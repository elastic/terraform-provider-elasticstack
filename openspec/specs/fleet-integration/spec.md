# `elasticstack_fleet_integration` — Schema and Functional Requirements

Resource implementation: `internal/fleet/integration`
Data source implementation: `internal/fleet/integrationds`

## Purpose

Manage the installation and uninstallation of Fleet integration packages (resource), and look up the latest available version of a Fleet integration package without managing its lifecycle (data source). The resource uses the Kibana Fleet package management API to install or uninstall packages. The data source uses the same API to list available packages and return version information for the named package.

## Schema

### Resource

```hcl
resource "elasticstack_fleet_integration" "example" {
  id      = <computed, string>  # hash of name+version
  name    = <required, string>  # force new
  version = <required, string>

  force                        = <optional, bool>
  prerelease                   = <optional, bool>
  ignore_mapping_update_errors = <optional, bool>  # requires server >= 8.11.0
  skip_data_stream_rollover    = <optional, bool>  # requires server >= 8.11.0
  ignore_constraints           = <optional, bool>
  allow_outdated_version       = <optional, bool>  # requires server >= 9.6.0
  acknowledge_breaking_changes = <optional, bool>  # requires server >= 9.5.7
  skip_destroy                 = <optional, bool>
  space_id                     = <optional+computed, string>  # force new
}
```

### Data Source

```hcl
data "elasticstack_fleet_integration" "example" {
  id         = <computed, string>  # hash of name
  name       = <required, string>
  prerelease = <optional, bool>
  space_id   = <optional, string>  # Kibana space to scope the package list request

  version = <computed, string>
}
```
## Requirements
### Requirement: Fleet package install API (REQ-001–REQ-003)

The resource SHALL use the Kibana Fleet install package API to install integration packages on create and update. The resource SHALL use the Kibana Fleet uninstall package API to remove integration packages on delete. When the Fleet API returns a non-success response for any install or uninstall operation, the resource SHALL surface the API error to Terraform diagnostics.

#### Scenario: API error on install

- GIVEN a failing Fleet API response during package installation
- WHEN create or update runs
- THEN diagnostics SHALL include the API error and the operation SHALL be aborted

### Requirement: Fleet package read API (REQ-004–REQ-005)

The resource SHALL use the Kibana Fleet get package API to refresh state on read, supplying the `name` and `version` from state. When `space_id` is configured, the get package API call SHALL be scoped to that Kibana space. The data source SHALL use the Kibana Fleet list packages API to retrieve available packages, filtered by the `prerelease` parameter.

When `space_id` is configured and the Kibana server version is at least 9.1.0, the resource SHALL determine that a package is "installed" only when its installation status is "installed" AND the package has Kibana assets installed in the target space, as indicated by `InstalledKibanaSpaceId` or `AdditionalSpacesInstalledKibana` in the Fleet API response. On Kibana versions below 9.1.0, or when `space_id` is not configured, the resource SHALL retain the existing behavior of treating global install status as sufficient.

#### Scenario: Package not found on resource read

- GIVEN the integration package is not present (status not "installed") or nil in the Fleet API response
- WHEN read runs on the resource
- THEN the resource SHALL be removed from Terraform state

#### Scenario: Package installed in a different space on resource read

- GIVEN the integration package is installed globally but its Kibana assets are in a different space than the resource's `space_id`
- AND the Kibana server version is at least 9.1.0
- WHEN read runs on the resource
- THEN the resource SHALL be removed from Terraform state

#### Scenario: Data source package lookup

