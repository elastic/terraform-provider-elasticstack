## 1. Helper: resolve expected `service`/`generic` frequency for the connected stack

- [x] 1.1 In `internal/kibana/security_entity_store/acc_test.go`, add an unexported helper (e.g.
      `expectedServiceGenericFrequency(t *testing.T) (service, generic string)`) that obtains a
      client via `clients.NewAcceptanceTestingElasticsearchScopedClient()`, calls
      `clients.AcceptanceServerInfo(ctx, client)`, and on `diags.HasError()` calls `t.Fatalf` with
      the diagnostics.
- [x] 1.2 Compare `serverVersion.Core()` against `version.Must(version.NewVersion("9.6.0"))` with
      `GreaterThanOrEqual`, OR'd with the `isServerless` return value. Return `("10m", "30m")` when
      that condition is true, else `("1m", "1m")`.

## 2. Replace the fixed-index `frequency` assertion with type-keyed checks

- [x] 2.0 Make `acctest.SkipIfNotAcceptanceTest(t)` the first statement of
      `TestAccDataSourceKibanaSecurityEntityStoreStatus_basic`, before `skipIfUnsupported(t)`, the
      helper from Task 1, and the `t.Cleanup` registration. `skipIfUnsupported(t)` does not skip when
      `TF_ACC` is unset and neither client helper checks it, so without this guard the helper would
      contact Elasticsearch during ordinary unit-test runs and fail without a live stack.
- [x] 2.1 In `TestAccDataSourceKibanaSecurityEntityStoreStatus_basic`'s first `TestStep` `Check`
      (`acc_test.go:326-347`), call the helper from Task 1 once before building the
      `resource.ComposeTestCheckFunc` list (after the guard from 2.0).
- [x] 2.2 Remove the `resource.TestCheckResourceAttr(statusDS, "engines.0.frequency", "1m")` line.
- [x] 2.3 Add four `resource.TestCheckTypeSetElemNestedAttrs(statusDS, "engines.*", map[string]string{"type": "<t>", "frequency": "<f>"})`
      calls to the same `ComposeTestCheckFunc` list:
      - `type: "host"`, `frequency: "1m"`
      - `type: "user"`, `frequency: "1m"`
      - `type: "service"`, `frequency: <service value from the helper>`
      - `type: "generic"`, `frequency: <generic value from the helper>`
- [x] 2.4 Leave every other assertion in the step unchanged: `engines.0.type` pattern match,
      `engines.0.status`, `engines.0.index_pattern`, `engines.0.field_history_length` (`"10"`),
      `engines.0.delay` (`"1m"`), `engines.0.lookback_period` (`"3h"`), the `error_action`/
      `error_message` unset checks, `checkEnginesHaveDistinctTypes`, `include_components` unset,
      `engines.0.components.#` unset, `space_id`, and `status_json`.
- [x] 2.5 Do not modify the `with_components` step, the `include_components` assertions, or
      `TestAccDataSourceKibanaSecurityEntityStoreStatus_notInstalled`.
- [x] 2.6 Do not modify `testdata/TestAccDataSourceKibanaSecurityEntityStoreStatus_basic/default/main.tf`
      (or any other fixture) — the install config keeps no `log_extraction` override.

## 3. Verification

- [x] 3.1 Run `go vet ./internal/kibana/security_entity_store/...` and `make build`.
- [x] 3.2 Run `OPENSPEC_TELEMETRY=0 ./node_modules/.bin/openspec validate entity-store-status-frequency-assertion --type change`
      and resolve any reported issues.
- [x] 3.3 At implementation time (not in this proposal), run
      `TF_ACC=1 go test ./internal/kibana/security_entity_store -run 'TestAccDataSourceKibanaSecurityEntityStoreStatus_basic$' -count=1 -v`
      (with the stack env vars from `dev-docs/high-level/testing.md` set) at least 5 times against a
      live 9.6.0 stack, and once each against 9.4.2 and 9.5.5. Without `TF_ACC=1` the test skips and
      exits successfully, so confirm each run reports `--- PASS` and not `--- SKIP`, with the
      per-type assertions matching the verified-defaults table in `design.md`.
