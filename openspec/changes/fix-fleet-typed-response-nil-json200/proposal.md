## Why

Issue #5640: about 18 call sites in `internal/clients/fleet/` (`output.go`, `fleet_server_host.go`,
`proxy.go`, `agent_policy.go`, `package_policy.go`) pass an extract callback such as
`func() *kbapi.FleetProxyItem { return &resp.JSON200.Item }` (or `.Items`) to
`kibanaoapi.HandleGetTypedResponse` / `kibanaoapi.HandleMutateTypedResponse`
(`internal/clients/kibanaoapi/responses.go`). Those helpers only call the callback when the HTTP
status is a success code, then check whether the returned pointer is `nil` to produce a `"Failed to
parse response"` diagnostic for a success status whose body didn't decode into `JSON200` (for example
a proxy or captive-portal login page returning HTML with a 200 status, which the generated
`oapi-codegen` client leaves `resp.JSON200` nil for).

That nil check never runs for the callback shapes above. Evaluating `&resp.JSON200.Item` when
`resp.JSON200` is a nil pointer panics immediately — confirmed with a minimal repro — because Go
inserts an implicit nil-pointer check when selecting a field through a pointer, even when only taking
the field's address, not just on a later dereference. The panic happens inside the callback, before
it can return, so the helper's `result == nil` branch is unreachable for this bug. The practitioner
gets a SIGSEGV crash instead of the existing, perfectly serviceable diagnostic.

Two call sites in this same package already avoid the bug by guarding the callback:
`internal/clients/fleet/packages.go`'s `GetPackage` and all three callbacks in
`internal/clients/fleet/managed_integration.go` check `if resp.JSON200 == nil { return nil }` before
taking the address. The ~18 remaining call sites listed below don't, and are the ones this change
fixes.

A wider audit of non-test code under `internal/` and `provider/` found a second shape of the same
bug outside the callback pattern: a status-only check (`HandleStatusResponse`, `StatusCode() != 200`)
followed by an unguarded `resp.JSON200.<Field>` or `*resp.JSON200` dereference. The fix for those is
`diagutil.UnwrapJSON200` (see "Additional sites" below).

## What Changes

