## MODIFIED Requirements

### Requirement: Create finalizes the modeled policy after bootstrap (REQ-009)

After the bootstrap create succeeds, the resource SHALL submit a Defend-specific update request that applies the configured typed `policy` settings and any configured `advanced_settings` to the new package policy. The finalized request SHALL include the provider-modeled Defend `policy` payload (including advanced settings merged into `policy.{os}.advanced`), the configured `preset` mapped under `config.integration_config.value.endpointConfig.preset`, and the top-level package policy `version`. The opaque `artifact_manifest` captured from the bootstrap response SHALL be echoed back under `config.artifact_manifest`, because Kibana requires it on typed update requests. Before sending the finalize request, the resource SHALL fill every top-level OS block (`windows`, `mac`, `linux`) that the configured policy payload omits with the corresponding block from the policy data captured from the bootstrap response, per REQ-019. Configured OS blocks SHALL NOT be modified by this step, except that the stored `advanced` subtree is carried per REQ-019.

#### Scenario: Create applies modeled policy settings after bootstrap

- GIVEN a Defend resource configuration with non-default policy settings
- WHEN create completes
- THEN the provider SHALL apply those settings through a follow-up Defend package policy update
- AND Terraform users SHALL NOT need to supply server-managed Defend payloads directly

#### Scenario: Create applies advanced settings after bootstrap

- GIVEN a Defend resource configuration with `advanced_settings` containing
  `linux.advanced.artifacts.global.base_url`
- WHEN create completes
- THEN the finalize update SHALL include that value under `policy.linux.advanced` in the typed
  Defend config payload

#### Scenario: Create synthesizes unconfigured OS blocks from the bootstrap response

- **GIVEN** a Defend resource configuration that sets only `policy.windows`, leaving `policy.mac` and
  `policy.linux` unconfigured
- **WHEN** the resource builds the finalize request after the bootstrap create
- **THEN** the finalize `policy` payload SHALL include `mac` and `linux` blocks sourced from the
  bootstrap response, each containing at minimum `memory_protection` and `behavior_protection`
- **AND** the `policy.windows` block SHALL be exactly the block built from configuration
- **AND** the finalize PUT SHALL succeed on Elastic Stack 9.6.0 and on 9.5.x

### Requirement: Update preserves opaque server-managed Defend payloads (REQ-010)

On update, the resource SHALL send the Defend-specific typed package policy shape required by Kibana, including the latest provider-modeled `preset`, `policy`, and `advanced_settings` values. The provider SHALL NOT send the top-level package policy `version` on update, so Kibana applies the update with last-write-wins semantics, and SHALL NOT expose it in the public Terraform schema. The opaque `artifact_manifest` held in private state SHALL be echoed back under `config.artifact_manifest`, because Kibana requires it. Before sending the update request, the resource SHALL fetch the current package policy from the API and fill every top-level OS block that the configured policy payload omits, per REQ-019. Configured OS blocks SHALL NOT be modified by this step, except that the stored `advanced` subtree is carried per REQ-019. If that fetch returns an error, or reports the policy as not found, the update SHALL fail with an error diagnostic and no update request SHALL be sent. Because the update is last-write-wins, a change made to the policy between the fetch and the update is overwritten by the fetched values for blocks the configuration does not manage.

#### Scenario: Update succeeds without exposing artifact manifest

- GIVEN an existing Defend resource that was previously created or imported
- WHEN a user changes a modeled policy setting
- THEN the provider SHALL NOT send a package policy `version` in the update request
- AND the Terraform schema SHALL not expose `artifact_manifest` as a configurable field
- AND the provider SHALL echo the opaque `artifact_manifest` from private state in the update request body

#### Scenario: Update synthesizes unconfigured OS blocks from a pre-update GET

- **GIVEN** an existing Defend resource whose configuration sets only `policy.windows`, with
  `policy.mac` and `policy.linux` unconfigured
- **WHEN** the practitioner changes `policy.windows.malware.mode` and runs `terraform apply`
- **THEN** the resource SHALL fetch the current package policy before building the update request
- **AND** the update `policy` payload SHALL include `mac` and `linux` blocks sourced from that fetch,
  each containing at minimum `memory_protection` and `behavior_protection`
