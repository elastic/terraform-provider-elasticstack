# `elasticstack_kibana_slo` — Schema and Functional Requirements

Resource implementation: `internal/kibana/slo`

## Purpose

Define the Terraform schema and runtime behavior for the `elasticstack_kibana_slo` resource: Kibana SLO HTTP APIs, composite identity and import, provider-level Kibana connection only, version-gated features (`group_by`, multiple `group_by`, `prevent_initial_backfill`, and `data_view_id`), exactly one indicator block enforced at config-validation time, read-after-create and read-after-update for computed fields, and migration of saved state from schema versions 0 and 1 to the current schema version 2.

## Schema

```hcl
resource "elasticstack_kibana_slo" "example" {
  # Identity
  id       = <computed, string>                   # composite: "<space_id>/<slo_id>"; UseStateForUnknown
  slo_id   = <optional, computed, string>         # 8–48 chars, [a-zA-Z0-9_-]; RequiresReplace; UseStateForUnknown
  space_id = <optional, computed, string>         # default "default"; RequiresReplace; UseStateForUnknown

  # Core definition
  name             = <required, string>
  description      = <required, string>
  budgeting_method = <required, string>           # one of: "occurrences" | "timeslices"

  # Grouping and tagging
  group_by = <optional, computed, list(string)>   # custom GroupByType; elements must be non-empty strings
  tags     = <optional, list(string)>

  time_window {                                   # exactly 1 block (SizeBetween 1,1)
    duration = <required, string>
    type     = <required, string>
  }

  objective {                                     # exactly 1 block (SizeBetween 1,1)
    target           = <required, float64>
    timeslice_target = <optional, float64>
    timeslice_window = <optional, string>
  }

  settings {                                      # optional single nested block; UseStateForUnknown on the object
    sync_delay              = <optional, computed, string>
    frequency               = <optional, computed, string>
    prevent_initial_backfill = <optional, computed, bool>  # requires stack >= 8.15.0
  }

  # Exactly one of the following indicator blocks must be specified
  # (enforced by ExactlyOneOf config validator)

  apm_latency_indicator {                         # exactly 1 block when present
    index            = <required, string>
    filter           = <optional, string>
    service          = <required, string>
    environment      = <required, string>
    transaction_type = <required, string>
    transaction_name = <required, string>
    threshold        = <required, int64>
  }

  apm_availability_indicator {                    # exactly 1 block when present
    index            = <required, string>
    filter           = <optional, string>
    service          = <required, string>
    environment      = <required, string>
    transaction_type = <required, string>
    transaction_name = <required, string>
  }

  kql_custom_indicator {                          # exactly 1 block when present
    index           = <required, string>
    data_view_id    = <optional, string>          # requires stack >= 8.15.0
    filter          = <optional, string>
    good            = <optional, computed, string> # default ""
    total           = <optional, computed, string> # default ""
    timestamp_field = <optional, computed, string> # default "@timestamp"
  }

  metric_custom_indicator {                       # exactly 1 block when present
    index           = <required, string>
    data_view_id    = <optional, string>          # requires stack >= 8.15.0
    filter          = <optional, string>
    timestamp_field = <optional, computed, string> # default "@timestamp"

    good {                                        # exactly 1 block
      equation = <required, string>
      metrics {                                   # at least 1 block
        name        = <required, string>
        aggregation = <required, string>
        field       = <required, string>
        filter      = <optional, string>
      }
    }

    total {                                       # exactly 1 block
      equation = <required, string>
      metrics {                                   # at least 1 block
        name        = <required, string>
        aggregation = <required, string>
        field       = <required, string>
        filter      = <optional, string>
      }
    }
  }

  histogram_custom_indicator {                    # exactly 1 block when present
    index           = <required, string>
    data_view_id    = <optional, string>          # requires stack >= 8.15.0
    filter          = <optional, string>
    timestamp_field = <optional, computed, string> # default "@timestamp"

    good {                                        # exactly 1 block
      aggregation = <required, string>            # one of: "value_count" | "range"
      field       = <required, string>
      filter      = <optional, string>
      from        = <optional, float64>
      to          = <optional, float64>
    }

    total {                                       # exactly 1 block
      aggregation = <required, string>            # one of: "value_count" | "range"
      field       = <required, string>
      filter      = <optional, string>
      from        = <optional, float64>
      to          = <optional, float64>
    }
  }

  timeslice_metric_indicator {                    # exactly 1 block when present
    index           = <required, string>
    data_view_id    = <optional, string>          # requires stack >= 8.15.0
    timestamp_field = <required, string>
    filter          = <optional, string>

    metric {                                      # exactly 1 block
      equation   = <required, string>
      comparator = <required, string>             # one of: "GT" | "GTE" | "LT" | "LTE"
      threshold  = <required, float64>

      metrics {                                   # at least 1 block
        name        = <required, string>
        aggregation = <required, string>          # one of: sum | avg | min | max | value_count | last_value | cardinality | std_deviation | percentile | doc_count
        field       = <optional, string>          # required for all aggregations except doc_count; must NOT be set for doc_count
        percentile  = <optional, float64>         # required when aggregation is "percentile"; must NOT be set otherwise
        filter      = <optional, string>          # supported for all aggregations except doc_count
      }
    }
  }
}
```

Notes:

- Schema version is **2**; state upgraders handle **0 → 2** (via v0→v1 then v1→v2) and **1 → 2**.
- Exactly one indicator block must be present per resource (enforced by `ResourceWithConfigValidators`).
## Requirements
### Requirement: Kibana SLO APIs (REQ-001–REQ-004)

The resource SHALL manage SLOs through Kibana's SLO HTTP APIs: create SLO, get SLO, update SLO, and delete SLO. After create and after update, the resource SHALL perform a read-back (get SLO) to populate computed fields into state; if the SLO cannot be found after create or update the resource SHALL fail with an error.

#### Scenario: Create then authoritative read

- GIVEN a successful create API response
- WHEN create completes
- THEN the provider SHALL re-fetch the SLO with get and SHALL fail with a "SLO not found" error if the SLO cannot be read back

#### Scenario: Update then authoritative read

- GIVEN a successful update API response
- WHEN update completes
- THEN the provider SHALL re-fetch the SLO with get and SHALL fail with a "SLO not found" error if the SLO cannot be read back

#### Scenario: Read removes missing SLOs

- GIVEN a read/refresh
- WHEN get returns HTTP 404 (not found)
- THEN the provider SHALL remove the resource from state

### Requirement: API error surfacing (REQ-005)

For create, update, and read, when the request fails at the transport layer or the API returns an unexpected status, the resource SHALL surface error diagnostics to Terraform. Delete SHALL surface errors from the API.

#### Scenario: Non-success API response

- GIVEN a non-success response from the Kibana SLO API (other than read not-found handled above)
- WHEN the operation completes
- THEN Terraform SHALL receive error diagnostics describing the failure

### Requirement: Provider configuration and Kibana client (REQ-006)

On create, read, update, and delete, if the provider did not supply a usable API client for this resource, the resource SHALL return a configuration error diagnostic ("Provider not configured"). The resource SHALL use the provider's configured Kibana HTTP client for all operations.

#### Scenario: Unconfigured provider

- GIVEN the resource has no provider-supplied API client
- WHEN any CRUD operation runs
- THEN the operation SHALL fail with a provider configuration error

### Requirement: Stack version for feature gates (REQ-007)

Before create and update, the resource SHALL obtain the Elastic Stack version from the provider client and SHALL fail with an error diagnostic if that version cannot be determined. The version SHALL be used to evaluate all feature-compatibility checks defined in the Compatibility requirements.

#### Scenario: Version fetch failure

- GIVEN the provider client cannot determine the Elastic Stack version
- WHEN create or update runs
- THEN the provider SHALL surface diagnostics and SHALL NOT proceed to call the SLO API

### Requirement: Identity and composite `id` (REQ-008–REQ-009)

The resource SHALL expose a computed `id` in the format `<space_id>/<slo_id>` where `space_id` is the Kibana space identifier and `slo_id` is the SLO object id returned by the API. On create the `id` SHALL be built from `space_id` and the `slo_id` returned in the create response. After each read the `id` SHALL be rebuilt from the `space_id` and `slo_id` fields in the API response.

#### Scenario: Composite id after create

- GIVEN a successful create call that returns `slo_id = "my-slo"` for `space_id = "default"`
- WHEN state is written
- THEN `id` SHALL equal `"default/my-slo"`

#### Scenario: Composite id preserved after read

- GIVEN state with `id = "my-space/my-slo"`
- WHEN a read/refresh completes
- THEN `id` SHALL be rebuilt as `<space_id>/<slo_id>` from the API response

### Requirement: Import (REQ-010)

The resource SHALL support Terraform import. Import SHALL use `ImportStatePassthroughID`, passing the raw import value directly as the `id` attribute. The expected format is `<space_id>/<slo_id>` (a composite id), which is parsed at the next read.

#### Scenario: Valid import id

- GIVEN an import id `"default/my-slo"`
- WHEN import runs
- THEN the provider SHALL persist the value as `id` in state, from which the subsequent read derives `space_id` and `slo_id`

### Requirement: Lifecycle — force replacement (REQ-011)

Changing `slo_id` or `space_id` SHALL require destroying and recreating the resource rather than an in-place update.

#### Scenario: Replace on slo_id change

- GIVEN an existing SLO with `slo_id = "old-id"`
- WHEN the practitioner changes `slo_id` to `"new-id"` in configuration
- THEN Terraform SHALL plan a replacement (destroy + create)

#### Scenario: Replace on space_id change

- GIVEN an existing SLO with `space_id = "space-a"`
- WHEN the practitioner changes `space_id` to `"space-b"`
- THEN Terraform SHALL plan a replacement

### Requirement: Exactly one indicator (REQ-012)

The resource SHALL enforce that exactly one of the following blocks is configured: `metric_custom_indicator`, `histogram_custom_indicator`, `apm_latency_indicator`, `apm_availability_indicator`, `kql_custom_indicator`, or `timeslice_metric_indicator`. Configuring zero or more than one SHALL produce a configuration error at plan time via the `ExactlyOneOf` config validator.

#### Scenario: No indicator block

- GIVEN a configuration with no indicator block
- WHEN Terraform validates configuration
- THEN the provider SHALL return a validation error

#### Scenario: Multiple indicator blocks

- GIVEN a configuration with two indicator blocks (e.g. both `kql_custom_indicator` and `apm_latency_indicator`)
- WHEN Terraform validates configuration
- THEN the provider SHALL return a validation error

### Requirement: Connection — provider default Kibana client with optional scoped override (REQ-013)

