## Why

Issue #5576: applying an `elasticstack_elasticsearch_watch` whose `webhook` action (or `http` input
request) has an *object* `body` whose `source` field is itself an object fails with `Provider
produced inconsistent result after apply ... .actions: inconsistent values for sensitive
attribute`, even though the watch is actually created/updated in Elasticsearch. Elasticsearch
Watcher treats such a body as a Mustache template and, on Get Watch, returns it with two fields the
provider never configured and never defaults: `"lang":"mustache"` and `"options":{"content_type":
"application/json;charset=utf-8"}` next to `source`. `populateWatcherJSONDefaults`
(`internal/elasticsearch/watcher/watch/json_defaults.go`) — the function that fills
Elasticsearch-injected defaults so semantic equality treats them as unchanged (REQ-031 in
`openspec/specs/elasticsearch-watch/spec.md`) — only knows about `search.request.*`, `script.lang`,
and `logging.level`. It has no notion of a Mustache-templated `body`, so the post-apply `actions` (or
`input`) value differs from the planned value and Terraform rejects the result. The error reports
"sensitive attribute" only because the diffed value is derived from a sensitive secret (for example
a webhook `Authorization` header); the redaction merge itself is unaffected and working correctly.

This is reproducible with a minimal webhook action (see the issue's repro) and is not a regression:
reverting #5461 does not change the behavior, so this is a long-standing gap in
`populateWatcherJSONDefaults`'s coverage of Watcher-injected defaults, not a regression introduced by
a recent change. A practitioner can work around it today by writing `lang` and `options.content_type`
explicitly in their `body`, but that requires knowing the exact injected shape, which is undocumented.

This change implements a fix that was reproduced and validated locally: extend
`populateWatcherJSONDefaults` to also fill `lang: "mustache"` and
`options.content_type: "application/json;charset=utf-8"` on the `body` of a webhook action and of an
`http` input's `request`, when that `body` is an object whose `source` is itself an object —
mirroring the existing `script.lang` and `logging.level` default-filling pattern, which also keys on a
specific parent. The reporter has not yet confirmed that the failing watches in their job log use this
shape (their `actions` are redacted there).

## What Changes

- Extend `populateWatcherJSONDefaults` (`internal/elasticsearch/watcher/watch/json_defaults.go`) with
  a new default-filling rule: wherever a JSON object has a `webhook` key, or an `http` key with a
  `request` object, and the `body` of that webhook / request is an object containing a `source` key
  whose value is itself an object, fill an absent `lang` with `"mustache"`
  and fill an absent `options.content_type` with `"application/json;charset=utf-8"` (creating
  `options` as `{"content_type": "application/json;charset=utf-8"}` when `options` itself is absent).
  This follows the same copy-on-write, absent-key-only semantics the function already uses for
  `search.request`, `script.lang`, and `logging.level`.
- Explicitly do **not** apply this default when: `body` is a string (not an object); `body.source` is
  a string (not an object); `lang` or `options.content_type` is already present (an explicit value is
  always preserved, even if it differs from the default); or the `body` is not directly under a
  `webhook` object or an `http` input's `request` — in particular a `search.request.body` and literal
  payload data such as a `simple` input are never touched, regardless of their contents.
- Add unit tests to `internal/elasticsearch/watcher/watch/json_defaults_test.go` covering: a webhook
  action body with an absent `lang`/`options`, an `http` input request body with the same shape, a
  string `body` (unaffected), a string `body.source` (unaffected), an explicit non-default `lang` or
  `options.content_type` (preserved), and a `search.request.body` whose own `source`-shaped content
  must not receive the new defaults, and a `simple` input payload with a `body.source` object
  (unaffected).
- Add an acceptance test `TestAccResourceWatch_webhookObjectBody` (or equivalent name) to
  `internal/elasticsearch/watcher/watch/acc_test.go` reproducing the issue's minimal webhook example
  and asserting both that `terraform apply` succeeds without a "Provider produced inconsistent
  result" error and that the follow-up `terraform plan` is empty.
- Add scenarios to the `elasticsearch-watch` capability's existing `Requirement: Semantic equality for
  Watcher-injected JSON defaults (REQ-031)` stating the new `body.lang` / `body.options.content_type`
  default-filling rule, its scope (webhook actions and `http` input requests; not
  `search.request.body` or literal payloads), and the absent-key-only / explicit-value-preserved behavior — without
  altering any of that requirement's existing scenarios or the `search.request` / `script.lang` /
  `logging.level` behavior it already specifies.

## Capabilities

### New Capabilities

- None. This change extends one existing capability.

### Modified Capabilities

- `elasticsearch-watch`: extends `Requirement: Semantic equality for Watcher-injected JSON defaults
  (REQ-031)` with the Mustache-template `body` default-filling rule described above. No existing
  requirement or scenario in that capability changes.

## Impact

- **Changed code**: `internal/elasticsearch/watcher/watch/json_defaults.go` (new helper alongside
  `fillSearchRequestDefaults`, `fillScriptLangDefault`, `fillLoggingLevelDefault`, wired into
  `walkWatcherJSONMap`).
- **Changed tests**: `internal/elasticsearch/watcher/watch/json_defaults_test.go` (new unit cases);
  `internal/elasticsearch/watcher/watch/acc_test.go` (new acceptance test).
- **Out of scope**: any change to `actions_merge.go` / redaction-merge behavior (already working
  correctly per the issue's own investigation); the unexplained `actions` diff on an unrelated watch
  mentioned in the original bug report, which the reporter could not reproduce a root cause for and
  which this change does not attempt to address; any change to `search.request`, `script.lang`, or
  `logging.level` default-filling.
