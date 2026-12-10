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

Issue #5576 (reported, root-caused, and fixed by the same practitioner who triggered this proposal)
identifies a fourth Elasticsearch-injected shape this function does not cover: a webhook action's
(or `http` input/action's) `body`, when configured as an *object* whose `source` is itself an object,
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
defect in the provider, confirmed by the reporter's repro and workaround (writing `lang` and
`options.content_type` explicitly makes the plan empty).

The reporter verified this is not a regression (temporarily reverting #5461 reproduces the same
failure) and verified a fix: extend `populateWatcherJSONDefaults` with a fourth rule for this
`body`/`source` shape, following the same absent-key-only, copy-on-write pattern as the three
existing rules.

## Goals / Non-Goals

**Goals:**
- Extend `populateWatcherJSONDefaults` so a `body` object whose `source` is itself an object gets an
  absent `lang` filled with `"mustache"` and an absent `options.content_type` filled with
  `"application/json;charset=utf-8"`, matching what Elasticsearch injects.
- Apply the new rule wherever such a `body` appears in watch JSON — webhook actions, `http` inputs,
  and `http` actions alike — without requiring the caller to know which action/input type it's under
  (mirroring how `fillScriptLangDefault` and `fillLoggingLevelDefault` already key off the presence
  of a `script` / `logging` object rather than the surrounding action type).
- Leave an explicitly-configured `lang` or `options.content_type` untouched, including non-default
  values, exactly as the existing three rules already do for their respective keys.
- Leave `search.request.body` alone: a search request's `body` is an Elasticsearch Query DSL body,
  not a Mustache template, and must continue to receive only the existing `search.request` defaults.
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
- A general-purpose "any Mustache template anywhere" rule. The fix is scoped to the specific
  `body`/`source`-is-an-object shape Elasticsearch actually injects defaults for, matching the
  precedent of the three existing rules (each keyed to a specific, narrow shape rather than a
  heuristic).

## Decisions

### 1. Key the new rule off `body` + object `source`, not off action/input type

Add a fourth helper, e.g. `fillWebhookBodyDefaults(body map[string]any) (map[string]any, bool)`,
called from `walkWatcherJSONMap` alongside the existing `search` / `script` / `logging` checks:
whenever the current object has a `body` key whose value is a `map[string]any` that itself has a
`source` key whose value is also a `map[string]any`, fill absent `lang` with `"mustache"` and absent
`options.content_type` with `"application/json;charset=utf-8"` (synthesizing `options` as
`{"content_type": "application/json;charset=utf-8"}` when `options` is entirely absent; when
`options` is present but lacks `content_type`, add only `content_type` to the existing `options`
clone, preserving any other keys already in `options`).

Why:
- Matches the existing pattern exactly: `script`/`logging` rules don't care whether they're under an
  action, a condition, or a transform — they fire on shape, not position. Keying on shape means the
  new rule automatically covers webhook actions, `http` inputs, and `http` actions (and any future
  action type with the same `body`/`source` shape) without the walk needing to special-case any of
  them by name.
- Avoids a combinatorial "is this under `actions.*.webhook` or `input.http` or `actions.*.http`"
  check, which would need to track ancestry the copy-on-write walk doesn't otherwise need.

Alternatives considered:
- Match only inside an object that also has a `webhook` or `http` sibling key: rejected as more
  fragile and unnecessary — a `body` object with an object `source` is unambiguous on its own (a
  Query DSL search body does not have this shape in practice, and even if some future action type
  introduced a similarly-shaped non-templated `body`, the narrower rule would need updating anyway;
  shape-matching is simplest and matches precedent).

### 2. Exclude `search.request.body` explicitly, by rule ordering and shape, not by a special case

Since `fillSearchRequestDefaults` only ever touches keys directly on the `request` object
(`rest_total_hits_as_int`, `search_type`, `indices`) and never descends into `request.body`, and the
new `body`/`source` rule only fires when `body.source` is an object, a `search.request.body` whose
`query` DSL happens to have a `source`-named sub-key (unlikely in practice, but the walk doesn't know
Query DSL semantics) would need to not match. Rather than threading an "am I under a `search` key"
flag through the recursive walk, document and test this as a shape-level non-concern: real
Elasticsearch Query DSL does not use a top-level `source` key with object-shaped content inside
`search.request.body`, so the new rule's shape check (`body.source` is an object) does not
practically collide with search bodies, and existing search-body test fixtures (none of which use a
`source` key inside `body`) confirm no regression. If review surfaces a concrete Query DSL shape that
would collide, narrow the rule at that point; no speculative guard is added now.

Why:
- The existing three rules already rely on similar shape-based disambiguation (e.g. `logging.level`
  doesn't check that it isn't somehow inside a `script`); adding an ancestry-tracking mechanism only
  for this one rule would be inconsistent with the rest of the file and is not justified by a
  concrete collision.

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

None. This proposal follows the issue reporter's own tested root-cause analysis and fix, and the
human direction on the issue ("implement the proposed fixed") takes precedence over further
exploration of alternative approaches.

## Risks / Trade-offs

- **A future Watcher action type could use a `body`/`source`-shaped object for a non-templated
  purpose, picking up this default incorrectly** → Scoped narrowly to the exact shape Elasticsearch
  is confirmed to inject for today; if a collision is found, the rule can be narrowed by action-type
  ancestry at that point without changing its external behavior for the webhook/http case.
- **Unit tests alone may not catch the Elasticsearch-side injection shape drifting in a future stack
  version** → Mitigated by the new acceptance test, which runs apply + plan against a real cluster
  and would fail if Elasticsearch's injected shape changes.
