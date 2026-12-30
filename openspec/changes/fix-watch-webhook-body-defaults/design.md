## Context

`populateWatcherJSONDefaults` (`internal/elasticsearch/watcher/watch/json_defaults.go`) is a
copy-on-write walk over a watch's JSON (`input`, `transform`, `condition`, `actions`) that fills in
defaults Elasticsearch injects on Get Watch, so the Plugin Framework's semantic-equality comparison
(`StringSemanticEquals`, specified by REQ-031 in `openspec/specs/elasticsearch-watch/spec.md`) does
not treat an Elasticsearch-injected default as a practitioner-made change. Today it knows about
exactly three shapes:

- `search.request.*` → `rest_total_hits_as_int`, `search_type`, `indices` (`fillSearchRequestDefaults`)
- `script.lang` → `"painless"` (`fillScriptLangDefault`)
- `logging.level` → `"info"` (`fillLoggingLevelDefault`)

Each is checked inside `walkWatcherJSONMap` by looking for a specific key
(`search`, `script`, `logging`) on the current object and, if present and shaped as expected, filling
absent sub-keys via a clone-on-change helper.

Issue #5576 (root cause reproduced and a fix validated locally; the reporter has not yet confirmed
that it matches their own watches, whose `actions` are redacted in the failing job log)
identifies a fourth Elasticsearch-injected shape this function does not cover: a webhook action's
(or `http` input's `request`) `body`, when configured as an *object* with a `source`, is treated by Watcher as a
Mustache template. Elasticsearch's Get Watch response for such a body includes fields the provider
never configured. For an object `source` it adds both `lang` and `options`:

```json
"body": {
  "source": { "...": "..." },
  "lang": "mustache",
  "options": { "content_type": "application/json;charset=utf-8" }
}
```

For a *string* `source` it adds only `lang: "mustache"` (no `options`). A string `body` and a body with
only an `id` (stored template) are returned untouched.

Because `populateWatcherJSONDefaults` doesn't fill these onto the *planned* value before comparing,
`StringSemanticEquals` reports a real difference between plan and post-apply state, and Terraform
raises "Provider produced inconsistent result after apply ... .actions: inconsistent values for
sensitive attribute" (the "sensitive" wording comes from the attribute being derived from a secret
elsewhere in the same JSON, e.g. a header; it is not evidence of a redaction bug). The watch itself
is still created/updated successfully in Elasticsearch — this is purely a plan/state consistency
defect in the provider, reproduced with a minimal webhook action; writing `lang` and
`options.content_type` explicitly in the config makes the plan empty.

