# `elasticstack_elasticsearch_watch` — Schema and Functional Requirements

Resource implementation: `internal/elasticsearch/watcher/watch/`

## Purpose

Define schema and behavior for the Elasticsearch Watcher resource: API usage, identity/import, connection, JSON mapping, read-time state synchronization, and the preserved Plugin Framework/entitycore behavior that implements those semantics. The resource manages Elasticsearch watches via the Watcher API, enabling scheduled or event-driven automated actions.

## Schema

```hcl
resource "elasticstack_elasticsearch_watch" "example" {
  id       = <computed, string> # internal identifier: <cluster_uuid>/<watch_id>
  watch_id = <required, string> # force new

  active   = <optional, bool>   # default: true
  trigger  = <required, string> # JSON object
  input    = <optional, string> # JSON object; default: {"none":{}}
  condition = <optional, string> # JSON object; default: {"always":{}}
  actions   = <optional, string> # JSON object; default: {}
  metadata  = <optional, string> # JSON object; default: {}
  transform = <optional, string> # JSON object; omitted when not set

  throttle_period_in_millis = <optional, int> # default: 5000

  elasticsearch_connection {
    endpoints                = <optional, list(string)>
    username                 = <optional, string>
    password                 = <optional, string>
    api_key                  = <optional, string>
    bearer_token             = <optional, string>
    es_client_authentication = <optional, string>
    insecure                 = <optional, bool>
    headers                  = <optional, map(string)>
    ca_file                  = <optional, string>
    ca_data                  = <optional, string>
    cert_file                = <optional, string>
    key_file                 = <optional, string>
    cert_data                = <optional, string>
    key_data                 = <optional, string>
  }
}
```

## Requirements

### Requirement: Watcher CRUD APIs (REQ-001–REQ-004)

