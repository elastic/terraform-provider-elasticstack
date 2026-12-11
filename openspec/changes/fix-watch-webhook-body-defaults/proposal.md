## Why

Issue #5576: applying an `elasticstack_elasticsearch_watch` whose `webhook` action (or `http` input
request) has an *object* `body` with a `source` fails with `Provider produced inconsistent result
after apply ... .actions: inconsistent values for sensitive attribute`, even though the watch is
actually created or updated in Elasticsearch.

Elasticsearch Watcher treats such a body as a Mustache template. On Get Watch it returns the body
with fields the provider never configured and never defaults: `"lang":"mustache"` next to `source`,
and, when `source` is an object, also `"options":{"content_type":"application/json;charset=utf-8"}`.
`populateWatcherJSONDefaults` (`internal/elasticsearch/watcher/watch/json_defaults.go`) is the
function that fills Elasticsearch-injected defaults so semantic equality treats them as unchanged
(REQ-031 in `openspec/specs/elasticsearch-watch/spec.md`). It only knows about `search.request.*`,
`script.lang` and `logging.level`, so the post-apply `actions` (or `input`) value differs from the
planned value and Terraform rejects the result. The error says "sensitive attribute" only because the
diffed value is derived from a sensitive secret (for example a webhook `Authorization` header). The
redaction merge itself is unaffected and works correctly.

This is not a regression. #5461 only changed `JSONWithDefaultsValue.Equal` and did not touch
`populateWatcherJSONDefaults`, which has never handled `body.lang` / `body.options` (it was introduced
in #4538). A practitioner can work around the problem today by writing `lang` and
`options.content_type` explicitly in the `body`, but that requires knowing the exact injected shape,
which is undocumented.

This change extends `populateWatcherJSONDefaults` to also fill `lang: "mustache"` and
`options.content_type: "application/json;charset=utf-8"` on the `body` of a webhook action and of an
`http` input's `request`, when that `body` is an object with a `source` (`lang` for a string or object
`source`, `options` only for an object `source`). It mirrors the existing `script.lang` and
`logging.level` rules, which also key on a specific parent object.

The fix was reproduced and validated locally against a minimal webhook action. The reporter has not yet
confirmed that the failing watches in their job log use this shape, because their `actions` are
redacted there. This change covers the `body` defaults only. Other fields Elasticsearch injects into
request templates (for example empty `params` and `headers` on an `http` input request) are not
addressed here, and configurations should set them explicitly.

## What Changes

- Extend `populateWatcherJSONDefaults` with a new default-filling rule. Wherever a JSON object has a
  `webhook` key, or an `http` key with a `request` object, and the `body` of that webhook / request is
  an object with a `source` that is a string or an object, fill an absent `lang` with `"mustache"`.
  When `source` is an object, also fill an absent `options.content_type` with
  `"application/json;charset=utf-8"` (creating `options` when it is absent). The rule follows the same
  copy-on-write, absent-key-only semantics the function already uses for `search.request`,
  `script.lang` and `logging.level`.
- Make the walk position-aware for the `input` attribute only, so that the payload of a `simple`
  input (including any `webhook` / `http.request` keys inside it) is excluded from the new rule, while
  an action id or `chain` sub-input *named* `simple` is not. The `input` attribute gets its own
  populate function for this; `transform`, `condition` and `actions` keep the existing generic one.
- Do not apply the new `lang` / `options.content_type` defaults when: `body` is a string; `body` has
  no `source` (for example it has only an `id`); or the `body` is not directly under a `webhook`
  object or an `http` input's `request`. An already-present `lang` or `options.content_type` is never
  overwritten, and the two are filled independently. The existing `search.request`, `script.lang` and
  `logging.level` rules are unchanged everywhere, including inside a `simple` payload.
- Out of scope: an object `source` combined with an explicit non-default `options.content_type`.
  Elasticsearch serialises such a source to a string, so the stored value differs from the
  configuration in a way default-filling cannot reconcile.
- Add unit tests in `json_defaults_test.go` for the new rule, its exclusions and the `simple`
  handling, and a semantic-equality test showing that injected defaults compare equal while real
  changes compare unequal.
- Add acceptance test `TestAccResourceWatch_webhookObjectBody`: the issue's minimal webhook action, an
  action id of `simple`, a string `source` and an `http` input body. Apply must succeed without a
  "Provider produced inconsistent result" error, and the acceptance framework's post-apply plan must
  be empty.
- Update the user-facing `watcherJSONDefaultsDescription` in `schema.go` and regenerate
  `docs/resources/elasticsearch_watch.md`.
- Update `Requirement: Semantic equality for Watcher-injected JSON defaults (REQ-031)`: add the new
  rule, the `simple` exclusion and their scenarios, and change its populate-function sentence (the
  `input` attribute now has its own populate function). No existing scenario changes.

## Capabilities

### New Capabilities

- None. This change extends one existing capability.

### Modified Capabilities

- `elasticsearch-watch`: modifies `Requirement: Semantic equality for Watcher-injected JSON defaults
  (REQ-031)`. The requirement's prose gains the Mustache-template `body` rule and the `simple`
  exclusion, and its populate-function sentence changes from one shared function to a generic function
  plus an input-specific one. Existing scenarios are unchanged.

## Impact

- **Changed code**: `internal/elasticsearch/watcher/watch/json_defaults.go` (new
  `fillHTTPRequestBodyDefaults` helper, a `walkContext` threaded through the walk, and
  `populateWatcherInputJSONDefaults` with input-specific type and value constructors); `schema.go`
  (the `input` attribute's custom type, and the shared defaults description); `models.go` (the `input`
  value constructor).
- **Changed tests**: `json_defaults_test.go` (new unit and semantic-equality tests) and `acc_test.go`
  plus its `testdata/` directory (new acceptance test).
- **Changed docs**: `docs/resources/elasticsearch_watch.md` (generated).
- **Out of scope**: any change to `actions_merge.go` or redaction-merge behavior (it works correctly
  here); the unexplained `actions` diff on a second watch in the original report, for which no root
  cause was found; any change to the `search.request`, `script.lang` or `logging.level` rules; other
  Elasticsearch-injected request-template fields such as `params` and `headers`.