It is not a regression. #5461 only changed `JSONWithDefaultsValue.Equal` and did not touch
`populateWatcherJSONDefaults`, which has never handled `body.lang` / `body.options` (it was introduced
in #4538). The validated fix extends `populateWatcherJSONDefaults` with a fourth rule for this
`body`/`source` shape under webhook and `http` input requests, following the same absent-key-only,
copy-on-write pattern as the three existing rules.

## Goals / Non-Goals

**Goals:**
- Extend `populateWatcherJSONDefaults` so a `body` object with a `source` gets an absent `lang` filled
  with `"mustache"`, and, when `source` is an object, an absent `options.content_type` filled with
  `"application/json;charset=utf-8"`, matching what Elasticsearch injects.
- Apply the new rule to a webhook action's `body` and to an `http` input's `request.body`, keyed on
  the `webhook` / `http.request` parent (mirroring how `fillScriptLangDefault` and
  `fillLoggingLevelDefault` key off a specific `script` / `logging` parent rather than a bare
  shape), so that literal payload data containing a similarly-shaped `body` is never rewritten.
- Leave an explicitly-configured `lang` or `options.content_type` untouched, including non-default
  values, exactly as the existing three rules already do for their respective keys.
- Leave `search.request.body` and literal payloads (for example a `simple` input) alone: they are
  not Mustache request templates, and must not receive the new defaults even when their own
  keys look like a templated body (for example an object `source`). `search.request` continues to receive only its existing defaults.
- Add unit test coverage for the new rule and its exclusions, plus one acceptance test reproducing
  the issue's repro end-to-end (apply succeeds, follow-up plan is empty).

**Non-Goals:**
- Changing `actions_merge.go` or any redaction-preservation behavior — the reporter's investigation
  confirmed redaction merging already works correctly here; the "sensitive attribute" wording in the
  error is a side effect of which attribute carries the diff, not a redaction defect.
- Explaining or fixing the report's secondary, unreproduced observation that an unrelated watch's
  `actions` appeared to change in the same deployment. The reporter could not confirm a cause for
  that; it is out of scope for this change, which fixes the one root cause they did confirm and test.
- Any change to the `search.request`, `script.lang`, or `logging.level` default-filling rules or
  their existing scenarios.
- An object `source` combined with an explicit non-default `options.content_type`. Elasticsearch
  serialises such a source to a *string* on write (`{"a":1}` becomes `"{\"a\":1}"`), so the stored
  value no longer matches the configured JSON and cannot be normalized by filling defaults. This
  is a separate limitation and is not addressed here.
- A general-purpose "any object that looks like a Mustache body" rule. The fix is scoped to the specific
  `body`/`source`-is-an-object shape under the request templates Elasticsearch actually injects defaults for, matching the
  precedent of the three existing rules (each keyed to a specific, narrow shape rather than a
  heuristic).

## Decisions

### 1. Scope the new rule to webhook actions and `http` input requests, keyed on the parent object

Add a fourth helper, `fillHTTPRequestBodyDefaults(request map[string]any) (map[string]any, bool)` (the
`request` parameter is the `webhook` object, or an `http` input's `request` object),
called from `walkWatcherJSONMap` alongside the existing `search` / `script` / `logging` checks, in two
places:

- when the current object has a `webhook` key whose value is an object, apply the helper to that
  `webhook` object (the helper looks at its `body`);
- when the current object has an `http` key whose value is an object with a `request` object, apply
  the helper to that `request` object.

The helper fires only when the target's `body` is a `map[string]any` with a `source` that is either
a string or a `map[string]any`. It fills an absent `lang` with `"mustache"` for either kind of
`source`. For an *object* `source` only, it also fills an absent `options.content_type` with
`"application/json;charset=utf-8"` (synthesizing `options` as
`{"content_type": "application/json;charset=utf-8"}` when `options` is entirely absent; when
`options` is present but lacks `content_type`, add only `content_type` to a clone of `options`). A body
without a `source` (for example one with only an `id`) is left alone. The helper itself only inspects
the direct `body` and does not recurse into it. (The surrounding walk still visits every nested
object, so see Risks for what that means for a `webhook` or `http.request` key nested inside other
literal JSON.)

Why:
- A bare `body`-plus-object-`source` shape is **not** unambiguous. `walkWatcherJSONMap` visits every
  child object before applying its own helpers, so a rule keyed only on the shape of `body` would also
  fire on literal data such as a `simple` input payload (`{"simple":{"body":{"source":{"x":1}}}}`,
  which Elasticsearch returns untouched) and on any nested payload that happens to contain a `body`
  key. That would make adding or removing `lang` / `options` in such data compare equal and hide real
  remote changes from Terraform. The `script` and `logging` rules key on a specific parent key for the
  same reason (`script.lang`, `logging.level` are only filled under their own key); this rule follows
  that precedent by keying on the specific parents Elasticsearch injects the defaults for.
- Elasticsearch injects these defaults only into HTTP request templates: a webhook action and an
  `http` input's `request`. (Watcher has no `http` action type; `PUT _watcher/watch` with one fails
  with `unknown action type [http]`. Other `body`-bearing objects are not request templates.)

Alternatives considered:
- Match any object with a `body` key whose `source` is an object (shape only): rejected, see the
  collision with literal payloads above.
- Key on the parent only (`webhook` / `http.request`), with no further context: rejected, because the
  walk is recursive and would still match a `webhook` or `http` key *inside* literal payload data
  (for example `{"simple":{"webhook":{"body":{"source":{...}}}}}`), contradicting the exclusion in
  REQ-031.
- Thread a boolean `literal` flag, set whenever the walk descends into a key *named* `simple`:
  rejected. `actions` is keyed by user-chosen action ids, and a `chain` input's sub-inputs are keyed
  by user-chosen names, so an action id or sub-input name of `simple` would switch the rule off for
  a real webhook and leave #5576 unfixed for that watch. (Verified against Elasticsearch: an action
  id of `simple` is returned with `lang` and `options` injected.)
- Track the walk's position with a small context value and treat `simple` as literal only where it
  is an input *type* (chosen; see below).

The walk carries a `walkContext` that changes as it descends:

- the `input` attribute starts in an "input root" context, where object keys are input types. A key
  `simple` there switches the context to "literal" for the whole subtree; a key `chain` leads to its
  `inputs` array, whose elements are objects keyed by user-chosen sub-input names, and the value of
  each name is again an input root. A key named `simple` in the *name* position is therefore not
  special;
- every other attribute (`transform`, `condition`, `actions`) starts in a generic context in which
  `simple` has no meaning, so an action id of `simple` is an ordinary webhook;
- a `simple` key anywhere else (for example a field inside an `http` request) is not an input type
  and is not special.

This needs the `input` attribute to use its own populate function (an input-specific wrapper around
the same walk) while the other three attributes keep the existing one.

### 2. `search.request.body` and `simple` payloads are excluded, and tested

The new rule is evaluated only on the `body` that is a direct child of a `webhook` object or of an
`http` input's `request`. A `search.request.body` is therefore not a target: `search.request` is
reached through a `search` key, `fillSearchRequestDefaults` only touches keys on `request` itself, and
the new rule never looks at a `body` under it. A `body` is also never treated as a request template
merely because of its own shape.

A `simple` input's payload is excluded by the "literal" context from Decision 1, including any
`webhook` / `http.request` keys nested inside it. That exclusion is enforced by the walk context, not
by rule ordering. The literal context disables **only** the new body rule. The existing
`search.request`, `script.lang` and `logging.level` rules keep applying inside a `simple` payload
exactly as today, so this change does not alter any existing behavior outside the new rule.

The unit tests add negative cases for: a `search.request.body` with an object `source`; a `simple`
payload with a bare `body.source` object; a `simple` payload containing a `webhook` key; one
containing an `http.request` key; those same keys nested two levels deep and inside an array; and the
same nested inside a `chain` input. All must be returned unchanged. Positive cases confirm the context
is not a key-name match: an action id of `simple`, a `chain` sub-input named `simple`, and a `simple`
field inside an `http` input's own request are all still filled. A further test asserts that an
existing default (for example `script.lang`) is still filled inside a `simple` payload, and
semantic-equality tests assert that adding `lang` to a `simple` payload is detected as a real change.

### 3. `lang` and `options.content_type` are filled independently

`lang` is filled whenever the `body` has a string or object `source`; `options.content_type` only
when `source` is an object. Each is filled only when absent, so an explicit `lang` still gets the
`content_type` default, and vice versa. When `options` is present but lacks `content_type`, the
helper clones `options` and adds `content_type` rather than treating `options` as all-or-nothing.
(Elasticsearch itself rejects `options` keys other than `content_type` with a 400 `illegal compiler
options`, so preserving other `options` keys is defensive behavior covered only by a unit test, not
something practitioners can configure.)

Why:
- Consistent with how `fillSearchRequestDefaults` fills each of its three keys independently rather
  than treating the whole `request` object as all-or-nothing.

## Open questions

Whether the reporter's failing watches actually contain a webhook object `body`. The `actions`
in the failing job log are redacted, so this is unconfirmed; the fix is correct for the reproduced
shape regardless.

## Risks / Trade-offs

- **A `webhook` or `http.request` key inside other user-supplied literal JSON, outside a `simple`
  payload, is not distinguished from a real request template** (for example `script.params.webhook`,
  a Query DSL field named `webhook`, or a `webhook` key inside another webhook's `body.source`). The
  walk is recursive and the rule is keyed on the parent key, so such an object would receive the
  defaults on both sides of the comparison, and a practitioner edit that only adds or removes
  `lang` / `options` there would compare equal. This is very unlikely, the rule only fills defaults
  when `body.source` is present, and it is the same class of imprecision the existing key-based rules
  already have. If a real collision appears, add ancestry tracking for those positions.
- **The `input`-only populate function adds a six-state walk context** for the `simple` exclusion. The
  alternative is applying the rule unconditionally, which would inject `lang` / `options` into a
  user's `simple` payload on both sides and mask real drift there. The extra machinery is small
  (an int-valued context and one switch) and is covered by unit tests.
- **A future Watcher action type could use a templated `body` and need the same defaults** → It would
  not be covered until its parent key is added to the rule; this fails safe (no new false equality).
- **Unit tests alone may not catch the Elasticsearch-side injection shape drifting in a future stack
  version** → Mitigated by the new acceptance test, which runs apply + plan against a real cluster
  and would fail if Elasticsearch's injected shape changes.