- **AND** the update SHALL succeed on Elastic Stack 9.6.0 and on 9.5.x

#### Scenario: Update fails without a PUT when the pre-update fetch fails

- **GIVEN** an existing Defend resource
- **WHEN** the practitioner applies a change and the pre-update fetch of the package policy returns an
  error or reports the policy as not found
- **THEN** apply SHALL fail with an error diagnostic
- **AND** the provider SHALL NOT send an update request or remove the resource from state

#### Scenario: Update falls back to a minimal block when the stored policy is truncated

- **GIVEN** an existing Defend resource whose configuration sets only `policy.windows`, and whose
  stored server-side policy has no `mac` and no `linux` (a legacy truncated policy)
- **WHEN** the practitioner changes `policy.windows.malware.mode` and runs `terraform apply`
- **THEN** the update `policy` payload SHALL include `mac` and `linux` blocks, each containing exactly
  `memory_protection` and `behavior_protection` built from the schema defaults
- **AND** the update SHALL succeed on every stack where such a stored policy can exist (Stack <= 9.5, or a policy created there and since upgraded)
- **AND** the server-side policy SHALL contain `mac` and `linux` afterwards

#### Scenario: Removing a nested optional object from configuration removes it from the server

- **GIVEN** an existing Defend resource whose configuration sets `policy.windows.device_control`
- **WHEN** the practitioner removes `device_control` from configuration and runs `terraform apply`
- **THEN** the update `policy.windows` payload SHALL NOT contain `device_control`
- **AND** `policy.windows.device_control` SHALL be null in state after apply, with no
  inconsistent-result error and no subsequent plan diff

#### Scenario: Removing a whole OS block from configuration leaves the stored block unchanged

- **GIVEN** an existing Defend resource whose configuration sets `policy.mac` with non-default values
- **WHEN** the practitioner removes `policy.mac` from configuration and runs `terraform apply`
- **THEN** the update `policy.mac` payload SHALL be the stored `mac` block fetched before the update,
  unchanged
- **AND** `policy.mac` SHALL be null in state after apply, with no subsequent plan diff

#### Scenario: Update preserves stored advanced settings when advanced_settings is unset

- **GIVEN** an existing Defend resource whose configuration sets `policy.windows` and does not set
  `advanced_settings`
- **AND** the stored policy has `windows.advanced.kernel.connect` set out of band
- **WHEN** the practitioner changes `policy.windows.malware.mode` and runs `terraform apply`
- **THEN** the update `policy.windows` payload SHALL include the stored `advanced` subtree unchanged
- **AND** the stored `windows.advanced.kernel.connect` value SHALL be unchanged after apply

#### Scenario: Removing advanced_settings from configuration does not clear stored advanced settings

- **GIVEN** an existing Defend resource whose prior state had `advanced_settings` set for `windows`, and
  whose configuration sets `policy.windows`
- **WHEN** the practitioner removes `advanced_settings` from configuration and runs `terraform apply`
- **THEN** the update `policy.windows` payload SHALL include the stored `advanced` subtree unchanged
- **AND** `advanced_settings` SHALL be null in state after apply

#### Scenario: A configured advanced_settings map is not extended with carried keys

- **GIVEN** an existing Defend resource whose stored policy has a server-only `windows.advanced` setting
- **WHEN** the practitioner configures `advanced_settings = {}` and runs `terraform apply`
- **THEN** no stored `advanced` subtree SHALL be carried into the request
- **AND** apply SHALL succeed with `advanced_settings` equal to the planned empty map, with no
  inconsistent-result error

#### Scenario: A copied unconfigured OS block does not carry advanced keys into a configured advanced_settings map