The resource SHALL use the Elasticsearch Put Watch API to create and update watches ([docs](https://www.elastic.co/guide/en/elasticsearch/reference/current/watcher-api-put-watch.html)). The resource SHALL use the Elasticsearch Get Watch API to read a watch ([docs](https://www.elastic.co/guide/en/elasticsearch/reference/current/watcher-api-get-watch.html)). The resource SHALL use the Elasticsearch Delete Watch API to delete a watch ([docs](https://www.elastic.co/guide/en/elasticsearch/reference/current/watcher-api-delete-watch.html)). When Elasticsearch returns a non-success status for create, update, read, or delete requests (other than 404 on read), the resource SHALL surface the API error as a Terraform diagnostic.

#### Scenario: API failure on create

- GIVEN the Put Watch API returns a non-success response
- WHEN the provider handles the response
- THEN Terraform diagnostics SHALL include the error from the API

#### Scenario: API failure on delete

- GIVEN the Delete Watch API returns a non-success response
- WHEN the provider handles the response
- THEN Terraform diagnostics SHALL include the error from the API

### Requirement: Identity (REQ-005–REQ-006)

The resource SHALL expose a computed `id` attribute representing the watch in the format `<cluster_uuid>/<watch_id>`. The resource SHALL compute `id` by combining the current cluster UUID with the configured `watch_id` value only during create. During update, the resource SHALL preserve the `id` already present in prior state unchanged and SHALL NOT recompute it from the currently connected cluster's UUID.

#### Scenario: ID set on create

- GIVEN a successful Put Watch API call during create
- WHEN create completes
- THEN the `id` in state SHALL be in the format `<cluster_uuid>/<watch_id>`

#### Scenario: Id preserved after update

- GIVEN an existing watch whose stored `id` carries a cluster UUID that no longer matches the UUID of the cluster the provider is currently connected to
- WHEN a non-id attribute of the watch is changed and applied
- THEN the update SHALL succeed
- AND `id` in the resulting state SHALL be unchanged from the value in prior state

### Requirement: Import (REQ-007–REQ-008)

The resource SHALL support import by storing the provided `id` value in state when the import identifier is in the format `<cluster_uuid>/<watch_id>`. For import and all subsequent read/delete operations, the resource SHALL require the `id` to be in the format `<cluster_uuid>/<watch_id>` and SHALL return an error diagnostic when the format is invalid.

#### Scenario: Import with valid composite id

- **GIVEN** an `id` in the format `<cluster_uuid>/<watch_id>`
- **WHEN** import completes
- **THEN** the `id` SHALL be stored in state for subsequent operations

#### Scenario: Invalid id format

- **GIVEN** a stored or imported `id` that does not contain exactly one `/`
- **WHEN** read or delete runs
- **THEN** the resource SHALL return an error diagnostic with "Wrong resource ID"

### Requirement: Lifecycle (REQ-009)

Changing `watch_id` SHALL require replacement (`ForceNew`). Updates to all other attributes SHALL be applied in place using the Put Watch API.

#### Scenario: watch_id change triggers replacement

- GIVEN an existing watch resource
- WHEN `watch_id` is changed in configuration
- THEN Terraform SHALL plan a destroy-and-recreate for the resource

### Requirement: Connection (REQ-010–REQ-011)

By default, the resource SHALL use the provider-level Elasticsearch client. When `elasticsearch_connection` is configured on the resource, the resource SHALL construct and use a resource-scoped Elasticsearch client for all API calls.

#### Scenario: Resource-level connection override

- GIVEN `elasticsearch_connection` is set with custom endpoints or credentials
- WHEN create, read, update, or delete runs
- THEN all API calls SHALL use the resource-scoped client instead of the provider client

### Requirement: Create and update (REQ-012–REQ-013)

On create and update, the resource SHALL construct a watch body from Terraform config, including `trigger`, `input`, `condition`, `actions`, `metadata`, optional `transform`, and `throttle_period_in_millis`, and submit it to the Put Watch API along with the `active` flag. After a successful Put Watch call, the resource SHALL set `id` in state and perform a read to refresh state.

#### Scenario: Read-back after create

- GIVEN a successful Put Watch API call on create
- WHEN create finishes
- THEN the resource SHALL perform a GET to refresh all state attributes

### Requirement: Read (REQ-014–REQ-016)

On read, the resource SHALL parse `id` using the framework resource's composite ID format to extract the watch identifier. The resource SHALL call the Get Watch API with the extracted watch identifier. When the Get Watch API returns 404, the resource SHALL remove itself from state. When the API returns a successful response, the resource SHALL decode the JSON response and update state from the response, except that for `actions` the resource SHALL preserve prior known Terraform values of any JSON type at nested paths where the API returns the redacted string sentinel. The prior `actions` JSON SHALL be the last-applied value from Terraform state when read is a refresh, and the configured value from the Terraform plan when read runs as read-after-write after create or update.

#### Scenario: Watch not found on refresh

- GIVEN the watch no longer exists on the cluster
- WHEN read runs
- THEN the resource SHALL be removed from state without an error

#### Scenario: Redacted action secret during refresh

- GIVEN the last-applied `actions` value in Terraform state includes a concrete nested action secret at a path
- WHEN read runs and the Get Watch API returns the same path with a redacted string sentinel
- THEN the resource SHALL preserve the prior state concrete value at that path while updating the rest of state from the API response

#### Scenario: Redacted action secret after create or update read-after-write

- GIVEN the Terraform plan for the apply includes a concrete `actions` value for a nested action secret at a path
- WHEN read runs as read-after-write after a successful Put Watch and the Get Watch API returns that path with a redacted string sentinel
- THEN the resource SHALL preserve the prior plan concrete value at that path while updating the rest of state from the API response

#### Scenario: Redacted action header preserved when prior is a non-string

- **GIVEN** the prior `actions` JSON has a non-string value at a nested path (for example `headers.Authorization = {"id": "service-now-key"}` or an inline-script object `{"source": "...", "lang": "painless"}`)
- **WHEN** read runs and the Get Watch API returns the redacted string sentinel at that same path
- **THEN** the resource SHALL preserve the prior non-string value at that path while updating the rest of state from the API response

### Requirement: Delete (REQ-017)

On delete, the resource SHALL parse `id` to extract the watch identifier and call the Delete Watch API with that identifier. The resource SHALL surface any non-success API response as a diagnostic error.

#### Scenario: Successful delete

- GIVEN a watch exists in state
- WHEN delete runs
- THEN the resource SHALL call the Delete Watch API with the watch identifier from `id`

### Requirement: JSON field mapping — create/update (REQ-018–REQ-022)

On create and update, the resource SHALL unmarshal each JSON string attribute (`trigger`, `input`, `condition`, `actions`, `metadata`) into a `map[string]any` before constructing the API request body; if any unmarshal fails, the resource SHALL return a diagnostic error and SHALL NOT call the Put Watch API. When `transform` is configured, the resource SHALL include its JSON object in the Put Watch request body. When `transform` is not configured on **create**, the `transform` field SHALL be omitted from the Put Watch JSON body. When `transform` is not configured on **update**, the Put Watch JSON body SHALL include `transform` with an empty JSON object `{}` so Elasticsearch clears any existing transform (omitting the field is not sufficient on update). The `throttle_period_in_millis` value SHALL be included in the request body when non-zero. The `active` flag SHALL be passed as a query parameter to the Put Watch API.

#### Scenario: Invalid JSON in trigger

- GIVEN `trigger` is set to a non-JSON string
- WHEN create or update runs
- THEN the resource SHALL return a diagnostic error and SHALL NOT call the Put Watch API

#### Scenario: transform omitted when not set on create

- GIVEN `transform` is not configured
- WHEN create builds the request body
- THEN the `transform` field SHALL be omitted from the Put Watch JSON body

#### Scenario: transform omitted when not set on update

- GIVEN `transform` is not configured
- WHEN update builds the request body for an existing watch
- THEN the Put Watch JSON body SHALL include `transform` with an empty JSON object

### Requirement: Defaulted watch attributes (REQ-028)

When `active` is omitted from configuration, the resource SHALL behave as if `active` were `true`. When `throttle_period_in_millis` is omitted, the resource SHALL submit the default throttle period and SHALL store the refreshed value in state. When `input`, `condition`, `actions`, or `metadata` are omitted, the resource SHALL use their documented JSON defaults during create and update.

#### Scenario: active omitted from configuration

- GIVEN a watch configuration that omits `active`
- WHEN the resource is created and refreshed
- THEN the `active` attribute in state SHALL be `true`

#### Scenario: throttle period omitted from configuration

- GIVEN a watch configuration that omits `throttle_period_in_millis`
- WHEN the resource is created and refreshed
- THEN the `throttle_period_in_millis` attribute in state SHALL be `5000`

### Requirement: JSON field mapping — read/state (REQ-023–REQ-027)

On read, the resource SHALL marshal the API response fields `trigger`, `input`, `condition`, and `metadata` back into normalized JSON strings and store them in state. For `actions`, the resource SHALL marshal the API response into a normalized JSON string, but when the API response contains the redacted string sentinel at a nested path and the prior known Terraform `actions` JSON value (state on refresh, or plan on read-after-write after create or update) has a concrete value of any JSON type at the same path, the resource SHALL preserve that prior concrete value at that path in the final stored JSON. When no prior concrete value exists for a redacted `actions` path, or when the prior value at that path is itself the redacted string sentinel, the resource SHALL store the API value as returned. The same redaction-preservation behavior applies to `input`: when the API response contains the redacted string sentinel at a nested `input` path and the prior known Terraform `input` JSON value (state on refresh, or plan on read-after-write after create or update) has a concrete value of any JSON type at the same path, the resource SHALL preserve that prior concrete value at that path in the final stored `input` JSON. When no prior concrete value exists for a redacted `input` path, or when the prior value at that path is itself the redacted string sentinel, the resource SHALL store the API value as returned. When the API response includes a non-nil `transform`, the resource SHALL marshal it to a normalized JSON string and store it in state. When the API response has a nil `transform`, the resource SHALL clear `transform` from state so the Terraform state reflects the remote watch. The resource SHALL store `watch_id` and `active` (from `watch.status.state.active`) directly from the API response. The resource SHALL store `throttle_period_in_millis` from the API response. JSON fields SHALL normalize semantically equivalent JSON so formatting-only changes do not create perpetual diffs.

When the Elasticsearch API response contains an empty `metadata` field, and the prior known Terraform `metadata` value (plan on read-after-write, or state on refresh) is the JSON string `"null"`, the resource SHALL preserve `"null"` in the `metadata` state attribute. When the API response contains an empty `metadata` field and the prior known value is anything other than `"null"`, the resource SHALL store the empty-object string `"{}"` in the `metadata` state attribute. This preserves round-trip consistency for configurations that set `metadata = jsonencode(null)`.

#### Scenario: empty metadata returned by API is stored as JSON null when prior value is null

- **GIVEN** the configuration sets `metadata = jsonencode(null)` (the string `"null"`)
- **AND** Elasticsearch receives null metadata and returns an empty metadata field in the Get Watch
  response
- **WHEN** read runs after create or during a subsequent refresh
- **THEN** the `metadata` attribute in Terraform state SHALL be `"null"`
- **AND** a subsequent plan SHALL be empty (no perpetual diff)

#### Scenario: empty-object metadata returned by API is stored as JSON empty object

- **GIVEN** the configuration sets `metadata` to the empty JSON object string `"{}"` (or omits
  `metadata` so the schema default `"{}"` is used)
- **AND** Elasticsearch returns an empty `metadata` field in the Get Watch response
- **WHEN** read runs
- **THEN** the `metadata` attribute in Terraform state SHALL be `"{}"`

#### Scenario: transform removed from the remote watch

- **GIVEN** the watch previously had a `transform` stored in Terraform state
- **WHEN** read runs and the API response has no `transform` field
- **THEN** the `transform` attribute SHALL be cleared from state

#### Scenario: active synced from watch status

- **GIVEN** the watch is deactivated on the cluster
- **WHEN** read runs
- **THEN** `active` in state SHALL reflect `watch.status.state.active` from the API response

#### Scenario: redacted action secret preserved from prior state

- **GIVEN** the last-applied `actions` JSON in Terraform state includes a concrete nested secret value at a path
- **WHEN** read runs and the API response returns `::es_redacted::` for that nested action path
- **THEN** the final `actions` value in state SHALL keep the prior concrete secret for that path
- **AND** non-redacted action fields from the API response SHALL still be reflected in state

#### Scenario: imported watch with redacted action secret

- **GIVEN** Terraform has no prior concrete `actions` value in state or plan for a redacted nested path
- **WHEN** read runs and the API response returns `::es_redacted::` for that path
- **THEN** the `actions` value in state SHALL store the redacted API value for that path

#### Scenario: redacted action header preserved when prior is an object

- **GIVEN** the prior `actions` JSON has an object at a nested path (for example a stored-script reference `headers.Authorization = {"id": "service-now-key"}`)
- **WHEN** read runs and the API response returns `::es_redacted::` for that nested action path
- **THEN** the final `actions` value in state SHALL keep the prior object at that path
- **AND** non-redacted action fields from the API response SHALL still be reflected in state

#### Scenario: redacted action header preserved when prior is an inline script

- **GIVEN** the prior `actions` JSON has an inline-script object at a nested path (for example `headers.Authorization = {"source": "return 'Bearer x'", "lang": "painless"}`)
- **WHEN** read runs and the API response returns `::es_redacted::` for that nested action path
- **THEN** the final `actions` value in state SHALL keep the prior inline-script object at that path

#### Scenario: redacted action leaf preserved when prior is an array

- **GIVEN** the prior `actions` JSON has an array at a nested path
- **WHEN** read runs and the API response returns `::es_redacted::` for that nested action path
- **THEN** the final `actions` value in state SHALL keep the prior array at that path

#### Scenario: Read/state narrative covers both actions and input redaction preservation

- **GIVEN** the resource preserves prior concrete values at nested paths where the Watcher API returns `::es_redacted::`
- **WHEN** the `JSON field mapping — read/state` requirement narrative is read
- **THEN** the requirement SHALL explicitly describe redaction-preservation for both `actions` and `input`
- **AND** `input` SHALL be treated with the same precedence rules as `actions` (prior concrete value preserved when the API returns the sentinel; API value stored when no prior concrete value exists or the prior value is itself the sentinel)

### Requirement: Input redaction preservation (REQ-030)

On read, the resource SHALL preserve prior known Terraform values of any JSON type at nested `input` paths where the Watcher API returns the redacted string sentinel (`::es_redacted::`), mirroring the existing `actions` redaction-preservation behavior (REQ-014–016, REQ-023–027). The prior `input` JSON SHALL be the last-applied value from Terraform state when read is a refresh, and the configured value from the Terraform plan when read runs as read-after-write after create or update. When no prior concrete value exists for a redacted `input` path, or when the prior value at that path is itself the redacted string sentinel, the resource SHALL store the API value as returned.

The `fromAPIModel` function SHALL accept the prior `input` value and, when that prior value is known, unmarshal both the API `input` response and the prior Terraform `input` value, call `mergePreserveRedactedLeaves` on the two `map[string]any` trees, and store the merged result in state. All non-redacted `input` fields SHALL remain authoritative from the API response.

#### Scenario: Redacted HTTP input basic auth password on create read-after-write

- **GIVEN** the Terraform plan for `apply` includes a concrete sensitive `password` value at `input.http.request.auth.basic.password`
- **WHEN** the provider performs read-after-write after a successful Put Watch call and the Get Watch API returns `::es_redacted::` at `input.http.request.auth.basic.password`
- **THEN** the resource SHALL store the prior plan concrete `password` value at that path in state
- **AND** all other `input` fields from the API response SHALL be stored in state unchanged
- **AND** a subsequent `terraform plan` SHALL produce an empty diff

#### Scenario: Redacted HTTP input basic auth password on refresh

- **GIVEN** the last-applied `input` JSON in Terraform state includes a concrete sensitive `password` value at `input.http.request.auth.basic.password`
- **WHEN** read runs as a refresh and the Get Watch API returns `::es_redacted::` at that path
- **THEN** the resource SHALL preserve the prior state concrete `password` value at that path
- **AND** non-redacted `input` fields from the API response SHALL still be reflected in state

#### Scenario: No prior input value on import or first read

- **GIVEN** Terraform has no prior concrete `input` value in state or plan for a redacted nested path (e.g. after `terraform import`)
- **WHEN** read runs and the Get Watch API returns `::es_redacted::` at a nested `input` path
- **THEN** the resource SHALL store the redacted API value at that path in state

#### Scenario: Redacted input path when prior is a non-string

- **GIVEN** the prior `input` JSON has a non-string value at a nested path (e.g. an object or array)
- **WHEN** read runs and the Get Watch API returns `::es_redacted::` at that same path
- **THEN** the resource SHALL preserve the prior non-string value at that path
- **AND** non-redacted `input` fields from the API response SHALL still be reflected in state

### Requirement: SDK-to-Framework watch state compatibility (REQ-029)

After the watch resource is migrated to the Terraform Plugin Framework, the resource SHALL continue to manage state created by the last SDK-backed provider release without requiring import, recreation, or changes to the configured resource type. The migrated resource SHALL preserve the existing composite `id` format, `watch_id` semantics, and import identifier format.

#### Scenario: upgrade an SDK-managed watch

- **GIVEN** a watch created by the last SDK-backed release of the provider
- **WHEN** Terraform refreshes and plans the resource with the Plugin Framework implementation
- **THEN** the resource SHALL keep the same `id` and `watch_id` without forcing replacement

### Requirement: Semantic equality for Watcher-injected JSON defaults (REQ-031)

The `input`, `transform`, `condition`, and `actions` attributes SHALL use a custom string type that performs semantic equality by populating known Elasticsearch-injected Watcher defaults on both the prior and new value before comparing them. Elasticsearch's Get Watch response injecting those defaults into JSON the practitioner omitted SHALL NOT be treated as a change.

The custom type SHALL be `customtypes.JSONWithDefaultsType[map[string]any]` with one generic populate function shared by `transform`, `condition` and `actions`, and an input-specific populate function for `input` that applies the same defaults and additionally tracks input-type position so that the `simple` input exclusion below can be applied. `trigger` and `metadata` SHALL remain `jsontypes.Normalized`.

Default-population SHALL recurse into JSON objects **and** JSON arrays so Watcher `chain.inputs` (an array of named wrapper objects) and any deeper nesting are visited. The populate function SHALL copy maps (and slices when descending into arrays) before inserting keys; it SHALL NOT mutate the tree it was given.

Wherever a JSON object has a `search` key whose value is an object containing a `request` object, the resource SHALL populate the following defaults on that `request` object when the corresponding key is absent:

- `rest_total_hits_as_int`: default `true`
- `search_type`: default `"query_then_fetch"`
- `indices`: default `[]`

These three keys SHALL be injected only on a `request` object reached via a `search` key. They SHALL NOT be injected into an `http` input's `request` object or any other `request` object.

Wherever a JSON object has a `script` key whose value is an object, the resource SHALL populate `lang: "painless"` on that object when `lang` is absent. The resource SHALL NOT treat arbitrary objects that merely contain `source` or `id` as scripts.

Wherever a JSON object has a `logging` key whose value is an object, the resource SHALL populate `level: "info"` on that object when `level` is absent. The resource SHALL NOT treat arbitrary objects that merely contain `level` as logging actions.

Wherever a JSON object has a `webhook` key whose value is an object (a webhook action), or an `http` key whose value is an object with a `request` object (an `http` input), the resource SHALL examine the `body` of that webhook object or `request` object. When that `body` is an object containing a `source` key whose value is a string or an object (the shape Elasticsearch treats as a Mustache-templated body), the resource SHALL populate `lang: "mustache"` on that `body` object when `lang` is absent.

When that `source` is an object, the resource SHALL also populate `options.content_type: "application/json;charset=utf-8"` when `options.content_type` is absent. It SHALL create `options` as `{"content_type": "application/json;charset=utf-8"}` when `options` itself is absent, and SHALL add only `content_type` to a clone of `options` when `options` is present as an object but lacks it. A present `options` value that is not an object SHALL be left unchanged. An object `source` combined with an explicit non-default `options.content_type` is outside this requirement, because Elasticsearch stores such a source as a string.

The rule SHALL be evaluated only on the `body` that is a direct child of a `webhook` object or of an `http` input's `request`. It SHALL NOT apply when `body` is a string, when `body` has no `source` (for example it has only an `id`), or to a `search.request.body` (a Query DSL body). It SHALL NOT treat a `body` object as a request template merely because of its own shape. A `webhook` or `http.request` key occurring inside other user-supplied literal JSON outside a `simple` input payload (for example inside `script.params`) is not distinguished from a real request template.

For the `input` attribute, the resource SHALL NOT apply this rule anywhere inside the payload of a `simple` input, including to a `webhook` or `http` key nested within that payload. Here `simple` means an input *type*: the `simple` key of the input object, or of the object a `chain` input's sub-input name maps to. A key named `simple` in any other position (an action id, a `chain` sub-input name, or a field inside an `http` request) is not a `simple` input and SHALL NOT disable the rule. This exclusion SHALL NOT change how the `search.request`, `script.lang` and `logging.level` defaults above apply, including inside a `simple` payload.

Default-population SHALL only fill a key that is **absent**; a key already present (including explicit `rest_total_hits_as_int: false`, a non-default `search_type`, a non-empty `indices` array, a non-painless `lang`, a non-info logging `level`, a non-mustache body `lang`, or an explicit `options.content_type`) SHALL be left unchanged.

Default-population SHALL be used exclusively for the Plugin Framework's semantic-equality comparison (`StringSemanticEquals`), which runs after create, update, and read, and during plan. It SHALL NOT be applied as a mutation inside `fromAPIModel`. `fromAPIModel` SHALL continue to marshal the Get Watch (redaction-merged) payload into the resource model as required by REQ-023–REQ-027. When `StringSemanticEquals` reports equality, the Framework SHALL keep the prior value in Terraform state (the plan on apply, prior state on refresh), so practitioner-authored JSON is preserved. Semantic equality SHALL NOT treat the redacted sentinel `::es_redacted::` as equal to a concrete secret; redaction preservation SHALL remain the responsibility of `fromAPIModel` and SHALL run before the custom type is constructed.

On import, when Terraform has no prior plan value, the resource MAY store the API JSON including injected defaults. A subsequent plan against configuration that omits only those defaults SHALL be empty.

#### Scenario: Omitted rest_total_hits_as_int does not cause apply inconsistency

- **GIVEN** a watch `input` configured as a `search` request whose `request` object omits `rest_total_hits_as_int`
- **WHEN** the resource is created and the Get Watch response used to refresh state includes `rest_total_hits_as_int: true` injected by Elasticsearch
- **THEN** the apply SHALL succeed without a "Provider produced inconsistent result after apply" error
- **AND** a subsequent `terraform plan` SHALL show no changes
- **AND** Terraform state SHALL keep the practitioner's `input` JSON (without the injected key)

#### Scenario: Omitted search_type does not cause apply inconsistency

- **GIVEN** a watch `input` configured as a `search` request whose `request` object omits `search_type`
- **WHEN** the resource is created and the Get Watch response used to refresh state includes `search_type: "query_then_fetch"` injected by Elasticsearch
- **THEN** the apply SHALL succeed without a "Provider produced inconsistent result after apply" error
- **AND** a subsequent `terraform plan` SHALL show no changes

#### Scenario: Omitted indices does not cause apply inconsistency

- **GIVEN** a watch `input` configured as a `search` request whose `request` object omits `indices`
- **WHEN** the resource is created and the Get Watch response used to refresh state includes `indices: []` injected by Elasticsearch
- **THEN** the apply SHALL succeed without a "Provider produced inconsistent result after apply" error
- **AND** a subsequent `terraform plan` SHALL show no changes

#### Scenario: transform search request defaults

- **GIVEN** a watch `transform` configured as a `search` request whose `request` object omits `rest_total_hits_as_int`, `search_type`, and `indices`
- **WHEN** the resource is created and the Get Watch response used to refresh state includes those keys injected by Elasticsearch
- **THEN** the apply SHALL succeed without a "Provider produced inconsistent result after apply" error
- **AND** a subsequent `terraform plan` SHALL show no changes

#### Scenario: Chained search sub-inputs each default independently

- **GIVEN** a watch `input` configured as a `chain` input whose `inputs` array contains two or more named sub-inputs, each a `search` request omitting `rest_total_hits_as_int`, `search_type`, and/or `indices`
- **WHEN** the resource is created and Elasticsearch injects those defaults independently into each chained search request's `request` object
- **THEN** the apply SHALL succeed without a "Provider produced inconsistent result after apply" error
- **AND** a subsequent `terraform plan` SHALL show no changes

#### Scenario: Action-level search transform defaults

- **GIVEN** a watch `actions` JSON containing a search transform whose `request` object omits `rest_total_hits_as_int`, `search_type`, and/or `indices`
- **WHEN** the resource is created and Elasticsearch injects those defaults into that nested `request` object
- **THEN** the apply SHALL succeed without a "Provider produced inconsistent result after apply" error
- **AND** a subsequent `terraform plan` SHALL show no changes

#### Scenario: Omitted script lang does not cause apply inconsistency

- **GIVEN** a watch `condition` or `transform` configured as a `script` whose script object omits `lang`
- **WHEN** the resource is created and the Get Watch response includes `lang: "painless"` injected by Elasticsearch
- **THEN** the apply SHALL succeed without a "Provider produced inconsistent result after apply" error
- **AND** a subsequent `terraform plan` SHALL show no changes

#### Scenario: Omitted logging action level does not cause apply inconsistency

- **GIVEN** a watch `actions` JSON containing a logging action whose `logging` object omits `level`
- **WHEN** the resource is created and the Get Watch response includes `level: "info"` injected by Elasticsearch
- **THEN** the apply SHALL succeed without a "Provider produced inconsistent result after apply" error
- **AND** a subsequent `terraform plan` SHALL show no changes

#### Scenario: Explicit non-default values are preserved and still detected as real changes

- **GIVEN** a watch `input` search request that explicitly sets `rest_total_hits_as_int = false`, `search_type = "dfs_query_then_fetch"`, and a non-empty `indices` array
- **WHEN** the resource is created and read back
- **THEN** the state SHALL preserve the practitioner's explicit values unchanged
- **AND** a subsequent `terraform plan` SHALL show no changes
- **AND** if the practitioner subsequently changes any of those values in configuration, the next plan SHALL show that change

#### Scenario: HTTP input request is not given search-request defaults

- **GIVEN** a watch `input` configured as an `http` input (which has a `request` object that is not a Watcher search request)
- **WHEN** semantic equality comparison runs
- **THEN** no `rest_total_hits_as_int`, `search_type`, or `indices` defaults SHALL be injected onto that `http.request` object
- **AND** existing key-order/whitespace-insensitive comparison SHALL be unchanged for that input

#### Scenario: Import then plan with omitted defaults is empty

- **GIVEN** a watch is imported and first state stores Get Watch JSON including injected search-request defaults
- **AND** configuration omits those defaults
- **WHEN** `terraform plan` runs
- **THEN** the plan SHALL show no changes on `input` / `transform` / `condition` / `actions` for those omitted defaults

#### Scenario: Omitted webhook body lang and content_type do not cause apply inconsistency

- **GIVEN** a webhook action whose `body` is an object with an object `source` and omits `lang` and `options`
- **WHEN** the resource is created and the Get Watch response used to refresh state includes `"lang":"mustache"` and `"options":{"content_type":"application/json;charset=utf-8"}` injected by Elasticsearch on that `body`
- **THEN** the apply SHALL succeed without a "Provider produced inconsistent result after apply" error
- **AND** a subsequent `terraform plan` SHALL show no changes
- **AND** Terraform state SHALL keep the practitioner's `body` JSON (without the injected keys)

#### Scenario: HTTP input request body receives the same Mustache-template defaults

- **GIVEN** an `http` input's `request.body` is an object with an object `source` and omits `lang` and `options`
- **WHEN** the resource is created and Elasticsearch injects `lang: "mustache"` and `options.content_type: "application/json;charset=utf-8"` onto that `body`
- **THEN** the apply SHALL succeed without a "Provider produced inconsistent result after apply" error
- **AND** a subsequent `terraform plan` SHALL show no changes

#### Scenario: String body is not given Mustache-template defaults

- **GIVEN** a webhook action or `http` input request whose `body` is a string
- **WHEN** semantic equality comparison runs
- **THEN** no `lang` or `options.content_type` default SHALL be injected onto that `body`

#### Scenario: String source is given only a lang default

- **GIVEN** a webhook action or `http` input request whose `body` is an object whose `source` is a string, and which omits `lang`
- **WHEN** the resource is created and the Get Watch response used to refresh state includes `"lang":"mustache"` and no `options`
- **THEN** the apply SHALL succeed without a "Provider produced inconsistent result after apply" error
- **AND** no `options` default SHALL be injected onto that `body`

#### Scenario: Body without a source is not given Mustache-template defaults

- **GIVEN** a webhook action or `http` input request whose `body` is an object with no `source` (for example `{"id": "stored-template"}`)
- **WHEN** semantic equality comparison runs
- **THEN** no `lang` or `options.content_type` default SHALL be injected onto that `body`

#### Scenario: Explicit lang is preserved and the remaining default is still filled

- **GIVEN** a webhook action `body` with an object `source` that explicitly sets `lang` (to `"mustache"` or any other value) and omits `options`
- **WHEN** semantic equality comparison runs
- **THEN** the explicit `lang` SHALL be preserved unchanged
- **AND** `options.content_type` SHALL still be filled with its default
- **AND** if the practitioner subsequently changes `lang` in configuration, the next plan SHALL show that change

#### Scenario: Explicit options.content_type is not overwritten

- **GIVEN** a `body` with an object `source` that explicitly sets `options.content_type` (to the default or to another value)
- **WHEN** semantic equality comparison runs
- **THEN** the explicit `options.content_type` SHALL be preserved unchanged

#### Scenario: Search request body is not given Mustache-template defaults

- **GIVEN** a watch `input` or `transform` configured as a `search` request whose `request.body` is a Query DSL object
- **WHEN** semantic equality comparison runs
- **THEN** no `lang` or `options.content_type` default SHALL be injected onto that `search.request.body`, even when it contains a `source` key whose value is an object
- **AND** the existing `search.request` defaults (`rest_total_hits_as_int`, `search_type`, `indices`) SHALL continue to apply to the `request` object unaffected

#### Scenario: Literal input payload is not given Mustache-template defaults

- **GIVEN** a watch `input` configured as a `simple` input whose payload contains `{"body": {"source": {"x": 1}}}`, or `{"webhook": {"body": {"source": {"x": 1}}}}`, or `{"http": {"request": {"body": {"source": {"x": 1}}}}}`, including when that `simple` input is a sub-input of a `chain` input
- **WHEN** semantic equality comparison runs
- **THEN** no `lang` or `options.content_type` default SHALL be injected into that payload
- **AND** adding `lang` or `options` to that payload in configuration SHALL be detected as a real change

#### Scenario: Other options keys are preserved when content_type is filled

- **GIVEN** a webhook action `body` with an object `source` and an `options` object that has other keys but no `content_type`
- **WHEN** semantic equality comparison runs
- **THEN** `options.content_type` SHALL be populated on a clone of `options`
- **AND** the other `options` keys SHALL be preserved and the input value SHALL NOT be mutated

#### Scenario: Non-object source or non-object options is left unchanged

- **GIVEN** a webhook action `body` whose `source` is neither a string nor an object, or whose `options` is present but not an object
- **WHEN** semantic equality comparison runs
- **THEN** no default SHALL be injected for the unsupported part, and the practitioner's value SHALL be left unchanged

#### Scenario: Existing defaults still apply inside a simple payload

- **GIVEN** a watch `input` configured as a `simple` input whose payload contains a `script` object without `lang`
- **WHEN** semantic equality comparison runs
- **THEN** `lang: "painless"` SHALL still be populated on that `script` object

#### Scenario: A key named simple outside the input-type position does not disable the rule

- **GIVEN** a watch whose `actions` contain an action with the id `simple` holding a webhook with an object `body.source`, or a `chain` input whose sub-input is named `simple` and holds an `http` input with such a `body`
- **WHEN** the resource is created and Elasticsearch injects `lang` and `options.content_type` onto that `body`
- **THEN** the apply SHALL succeed without a "Provider produced inconsistent result after apply" error
- **AND** a subsequent `terraform plan` SHALL show no changes