The resource SHALL use the provider's configured Kibana client by default. When `kibana_connection` is configured on the resource, the resource SHALL resolve an effective scoped client from that block and SHALL use the scoped Kibana client for all API calls and version checks.

#### Scenario: All operations use provider Kibana client by default

- **WHEN** `kibana_connection` is not configured on the resource
- **THEN** the resource SHALL use the provider's Kibana client for all API calls

#### Scenario: Scoped Kibana connection drives operations and version checks

- **WHEN** `kibana_connection` is configured on the resource
- **THEN** the resource SHALL use the scoped Kibana client derived from that block for API calls and stack-version-dependent behavior

### Requirement: Compatibility — `group_by` (REQ-014)

When `group_by` is configured with at least one element, the resource SHALL verify the Elastic Stack version is at least **8.10.0**; if it is lower the resource SHALL fail with an "Unsupported Elastic Stack version" error stating that `group_by` requires 8.10.0 or higher. When the stack version is below 8.10.0 and `group_by` is empty or not set, the resource SHALL omit `group_by` from the API request body entirely.

#### Scenario: group_by on old stack

- GIVEN server version &lt; 8.10.0 and `group_by` set to one or more non-empty strings
- WHEN create or update runs
- THEN the provider SHALL return an unsupported version error for `group_by`

#### Scenario: group_by omitted below minimum version

- GIVEN server version &lt; 8.10.0 and `group_by` not configured or empty
- WHEN create or update runs
- THEN `group_by` SHALL NOT appear in the API request body

### Requirement: Compatibility — multiple `group_by` fields (REQ-015)

When `group_by` contains more than one element, the resource SHALL verify the Elastic Stack version is at least **8.14.0**; if it is lower the resource SHALL fail with an "Unsupported Elastic Stack version" error stating that multiple `group_by` fields require 8.14.0 or higher.

#### Scenario: Multiple group_by on old stack

- GIVEN server version &lt; 8.14.0 and `group_by` set to two or more strings
- WHEN create or update runs
- THEN the provider SHALL return an unsupported version error for multiple `group_by` fields

### Requirement: Compatibility — `settings.prevent_initial_backfill` (REQ-016)

When `settings.prevent_initial_backfill` is configured with a known value, the resource SHALL verify the Elastic Stack version is at least **8.15.0**; if it is lower the resource SHALL fail with an "Unsupported Elastic Stack version" error stating that `prevent_initial_backfill` requires 8.15.0 or higher.

#### Scenario: prevent_initial_backfill on old stack

- GIVEN server version &lt; 8.15.0 and `settings.prevent_initial_backfill` set
- WHEN create or update runs
- THEN the provider SHALL return an unsupported version error

### Requirement: Compatibility — `data_view_id` (REQ-017)

When any indicator block has `data_view_id` configured with a non-empty known value, the resource SHALL verify the Elastic Stack version is at least **8.15.0**; if it is lower the resource SHALL fail with an "Unsupported Elastic Stack version" error stating that `data_view_id` is not supported below 8.15.0.

#### Scenario: data_view_id on old stack

- GIVEN server version &lt; 8.15.0 and `data_view_id` set to a non-empty string in any indicator
- WHEN create or update runs
- THEN the provider SHALL return an unsupported version error for `data_view_id`

### Requirement: Create flow (REQ-018)

On create, the resource SHALL convert the Terraform plan to an API model and call the Kibana Create SLO API. If `slo_id` is configured with a non-empty known value, the resource SHALL pass it as the requested SLO id; otherwise the API SHALL generate the id. The `slo_id` returned in the create response SHALL be stored in state as `slo_id`. The resource SHALL then perform a read-back to populate all computed fields before writing final state.

#### Scenario: slo_id omitted — server-generated id used

- GIVEN `slo_id` is not set in configuration
- WHEN create completes successfully
- THEN `slo_id` in state SHALL hold the id returned by the Kibana API

#### Scenario: slo_id provided — sent to API

- GIVEN `slo_id = "custom-id"` in configuration
- WHEN create runs
- THEN the create request body SHALL include `id = "custom-id"`

### Requirement: Update flow (REQ-019)
On update, the resource SHALL convert the Terraform plan to an API model and call the Kibana Update SLO API using the `slo_id` and `space_id` from the current composite `id`. If the planned `enabled` value differs from the server state after the definition update, the resource SHALL call the dedicated Kibana enable or disable SLO API as needed. The resource SHALL perform a read-back after successful write operations to populate computed fields into state.

#### Scenario: Update calls API and reads back
- **WHEN** an existing SLO has a changed `name` in the Terraform plan
- **THEN** the provider SHALL call the Kibana Update SLO API and SHALL perform a subsequent get to populate computed fields in state

#### Scenario: Update reconciles enabled state through dedicated APIs
- **WHEN** an existing SLO changes only its `enabled` value in the Terraform plan
- **THEN** the provider SHALL call the Kibana enable or disable SLO API instead of attempting to send `enabled` in the update request body

### Requirement: Read flow (REQ-020)
On read, the resource SHALL parse the composite `id` from state to extract `space_id` and `slo_id`, then call the Kibana Get SLO API. If the API returns HTTP 404, the resource SHALL remove itself from state without error. On a successful response, the resource SHALL update all state attributes from the API response, including `enabled`, `artifacts`, and any supported `settings` members.

