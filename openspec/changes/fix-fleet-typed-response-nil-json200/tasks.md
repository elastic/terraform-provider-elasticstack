## 1. Guard `output.go` callbacks

- [ ] 1.1 `internal/clients/fleet/output.go:37` (`GetOutputs`): change
      `func() *[]kbapi.OutputUnion { return &resp.JSON200.Items }` to check
      `if resp.JSON200 == nil { return nil }` before returning `&resp.JSON200.Items`.
- [ ] 1.2 `internal/clients/fleet/output.go:51` (`GetOutput`): same guard before
      `&resp.JSON200.Item`.
- [ ] 1.3 `internal/clients/fleet/output.go:62` (`CreateOutput`): same guard before
      `&resp.JSON200.Item`.
- [ ] 1.4 `internal/clients/fleet/output.go:75` (`UpdateOutput`): same guard before
      `&resp.JSON200.Item`.

## 2. Guard `fleet_server_host.go` callbacks

- [ ] 2.1 `internal/clients/fleet/fleet_server_host.go:40` (`GetFleetServerHost`): same guard before
      `&resp.JSON200.Item`.
- [ ] 2.2 `internal/clients/fleet/fleet_server_host.go:74` (`CreateFleetServerHost`): same guard
      before `&resp.JSON200.Item`.

## 3. Guard `proxy.go` callbacks

- [ ] 3.1 `internal/clients/fleet/proxy.go:37` (`GetProxy`): same guard before `&resp.JSON200.Item`.
- [ ] 3.2 `internal/clients/fleet/proxy.go:48` (`CreateProxy`): same guard before
      `&resp.JSON200.Item`.
- [ ] 3.3 `internal/clients/fleet/proxy.go:61` (`UpdateProxy`): same guard before
      `&resp.JSON200.Item`.

## 4. Guard `agent_policy.go` callbacks

- [ ] 4.1 `internal/clients/fleet/agent_policy.go:40` (`GetAgentPolicy`): same guard before
      `&resp.JSON200.Item`.
- [ ] 4.2 `internal/clients/fleet/agent_policy.go:137` (`CreateAgentPolicy`): same guard before
      `&resp.JSON200.Item`.
- [ ] 4.3 `internal/clients/fleet/agent_policy.go:156` (`UpdateAgentPolicy`): same guard before
      `&resp.JSON200.Item`.

## 5. Guard `package_policy.go` callbacks

- [ ] 5.1 `internal/clients/fleet/package_policy.go:41` (`GetPackagePolicy`): same guard before
      `&resp.JSON200.Item`.
- [ ] 5.2 `internal/clients/fleet/package_policy.go:54` (`GetDefendPackagePolicy`): same guard
      before `&resp.JSON200.Item`.
- [ ] 5.3 `internal/clients/fleet/package_policy.go:74` (`CreatePackagePolicy`): same guard before
      `&resp.JSON200.Item`.
- [ ] 5.4 `internal/clients/fleet/package_policy.go:94` (`CreateDefendPackagePolicy`): same guard
      before `&resp.JSON200.Item`.
- [ ] 5.5 `internal/clients/fleet/package_policy.go:116` (`UpdatePackagePolicy`): same guard before
      `&resp.JSON200.Item`.
- [ ] 5.6 `internal/clients/fleet/package_policy.go:137` (`UpdateDefendPackagePolicy`): same guard
      before `&resp.JSON200.Item`.

Every guard added in groups 1-5 MUST be exactly:

```go
if resp.JSON200 == nil {
    return nil
}
```

as the first statement of the callback, before the existing `return &resp.JSON200.<Item|Items>`
line — matching the style already used in `internal/clients/fleet/packages.go` (`GetPackage`) and
`internal/clients/fleet/managed_integration.go` (all three call sites). Do not change any other line
in these 18 callbacks, their call sites, or the two helpers in
`internal/clients/kibanaoapi/responses.go`.

## 6. Guard additional status-then-dereference sites

Each task: after the existing status check, call `diagutil.UnwrapJSON200(resp.JSON200, "<entity>")`,
return its diagnostics on error, and use the unwrapped value instead of `resp.JSON200`.

- [ ] 6.1 `internal/clients/fleet/enrollment_tokens.go:42` (`GetEnrollmentTokens`) and `:59`
      (`GetEnrollmentTokensByPolicy`): unwrap before returning `.Items`.
- [ ] 6.2 `internal/clients/kibanaoapi/connector.go:71` (`CreateConnector`), `:88`
      (`UpdateConnector`) and `:128` (`SearchConnectors`): unwrap before using `.Id` / ranging.
- [ ] 6.3 `internal/clients/kibanaoapi/prebuilt_rules.go:31` (`GetPrebuiltRulesStatus`): unwrap after
      the status check so `models.go:57-62` (`populateFromStatus`) never sees a nil `JSON200`.
- [ ] 6.4 `internal/kibana/security_detection_rule/create.go:67` and `read.go:75`: unwrap
      `response.JSON200` after the status check, before `extractID` / `updateFromRule`.
- [ ] 6.5 `internal/clients/kibanaoapi/maintenance_window.go` (`CreateMaintenanceWindow`,
      `GetMaintenanceWindow`): add `if resp.JSON200 == nil { return nil }` before `return resp` in the
      callback. `internal/kibana/maintenance_window/create.go:48` then needs no change.
- [ ] 6.6 No change (record in the PR description): `space_settings.go:49` (already guarded),
      `internal/acctest/fleet_download_source.go:57` (test-only).

## 7. Unit tests — one per guarded function, proving the fix

