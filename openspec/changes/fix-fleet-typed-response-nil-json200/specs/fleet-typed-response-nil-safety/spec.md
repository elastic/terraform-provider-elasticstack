## Purpose

Client functions in `internal/clients/fleet/` extract a `kbapi`-generated typed field (for example
`resp.JSON200.Item`) from an HTTP response via a callback passed to
`kibanaoapi.HandleGetTypedResponse` or `kibanaoapi.HandleMutateTypedResponse`. Other client and
resource code (`internal/clients/kibanaoapi/` connectors, prebuilt rules and maintenance windows, and
the security detection rule paths) reads `resp.JSON200` after a status check. This capability
guarantees that each such site handles a nil `resp.JSON200` before dereferencing it, so that an HTTP
success status for which the generated call returned no error but left `JSON200` nil produces an error
diagnostic instead of a provider panic.

## ADDED Requirements

### Requirement: Typed-response consumers guard against nil JSON200

Every extract callback (`func() *T`) passed to `kibanaoapi.HandleGetTypedResponse` or
`kibanaoapi.HandleMutateTypedResponse` by a function in `internal/clients/fleet/` that returns the
address of a field of `resp.JSON200` (for example `&resp.JSON200.Item` or `&resp.JSON200.Items`)
SHALL check whether `resp.JSON200` is `nil` and return `nil` before evaluating that address-of
expression. This applies to all of the following exported functions:

- `internal/clients/fleet/output.go`: `GetOutputs`, `GetOutput`, `CreateOutput`, `UpdateOutput`
- `internal/clients/fleet/fleet_server_host.go`: `GetFleetServerHost`, `CreateFleetServerHost`
- `internal/clients/fleet/proxy.go`: `GetProxy`, `CreateProxy`, `UpdateProxy`
- `internal/clients/fleet/agent_policy.go`: `GetAgentPolicy`, `CreateAgentPolicy`,
  `UpdateAgentPolicy`
- `internal/clients/fleet/package_policy.go`: `GetPackagePolicy`, `GetDefendPackagePolicy`,
  `CreatePackagePolicy`, `CreateDefendPackagePolicy`, `UpdatePackagePolicy`,
  `UpdateDefendPackagePolicy`

When the HTTP status is a success status for the call (HTTP 200 for all of the above), the generated
`WithResponse` call returned no error, and `resp.JSON200` is `nil` (for example because the response
`Content-Type` is not JSON, such as `text/plain`), the function SHALL
return the diagnostic produced by `kibanaoapi.HandleGetTypedResponse` /
`kibanaoapi.HandleMutateTypedResponse`'s existing nil-result branch — an error diagnostic titled
"Failed to parse response" with detail "API returned success status but response body was nil or not
JSON" — and SHALL NOT panic.

The same behavior applies to the following functions, which check the HTTP status and then read
`resp.JSON200` directly; they SHALL return an error diagnostic when `resp.JSON200` is nil on an HTTP
200 and SHALL NOT panic: `GetEnrollmentTokens`, `GetEnrollmentTokensByPolicy`, `CreateConnector`,
`UpdateConnector`, `SearchConnectors`, `GetPrebuiltRulesStatus`, `CreateMaintenanceWindow`,
`GetMaintenanceWindow`, and the security detection rule create and read paths.

This requirement does not alter existing decoding-error handling: an HTTP 200 with a JSON
`Content-Type` and an invalid body makes the generated parser return an error, and callers continue to
return that error (for Fleet callers, via `FrameworkDiagFromError`) before any callback runs.

This requirement does not change `kibanaoapi.HandleGetTypedResponse`, `HandleMutateTypedResponse`, or
any behavior on a path where `resp.JSON200` is non-nil, where the HTTP status is not a success status,
or (for `HandleGetTypedResponse`) where the status is HTTP 404.

#### Scenario: GetOutputs returns a diagnostic instead of panicking on a 200 with nil JSON200

- **GIVEN** `GetFleetOutputsWithResponse` returns HTTP 200 with `Content-Type: text/plain` and body `not-json`, and no error, so `resp.JSON200` is nil
- **WHEN** `GetOutputs` is called
- **THEN** it SHALL return `(nil, diags)` where `diags.HasError()` is true
- **AND** it SHALL NOT panic

#### Scenario: GetOutput returns a diagnostic instead of panicking on a 200 with nil JSON200