#### Scenario: Successful read maps all attributes
- **WHEN** a valid get-SLO API response is returned
- **THEN** all supported attributes, including `name`, `description`, `budgeting_method`, `time_window`, `objective`, `indicator`, `settings`, `group_by`, `tags`, `slo_id`, `space_id`, `enabled`, and `artifacts`, SHALL be updated in state from the response

### Requirement: Delete flow (REQ-021)

On delete, the resource SHALL parse the composite `id` from state to extract `space_id` and `slo_id`, then call the Kibana Delete SLO API with both identifiers.

#### Scenario: Delete uses composite id

- GIVEN state with `id = "my-space/my-slo"`
- WHEN delete runs
- THEN the delete request SHALL be made for `slo_id = "my-slo"` in space `"my-space"`

### Requirement: Mapping — `slo_id` and `space_id` defaults (REQ-022)

If `space_id` is not explicitly set in configuration, it SHALL default to `"default"`. If `slo_id` is not set or is empty in configuration, it SHALL be left to the server to generate; after create the server-generated id SHALL be stored as the computed `slo_id` value.

#### Scenario: Default space_id

- GIVEN a configuration without `space_id`
- WHEN the resource is created
- THEN `space_id` in state SHALL be `"default"`

### Requirement: Mapping — `group_by` wire format (REQ-023)

When the stack version is at least **8.14.0** (supports multiple group-by fields), the resource SHALL send `group_by` as a JSON array of strings. When the stack version is at least **8.10.0** but below **8.14.0**, the resource SHALL send `group_by` as a single string (only one element is permitted per REQ-015). When reading from the API, regardless of whether the response contains a string or an array, the resource SHALL normalize `group_by` to a list of strings in state.

#### Scenario: Single group_by on 8.10–8.13

- GIVEN server version in [8.10.0, 8.14.0) and `group_by = ["field.name"]`
- WHEN create or update runs
- THEN the API request SHALL include `group_by` as a single string `"field.name"`

### Requirement: Mapping — `settings` block (REQ-024)
The `settings` block uses `UseStateForUnknown` on its object plan modifier. When the `settings` block is configured, the resource SHALL send `sync_delay`, `frequency`, `prevent_initial_backfill`, and `sync_field` where those values are known. When the `settings` block is not configured, no settings SHALL be sent. After reading from the API, if the `settings` block was previously configured in state, the resource SHALL update the `settings` object in state from the API response; if it was not configured, `settings` SHALL remain null in state.

#### Scenario: Settings omitted when not configured
- **WHEN** create runs with no `settings` block in configuration
- **THEN** the create request SHALL NOT include a `settings` payload

#### Scenario: Sync field is sent when configured
- **WHEN** `settings.sync_field` is configured with a known value
- **THEN** the provider SHALL include `syncField` in the SLO settings payload

### Requirement: Mapping — indicator type round-trip (REQ-025)

On read, the resource SHALL map the API indicator type to exactly one indicator block in state and SHALL clear all other indicator blocks to null/empty. The mapping from Kibana API type strings to Terraform blocks SHALL be:

- `sli.apm.transactionDuration` → `apm_latency_indicator`
- `sli.apm.transactionErrorRate` → `apm_availability_indicator`
- `sli.kql.custom` → `kql_custom_indicator`
- `sli.metric.custom` → `metric_custom_indicator`
- `sli.histogram.custom` → `histogram_custom_indicator`
- `sli.metric.timeslice` → `timeslice_metric_indicator`

If the API response contains an indicator type not in this mapping, the resource SHALL return an "Unexpected API response" error.

#### Scenario: Indicator type set to apm_latency

- GIVEN an API response with indicator type `sli.apm.transactionDuration`
- WHEN read maps the response to state
- THEN `apm_latency_indicator` SHALL be populated and all other indicator blocks SHALL be null or empty

### Requirement: Mapping — `tags` and `group_by` null handling (REQ-026)

When the API returns a null or absent `group_by`, the resource SHALL store null for `group_by` in state. When the API returns a non-null `group_by` list (including an empty list), the resource SHALL store it as a list in state. For `tags`, the resource SHALL store null when the API returns no tags, and SHALL store the list of tag strings when tags are present.

#### Scenario: Null group_by from API

- GIVEN an API response with no `group_by` value
- WHEN read maps the response to state
- THEN `group_by` SHALL be null in state

#### Scenario: No tags from API

- GIVEN an API response with no tags
- WHEN read maps the response to state
- THEN `tags` SHALL be null in state

### Requirement: Mapping — `objective` timeslice fields (REQ-027)

When the API returns a null `timeslice_target` or `timeslice_window`, the resource SHALL store null (not zero) for those fields in state.

#### Scenario: timeslice_target absent from API

- GIVEN an API response without `timeslice_target`
- WHEN read maps the response to state
- THEN `objective.timeslice_target` SHALL be null in state

### Requirement: StateUpgrade — v0 to v2 (REQ-028)

Saved state at schema version **0** SHALL be automatically upgraded to version **2** by first applying the v0→v1 migration and then the v1→v2 migration. If the v0→v1 step fails, the v1→v2 step SHALL NOT run. If the raw state or its JSON payload is nil, the upgrader SHALL return an error diagnostic `"Invalid raw state"`. If the JSON cannot be unmarshaled, the upgrader SHALL return an error diagnostic `"Failed to unmarshal raw state"`. If re-serialization fails after changes, the upgrader SHALL return an error diagnostic `"Failed to marshal raw state"`.

