## 1. Implement the new default-filling rule

- [x] 1.1 In `internal/elasticsearch/watcher/watch/json_defaults.go`, add
      `fillHTTPRequestBodyDefaults(request map[string]any) (map[string]any, bool)`: when
      `request["body"]` is a `map[string]any` whose `source` is a string or a `map[string]any`, fill
      an absent `lang` with `"mustache"`; when `source` is a `map[string]any`, also fill an absent
      `options.content_type` with `"application/json;charset=utf-8"` (create `options` as
      `{"content_type": "application/json;charset=utf-8"}` when `options` is entirely absent; when
      `options` is present but is a `map[string]any` lacking `content_type`, clone it and add only
      `content_type`). Return `request, false` when `body` is absent or not an object, `source` is
      absent or neither a string nor an object, or nothing needs filling. The helper SHALL NOT
      descend into `body`.
- [x] 1.2 Wire the helper into `walkWatcherJSONMap`, alongside the existing `search` / `script` /
      `logging` checks, keyed on the parent: (a) when the current object has a `webhook` key whose
      value is an object, call the helper on that `webhook` object; (b) when it has an `http` key
      whose value is an object with a `request` object, call the helper on that `request`. Clone and
      replace only the changed parent (same `ensure()`/`changed` pattern used for `script` and
      `logging`). Do NOT key on a bare `body` key.
- [x] 1.3 Make the walk position-aware for the `input` attribute only. Add a `walkContext` threaded
      through `walkWatcherJSONMap` / `walkWatcherJSONValue` / `walkWatcherJSONSlice`, with states for
      a generic position, an input root (object keys are input types), a `chain` value, a chain
      `inputs` array, a named chain sub-input, and a `simple` literal payload. The input root maps
      `simple` to the literal state and `chain` to the chain state; a named sub-input's value is an
      input root again. Skip (a) and (b) from 1.2 only in the literal state; the `search`, `script`
      and `logging` rules MUST still run there. Do NOT use a bare key-name match on `simple`.
- [x] 1.4 Add `populateWatcherInputJSONDefaults`, start its walk in the input-root state, and use it
      (via an input-specific type and value constructor) for the `input` attribute in `schema.go`
      and `models.go`. `transform`, `condition` and `actions` keep `populateWatcherJSONDefaults`
      (generic start).
- [x] 1.5 Update the doc comment on `populateWatcherJSONDefaults` to describe the new rule alongside
      the three it already documents.
- [x] 1.6 Extend `watcherJSONDefaultsDescription` in `schema.go` to mention the injected body `lang`
      and `options.content_type` for webhook and `http` input request bodies, then run
      `make docs-generate` and commit `docs/resources/elasticsearch_watch.md`. The constant is shared,
      so the text also appears on `condition` and `transform`, as the existing search-default text
      already does.

## 2. Unit tests

- [x] 2.1 In `internal/elasticsearch/watcher/watch/json_defaults_test.go`, add a new test func
      `Test_populateWatcherJSONDefaults_httpRequestBody` (named like the existing
      `Test_populateWatcherJSONDefaults*` tests) covering, with the `simple` cases calling
      `populateWatcherInputJSONDefaults` and the others `populateWatcherJSONDefaults`:
      - a webhook action `body` with an object `source` and no `lang`/`options` gets both defaults
        filled
      - an `http` input `request.body` with the same shape gets both defaults filled
      - a string `body` (not an object) is left unchanged
      - an object `body` whose `source` is a string gets `lang` only (no `options`)
      - a `body` with no `source` (for example only an `id`), or a `source` that is neither a string
        nor an object, is left unchanged
      - an explicit `lang` (any value) is preserved, and `options.content_type` is still filled for
        an object `source`
      - an explicit `options.content_type` is preserved unchanged
      - `options` present with unrelated keys and no `content_type` gets `content_type` added while
        preserving the other keys (defensive only: Elasticsearch rejects other `options` keys)
      - a `search.request.body` with an object `source` is not affected by this rule
      - a `simple` input whose payload has `body.source` as an object, or contains a nested
        `webhook` key, or a nested `http.request` key (also inside a `chain` input), is not affected
        by this rule
      - an action id of `simple` (generic walk), a `chain` sub-input named `simple` holding an `http`
        input, and a `simple` field inside an `http` input's own request are all still filled
      - an existing default (for example `script.lang`) is still filled inside a `simple` payload
      - `simple` payloads with the webhook / http key two levels deep and inside an array stay
        unchanged
      - a non-object `options` value is left unchanged
      - the input tree is not mutated (copy-on-write) for both entry points, and an already-complete
        tree is returned as the same map