- **GIVEN** `GetFleetOutputsOutputidWithResponse` returns HTTP 200 with `Content-Type: text/plain` and body `not-json`, and no error, so `resp.JSON200` is nil
- **WHEN** `GetOutput` is called
- **THEN** it SHALL return `(nil, diags)` where `diags.HasError()` is true
- **AND** it SHALL NOT panic

#### Scenario: CreateOutput returns a diagnostic instead of panicking on a 200 with nil JSON200

- **GIVEN** `PostFleetOutputsWithResponse` returns HTTP 200 with `Content-Type: text/plain` and body `not-json`, and no error, so `resp.JSON200` is nil
- **WHEN** `CreateOutput` is called
- **THEN** it SHALL return `(nil, diags)` where `diags.HasError()` is true
- **AND** it SHALL NOT panic

#### Scenario: UpdateOutput returns a diagnostic instead of panicking on a 200 with nil JSON200

- **GIVEN** `PutFleetOutputsOutputidWithResponse` returns HTTP 200 with `Content-Type: text/plain` and body `not-json`, and no error, so `resp.JSON200` is nil
- **WHEN** `UpdateOutput` is called
- **THEN** it SHALL return `(nil, diags)` where `diags.HasError()` is true
- **AND** it SHALL NOT panic

#### Scenario: GetFleetServerHost returns a diagnostic instead of panicking on a 200 with nil JSON200

- **GIVEN** `GetFleetFleetServerHostsItemidWithResponse` returns HTTP 200 with `Content-Type: text/plain` and body `not-json`, and no error, so `resp.JSON200` is nil
- **WHEN** `GetFleetServerHost` is called
- **THEN** it SHALL return `(nil, diags)` where `diags.HasError()` is true
- **AND** it SHALL NOT panic

#### Scenario: CreateFleetServerHost returns a diagnostic instead of panicking on a 200 with nil JSON200

- **GIVEN** `PostFleetFleetServerHostsWithResponse` returns HTTP 200 with `Content-Type: text/plain` and body `not-json`, and no error, so `resp.JSON200` is nil
- **WHEN** `CreateFleetServerHost` is called
- **THEN** it SHALL return `(nil, diags)` where `diags.HasError()` is true
- **AND** it SHALL NOT panic

#### Scenario: GetProxy returns a diagnostic instead of panicking on a 200 with nil JSON200

- **GIVEN** `GetFleetProxiesItemidWithResponse` returns HTTP 200 with `Content-Type: text/plain` and body `not-json`, and no error, so `resp.JSON200` is nil
- **WHEN** `GetProxy` is called
- **THEN** it SHALL return `(nil, diags)` where `diags.HasError()` is true
- **AND** it SHALL NOT panic

#### Scenario: CreateProxy returns a diagnostic instead of panicking on a 200 with nil JSON200

- **GIVEN** `PostFleetProxiesWithResponse` returns HTTP 200 with `Content-Type: text/plain` and body `not-json`, and no error, so `resp.JSON200` is nil
- **WHEN** `CreateProxy` is called
- **THEN** it SHALL return `(nil, diags)` where `diags.HasError()` is true
- **AND** it SHALL NOT panic

#### Scenario: UpdateProxy returns a diagnostic instead of panicking on a 200 with nil JSON200

- **GIVEN** `PutFleetProxiesItemidWithResponse` returns HTTP 200 with `Content-Type: text/plain` and body `not-json`, and no error, so `resp.JSON200` is nil
- **WHEN** `UpdateProxy` is called
- **THEN** it SHALL return `(nil, diags)` where `diags.HasError()` is true
- **AND** it SHALL NOT panic

#### Scenario: GetAgentPolicy returns a diagnostic instead of panicking on a 200 with nil JSON200

- **GIVEN** `GetFleetAgentPoliciesAgentpolicyidWithResponse` returns HTTP 200 with `Content-Type: text/plain` and body `not-json`, and no error, so `resp.JSON200` is nil
- **WHEN** `GetAgentPolicy` is called
- **THEN** it SHALL return `(nil, diags)` where `diags.HasError()` is true
- **AND** it SHALL NOT panic

#### Scenario: CreateAgentPolicy returns a diagnostic instead of panicking on a 200 with nil JSON200

- **GIVEN** `PostFleetAgentPoliciesWithResponse` returns HTTP 200 with `Content-Type: text/plain` and body `not-json`, and no error, so `resp.JSON200` is nil
- **WHEN** `CreateAgentPolicy` is called
- **THEN** it SHALL return `(nil, diags)` where `diags.HasError()` is true
- **AND** it SHALL NOT panic