#### Scenario: v0 group_by string promoted to list

- GIVEN v0 state with `group_by` stored as a non-empty JSON string `"field.name"`
- WHEN the v0→v1 upgrader runs
- THEN `group_by` in the upgraded state SHALL be `["field.name"]` (a single-element JSON array) and a warning diagnostic SHALL be added

#### Scenario: v0 group_by absent or null — no change

- GIVEN v0 state where `group_by` is null or absent
- WHEN the v0→v1 upgrader runs
- THEN `group_by` SHALL remain null or absent without error

#### Scenario: v0→v2 chains both migrations

- GIVEN v0 state
- WHEN the v0→v2 upgrader runs
- THEN both the v0→v1 and v1→v2 transformations SHALL be applied in order

### Requirement: StateUpgrade — v1 to v2 (REQ-029)

Saved state at schema version **1** SHALL be automatically upgraded to version **2**. The v1→v2 upgrade converts `settings` from a nested block (stored as a list) to a single nested object. If `settings` is absent or null, the upgrader SHALL leave it unchanged. If `settings` is already an object (map), the upgrader SHALL leave it unchanged. If `settings` is a list with one element, the upgrader SHALL replace the list with the first element (the object). If `settings` is an empty list, the upgrader SHALL set `settings` to null. A warning diagnostic `"Upgraded legacy settings state"` SHALL be added when the list form is converted.

#### Scenario: v1 settings empty list becomes null

- GIVEN v1 state with `settings = []`
- WHEN the v1→v2 upgrader runs
- THEN `settings` in upgraded state SHALL be null and a warning diagnostic SHALL be added

#### Scenario: v1 settings single-element list becomes object

- GIVEN v1 state with `settings = [{"sync_delay": "1m", ...}]`
- WHEN the v1→v2 upgrader runs
- THEN `settings` in upgraded state SHALL be the inner object `{"sync_delay": "1m", ...}` and a warning diagnostic SHALL be added

#### Scenario: v1 settings already an object — no change

- GIVEN v1 state with `settings` already in object form
- WHEN the v1→v2 upgrader runs
- THEN `settings` SHALL remain unchanged

### Requirement: Plan/State — `id` and `slo_id` stability (REQ-030)

The `id` attribute SHALL use `UseStateForUnknown` so it is preserved across plans once set. `slo_id` SHALL also use `UseStateForUnknown` so a server-generated id from create is preserved on subsequent plans without requiring replacement.

#### Scenario: slo_id preserved after create

- GIVEN an SLO where `slo_id` was not configured and was server-generated
- WHEN Terraform plans a subsequent non-replacement change
- THEN `slo_id` SHALL show as known (the server-generated value) in the plan, not unknown

### Requirement: SLO HTTP via shared kbapi client (REQ-031)

The `elasticstack_kibana_slo` implementation SHALL perform Find SLOs (search/list), Get SLO, Create SLO, Update SLO, and Delete SLO HTTP calls using the generated OpenAPI Kibana package `github.com/elastic/terraform-provider-elasticstack/generated/kbapi` and helper functions under `internal/clients/kibanaoapi` colocated with other Kibana entity helpers. The implementation SHALL NOT use `github.com/elastic/terraform-provider-elasticstack/generated/slo` types or `slo.SloAPI` for those operations after this migration.

#### Scenario: Reads and mutations use kbapi transport

- **WHEN** the provider performs create, read, update, or delete for `elasticstack_kibana_slo`
- **THEN** each corresponding Kibana SLO HTTP request SHALL be executed through the configured `kibanaoapi.Client` (`kbapi.ClientWithResponses`) for the effective Kibana connection (provider default or `kibana_connection` scoped client)

#### Scenario: Legacy generated/slo client not used for SLO

- **WHEN** the provider issues any SLO HTTP request for this resource
- **THEN** the code path SHALL NOT depend on `GetSloClient`, `buildSloClient`, or `SetSloAuthContext` for authentication or transport

### Requirement: kbapi SLO models replace generated/slo in domain layer (REQ-032)

`internal/models/slo.go` and all SLO Terraform model and indicator mapping code under `internal/kibana/slo` SHALL use kbapi SLO request and response types (including `KibanaHTTPAPIsSLOWithSummaryResponse`, the shared `KibanaHTTPAPIsSLOIndicator` union, `CreateSloOpJSONRequestBody`, `UpdateSloOpJSONRequestBody`, `KibanaHTTPAPIsSLOGroupBy`, and related indicator structs) instead of types from `generated/slo`. Where the generated client models a field as an anonymous struct or a string-or-object union, the implementation MAY convert through JSON. Indicator mapping SHALL preserve the same logical JSON payloads as the pre-migration implementation for each indicator variant.

#### Scenario: Model compile-time binding to kbapi

- **WHEN** a developer builds the provider after the migration
- **THEN** `internal/models/slo.go` and `internal/kibana/slo` SHALL not import `generated/slo`

### Requirement: kibanaoapi SLO helper surface (REQ-033)

The provider SHALL expose focused `kibanaoapi` functions (or methods on `*kibanaoapi.Client`) for at minimum: **Get** SLO by space and id, **Create** SLO, **Update** SLO, **Delete** SLO, and **Find** SLOs (paginated search using the kbapi `FindSlos` operation). Helpers SHALL apply space-aware path editing consistent with other `kibanaoapi` modules and SHALL map HTTP status codes to Terraform diagnostics in line with existing patterns (including treating get-by-id not found as absence where the resource layer expects it).

