## 1. Implement the new default-filling rule

- [ ] 1.1 In `internal/elasticsearch/watcher/watch/json_defaults.go`, add
      `fillWebhookBodyDefaults(body map[string]any) (map[string]any, bool)`: when `body["source"]` is
      a `map[string]any`, fill an absent `lang` with `"mustache"`; fill an absent
      `options.content_type` with `"application/json;charset=utf-8"` (create `options` as
      `{"content_type": "application/json;charset=utf-8"}` when `options` is entirely absent; when
      `options` is present but is a `map[string]any` lacking `content_type`, clone it and add only
      `content_type`). Leave `body` unchanged (return `body, false`) when `source` is absent or not an
      object, or when both `lang` and `options.content_type` are already present.
- [ ] 1.2 Wire the new helper into `walkWatcherJSONMap`, alongside the existing `search` / `script` /
      `logging` checks: when the current object has a `body` key whose value is a `map[string]any`,
      call `fillWebhookBodyDefaults` and, if changed, clone the current object's `body` key with the
      result (same `ensure()`/`changed` pattern already used for `script` and `logging`).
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
      - a `search.request.body` is not affected by this rule (existing search-request-only fixtures
        continue to pass unchanged)
- [ ] 2.2 Run `go test ./internal/elasticsearch/watcher/watch/... -run Test_populateWatcherJSONDefaults`
      (and any other renamed/related unit test funcs in that file) and confirm they pass.

## 3. Acceptance test

- [ ] 3.1 Add `TestAccResourceWatch_webhookObjectBody` to
      `internal/elasticsearch/watcher/watch/acc_test.go`, reproducing the issue's minimal webhook
      example (a webhook action with foreach/max_iterations and an object `body.source` containing a
      Mustache placeholder, plus a header carrying a secret value) using the existing acceptance-test
      helpers/patterns in that file (see the `TestAccResourceWatch_redactedWebhookAuthPreserved` /
      `TestAccResourceWatch_watcherJSONDefaultsOmitted` style tests for structure and `testdata/`
      conventions).
- [ ] 3.2 Assert the test's `terraform apply` step succeeds without a "Provider produced inconsistent
      result after apply" error, and that a subsequent `terraform plan` step (`PlanOnly: true` /
      `ExpectNonEmptyPlan: false`, matching this file's existing idempotency-check pattern) reports no
      changes.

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