- Add the same `if resp.JSON200 == nil { return nil }` guard already used in `packages.go` and
  `managed_integration.go` to the extract callback at each of the following 18 call sites (every
  `&resp.JSON200.Item` / `&resp.JSON200.Items` closure passed to `HandleGetTypedResponse` or
  `HandleMutateTypedResponse` in `internal/clients/fleet/` that doesn't already have it):
  - `internal/clients/fleet/output.go`: `GetOutputs`, `GetOutput`, `CreateOutput`, `UpdateOutput`
  - `internal/clients/fleet/fleet_server_host.go`: `GetFleetServerHost`, `CreateFleetServerHost`
  - `internal/clients/fleet/proxy.go`: `GetProxy`, `CreateProxy`, `UpdateProxy`
  - `internal/clients/fleet/agent_policy.go`: `GetAgentPolicy`, `CreateAgentPolicy`,
    `UpdateAgentPolicy`
  - `internal/clients/fleet/package_policy.go`: `GetPackagePolicy`, `GetDefendPackagePolicy`,
    `CreatePackagePolicy`, `CreateDefendPackagePolicy`, `UpdatePackagePolicy`,
    `UpdateDefendPackagePolicy`
- Additional sites (status-only check, then unguarded `JSON200` dereference). Each gets
  `diagutil.UnwrapJSON200(resp.JSON200, "<entity>")` right after the status check, returning the
  diagnostic on nil (all succeed with HTTP 200, so `UnwrapJSONStatus` is not needed):
  - `internal/clients/fleet/enrollment_tokens.go:42` (`GetEnrollmentTokens`) and `:59`
    (`GetEnrollmentTokensByPolicy`): `resp.JSON200.Items`
  - `internal/clients/kibanaoapi/connector.go:71` (`CreateConnector`) and `:88` (`UpdateConnector`):
    `resp.JSON200.Id`; `:128` (`SearchConnectors`): `*resp.JSON200`
  - `internal/clients/kibanaoapi/prebuilt_rules.go:31` (`GetPrebuiltRulesStatus`): checks only
    status; its caller `internal/kibana/prebuilt_rules/models.go:57-62` reads `status.JSON200.*`
  - `internal/kibana/security_detection_rule/create.go:67` and `read.go:75`: pass a possibly nil
    `response.JSON200` to `extractID` / `updateFromRule`, whose `ValueByDiscriminator` has a value
    receiver and so panics on nil
  - `internal/kibana/maintenance_window/create.go:48` (`.JSON200.Id`):
    `kibanaoapi.CreateMaintenanceWindow` returns the whole `resp`, so the helper's nil check cannot
    fire. Fix in `internal/clients/kibanaoapi/maintenance_window.go` by guarding the callback
    (`if resp.JSON200 == nil { return nil }; return resp`) in `CreateMaintenanceWindow` and, for
    consistency (read currently skips population silently), `GetMaintenanceWindow`.
- Verified safe, no change: `internal/clients/fleet/space_settings.go:49` (the callback already
  begins with `if resp.JSON200 == nil { return nil }`, and `Item` is a value struct, so
  `resp.JSON200.Item.X` is only reached after the guard), `source_map.go`, `security_lists.go`,
  `data_views.go`, `tag.go`, `osquery_saved_query.go`, `synthetics/parameter/*`, `dashboard/*`,
  `agentdownloadsource/read.go`. `internal/acctest/fleet_download_source.go:57` is test-only and out
  of scope.
- No change to `HandleGetTypedResponse` / `HandleMutateTypedResponse` themselves, to any resource
  schema, or to any other behavior. Only the nil-`JSON200` path changes (panic becomes the existing
  "Failed to parse response" diagnostic); the success path and every other error path are unchanged.
- Add one unit test per affected exported function (18 callback tests plus one per additional-site
  function above) using the existing
  `httptest.NewServer` + `newTestClient(t, srv)` pattern already used for this exact scenario in
  `TestGetAgentPolicyByName_NonJSON200ReturnsDiagnostic` (`internal/clients/fleet/redirect_test.go`
  is unrelated; the pattern lives in `agent_policy_test.go`): serve HTTP 200 with a non-JSON `Content-Type`
  (e.g. `text/plain`, body `not-json`; a JSON `Content-Type` with an invalid body errors in the parser instead), and assert the function returns a non-nil
  diagnostic (not a panic) and a nil result. Each new test fails today (panics) and passes after the
  fix.

## Capabilities

### New Capabilities

- `fleet-typed-response-nil-safety`: Fleet client functions in `internal/clients/fleet/` that extract
  a `kbapi` response field for `kibanaoapi.HandleGetTypedResponse` / `HandleMutateTypedResponse` via
  an extract callback MUST guard against `resp.JSON200` being nil before taking the address of one of
  its fields, so that an HTTP success status for which the generated call returns no error but leaves `JSON200` nil (for example a non-JSON `Content-Type`) produces the helper's existing
  "Failed to parse response" diagnostic instead of a panic. The same requirement covers the
  additional status-check-then-dereference sites outside `internal/clients/fleet/`, which use
  `diagutil.UnwrapJSON200`.

### Modified Capabilities

- None. This is a panic-to-diagnostic bug fix in the internal client layer; it does not change any
  resource or data source's documented schema or behavior contract (the "Failed to parse response"
  diagnostic this change makes reachable already exists and is documented nowhere as resource-visible
  behavior beyond "errors surface as Terraform diagnostics").

## Impact

- **Code**: `internal/clients/fleet/output.go`, `fleet_server_host.go`, `proxy.go`, `agent_policy.go`,
  `package_policy.go` — each extract callback gets a nil guard; plus `enrollment_tokens.go`,
  `kibanaoapi/connector.go`, `kibanaoapi/prebuilt_rules.go`, `kibanaoapi/maintenance_window.go`,
  `kibana/security_detection_rule/{create,read}.go`. No signature changes.
- **Tests**: 18 callback unit tests plus one per additional-site function, added to the existing
  `*_test.go` file for each package file (`output_test.go`, `fleet_server_host_test.go`,
  `proxy_test.go`, `agent_policy_test.go`, `package_policy_test.go`; new files created where one
  doesn't yet exist).
- **Users**: Zero behavior change on the success path. On the failure path this change fixes (a 200
  response that isn't JSON), users get the provider's existing clear diagnostic instead of a crash.
- **No schema, resource, data source, or state changes.**