#### Scenario: Find helper is available for search operations

- **WHEN** code requests a paginated SLO search within a space via the new helper
- **THEN** the helper SHALL call the kbapi find-SLOs operation with `SpaceAwarePathRequestEditor` for that space and return typed results or diagnostics on failure

### Requirement: Version gates and group_by wire format unchanged (REQ-034)

After migration, the resource SHALL continue to satisfy existing compatibility and mapping requirements **without weakening minimum stack versions or error messages**: REQ-014 (`group_by` when non-empty), REQ-015 (multiple `group_by` elements), REQ-016 (`settings.prevent_initial_backfill` when set to a known value), REQ-017 (non-empty `data_view_id` on indicators), REQ-023 (`group_by` JSON string vs array encoding by stack version), and REQ-007 (version must be obtainable before create/update). Version evaluation SHALL use the same effective scoped Kibana client and version source as today.

#### Scenario: Multi group_by still blocked below 8.14

- **WHEN** the resolved stack version is below 8.14.0 and the user configures more than one `group_by` element
- **THEN** the provider SHALL return an unsupported-version error diagnostic and SHALL NOT successfully persist an SLO that violates REQ-015

#### Scenario: prevent_initial_backfill still gated below 8.15

- **WHEN** the resolved stack version is below 8.15.0 and `settings.prevent_initial_backfill` is set to a known value
- **THEN** the provider SHALL return an unsupported-version error diagnostic consistent with REQ-016

#### Scenario: data_view_id still gated below 8.15

- **WHEN** the resolved stack version is below 8.15.0 and any indicator has a non-empty `data_view_id`
- **THEN** the provider SHALL return an unsupported-version error diagnostic consistent with REQ-017

#### Scenario: group_by wire encoding by version

- **WHEN** the stack version is in [8.10.0, 8.14.0) and a single-element `group_by` is sent on create or update
- **THEN** the JSON body SHALL encode `group_by` as a single string as required by REQ-023

- **WHEN** the stack version is at least 8.14.0 and multiple `group_by` elements are sent
- **THEN** the JSON body SHALL encode `group_by` as a JSON array of strings as required by REQ-023

### Requirement: Mapping — `metric_custom_indicator` doc_count aggregation (REQ-035)
When a `metric_custom_indicator` metric entry uses `aggregation = "doc_count"`, the `field` attribute SHALL be optional and the provider SHALL NOT send `field` to the Kibana API. For all other supported `metric_custom_indicator` aggregation types, `field` SHALL be required. The schema SHALL declare `field` as optional for `metric_custom_indicator.{good,total}.metrics`, SHALL validate `aggregation` as `sum` or `doc_count`, and SHALL validate metric `name` values against the generated union contract.

On write, when `aggregation = "doc_count"` the provider SHALL serialise the metric using the no-field API variant. For all other supported aggregations the provider SHALL use the field-bearing API variant. After a successful read-back, when the API returns a `doc_count` metric the provider SHALL store `field = null` in state.

#### Scenario: Doc count omits field
- **WHEN** a `metric_custom_indicator` good or total metric has `aggregation = "doc_count"` and `field` is not set
- **THEN** the provider SHALL serialize the no-field API variant and SHALL accept the configuration

#### Scenario: Doc count round-trips with null field
- **WHEN** the Kibana API returns a `metric_custom_indicator` metric with `aggregation = "doc_count"`
- **THEN** the provider SHALL store `field = null` in state for that metric

#### Scenario: Non-doc_count requires field
- **WHEN** a `metric_custom_indicator` metric has `aggregation != "doc_count"` and a non-null `field`
- **THEN** the provider SHALL serialize the field-bearing API variant for that metric

### Requirement: Mapping — `kql_custom_indicator` string and object-form KQL inputs (REQ-036)
The `kql_custom_indicator` block SHALL support both the existing string form and an additive object form for `filter`, `good`, and `total`. The object-form attributes SHALL use the names `filter_kql`, `good_kql`, and `total_kql`, and each SHALL model the Kibana KQL object variant with `kql_query` and `filters`. For each logical field, the provider SHALL allow exactly one representation to be configured: either the existing string attribute or the new `_kql` attribute.

On write, when a string form is configured, the provider SHALL serialize the string arm of the generated kbapi union. When a `_kql` object form is configured, the provider SHALL serialize the object arm of the generated kbapi union, always including both `kqlQuery` and `filters`. A configured `kql_query` SHALL NOT be an empty string; validation SHALL reject it, because an empty `kqlQuery` is read back as null. On read, the provider SHALL round-trip object-form responses without discarding `filters`.

Mutual exclusivity SHALL apply to practitioner-configured values. The `_kql` attributes SHALL support computed state so the provider can retain a richer object-form API response when it cannot be represented losslessly by the legacy string attribute alone.

#### Scenario: String-form KQL input remains supported
- **WHEN** `kql_custom_indicator.good` is configured as a string and `good_kql` is unset
- **THEN** the provider SHALL serialize the string arm of the Kibana KQL union for `good`

#### Scenario: Object-form KQL input is serialized
- **WHEN** `kql_custom_indicator.good_kql` is configured with `kql_query` and one or more `filters`
- **THEN** the provider SHALL serialize the object arm of the Kibana KQL union for `good`

