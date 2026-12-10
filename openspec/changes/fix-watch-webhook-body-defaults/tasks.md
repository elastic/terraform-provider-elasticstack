## 1. Implement the new default-filling rule

- [ ] 1.1 In `internal/elasticsearch/watcher/watch/json_defaults.go`, add
      `fillHTTPRequestBodyDefaults(request map[string]any) (map[string]any, bool)`: when
      `request["body"]` is a `map[string]any` whose `source` is a `map[string]any`, fill an absent
      `lang` with `"mustache"`; fill an absent `options.content_type` with
      `"application/json;charset=utf-8"` (create `options` as
      `{"content_type": "application/json;charset=utf-8"}` when `options` is entirely absent; when
      `options` is present but is a `map[string]any` lacking `content_type`, clone it and add only
      `content_type`). Return `request, false` when `body` is absent or not an object, `source` is
      absent or not an object, or both `lang` and `options.content_type` are already present. The
      helper SHALL NOT descend into `body`.
- [ ] 1.2 Wire the helper into `walkWatcherJSONMap`, alongside the existing `search` / `script` /
      `logging` checks, keyed on the parent: (a) when the current object has a `webhook` key whose
      value is an object, call the helper on that `webhook` object; (b) when it has an `http` key
      whose value is an object with a `request` object, call the helper on that `request`. In both
      cases clone and replace only the changed parent (same `ensure()`/`changed` pattern used for
      `script` and `logging`). Do NOT key on a bare `body` key. Thread a `literal bool` through
      `walkWatcherJSONMap` / `walkWatcherJSONValue` / `walkWatcherJSONSlice`, set when descending
      into the value of a `simple` key, and skip (a) and (b) while it is set. The existing `search`,
      `script` and `logging` rules MUST still run while it is set.
- [ ] 1.3 Update the doc comment on `populateWatcherJSONDefaults` (`json_defaults.go:33-44`) to
      describe the new rule alongside the three it already documents.

## 2. Unit tests

- [ ] 2.1 In `internal/elasticsearch/watcher/watch/json_defaults_test.go`, add cases to the existing
      table-driven test(s) covering:
      - a webhook action `body` with an object `source` and no `lang`/`options` gets both defaults
        filled
      - an `http` input `request.body` with the same shape gets both defaults filled
      - a string `body` (not an object) is left unchanged
      - an object `body` whose `source` is a string (not an object) is left unchanged
      - an explicit non-default `lang` (e.g. `"mustache_json"` or any other value) is preserved
        unchanged
      - an explicit `options.content_type` is preserved unchanged, including when other `options`
        keys are present alongside it
      - `options` present with unrelated keys and no `content_type` gets `content_type` added while
        preserving the other keys
      - a `search.request.body` with an object `source` is not affected by this rule (existing
        search-request-only fixtures continue to pass unchanged)
      - a `simple` input whose payload has `body.source` as an object, or contains a nested
        `webhook` key, or a nested `http.request` key (also when inside a `chain` input), is not
        affected by this rule
      - an existing default (for example `script.lang`) is still filled inside a `simple` payload
      - the input tree is not mutated (copy-on-write)
- [ ] 2.2 Run `go test ./internal/elasticsearch/watcher/watch/... -run 'Test_populateWatcherJSONDefaults|TestJSONWithDefaultsValue_StringSemanticEquals_watcherDefaults'`
      (and any new test funcs added for this rule) and confirm they pass.

## 3. Acceptance test

- [ ] 3.1 Add `TestAccResourceWatch_webhookObjectBody` to
      `internal/elasticsearch/watcher/watch/acc_test.go`, reproducing the issue's minimal webhook
      example (a webhook action with foreach/max_iterations and an object `body.source` containing a
      Mustache placeholder, plus a header carrying a secret value) using the existing acceptance-test
      helpers/patterns in that file (see the `TestAccResourceWatch_redactedWebhookAuthPreserved` /
      `TestAccResourceWatch_watcherJSONDefaultsOmitted` style tests for structure and `testdata/`
      conventions).
- [ ] 3.2 Assert the test's `terraform apply` step succeeds without a "Provider produced inconsistent
      result after apply" error, and that a subsequent `terraform plan` step reports no changes. The acceptance framework already fails an apply step that leaves a non-empty
      plan; add an explicit `PlanOnly` step only if a later update step needs it.

## 4. Specs and validation

- [ ] 4.1 Add the new scenarios to
      `openspec/changes/fix-watch-webhook-body-defaults/specs/elasticsearch-watch/spec.md` under a
      `MODIFIED Requirements` section for `Requirement: Semantic equality for Watcher-injected JSON
      defaults (REQ-031)`, stating the new `body.lang` / `body.options.content_type` rule and its
      exclusions.
- [ ] 4.2 Run `OPENSPEC_TELEMETRY=0 ./node_modules/.bin/openspec validate
      fix-watch-webhook-body-defaults --type change` and resolve any reported issues.
- [ ] 4.3 (Implementer, not this proposal) Run `go test ./internal/elasticsearch/watcher/watch/...`
      for the full package, and the new acceptance test with `TF_ACC=1` against a running Elastic
      Stack, per `dev-docs/high-level/testing.md`.