- **GIVEN** a Defend resource configuration that sets only `policy.linux` and `advanced_settings = {}`
- **AND** the stored policy has a `windows` block containing `advanced.kernel.connect`
- **WHEN** the resource builds the update request
- **THEN** the outbound `windows` block SHALL be the stored block without a non-empty `advanced` object (an empty object MAY be present for an OS the prior state's `advanced_settings` managed)
- **AND** apply SHALL succeed with `advanced_settings` equal to the planned empty map, with no
  inconsistent-result error

#### Scenario: Update after import into a partial configuration does not change unconfigured OS blocks

- **GIVEN** a Defend package policy on the server with full `windows`, `mac` and `linux` blocks, imported
  with no prior state, and a configuration that sets only `policy.windows`
- **WHEN** the practitioner applies that configuration
- **THEN** the update payload SHALL contain the stored `mac` and `linux` blocks unchanged, including
  their protection modes
- **AND** `policy.mac` and `policy.linux` SHALL be null in state after apply, with no subsequent plan
  diff

### Requirement: Read and import map only modeled fields to state (REQ-011)

On read and import, the resource SHALL parse the Defend-specific package policy response and populate only the modeled Terraform schema fields. The provider SHALL map `preset` from the Defend `integration_config` payload, SHALL map the typed `policy` payload into the corresponding operating-system nested attributes, and SHALL map `policy.{os}.advanced` nested objects into `advanced_settings` when that attribute is managed in configuration. The provider SHALL ignore unmodeled server-managed Defend payloads in Terraform state, except for preserving any opaque values required for future updates in internal provider-managed state. When mapping the typed `policy` payload into the `windows`/`mac`/`linux` nested attributes, and the model being populated has a known, non-null `policy` object (i.e. this is not a fresh import), the resource SHALL keep a top-level OS attribute null in state when that attribute was null in the model being populated — even when the API response contains a populated object for that OS — rather than mapping the API's (possibly Kibana-synthesized, per REQ-019) object into state. When the model being populated has a null or unknown `policy` object (a fresh import, which has no prior configuration to compare against), the resource SHALL map every OS block present in the API response normally, with no sticky-null suppression.

#### Scenario: Read ignores unmodeled server-managed Defend fields

- GIVEN a Defend package policy response that includes `artifact_manifest` and other server-managed Defend data
- WHEN the resource reads or imports that package policy
- THEN Terraform state SHALL include only the modeled schema fields
- AND the provider SHALL preserve any required opaque update data internally

#### Scenario: Read maps advanced settings when configured

- GIVEN a Defend package policy whose API payload includes `policy.linux.advanced.artifacts.global.base_url`
- AND Terraform configuration that sets `advanced_settings`
- WHEN the resource reads state
- THEN `advanced_settings` SHALL include
  `linux.advanced.artifacts.global.base_url` with the API value

#### Scenario: Refresh keeps an unconfigured OS attribute sticky-null

- **GIVEN** a Defend resource in state, created from a configuration that sets only
  `policy.windows`, with `policy.mac` and `policy.linux` null in state
- **AND** the server's stored policy now has real `mac` and `linux` objects (populated via REQ-009 or
  REQ-010's merge)
- **WHEN** the resource refreshes (read, or the read that follows create/update)
- **THEN** `policy.mac` and `policy.linux` SHALL remain null in state
- **AND** a subsequent `terraform plan` SHALL show no diff for `policy.mac` or `policy.linux`

#### Scenario: Import populates all OS blocks present on the server

- **GIVEN** an existing Defend package policy on the server with real `windows`, `mac`, and `linux`
  policy objects
- **WHEN** that policy is imported into `elasticstack_fleet_elastic_defend_integration_policy` with no
  prior state
- **THEN** `policy.windows`, `policy.mac`, and `policy.linux` SHALL all be populated in state from the
  API response, including OS blocks the eventual configuration may not set

### Requirement: Advanced settings map attribute (REQ-015)

The resource SHALL expose an optional `advanced_settings` attribute of type `map(string)`. Keys
SHALL use Elastic's documented advanced-setting names with OS prefix and dot notation (for example
`linux.advanced.artifacts.global.base_url`, `windows.advanced.kernel.connect`,
`mac.advanced.harden.self_protect`) as defined in
[Elastic Defend advanced settings](https://www.elastic.co/docs/reference/security/defend-advanced-settings).
Values SHALL be opaque strings passed through to the Defend policy payload; the provider SHALL NOT
attempt to validate setting semantics or coerce types beyond string encoding.

The provider SHALL translate flat Terraform map keys into the nested `policy.{os}.advanced`
structure expected by the Fleet typed Defend config envelope, and SHALL flatten nested advanced
objects back into dot-notation keys on read. Keys MUST begin with one of `linux.`, `mac.`, or
`windows.` followed by `.advanced.`; keys that do not match this pattern SHALL produce a plan-time
or apply-time validation error.

When `advanced_settings` is null or unset in configuration, the provider SHALL NOT derive any
advanced settings from Terraform and SHALL NOT clear advanced settings that exist only on the server
(matching the unmanaged-field pattern used for `description`). Because the typed update replaces the
stored policy, the provider SHALL carry the stored `policy.{os}.advanced` subtree from the server into the
create-finalize and update payloads so that those settings survive; this also applies when
`advanced_settings` was set in prior state and has just been removed from configuration, which leaves the
stored values in place rather than clearing them (REQ-019). When `advanced_settings` is
configured (including an empty map), the map SHALL own the advanced settings of every operating system: the provider SHALL send only the configured keys on create/update and SHALL NOT carry any stored `advanced` subtree, so an advanced setting that exists on the server but is absent from the map, for any OS, SHALL be removed by the update. This is a consequence of the typed update replacing the stored policy and is the existing behavior; only a null `advanced_settings` leaves server-only advanced settings in place.

#### Scenario: Air-gapped artifact base URL

- GIVEN `advanced_settings = { "linux.advanced.artifacts.global.base_url" = "http://10.0.0.33" }`
- WHEN create or update runs
- THEN the typed Defend policy payload SHALL include
  `policy.linux.advanced.artifacts.global.base_url = "http://10.0.0.33"`

#### Scenario: Multiple OS advanced settings in one map

- GIVEN `advanced_settings` with distinct keys for `linux`, `mac`, and `windows` artifact base URLs
- WHEN create or update runs
- THEN each value SHALL be placed under the corresponding `policy.{os}.advanced` subtree
- AND keys for different operating systems SHALL NOT overwrite one another

#### Scenario: Invalid advanced setting key rejected

- GIVEN `advanced_settings` containing key `artifacts.global.base_url` without an OS prefix
- WHEN Terraform validates or applies the configuration
- THEN the provider SHALL return an error diagnostic
- AND no package policy SHALL be modified

#### Scenario: Unset advanced settings leaves server values intact

- GIVEN an existing Defend package policy with advanced settings configured in Kibana
- AND a Terraform configuration that does not set `advanced_settings`
- WHEN update runs changing only a modeled `policy` field
- THEN the update payload SHALL NOT include an `advanced` subtree derived from Terraform
- AND the update payload SHALL carry the stored `advanced` subtree for each OS unchanged
- AND server-side advanced settings outside Terraform management SHALL remain unchanged

#### Scenario: Empty advanced settings map clears managed keys

- GIVEN a Terraform configuration with `advanced_settings = {}`
- WHEN update runs
- THEN the provider SHALL send advanced settings as empty for each OS that had previously managed
  advanced keys in state
- AND keys previously managed by Terraform SHALL be removed from the Defend policy
- AND advanced settings that exist only on the server, for any OS, SHALL also be removed, so the update payload SHALL NOT contain any non-empty `advanced` object

#### Scenario: A configured map owns every OS's advanced settings

- GIVEN a Defend package policy with `windows.advanced.kernel.connect` set out of band
- AND a Terraform configuration whose `advanced_settings` contains only a `linux` key
- WHEN update runs
- THEN the update payload SHALL NOT include a non-empty `windows.advanced` object (an empty object MAY be sent for an OS the prior state managed)
- AND the stored `windows.advanced` setting SHALL be removed by the update
- AND `advanced_settings` in state SHALL equal the configured map

### Requirement: Typed Defend configuration schema (REQ-006)

The resource SHALL model Defend-owned configuration through typed Terraform attributes and nested attributes. The `preset` attribute SHALL map to `config.integration_config.value.endpointConfig.preset` in read/update payloads. The `policy` attribute SHALL contain optional `windows`, `mac`, and `linux` nested attributes, each with a distinct schema containing only the fields applicable to that operating system. Structurally invalid combinations (such as `policy.linux.ransomware`) SHALL be impossible at plan time without requiring custom validation. The typed schema SHALL also model the provider-known Defend defaults for popup entries, protection mode objects, behavior protection, Windows antivirus registration, and Windows attack surface reduction credential hardening so omitted or empty nested blocks plan with the same effective values the Defend policy uses.
The `policy.{windows,mac}.device_control` object SHALL NOT have an object-level default, so it remains null (and, in a policy block built from configuration, is omitted from the request payload) unless configured. A `device_control` object that already exists in the stored policy of an unconfigured OS block is sent back as stored, per REQ-019.

#### Scenario: Policy settings are modeled as typed attributes

- GIVEN a configuration that enables or disables Defend protections and event collection
- WHEN Terraform validates the configuration
- THEN those settings SHALL be represented by typed resource attributes and nested attributes
- AND the configuration SHALL NOT require users to provide raw `policy` JSON

#### Scenario: Linux event settings include documented Linux-specific leaves

- GIVEN a configuration for Linux event collection on the Defend resource
- WHEN Terraform maps the `policy.linux.events` schema to and from the API
- THEN the typed schema SHALL include the documented Linux-specific event flags
- AND those flags SHALL include `session_data` and `tty_io`

#### Scenario: Device control, macOS ransomware, and custom YARA settings are modeled

- GIVEN a configuration that sets `policy.{windows,mac}.device_control`, `policy.mac.ransomware`, `policy.{windows,mac}.popup.device_control`, `policy.mac.popup.ransomware`, or `policy.{windows,mac,linux}.memory_protection.custom_yara_signatures`
- WHEN the provider builds the finalize or update request
- THEN those values SHALL be written to the matching keys under the Defend `policy` payload
- AND `device_control.usb_storage` SHALL accept only `"audit"`, `"read_only"`, `"no_execute"`, or `"deny_all"`
- AND reading the policy SHALL map those keys back into the same attributes

#### Scenario: Event and malware flags cover documented per-OS leaves

- GIVEN a configuration for Defend event collection or malware protection
- WHEN Terraform maps the policy schema to and from the API
- THEN `policy.windows.events` SHALL include `credential_access`
- AND `policy.mac.events` SHALL include `dns` and `security`
- AND `policy.linux.events` SHALL include `dns`
- AND `policy.linux.malware` SHALL include `on_write_scan`

#### Scenario: Omitted nested policy settings use modeled defaults

- GIVEN a configuration that omits or leaves empty a popup item, protection-mode object, behavior-protection object, Windows antivirus registration object, or Windows attack-surface-reduction credential hardening object
- WHEN Terraform plans the Defend resource
- THEN the omitted or empty nested object SHALL use the modeled defaults
- AND `policy.windows.popup` SHALL default to an object whose `malware`, `ransomware`, `memory_protection`, `behavior_protection`, and `device_control` entries each use the popup-item defaults
- AND popup items SHALL default to `{ message = "", enabled = false }`
- AND protection-mode objects SHALL default to `{ mode = "off", supported = true }`
- AND behavior-protection objects SHALL default to `{ mode = "off", supported = true, reputation_service = false }`
- AND `policy.windows.antivirus_registration` SHALL default to `{ mode = "disabled", enabled = false }`
- AND `policy.windows.attack_surface_reduction.credential_hardening` SHALL default to `{ enabled = false }`

### Requirement: Provider-managed internal state for update prerequisites (REQ-012)

The resource SHALL maintain internal provider-managed state for opaque Defend data that must survive between operations but does not belong in the public schema. This internal state SHALL include the latest package policy `version` (sent only on the create-finalize request; update requests send no `version`) and the latest `artifact_manifest` (echoed back under `config.artifact_manifest` on create-finalize and update requests, because Kibana requires it). Both SHALL be refreshed from successful create, read, update, and import responses.

#### Scenario: Import captures opaque update prerequisites

- GIVEN a Defend package policy imported into Terraform
- WHEN the import-triggered read runs
- THEN the provider SHALL capture the current opaque Defend update prerequisites from the API response
- AND a subsequent update SHALL be able to reuse them without additional user input

## ADDED Requirements

### Requirement: Defend policy payloads always include all three OS blocks (REQ-019)

Every finalize (create) and update request body built by the resource SHALL include a `policy.windows`, `policy.mac`, and `policy.linux` key, regardless of which of those are configured in Terraform. An OS block present in the payload built from configuration SHALL be sent exactly as built, with one exception: when `advanced_settings` is null in the current configuration, the stored `advanced` subtree SHALL be carried into every OS block, configured or not (REQ-015). When `advanced_settings` is non-null, including an empty map, nothing SHALL be carried over and the existing `advanced_settings` handling applies unchanged. No other key from any Kibana-sourced data SHALL be copied into a configured OS block. The omission rule for optional nested objects in REQ-006 applies to blocks built from configuration; an OS block copied from the stored policy for an unconfigured OS is sent as stored, including any `device_control`. Top-level `policy` keys other than `windows`, `mac` and `linux` (such as `meta`, `global_manifest_version` and `global_telemetry_enabled`) are not modeled by the resource, SHALL NOT be sent, and are therefore not preserved by an update; this is the existing behavior and is not changed by this requirement. In this requirement a null `advanced_settings` includes an unknown one, which the resource already treats as null.

An OS block that the configured payload omits is unmanaged and SHALL be resolved as follows:

1. The base is the stored block: from the bootstrap response on create, or from a package policy fetched before the update request on update. All of its keys and values SHALL be preserved, except `advanced`: it SHALL be kept when `advanced_settings` is null in the current configuration and SHALL be removed from the copied block when `advanced_settings` is non-null, including an empty map.
2. If the stored block lacks `memory_protection` or `behavior_protection`, only the missing object(s) SHALL be added, built from the provider's schema defaults.
3. If there is no stored block, the block SHALL contain exactly `memory_protection` and `behavior_protection`, built from the provider's schema defaults.

The resource SHALL NOT treat an OS attribute that is non-null in prior state and null in the plan as a removal that resets the stored block, because `terraform import` populates every server OS block (REQ-011) and the two cases cannot be distinguished.

Each of the three OS blocks in the outbound payload SHALL contain at minimum a `memory_protection` and a `behavior_protection` object, since Kibana's policy validation reads those paths unconditionally for all three OS keys.

Version gating is covered by REQ-021.

#### Scenario: Finalize and update payloads are never missing an OS block

- **GIVEN** any Defend resource configuration, whether it sets zero, one, two, or three of
  `policy.windows`, `policy.mac`, `policy.linux`
- **WHEN** the resource builds a create-finalize or update request
- **THEN** the request's `policy` payload SHALL contain all three of `windows`, `mac`, and `linux`
- **AND** each of those three objects SHALL contain a `memory_protection` object and a
  `behavior_protection` object

#### Scenario: Configured OS blocks are never merged with Kibana-sourced data

- **GIVEN** a Defend resource configuration that sets `policy.windows.malware.mode = "prevent"` and
  does not set `policy.windows.device_control`
- **AND** the bootstrap or pre-update response's `policy.windows` contains a `device_control` object
  and a different `malware.mode`
- **WHEN** the resource builds the finalize or update request
- **THEN** the outbound `policy.windows` SHALL be the block built from configuration, with
  `malware.mode` equal to `"prevent"` and no `device_control` key
- **AND** the only key that MAY differ from the configured block is `advanced`, carried from the stored
  policy per REQ-015 when `advanced_settings` is null

#### Scenario: Sparse create with a single configured OS

- **GIVEN** a Defend resource configuration that sets only `policy.linux`
- **WHEN** the resource builds the finalize request
- **THEN** the outbound `policy` payload SHALL contain `linux` built from configuration, and `windows`
  and `mac` sourced from the bootstrap response, each containing `memory_protection` and
  `behavior_protection`

#### Scenario: A stored block missing one required object keeps its other values

- **GIVEN** a Defend resource configuration that sets only `policy.windows`
- **AND** the stored `mac` block contains `memory_protection.mode = "prevent"` and `malware` settings but
  no `behavior_protection`
- **WHEN** the resource builds the update request
- **THEN** the outbound `mac` block SHALL keep `memory_protection.mode = "prevent"` and the `malware`
  settings
- **AND** SHALL gain only a `behavior_protection` object built from the schema defaults

### Requirement: Import and refresh state asymmetry for unconfigured OS blocks (REQ-020)

Because `terraform import` has no prior Terraform configuration to compare against, and the resource's state-mapping behavior for unconfigured OS attributes depends on prior configuration (REQ-011), importing a Defend package policy whose configuration will set only a subset of `policy.{windows,mac,linux}` SHALL produce a different initial `policy.{windows,mac,linux}` shape than creating the same resource from that configuration does: import populates every OS block present on the server, while create/update keep an unconfigured OS attribute null. An `ImportStateVerify` comparison for a configuration that leaves top-level OS attributes unconfigured therefore differs for exactly those attributes, and the acceptance tests ignore them (see tasks).

#### Scenario: ImportStateVerify ignores unconfigured OS attributes

- **GIVEN** an acceptance test whose configuration sets only `policy.windows`
- **WHEN** the test imports that resource and runs `ImportStateVerify`
- **THEN** the test SHALL list `policy.mac` and `policy.linux` in `ImportStateVerifyIgnore`
- **AND** the import SHALL otherwise verify successfully

### Requirement: OS block defaulting applies unconditionally across supported Stack versions (REQ-021)

The OS-block-defaulting behavior in REQ-009, REQ-010, and REQ-019 SHALL apply on every Elastic Stack version the resource supports, with no minimum-version gate. It was verified against Stack 9.5.5 and 9.6.0; no older version was probed.

#### Scenario: Fix applies the same way on 9.5.x and 9.6.0

- **GIVEN** the same Defend resource configuration that sets only `policy.windows`
- **WHEN** that configuration is applied against Elastic Stack 9.5.x and, separately, against 9.6.0
- **THEN** both applies SHALL succeed with the same payload rule applied
- **AND** the outbound finalize/update payload SHALL contain all three OS blocks in both cases

### Requirement: Upgrade compatibility for previously truncated Defend policies (REQ-022)

No Terraform state upgrader is introduced by this change. A Defend package policy created or last updated by a provider version that predates this change may already have a truncated server-side policy (missing `mac`, `linux`, `meta`, or `global_*` keys; only `mac` and `linux` are restored by this change, and `meta`/`global_*` remain unrestored per REQ-019), per the silent-drop behavior Elastic Stack <= 9.5 exhibits for the validation failure this change fixes. After upgrading to a provider version that includes this change, the next `terraform apply` that performs an update for such a resource SHALL send `mac` and `linux` blocks per REQ-019, using the minimal fallback because the stored policy cannot supply them, with no Terraform plan diff for attributes that remain unconfigured, since those attributes were, and remain, null per REQ-011's sticky-null behavior.

Repair SHALL NOT occur on an apply whose plan is empty, because Terraform does not call the resource's `Update` for an empty plan and Read does not write to the server. The resource documentation SHALL state that a practitioner who wants to repair a legacy policy without otherwise changing it can make any configuration change that produces an update, for example a trivial change to `description`. `terraform apply -replace` is not suitable because it destroys and recreates the policy.

#### Scenario: The next update repairs a previously truncated policy with no plan diff

- **GIVEN** a Defend resource in state whose configuration sets only `policy.windows`, last applied by
  a provider version that predates this change, and whose server-side policy is missing `mac` and
  `linux` entirely
- **WHEN** the practitioner upgrades to a provider version that includes this change and applies a
  configuration change that produces an update, such as a different `policy.windows.malware.mode`
- **THEN** apply SHALL succeed, the update request SHALL include `mac` and `linux` blocks built from
  the minimal fallback per REQ-019, and the server-side policy SHALL have those blocks afterward
- **AND** `terraform plan` immediately following SHALL show no diff, with `policy.mac` and
  `policy.linux` remaining null in state

#### Scenario: An empty plan does not repair a truncated policy

- **GIVEN** the same legacy resource and provider upgrade as above
- **WHEN** the practitioner runs `terraform apply` with unchanged configuration
- **THEN** the provider SHALL NOT send any request to Kibana
- **AND** the server-side policy SHALL remain truncated until the next apply that performs an update