#### Scenario: Multiple representations are rejected
- **WHEN** both `kql_custom_indicator.total` and `kql_custom_indicator.total_kql` are configured
- **THEN** the provider SHALL return a plan-time validation error for conflicting representations of the same logical field

#### Scenario: Object-form response preserves filters
- **WHEN** the Kibana API returns object-form `filter`, `good`, or `total` values containing `filters`
- **THEN** the provider SHALL preserve that object-form information in state rather than degrading it to the string-only representation

#### Scenario: Richer response upgrades state representation
- **WHEN** configuration uses the legacy string form for a KQL field and the API response includes an object-form value with `filters`
- **THEN** the provider SHALL retain the `_kql` state representation for that field and SHALL treat the legacy string attribute as unset in state for that field

#### Scenario: Configured representation is preserved when lossless
- **WHEN** configuration uses the legacy string form for a KQL field and the API response is representable losslessly as the same string form
- **THEN** the provider SHALL keep the string representation in state for that field and SHALL leave the corresponding `_kql` attribute unset

### Requirement: Validation — indicator-specific conditional fields (REQ-037)
The provider SHALL validate indicator-specific required and forbidden fields at plan time where the Terraform Plugin Framework can express the rule. This SHALL include nested indicator blocks that are currently only rejected during model conversion and conditional field rules driven by sibling `aggregation` values.

At minimum, plan-time validation SHALL cover:
- `metric_custom_indicator.good` and `metric_custom_indicator.total`
- `histogram_custom_indicator.good` and `histogram_custom_indicator.total`
- `timeslice_metric_indicator.metric`
- `metric_custom_indicator.{good,total}.metrics[].field` required unless `aggregation = "doc_count"`
- `metric_custom_indicator.{good,total}.metrics[].field` forbidden when `aggregation = "doc_count"`
- `timeslice_metric_indicator.metric.metrics[].field` required for aggregations that require a field
- `timeslice_metric_indicator.metric.metrics[].field` forbidden when `aggregation = "doc_count"`
- `timeslice_metric_indicator.metric.metrics[].percentile` required when `aggregation = "percentile"` and forbidden otherwise

#### Scenario: Missing metric field for non-doc_count is rejected
- **WHEN** a `metric_custom_indicator` metric entry has `aggregation = "sum"` and `field` is unset
- **THEN** the provider SHALL return a plan-time validation error

#### Scenario: Field on doc_count metric is rejected
- **WHEN** a `timeslice_metric_indicator.metric.metrics` entry has `aggregation = "doc_count"` and `field` is set
- **THEN** the provider SHALL return a plan-time validation error

#### Scenario: Missing percentile is rejected
- **WHEN** a `timeslice_metric_indicator.metric.metrics` entry has `aggregation = "percentile"` and `percentile` is unset
- **THEN** the provider SHALL return a plan-time validation error

### Requirement: Validation — simple schema constraints aligned with the API (REQ-038)
The provider SHALL validate simple SLO schema constraints at plan time to match the current generated SLO API contract and generated union types. The resource SHALL:
- restrict `slo_id` to 8 through 48 characters and `[a-zA-Z0-9_-]+`
- restrict `metric_custom_indicator.{good,total}.metrics[].aggregation` to `sum` or `doc_count`
- restrict metric `name` fields that map to the generated metric unions to `^[A-Z]$`
- restrict `time_window.type` to `rolling` or `calendarAligned`

When `RequiredIfDependentPathExpressionOneOf` or `RequiredIfDependentPathOneOf` is evaluating whether a field is required, if the attribute being validated is unknown at config-validation time (that is, `val.IsUnknown()` is true), the validator SHALL return without error and defer the required-field check to apply time. This behavior applies to:
- `metric_custom_indicator.good.metrics.field`
- `metric_custom_indicator.total.metrics.field`
- `histogram_custom_indicator.good.from`
- `histogram_custom_indicator.good.to`
- `histogram_custom_indicator.total.from`
- `histogram_custom_indicator.total.to`

#### Scenario: Unknown field in for_each resource does not raise a false-positive error
- **GIVEN** an `elasticstack_kibana_slo` resource configured with `for_each`
- **AND** `metric_custom_indicator.good.metrics.field` or `metric_custom_indicator.total.metrics.field` is set via `each.value.*` interpolation
- **AND** Terraform marks the field value as unknown during `ValidateResourceConfig`
- **WHEN** `RequiredIfDependentPathExpressionOneOf` runs
- **THEN** the provider SHALL NOT emit an `Attribute ... must be set` diagnostic
- **AND** validation SHALL be deferred to apply time

#### Scenario: Known null field still raises the required-field error
- **GIVEN** `metric_custom_indicator.good.metrics.field` is null or an empty string, not unknown
- **AND** the sibling `aggregation` matches a value that makes `field` required
- **WHEN** `RequiredIfDependentPathExpressionOneOf` runs
- **THEN** the provider SHALL emit an `Attribute ... must be set` diagnostic

#### Scenario: Oversized slo_id is rejected
- **WHEN** `slo_id` is set to a value longer than 48 characters
- **THEN** the provider SHALL return a plan-time validation error

#### Scenario: 48-character slo_id is accepted
- **WHEN** `slo_id` is set to a value that is exactly 48 characters long and matches `[a-zA-Z0-9_-]+`
- **THEN** the provider SHALL accept the configuration without a plan-time validation error

