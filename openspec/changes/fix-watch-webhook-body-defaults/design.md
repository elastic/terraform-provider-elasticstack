## Context

`populateWatcherJSONDefaults` (`internal/elasticsearch/watcher/watch/json_defaults.go:45`) is a
copy-on-write walk over a watch's JSON (`input`, `transform`, `condition`, `actions`) that fills in
defaults Elasticsearch injects on Get Watch, so the Plugin Framework's semantic-equality comparison
(`StringSemanticEquals`, specified by REQ-031 in `openspec/specs/elasticsearch-watch/spec.md`) does
not treat an Elasticsearch-injected default as a practitioner-made change. Today it knows about
exactly three shapes:

- `search.request.*` → `rest_total_hits_as_int`, `search_type`, `indices` (`fillSearchRequestDefaults`,
  `json_defaults.go:152`)
- `script.lang` → `"painless"` (`fillScriptLangDefault`, `json_defaults.go:173`)
- `logging.level` → `"info"` (`fillLoggingLevelDefault`, `json_defaults.go:182`)

Each is checked inside `walkWatcherJSONMap` (`json_defaults.go:64`) by looking for a specific key
(`search`, `script`, `logging`) on the current object and, if present and shaped as expected, filling
absent sub-keys via a clone-on-change helper.

Issue #5576 (root cause reproduced and a fix validated locally; the reporter has not yet confirmed
that it matches their own watches, whose `actions` are redacted in the failing job log)
identifies a fourth Elasticsearch-injected shape this function does not cover: a webhook action's
(or `http` input's `request`) `body`, when configured as an *object* whose `source` is itself an object,
is treated by Watcher as a Mustache template. Elasticsearch's Get Watch response for such a body
includes two fields the provider never configured:

```json
"body": {
  "source": { "...": "..." },
  "lang": "mustache",
  "options": { "content_type": "application/json;charset=utf-8" }
}
```

Because `populateWatcherJSONDefaults` doesn't fill these onto the *planned* value before comparing,
`StringSemanticEquals` reports a real difference between plan and post-apply state, and Terraform
raises "Provider produced inconsistent result after apply ... .actions: inconsistent values for
sensitive attribute" (the "sensitive" wording comes from the attribute being derived from a secret
elsewhere in the same JSON, e.g. a header; it is not evidence of a redaction bug). The watch itself
is still created/updated successfully in Elasticsearch — this is purely a plan/state consistency
defect in the provider, reproduced with a minimal webhook action; writing `lang` and
`options.content_type` explicitly in the config makes the plan empty.

It is not a regression: temporarily reverting #5461 reproduces the same failure. The validated fix
extends `populateWatcherJSONDefaults` with a fourth rule for this `body`/`source` shape under webhook
and `http` input requests, following the same absent-key-only, copy-on-write pattern as the three
existing rules.

## Goals / Non-Goals

**Goals:**
- Extend `populateWatcherJSONDefaults` so a `body` object whose `source` is itself an object gets an
  absent `lang` filled with `"mustache"` and an absent `options.content_type` filled with
  `"application/json;charset=utf-8"`, matching what Elasticsearch injects.
- Apply the new rule to a webhook action's `body` and to an `http` input's `request.body`, keyed on
  the `webhook` / `http.request` parent (mirroring how `fillScriptLangDefault` and
  `fillLoggingLevelDefault` key off a specific `script` / `logging` parent rather than a bare
  shape), so that literal payload data containing a similarly-shaped `body` is never rewritten.
- Leave an explicitly-configured `lang` or `options.content_type` untouched, including non-default
  values, exactly as the existing three rules already do for their respective keys.
- Leave `search.request.body` and literal payloads (for example a `simple` input) alone: they are
  not Mustache request templates, and must not receive the new defaults regardless of their
  contents. `search.request` continues to receive only its existing defaults.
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
- A general-purpose "any object that looks like a Mustache body" rule. The fix is scoped to the specific
  `body`/`source`-is-an-object shape under the request templates Elasticsearch actually injects defaults for, matching the
  precedent of the three existing rules (each keyed to a specific, narrow shape rather than a
  heuristic).

## Decisions

### 1. Scope the new rule to webhook actions and `http` input requests, keyed on the parent object

Add a fourth helper, e.g. `fillHTTPRequestBodyDefaults(request map[string]any) (map[string]any, bool)`,
called from `walkWatcherJSONMap` alongside the existing `search` / `script` / `logging` checks, in two
places:

- when the current object has a `webhook` key whose value is an object, apply the helper to that
  `webhook` object (the helper looks at its `body`);
- when the current object has an `http` key whose value is an object with a `request` object, apply
  the helper to that `request` object.

The helper fires only when the target's `body` is a `map[string]any` whose `source` is also a
`map[string]any`. It then fills an absent `lang` with `"mustache"` and an absent
`options.content_type` with `"application/json;charset=utf-8"` (synthesizing `options` as
`{"content_type": "application/json;charset=utf-8"}` when `options` is entirely absent; when `options`
is present but lacks `content_type`, add only `content_type` to a clone of `options`, preserving any
other keys). It never descends into `body`, so literal data inside a body is not inspected.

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
- Thread a `literal` flag through the walk, set when descending into a `simple` input's value, and
  skip the new rule while it is set: chosen. `simple` is the one place Watcher stores user-authored
  literal data as a watch input, and the flag costs one boolean on the existing recursive helpers.

### 2. `search.request.body` and literal payloads are excluded by construction, and tested

A `search.request.body` is never a target: `search.request` is reached through a `search` key,
`fillSearchRequestDefaults` only touches keys on `request` itself, and the new rule only looks at the
`body` of a `webhook` object or an `http` input's `request`. Literal `simple` input payloads are
excluded by the `literal` flag from Decision 1, including any `webhook` / `http.request` keys nested
inside them. This is enforced by the rule's keying and the flag, not by rule ordering.

The `literal` flag disables **only** the new body rule. The existing `search.request`, `script.lang`
and `logging.level` rules keep applying inside a `simple` payload exactly as today, so this change
does not alter any existing behavior outside the new rule.

The unit tests add negative cases for: a `search.request.body` with an object `source`; a `simple`
payload with a bare `body.source` object; a `simple` payload containing a `webhook` key; a `simple`
payload containing an `http.request` key; and the same nested inside a `chain` input. All must be
returned unchanged. A further test asserts that an existing default (for example `script.lang`) is
still filled inside a `simple` payload.

### 3. `options.content_type` merges into an existing `options`, it does not replace it

When `options` is present (e.g. a practitioner already sets `options.some_other_key`) but lacks
`content_type`, clone `options` and add `content_type` to the clone rather than treating `options`
as all-or-nothing. This matches the issue's proposed fix and the granularity the repro's workaround
uses (full `options` block provided explicitly is respected by the existing "key already present"
exclusion).

Why:
- Consistent with how `fillSearchRequestDefaults` fills each of its three keys independently rather
  than treating the whole `request` object as all-or-nothing.

## Open questions

One: whether the reporter's failing watches actually contain a webhook object `body`. The `actions`
in the failing job log are redacted, so this is unconfirmed; the fix is correct for the reproduced
shape regardless.

## Risks / Trade-offs

- **A future Watcher action type could use a templated `body` and need the same defaults** → It would
  not be covered until its parent key is added to the rule; this fails safe (no new false equality).
- **Unit tests alone may not catch the Elasticsearch-side injection shape drifting in a future stack
  version** → Mitigated by the new acceptance test, which runs apply + plan against a real cluster
  and would fail if Elasticsearch's injected shape changes.