For each function touched in groups 1-5, add a test named `Test<FuncName>_NonJSON200ReturnsDiagnostic`
following the existing pattern in
`internal/clients/fleet/agent_policy_test.go`'s `TestGetAgentPolicyByName_NonJSON200ReturnsDiagnostic`:
an `httptest.NewServer` handler that sets `Content-Type: text/plain`, writes HTTP 200, and writes the
body `not-json` (the non-JSON `Content-Type` is required: a JSON `Content-Type` with an invalid body makes the
generated parser return an error, so the test would hit that earlier path instead of the guarded callback); a client built with the package's `newTestClient(t, srv)` helper
(`internal/clients/fleet/fleet_test.go`); a call to the function under test; and assertions that
`diags.HasError()` is true and the returned value is nil (for `GetOutputs`, assert the returned slice
is nil). Each test MUST be written and run against the code *before* task group 1-5's fix to confirm
it panics (fails) today, then confirmed to pass after the fix, per the issue's "Proof" requirement.

- [ ] 7.1 Create `internal/clients/fleet/output_test.go` (new file, `package fleet_test`) with
      `TestGetOutputs_NonJSON200ReturnsDiagnostic`, `TestGetOutput_NonJSON200ReturnsDiagnostic`,
      `TestCreateOutput_NonJSON200ReturnsDiagnostic`, `TestUpdateOutput_NonJSON200ReturnsDiagnostic`.
      `UpdateOutput` and `CreateOutput` need a minimal valid request body argument
      (`kbapi.NewOutputUnion` / `kbapi.UpdateOutputUnion`); the server response is what's under test,
      not the request body shape, so any minimally valid union value is fine.
- [ ] 7.2 Add to `internal/clients/fleet/fleet_server_host_test.go`:
      `TestGetFleetServerHost_NonJSON200ReturnsDiagnostic`,
      `TestCreateFleetServerHost_NonJSON200ReturnsDiagnostic`.
- [ ] 7.3 Create `internal/clients/fleet/proxy_test.go` (new file, `package fleet_test`) with
      `TestGetProxy_NonJSON200ReturnsDiagnostic`, `TestCreateProxy_NonJSON200ReturnsDiagnostic`,
      `TestUpdateProxy_NonJSON200ReturnsDiagnostic`.
- [ ] 7.4 Add to `internal/clients/fleet/agent_policy_test.go`:
      `TestGetAgentPolicy_NonJSON200ReturnsDiagnostic` (distinct from the existing
      `TestGetAgentPolicy_Non2xxReturnsDiagnostic`, which covers HTTP 500, not a 200 with nil `JSON200`),
      `TestCreateAgentPolicy_NonJSON200ReturnsDiagnostic`,
      `TestUpdateAgentPolicy_NonJSON200ReturnsDiagnostic`.
- [ ] 7.5 Create `internal/clients/fleet/package_policy_test.go` (new file, `package fleet_test`)
      with `TestGetPackagePolicy_NonJSON200ReturnsDiagnostic`,
      `TestGetDefendPackagePolicy_NonJSON200ReturnsDiagnostic`,
      `TestCreatePackagePolicy_NonJSON200ReturnsDiagnostic`,
      `TestCreateDefendPackagePolicy_NonJSON200ReturnsDiagnostic`,
      `TestUpdatePackagePolicy_NonJSON200ReturnsDiagnostic`,
      `TestUpdateDefendPackagePolicy_NonJSON200ReturnsDiagnostic`.
- [ ] 7.6 For each task in group 6, add `Test<FuncName>_NonJSON200ReturnsDiagnostic` (HTTP 200,
      `Content-Type: text/plain`, body `not-json`; assert an error diagnostic, nil/zero result, no
      panic): `GetEnrollmentTokens` and `GetEnrollmentTokensByPolicy` in
      `internal/clients/fleet/enrollment_tokens_test.go`; `CreateConnector`, `UpdateConnector`,
      `SearchConnectors`, `GetPrebuiltRulesStatus`, `CreateMaintenanceWindow` and
      `GetMaintenanceWindow` in `internal/clients/kibanaoapi/` (existing `connector_test.go` for the
      connector ones); and `createDetectionRule` / `readDetectionRule` in
      `internal/kibana/security_detection_rule/`. Run each against the unfixed code first to confirm
      it panics or (for `GetMaintenanceWindow`) returns no error, then confirm it passes after.
- [ ] 7.7 Run `go test ./internal/clients/... ./internal/kibana/security_detection_rule/... -run NonJSON200ReturnsDiagnostic -v` and confirm
      all new tests (plus the pre-existing `TestGetAgentPolicyByName_NonJSON200ReturnsDiagnostic`)
      pass with the guards from groups 1-6 in place.

## 8. Specs, validation and delivery

- [ ] 8.1 The delta spec
      `openspec/changes/fix-fleet-typed-response-nil-json200/specs/fleet-typed-response-nil-safety/spec.md`
      documents the new capability's requirement and one scenario per guarded function. Keep it in
      step with tasks 1-6.
- [ ] 8.2 Run `OPENSPEC_TELEMETRY=0 ./node_modules/.bin/openspec validate
      fix-fleet-typed-response-nil-json200 --type change` and fix any reported problem.
- [ ] 8.3 Implementation PR: run `make build`, `go vet ./internal/clients/fleet/...`, and
      `go test ./internal/clients/fleet/...` on a clean tree.
- [ ] 8.4 Implementation PR: list every call site changed (18 callbacks plus group 6) (file + function) in the PR
      description, per the human direction for this issue.
- [ ] 8.5 Implementation PR: run `openspec-verify-change` and apply the `verify-openspec` label (or
      run `openspec-sync-specs` and `openspec-archive-change`) so the new
      `fleet-typed-response-nil-safety` capability lands in `openspec/specs/` and the change is
      archived.