#### Scenario: Invalid custom metric aggregation is rejected
- **WHEN** a `metric_custom_indicator` metric entry uses `aggregation = "avg"`
- **THEN** the provider SHALL return a plan-time validation error

#### Scenario: Invalid metric name is rejected
- **WHEN** a metric entry uses `name = "AA"`
- **THEN** the provider SHALL return a plan-time validation error

#### Scenario: Invalid time window type is rejected
- **WHEN** `time_window.type` is set to a value other than `rolling` or `calendarAligned`
- **THEN** the provider SHALL return a plan-time validation error

### Requirement: Mapping — `artifacts` field (REQ-039)
The resource SHALL expose the SLO `artifacts` field using the shape currently modeled by the filtered Kibana spec. The provider SHALL support `artifacts.dashboards[].id` on create and update, and SHALL round-trip the same structure from read responses.

#### Scenario: Artifacts are sent on create
- **WHEN** the configuration includes `artifacts` with dashboard references
- **THEN** the create request SHALL include those dashboard references in the SLO `artifacts` payload

#### Scenario: Artifacts are updated from read
- **WHEN** the Kibana API returns dashboard references under `artifacts`
- **THEN** the provider SHALL populate the Terraform `artifacts` state with those references

### Requirement: Management — `enabled` state (REQ-040)
The resource SHALL expose SLO enabled state as a managed Terraform attribute. Because the generated update request model does not include `enabled`, the provider SHALL manage write reconciliation through the dedicated Kibana enable and disable SLO APIs rather than by extending the update request body.

If `enabled` is omitted from configuration, the provider SHALL preserve server behavior rather than forcing a value. In that case, it SHALL read the returned enabled state into Terraform state and SHALL NOT call the enable or disable APIs solely to normalize the value.

#### Scenario: Disabled SLO is disabled after create
- **WHEN** configuration sets `enabled = false` and the created SLO is initially enabled
- **THEN** the provider SHALL call the Kibana disable SLO API before the final read-back

#### Scenario: Enabled SLO is re-enabled on update
- **WHEN** configuration sets `enabled = true` for an existing disabled SLO
- **THEN** the provider SHALL call the Kibana enable SLO API and SHALL read the SLO again before writing final state

#### Scenario: Enabled unset preserves server behavior
- **WHEN** `enabled` is omitted from configuration
- **THEN** the provider SHALL record the server-returned enabled value in state and SHALL NOT issue enable or disable API calls only to force a default

### Requirement: Documentation — ES Query DSL filter example in `kql_custom_indicator` (REQ-041)

The provider documentation and examples for `elasticstack_kibana_slo` SHALL include a worked example demonstrating how to use an ES Query DSL `regexp` query as the value of `filter_kql.filters[*].query` within a `kql_custom_indicator` block. The example SHALL use the `jsonencode({...})` helper so practitioners can construct the required JSON string inline.

The schema attribute description for `query` inside the `filters` list (used by `filter_kql`, `good_kql`, and `total_kql`) SHALL explicitly state that the field accepts an ES Query DSL JSON object (including `regexp`, `wildcard`, `prefix`, `range`, and `bool` combinators; support is subject to the Kibana SLO API / stack version) and SHALL reference the `jsonencode({...})` usage pattern.

#### Scenario: Regexp filter example is present in docs

- GIVEN the `docs/resources/kibana_slo.md` documentation page
- WHEN a user looks for guidance on using regexp or advanced ES Query DSL filters in an SLO
- THEN the documentation SHALL include an HCL example with `filter_kql.filters` and a `jsonencode({regexp: {...}})` query value

#### Scenario: ES Query DSL schema description is present on the `query` attribute

- GIVEN the Terraform schema for `kql_custom_indicator` in the resource documentation
- WHEN a user reads the attribute description for `query` inside `filter_kql.filters`, `good_kql.filters`, or `total_kql.filters`
- THEN the description SHALL state that the field accepts any ES Query DSL JSON object and SHALL reference the `jsonencode({...})` pattern

#### Scenario: Example uses the reporter's regexp pattern

- GIVEN the reporter's use case from issue #1049 — filtering `httpRequest.referer` with a `regexp` matching PR-environment CDN URLs
- WHEN the documentation example is rendered
- THEN the `regexp` query block SHALL include `case_insensitive`, `flags`, and `value` keys, matching the shape from the issue

## Traceability (implementation index)

| Area | Primary files |
|------|---------------|
| Schema | `internal/kibana/slo/schema.go` |
| Metadata / Configure / Import / Config validators | `internal/kibana/slo/resource.go` |
| Create | `internal/kibana/slo/create.go` |
| Read | `internal/kibana/slo/read.go` |
| Update | `internal/kibana/slo/update.go` |
| Delete | `internal/kibana/slo/delete.go` |
| Model mapping (tfModel ↔ API), indicator mapping | `internal/kibana/slo/models.go` |
| Indicator models | `internal/kibana/slo/models_*_indicator.go` |
| Version constants | `internal/kibana/slo/constants.go` |
| group_by custom type | `internal/kibana/slo/group_by_type.go` |
| State upgrade | `internal/kibana/slo/state_upgrade.go` |
| HTTP client (create/read/update/delete, group_by wire format) | `internal/clients/kibana/slo.go` |
| Composite id parsing | `internal/clients/api_client.go` (`CompositeID`, `CompositeIDFromStrFw`) |