- GIVEN a valid `name` and optional `prerelease` flag
- WHEN read runs on the data source
- THEN the read callback SHALL set `id` and set `version` to the version returned by the Fleet list packages API for the matching package name, or null if not found, and SHALL return `found == true` (this data source intentionally retains soft not-found semantics; the envelope's not-found error is not raised)

#### Scenario: Data source with space_id

- GIVEN `space_id` is set to a non-default Kibana space
- WHEN read runs on the data source
- THEN the list packages API SHALL be called with that space ID as context (i.e. via the `/s/{space_id}/api/fleet/epm/packages` path)

### Requirement: Resource identity (REQ-006)

The resource SHALL expose a computed `id` attribute. The `id` SHALL be computed as a hash of `name` concatenated with `version` using `schemautil.StringToHash`. The data source SHALL expose a computed `id` computed as a hash of `name`.

#### Scenario: ID stability

- GIVEN a specific `name` and `version`
- WHEN create completes
- THEN `id` SHALL equal the hash of `name + version`

### Requirement: Lifecycle — name and space_id require replacement (REQ-007)

When the `name` attribute changes, the resource SHALL require replacement. When the `space_id` attribute changes, the resource SHALL require replacement.

#### Scenario: Name change triggers replacement

- GIVEN `name` changes in the Terraform plan
- WHEN Terraform plans
- THEN a resource replacement SHALL be required

#### Scenario: space_id change triggers replacement

- GIVEN `space_id` changes in the Terraform plan
- WHEN Terraform plans
- THEN a resource replacement SHALL be required

### Requirement: Connection (REQ-008)

The resource and data source SHALL use the provider-level Fleet client obtained from provider configuration by default. When `kibana_connection` is configured on the resource or data source, the entity SHALL resolve an effective scoped client from that block and SHALL use the Fleet client derived from the scoped connection for the API call.

#### Scenario: Provider Fleet client used by default

- **WHEN** `kibana_connection` is not configured on the resource or data source
- **THEN** the entity SHALL obtain its Fleet client from the provider configuration

#### Scenario: Scoped Fleet client used when overridden

- **WHEN** `kibana_connection` is configured on the resource or data source
- **THEN** the entity SHALL obtain its effective Fleet client from the scoped connection for the read or lifecycle operation

### Requirement: Compatibility — version-gated parameters (REQ-009–REQ-010)

When `ignore_mapping_update_errors` is configured with a known value, the resource SHALL verify the server version is at least 8.11.0; if the server version is lower, the resource SHALL return an error diagnostic with "Unsupported parameter for server version" and SHALL not call the install API.

When `skip_data_stream_rollover` is configured with a known value, the resource SHALL verify the server version is at least 8.11.0; if the server version is lower, the resource SHALL return an error diagnostic with "Unsupported parameter for server version" and SHALL not call the install API.

#### Scenario: ignore_mapping_update_errors on old server

- GIVEN `ignore_mapping_update_errors` is set and the server version is below 8.11.0
- WHEN create or update runs
- THEN the provider SHALL return an error diagnostic and SHALL not call the install API

#### Scenario: skip_data_stream_rollover on old server

- GIVEN `skip_data_stream_rollover` is set and the server version is below 8.11.0
- WHEN create or update runs
- THEN the provider SHALL return an error diagnostic and SHALL not call the install API

### Requirement: Create/Update — install options (REQ-011)

On create, and on every update that sends an install request (REQ-013), the resource SHALL pass `force`, `prerelease`, and `ignore_constraints` as install options to the Fleet install package API when configured. When `ignore_mapping_update_errors`, `skip_data_stream_rollover`, `allow_outdated_version`, and `acknowledge_breaking_changes` pass any applicable server version check, they SHALL also be included in the install options when configured, and `allow_outdated_version` and `acknowledge_breaking_changes` SHALL each be omitted from the request body entirely when left unset. When `space_id` is a known value, the resource SHALL pass it as the space context for installation. After the regular install API succeeds, the resource SHALL wait for the package to reach a globally installed state by polling the Fleet get-package API using the **same space context** (the configured `space_id`, or the default space when `space_id` is not configured) as the install call, before evaluating target-space asset state. That first post-install poll SHALL use global install detection only and SHALL NOT apply strict target-space install detection during the wait. The poll SHALL NOT query the default-space endpoint when `space_id` is configured to a non-default space.

When `space_id` is configured, the Kibana server version is at least 9.1.0, and the package is installed globally but not in the target space after the regular install completes, the resource SHALL call the Fleet `POST /api/fleet/epm/packages/{pkg}/{version}/kibana_assets` API scoped to the target space and wait until a strict space-aware read reports the package installed in the target space.

When `space_id` is configured, the Kibana server version is below 9.1.0, and the package is installed globally but not in the target space after the regular install completes, the resource SHALL emit a warning diagnostic that Kibana assets may not be available in the target space and SHALL preserve the existing global install behavior.

#### Scenario: space-aware installation

- GIVEN `space_id` is set to a known string
- WHEN create or update runs
- THEN the install API SHALL be called with that space ID as context
- AND the resource SHALL wait for global package installation via a get-package call scoped to that same space ID before any space-specific asset follow-up

#### Scenario: Post-install poll uses the configured space, not the default space

- GIVEN `space_id` is set to a known, non-default string
- AND the caller's Elastic credentials are scoped only to that space (no default-space access)
- WHEN create or update runs and the regular install API call succeeds
- THEN the post-install poll SHALL call the Fleet get-package API scoped to `space_id` (i.e. via the `/s/{space_id}/api/fleet/epm/packages/{name}/{version}` path)
- AND the poll SHALL treat the package as installed when Fleet reports a global installed state, without requiring strict target-space install metadata during this wait
- AND the poll SHALL NOT return an error caused by insufficient default-space permissions
- AND the resource creation SHALL succeed once the package is installed in the target space

#### Scenario: Package already installed in another space

- GIVEN `space_id` is set to a known string
- AND the Kibana server version is at least 9.1.0
- AND the integration package is installed globally but not in the target space after the regular install completes
- WHEN create or update runs
- THEN the resource SHALL call the Fleet kibana_assets API scoped to the target space to install Kibana assets there
- AND the resource SHALL wait for the package to be installed in the target space using strict space-aware install detection

#### Scenario: Package installed in another space on unsupported server

- GIVEN `space_id` is set to a known string
- AND the Kibana server version is below 9.1.0
- AND the integration package is installed globally but not in the target space after the regular install completes
- WHEN create or update runs
- THEN the resource SHALL emit a warning diagnostic that Kibana assets may not be available in the target space
- AND no error diagnostic SHALL be returned solely due to the server version being below 9.1.0

#### Scenario: allow_outdated_version passed when configured

- GIVEN `allow_outdated_version` is set to a known boolean value (`true` or `false`)
- AND the Kibana server version is at least 9.6.0
- WHEN create or update runs
- THEN the install API request body SHALL include `allow_outdated_version` set to that value

#### Scenario: allow_outdated_version omitted when unset

- GIVEN `allow_outdated_version` is not configured (null/unknown)
- WHEN create or update runs
- THEN the install API request body SHALL NOT include the `allow_outdated_version` key

#### Scenario: acknowledge_breaking_changes passed when configured

- GIVEN `acknowledge_breaking_changes` is set to a known boolean value (`true` or `false`)
- AND the Kibana server version is at least 9.5.7
- WHEN create or update sends an install request
- THEN the install API request body SHALL include `acknowledge_breaking_changes` set to that value

#### Scenario: acknowledge_breaking_changes omitted when unset

- GIVEN `acknowledge_breaking_changes` is not configured (null/unknown)
- WHEN create or update runs
- THEN the install API request body SHALL NOT include the `acknowledge_breaking_changes` key

### Requirement: Create/Update — space_id state handling (REQ-012)

After a successful install, when `space_id` was unknown in the plan (not provided by user), the resource SHALL set `space_id` to null in state.

#### Scenario: space_id unknown becomes null

- GIVEN `space_id` is not configured by the user (unknown in plan)
- WHEN create completes
- THEN `space_id` in state SHALL be null

### Requirement: Update reuses create logic (REQ-013)

The resource's Update operation SHALL delegate to the same logic as Create, re-installing the package with the plan values, when `version`, `space_id`, `kibana_connection`, or any install option other than `acknowledge_breaking_changes` differs from prior state. Otherwise, the resource SHALL NOT call the install API or poll for installation, and SHALL store the plan values in state. Fleet only checks `acknowledge_breaking_changes` when the version changes, so a change to that attribute alone has nothing to install.

#### Scenario: Version change triggers reinstall

- GIVEN `version` changes in the Terraform plan
- WHEN update runs
- THEN the Fleet install package API SHALL be called with the new version values from the plan

#### Scenario: Only acknowledge_breaking_changes changes

- GIVEN `acknowledge_breaking_changes` is added, changed, or removed
- AND `version`, `space_id`, `kibana_connection`, and the other install options are unchanged
- WHEN update runs
- THEN the Fleet install package API SHALL NOT be called
- AND state SHALL store the new `acknowledge_breaking_changes` value

### Requirement: Delete — skip_destroy (REQ-014)

On delete, when `skip_destroy` is true, the resource SHALL skip calling the uninstall API and SHALL only remove the resource from Terraform state.

#### Scenario: skip_destroy set to true

- GIVEN `skip_destroy` is true
- WHEN destroy runs
- THEN the Fleet uninstall API SHALL NOT be called and the resource SHALL be removed from state

### Requirement: Delete — space-aware uninstall (REQ-015)

This requirement modifies REQ-015 (space-aware uninstall). When the Fleet API returns HTTP 400 with a message containing the substring "Impossible to delete kibana assets from the space where the package was installed" in response to `DELETE /api/fleet/epm/packages/{pkg}/{version}/kibana_assets`, the target space is the package's install space and the package is also installed in one or more other spaces. Because `fleet.Uninstall` (`DELETE /api/fleet/epm/packages/{name}/{version}`) removes the package globally — including from every other space where it is installed — the resource SHALL only take this destructive fallback when the caller has explicitly opted in via the `force` flag in state:

- When `force` is true in state, the resource SHALL NOT surface the 400 as a Terraform error and SHALL instead call `fleet.Uninstall` with the `force` flag from state. The resource SHALL emit a DEBUG log entry before the fallback recording the package name, version, and space ID.
- When `force` is false (the default) in state, the resource SHALL NOT call `fleet.Uninstall` and SHALL instead surface a distinct, actionable error diagnostic explaining that the target space is the package's install space, that the package remains installed in other spaces, that Fleet does not support removing Kibana assets from only the install space in this situation, and that the caller must either destroy the resource(s) managing the other space(s) first or set `force = true` to accept a global uninstall.

All other non-success responses from `DeleteKibanaAssets` SHALL still be surfaced as Terraform diagnostics without triggering either behavior above, regardless of `force`.

#### Scenario: DeleteKibanaAssets returns install-space 400 with force enabled

- **GIVEN** `space_id` is set to a known string in state
- **AND** the package is installed in multiple spaces
- **AND** `force` is true in state
- **AND** `DeleteKibanaAssets` returns HTTP 400 with message containing `"Impossible to delete kibana assets from the space where the package was installed"`
- **WHEN** destroy runs
- **THEN** the resource SHALL NOT surface the 400 as a Terraform error
- **AND** the resource SHALL call `fleet.Uninstall` with the package name, version, space ID, and `force` flag from state
- **AND** diagnostics from `fleet.Uninstall` SHALL be returned to the caller
- **AND** a DEBUG log entry SHALL be emitted before the fallback indicating the package name, version, and space ID

#### Scenario: DeleteKibanaAssets returns install-space 400 without force

- **GIVEN** `space_id` is set to a known string in state
- **AND** the package is installed in multiple spaces
- **AND** `force` is false (or unset) in state
- **AND** `DeleteKibanaAssets` returns HTTP 400 with message containing `"Impossible to delete kibana assets from the space where the package was installed"`
- **WHEN** destroy runs
- **THEN** the resource SHALL surface an actionable error diagnostic distinct from the raw Fleet 400 message
- **AND** `fleet.Uninstall` SHALL NOT be called
- **AND** the error SHALL indicate that the caller must destroy the resource(s) for the other space(s) first or set `force = true`

#### Scenario: DeleteKibanaAssets returns a different 400

- **GIVEN** `space_id` is set to a known string in state
- **AND** the package is installed in multiple spaces
- **AND** `DeleteKibanaAssets` returns HTTP 400 with a message NOT containing the install-space substring
- **WHEN** destroy runs
- **THEN** the resource SHALL surface the 400 as a Terraform error regardless of `force`
- **AND** `fleet.Uninstall` SHALL NOT be called

#### Scenario: DeleteKibanaAssets succeeds (HTTP 200)

- **GIVEN** `space_id` is set to a known string in state
- **AND** the package is installed in multiple spaces
- **AND** `DeleteKibanaAssets` returns HTTP 200
- **WHEN** destroy runs
- **THEN** no fallback is triggered
- **AND** `fleet.Uninstall` SHALL NOT be called as a fallback
- **AND** no error diagnostic is returned

### Requirement: State upgrade — v0 to v1 (REQ-016–REQ-017)

The resource SHALL support state upgrade from schema version 0 to version 1. During v0→v1 upgrade, the `space_ids` set attribute (v0) SHALL be replaced by a single `space_id` string attribute (v1). When `space_ids` in v0 state is null or unknown, `space_id` in the upgraded state SHALL be set to null. When `space_ids` in v0 state contains one or more values, the first element SHALL be used as `space_id` in the upgraded state, and a warning diagnostic SHALL be added on the `space_ids` path noting that multiple space IDs were present and only the first was selected. All other attributes (id, name, version, force, prerelease, ignore_mapping_update_errors, skip_data_stream_rollover, ignore_constraints, skip_destroy) SHALL be carried over unchanged.

#### Scenario: Single space ID in v0 state

- GIVEN v0 state with `space_ids = ["my-space"]`
- WHEN state upgrade runs
- THEN `space_id` in v1 state SHALL equal "my-space" and no warning SHALL be required (one space only)

#### Scenario: Multiple space IDs in v0 state

- GIVEN v0 state with `space_ids = ["space-a", "space-b"]`
- WHEN state upgrade runs
- THEN `space_id` in v1 state SHALL equal "space-a" and a warning diagnostic SHALL be added referencing the ignored spaces

#### Scenario: Null space_ids in v0 state

- GIVEN v0 state with `space_ids = null`
- WHEN state upgrade runs
- THEN `space_id` in v1 state SHALL be null

### Requirement: Compatibility — space-aware behavior version gate (REQ-018)

When `space_id` is configured with a known value, the resource SHALL verify the server version before enabling space-aware behavior. If the Kibana server version is at least 9.1.0, the resource SHALL use space-aware install and uninstall logic. If the Kibana server version is below 9.1.0, the resource SHALL fall back to the existing non-space-aware behavior.

#### Scenario: space-aware behavior on supported server

- GIVEN `space_id` is set to a known string
- AND the Kibana server version is at least 9.1.0
- WHEN create or delete runs
- THEN the resource SHALL use space-aware logic (kibana_assets endpoints for cross-space installs, multi-space detection on delete)

#### Scenario: space-aware behavior falls back on old server

- GIVEN `space_id` is set to a known string
- AND the Kibana server version is below 9.1.0
- WHEN create or delete runs
- THEN the resource SHALL use the existing non-space-aware behavior (regular install and uninstall APIs)
- AND no error diagnostic SHALL be returned solely due to the server version being below 9.1.0

### Requirement: GetPackages nil-safe response handling (REQ-019)

The `GetPackages` internal client function (`internal/clients/fleet/packages.go`) SHALL guard against a nil `JSON200` field on the Fleet EPM packages list response even when the HTTP status code is 200.

The generated Kibana API client (`ParseGetFleetEpmPackagesResponse`) only populates the `JSON200` field when **both** the HTTP status is 200 **and** the `Content-Type` response header contains the string `"json"`. If the `Content-Type` condition is not met the field remains nil. Dereferencing a nil `JSON200` causes an unrecoverable provider crash (SIGSEGV). Both the primary code path and the prerelease-parameter compatibility retry path are affected.

`GetPackages` SHALL:

1. After receiving an HTTP 200 response (primary path), check whether `resp.JSON200` is nil before accessing `resp.JSON200.Items`. When nil, the function SHALL return `nil, diag.Diagnostics` containing an `ErrorDiagnostic` with summary `"Unexpected Fleet response"` and a detail explaining that the Fleet endpoint returned HTTP 200 but the response body could not be decoded as JSON, and advising the operator to verify the Kibana Fleet endpoint is reachable and returns a JSON `Content-Type`.

2. After receiving an HTTP 200 response on the prerelease-parameter compatibility retry (the `retryResp` path), apply the same nil guard before accessing `retryResp.JSON200.Items`, returning the same form of error when nil.

In both cases the function SHALL NOT panic.

#### Scenario: HTTP 200 with non-JSON Content-Type (primary path)

- GIVEN the Kibana Fleet EPM packages list endpoint responds with HTTP 200
- AND the response `Content-Type` header does not contain `"json"`
- WHEN `GetPackages` processes the response
- THEN `resp.JSON200` SHALL be nil
- AND `GetPackages` SHALL return a non-nil `diag.Diagnostics` containing an error diagnostic
- AND the provider SHALL NOT crash with a nil pointer dereference

#### Scenario: HTTP 200 with non-JSON Content-Type (retry path)

- GIVEN the Kibana Fleet EPM packages list endpoint responds with HTTP 400 containing "prerelease" (triggering the compatibility retry)
- AND the retry response has HTTP 200 but a `Content-Type` header that does not contain `"json"`
- WHEN `GetPackages` processes the retry response
- THEN `retryResp.JSON200` SHALL be nil
- AND `GetPackages` SHALL return a non-nil `diag.Diagnostics` containing an error diagnostic
- AND the provider SHALL NOT crash with a nil pointer dereference

#### Scenario: HTTP 200 with JSON Content-Type (no change)

- GIVEN the Kibana Fleet EPM packages list endpoint responds with HTTP 200
- AND the response `Content-Type` header contains `"json"`
- WHEN `GetPackages` processes the response
- THEN `resp.JSON200` SHALL be non-nil
- AND `GetPackages` SHALL return the items list and nil diagnostics as before

### Requirement: allow_outdated_version attribute (REQ-020)

The resource SHALL expose an `allow_outdated_version` attribute of type `bool`, `Optional`, with no `Computed` flag and no default — the same declaration shape as `force` and `ignore_constraints`. When true, installing the configured `version` SHALL bypass the Fleet out-of-date-version check, allowing installation of a version older than the latest available for the package. The attribute SHALL apply to both create and update, since both operations share the same install-options construction.

#### Scenario: Install an outdated version with allow_outdated_version true

- GIVEN a configuration with `version` set to a package version older than the latest available
- AND `allow_outdated_version = true`
- AND the Kibana server version is at least 9.6.0
- WHEN create or update runs
- THEN the install API request body SHALL include `allow_outdated_version: true`
- AND the install SHALL succeed despite the requested version being out of date

#### Scenario: Attribute value is preserved across refresh

- GIVEN `allow_outdated_version` is explicitly set in configuration
- WHEN read runs
- THEN the attribute's value in state SHALL remain unchanged by the read operation, consistent with the existing treatment of `force` and `ignore_constraints`

### Requirement: allow_outdated_version pointer-if-known wiring (REQ-021)

The resource SHALL wire `allow_outdated_version` pointer-if-known: a known value (`true` or `false`) SHALL be sent in the install request body; a null or unknown value SHALL be omitted from the request body entirely. Configurations that leave the attribute unset SHALL be unchanged on any server version. This differs from `force` and `ignore_constraints`, which are always sent (as `true` or `false`) regardless of whether they were explicitly configured.

#### Scenario: Unset attribute never sends the field

- GIVEN a configuration that never sets `allow_outdated_version`
- WHEN create or update runs
- THEN the install API request body SHALL NOT include an `allow_outdated_version` key
- AND behavior SHALL be unchanged from before this attribute existed, on any server version

### Requirement: allow_outdated_version version gate (REQ-022)

The resource SHALL require Kibana server version 9.6.0 or higher whenever `allow_outdated_version` is explicitly configured with a known value, including an explicit `false`. When the server version is lower, the resource SHALL return an "Unsupported server version" error diagnostic before calling the install API. A null or unknown `allow_outdated_version` SHALL NOT trigger any version check or diagnostic.

#### Scenario: Explicit value on unsupported server

- GIVEN `allow_outdated_version` is set to `true` or `false`
- AND the Kibana server version is below 9.6.0
- WHEN create or update runs
- THEN the resource SHALL return an error diagnostic with summary "Unsupported server version" stating that the `allow_outdated_version` parameter requires server version 9.6.0 or higher
- AND the install API SHALL NOT be called

#### Scenario: Unset on unsupported server

- GIVEN `allow_outdated_version` is not configured
- AND the Kibana server version is below 9.6.0
- WHEN create or update runs
- THEN no version diagnostic SHALL be returned for `allow_outdated_version`

### Requirement: acknowledge_breaking_changes attribute (REQ-023)

The resource SHALL expose an `acknowledge_breaking_changes` attribute of type `bool`, `Optional`, with no `Computed` flag and no default. When true, the install request SHALL acknowledge the breaking changes listed in the package changelog between the installed version and the configured `version`. The resource SHALL NOT infer the acknowledgement from `force`. The attribute SHALL apply to both create and update.

#### Scenario: Acknowledged breaking upgrade

- GIVEN a package is installed and `version` is changed to one whose upgrade range includes breaking changes
- AND `acknowledge_breaking_changes = true`
- WHEN update runs
- THEN the install API request body SHALL include `acknowledge_breaking_changes: true`
- AND the upgrade SHALL succeed

#### Scenario: Unacknowledged breaking upgrade

- GIVEN a package is installed and `version` is changed to one whose upgrade range includes breaking changes
- AND `acknowledge_breaking_changes` is `false` or not configured
- AND the Kibana server version is at least 9.5.7
- WHEN update runs, with any value of `force`
- THEN the resource SHALL surface the Fleet API rejection as an error diagnostic
- AND the installed version recorded in state SHALL remain unchanged

#### Scenario: Attribute value is preserved across refresh

- GIVEN `acknowledge_breaking_changes` is explicitly set in configuration
- WHEN read runs
- THEN the attribute's value in state SHALL remain unchanged by the read operation

### Requirement: acknowledge_breaking_changes version gate (REQ-024)

The resource SHALL require Kibana server version 9.5.7 or higher whenever `acknowledge_breaking_changes` is explicitly configured with a known value, including an explicit `false`. When the server version is lower, the resource SHALL return an "Unsupported server version" error diagnostic before calling the install API. A null or unknown value SHALL NOT trigger any version check or diagnostic.

#### Scenario: Explicit value on unsupported server

- GIVEN `acknowledge_breaking_changes` is set to `true` or `false`
- AND the Kibana server version is below 9.5.7
- WHEN create or update runs
- THEN the resource SHALL return an error diagnostic with summary "Unsupported server version"
- AND the install API SHALL NOT be called

#### Scenario: Unset on unsupported server

- GIVEN `acknowledge_breaking_changes` is not configured
- AND the Kibana server version is below 9.5.7
- WHEN create or update runs
- THEN no version diagnostic SHALL be returned for `acknowledge_breaking_changes`