#### Scenario: UpdateAgentPolicy returns a diagnostic instead of panicking on a 200 with nil JSON200

- **GIVEN** `PutFleetAgentPoliciesAgentpolicyidWithResponse` returns HTTP 200 with `Content-Type: text/plain` and body `not-json`, and no error, so `resp.JSON200` is nil
- **WHEN** `UpdateAgentPolicy` is called
- **THEN** it SHALL return `(nil, diags)` where `diags.HasError()` is true
- **AND** it SHALL NOT panic

#### Scenario: GetPackagePolicy returns a diagnostic instead of panicking on a 200 with nil JSON200

- **GIVEN** `GetFleetPackagePoliciesPackagepolicyidWithResponse` returns HTTP 200 with `Content-Type: text/plain` and body `not-json`, and no error, so `resp.JSON200` is nil
- **WHEN** `GetPackagePolicy` is called
- **THEN** it SHALL return `(nil, diags)` where `diags.HasError()` is true
- **AND** it SHALL NOT panic

#### Scenario: GetDefendPackagePolicy returns a diagnostic instead of panicking on a 200 with nil JSON200

- **GIVEN** `GetFleetPackagePoliciesPackagepolicyidWithResponse` returns HTTP 200 with `Content-Type: text/plain` and body `not-json`, and no error, so `resp.JSON200` is nil
- **WHEN** `GetDefendPackagePolicy` is called
- **THEN** it SHALL return `(nil, diags)` where `diags.HasError()` is true
- **AND** it SHALL NOT panic

#### Scenario: CreatePackagePolicy returns a diagnostic instead of panicking on a 200 with nil JSON200

- **GIVEN** `PostFleetPackagePoliciesWithResponse` returns HTTP 200 with `Content-Type: text/plain` and body `not-json`, and no error, so `resp.JSON200` is nil
- **WHEN** `CreatePackagePolicy` is called
- **THEN** it SHALL return `(nil, diags)` where `diags.HasError()` is true
- **AND** it SHALL NOT panic

#### Scenario: CreateDefendPackagePolicy returns a diagnostic instead of panicking on a 200 with nil JSON200

- **GIVEN** `PostFleetPackagePoliciesWithResponse` returns HTTP 200 with `Content-Type: text/plain` and body `not-json`, and no error, so `resp.JSON200` is nil
- **WHEN** `CreateDefendPackagePolicy` is called
- **THEN** it SHALL return `(nil, diags)` where `diags.HasError()` is true
- **AND** it SHALL NOT panic

#### Scenario: UpdatePackagePolicy returns a diagnostic instead of panicking on a 200 with nil JSON200

- **GIVEN** `PutFleetPackagePoliciesPackagepolicyidWithResponse` returns HTTP 200 with `Content-Type: text/plain` and body `not-json`, and no error, so `resp.JSON200` is nil
- **WHEN** `UpdatePackagePolicy` is called
- **THEN** it SHALL return `(nil, diags)` where `diags.HasError()` is true
- **AND** it SHALL NOT panic

#### Scenario: UpdateDefendPackagePolicy returns a diagnostic instead of panicking on a 200 with nil JSON200

- **GIVEN** `PutFleetPackagePoliciesPackagepolicyidWithResponse` returns HTTP 200 with `Content-Type: text/plain` and body `not-json`, and no error, so `resp.JSON200` is nil
- **WHEN** `UpdateDefendPackagePolicy` is called
- **THEN** it SHALL return `(nil, diags)` where `diags.HasError()` is true
- **AND** it SHALL NOT panic

#### Scenario: Additional status-then-dereference functions return a diagnostic on a 200 with nil JSON200

- **GIVEN** the API returns HTTP 200 with `Content-Type: text/plain` and body `not-json`, and no error, so `resp.JSON200` is nil
- **WHEN** any of `GetEnrollmentTokens`, `GetEnrollmentTokensByPolicy`, `CreateConnector`,
  `UpdateConnector`, `SearchConnectors`, `GetPrebuiltRulesStatus`, `CreateMaintenanceWindow`,
  `GetMaintenanceWindow`, or the security detection rule create or read path is called
- **THEN** it SHALL return an error diagnostic and a nil or zero result
- **AND** it SHALL NOT panic