- [x] 2.2 Add `TestJSONWithDefaultsValue_StringSemanticEquals_webhookBodyDefaults` (semantic equality,
      using `watcherJSONValue` and `watcherInputJSONValue`): a webhook body omitting the defaults equals
      one with them injected; a different explicit `lang` is unequal; a string `source` equals injected
      `lang` but not injected `options`; an action id of `simple` is equal under the generic function;
      adding `lang` inside a `simple` payload is unequal under the input function. This is what backs
      the spec clauses that say a real change is still detected.
- [x] 2.3 Run `go test ./internal/elasticsearch/watcher/watch/... -run 'Test_populateWatcherJSONDefaults|TestJSONWithDefaultsValue_StringSemanticEquals'`
      and confirm they pass. The first pattern also matches the new
      `Test_populateWatcherJSONDefaults_httpRequestBody`.

## 3. Acceptance test

- [x] 3.1 Add `TestAccResourceWatch_webhookObjectBody` to
      `internal/elasticsearch/watcher/watch/acc_test.go` with a `testdata/` config that includes: the
      issue's minimal webhook action (foreach/max_iterations, an object `body.source` containing a
      Mustache placeholder, and a header carrying a secret value); a second action whose id is
      `simple`; a third action with a string `body.source`; and an `http` input with an object
      `body.source`. Give the `http` input and webhook requests explicit `params = {}` and
      `headers = {}`, since Elasticsearch also injects those (not covered by this change).
      The `chain` sub-input named `simple` case is covered by unit tests only, not by this acceptance
      test.
- [x] 3.2 The test's `terraform apply` step MUST succeed without a "Provider produced inconsistent
      result after apply" error. The acceptance framework already fails an apply step that leaves a
      non-empty plan, so no extra `PlanOnly` step is needed.

## 4. Specs, validation and delivery

- [x] 4.1 The delta spec
      `openspec/changes/fix-watch-webhook-body-defaults/specs/elasticsearch-watch/spec.md` modifies
      `Requirement: Semantic equality for Watcher-injected JSON defaults (REQ-031)` with the new rule,
      the `simple` exclusion, and their scenarios. Keep it in step with tasks 1 and 2.
- [x] 4.2 Run `OPENSPEC_TELEMETRY=0 ./node_modules/.bin/openspec validate
      fix-watch-webhook-body-defaults --type change`. It passes; the only warning is the
      long-requirement length warning that REQ-031 already triggers.
- [x] 4.3 Implementation PR: run `make build` and `make lint` (or `make check-lint`) on a clean tree,
      run `go test ./internal/elasticsearch/watcher/watch/...`, and run the new acceptance test with
      `TF_ACC=1` against a running Elastic Stack, per `dev-docs/high-level/testing.md`.
- [x] 4.4 Implementation PR: use a conventional title such as `fix(elasticsearch-watch): ...`, do not
      carry the `no-changelog` label, and do not hand-edit `CHANGELOG.md` (it is generated).
- [ ] 4.5 Implementation PR: run `openspec-verify-change` and apply the `verify-openspec` label (or
      run `openspec-sync-specs` and `openspec-archive-change`) so the REQ-031 delta lands in
      `openspec/specs/elasticsearch-watch/spec.md` and the change is archived, as in #3839 and #4538.
