# Delta spec: `fleet-integration` — `acknowledge_breaking_changes`

Extends the main spec at `openspec/specs/fleet-integration/spec.md`.

## MODIFIED Requirements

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

## ADDED Requirements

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
