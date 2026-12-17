## MODIFIED Requirements

### Requirement: Inference endpoint CRUD APIs (REQ-001–REQ-004)

The resource SHALL use the Elasticsearch Inference Put API to create inference endpoints, the Elasticsearch Inference Get API to read inference endpoints, the Elasticsearch Inference Update API to update inference endpoints, except when the update request would carry no settings (REQ-025), and the Elasticsearch Inference Delete API to delete inference endpoints. When Elasticsearch returns a non-success response for create, update, read, or delete requests, other than not found on read or delete, the resource SHALL surface the API error to Terraform diagnostics.

#### Scenario: API error on create

- GIVEN the Inference Put API returns a non-success response
- WHEN create runs
- THEN Terraform diagnostics SHALL include the API error

#### Scenario: Not found on read removes state

- GIVEN the Inference Get API returns no matching endpoint
- WHEN read runs
- THEN the resource SHALL be removed from state without an error

#### Scenario: Not found on delete is ignored

- GIVEN the Inference Delete API returns not found
- WHEN delete runs
- THEN the resource SHALL complete successfully without an error

### Requirement: JSON validation and request mapping (REQ-013–REQ-016)

On create and update, the resource SHALL parse `service_settings`, `task_settings`, and `chunking_settings` from Terraform JSON strings into API request objects. If any configured value is not valid JSON, or is a JSON array, string, number or boolean, the resource SHALL return an error diagnostic and SHALL NOT call the Inference Put API or the Inference Update API. A `service_settings` value that is JSON `null` SHALL be rejected in the same way. JSON `null` in `task_settings` or `chunking_settings` is not rejected by the resource. When an update changes one of the three attributes, planning SHALL report such a value as an error. The create request SHALL include `service`, and MAY include `task_type`, `service_settings`, `task_settings`, and `chunking_settings`. The update request SHALL omit immutable `service` from the request body, SHALL carry `service_settings` as defined in REQ-024 and REQ-027, and MAY include `task_settings` and `chunking_settings`.

#### Scenario: Invalid service settings JSON

- GIVEN `service_settings` contains invalid JSON
- WHEN create or update runs
- THEN the provider SHALL return an error diagnostic before calling the Inference Put API or the Inference Update API

#### Scenario: Settings that are not a JSON object

- GIVEN `service_settings = []`
- WHEN update runs
- THEN the provider SHALL return an error diagnostic
- AND it SHALL NOT call the Inference Update API

#### Scenario: Settings that are not a JSON object, during planning

- GIVEN an existing endpoint
- WHEN the configuration changes `model_id` and sets `task_settings = []`
- THEN the plan SHALL fail with an error diagnostic
- AND the endpoint SHALL NOT be replaced

#### Scenario: Service settings that are JSON null

- GIVEN `service_settings` is the JSON value `null`, for example `jsonencode(null)`
- WHEN create or update runs
- THEN the provider SHALL return an error diagnostic
- AND it SHALL NOT call the Inference Put API or the Inference Update API

#### Scenario: Update omits immutable service field

- GIVEN an existing endpoint is being updated
- WHEN the update request body is built
- THEN the request body SHALL omit `service`

### Requirement: Create and update behavior (REQ-017–REQ-018)

On create, the resource SHALL call the Inference Put API for the configured endpoint, set `id`, and then perform a read to refresh state. On update, the resource SHALL call the Inference Update API for the existing endpoint, unless the update request would carry no settings (REQ-025), and then perform a read to refresh state.

#### Scenario: Read-after-write after create

- GIVEN a successful create API call
- WHEN create completes
- THEN the resource SHALL perform a read and persist the refreshed state

#### Scenario: Read-after-write after update

- GIVEN a successful update API call
- WHEN update completes
- THEN the resource SHALL perform a read and persist the refreshed state

## ADDED Requirements

### Requirement: Update — service settings sent to the Update API (REQ-024)

On serverless, on `9.5.0` or later, and for the `elasticsearch` and `elser` services on `9.2.2` or later, the `service_settings` of the update request SHALL contain only the top-level keys whose planned value is not null and differs from prior state, plus the keys REQ-027 adds, and SHALL be omitted when there is none. Otherwise it SHALL contain the complete planned `service_settings`. Before `9.5.0` the request SHALL omit `chunking_settings`.

#### Scenario: Rotated secret

- **GIVEN** Elasticsearch `9.5.0` and prior state `service_settings = {"api_key": "key-1", "model_id": "gpt-4o"}`
- **WHEN** an update plans `service_settings = {"api_key": "key-2", "model_id": "gpt-4o"}`
- **THEN** the update request SHALL contain `service_settings = {"api_key": "key-2"}`

#### Scenario: Only task settings change

- **GIVEN** Elasticsearch `9.5.0` and an update that changes `task_settings` and leaves `service_settings` as in prior state
- **WHEN** the update request body is built
- **THEN** the request body SHALL contain `task_settings`
- **AND** the request body SHALL omit `service_settings`

#### Scenario: Key order and whitespace are not a change

- **GIVEN** Elasticsearch `9.5.0`, prior state `service_settings = {"model_id":"gpt-4o","api_key":"key-1"}` and planned `service_settings = { "api_key": "key-1", "model_id": "gpt-4o" }`
- **WHEN** the update request body is built
- **THEN** the request body SHALL omit `service_settings`

#### Scenario: Changed nested value

- **GIVEN** Elasticsearch `9.5.0` and prior state `service_settings` with `rate_limit = {"requests_per_minute": 500}`
- **WHEN** an update plans `rate_limit = {"requests_per_minute": 100}` and changes no other key
- **THEN** the update request SHALL contain `service_settings = {"rate_limit": {"requests_per_minute": 100}}`

#### Scenario: In-cluster endpoint from 9.2.2

- **GIVEN** Elasticsearch `9.4.9` and an `elasticsearch` endpoint whose `num_allocations` changes
- **WHEN** the update request body is built
- **THEN** the request SHALL contain `service_settings = {"num_allocations": ...}` and no `num_threads`

#### Scenario: Chunking settings before 9.5.0

- **GIVEN** Elasticsearch `9.4.9` and an endpoint with `chunking_settings` whose `api_key` changes
- **WHEN** the update request body is built
- **THEN** the request SHALL contain the complete planned `service_settings` and no `chunking_settings`

#### Scenario: Serverless

- **GIVEN** a serverless Elasticsearch that reports version `8.11.0` and an update that changes only `api_key`
- **WHEN** the update request body is built
- **THEN** the `service_settings` of the request SHALL contain only `api_key`

#### Scenario: Before 9.5.0

- **GIVEN** Elasticsearch `9.4.9` that is not serverless and an update that changes only `api_key`
- **WHEN** the update request body is built
- **THEN** the request body SHALL contain the complete planned `service_settings`

#### Scenario: Key that is null in the plan

- **GIVEN** Elasticsearch `9.5.0`
- **WHEN** an update plans `organization_id = null` and changes `api_key`
- **THEN** the update request SHALL contain `service_settings = {"api_key": ...}` without `organization_id`

### Requirement: Update — no request when there is nothing to send (REQ-025)

When the update request would contain none of `service_settings`, `task_settings` and `chunking_settings`, the resource SHALL NOT call the Inference Update API. It SHALL then perform the read that follows every update, and SHALL complete the update without an error unless that read fails. Planned `task_settings` is part of every update request, and so is `chunking_settings` from `9.5.0`.

#### Scenario: Only the update timeout changes

- **GIVEN** Elasticsearch `9.5.0` and an endpoint without `task_settings` and `chunking_settings`
- **WHEN** an update changes only `timeouts.update`
- **THEN** no Inference Update API request SHALL be sent
- **AND** the resource SHALL read the endpoint and persist the refreshed state

### Requirement: Update — Elasticsearch version cannot be read (REQ-026)

The resource SHALL read the Elasticsearch version before it builds the update request, as it does on create, and when it plans a change of `service_settings`, `task_settings` or `chunking_settings`. When the version cannot be read, for example because the credential lacks the `monitor` cluster privilege, the resource SHALL return the error, and on update SHALL NOT call the Inference Update API.

#### Scenario: Credential without the monitor privilege

- **GIVEN** a credential that may manage inference endpoints and may not read the cluster info
- **WHEN** update runs
- **THEN** Terraform diagnostics SHALL include the error of the version lookup
- **AND** the resource SHALL NOT call the Inference Update API

### Requirement: Update — settings that Elasticsearch accepts only together (REQ-027)

Elasticsearch rejects an update that carries one of `access_key` and `secret_key` without the other. When REQ-024 selects either key, the `service_settings` of the update request SHALL also contain the planned value of the other key when the plan has it. Among the requests that REQ-024 limits to the changed keys, this is the only case in which a key whose value did not change is sent. The resource SHALL NOT add a key that the plan does not have; when the service needs both keys, Elasticsearch rejects that update and the resource reports its error.

#### Scenario: The other key is not in the plan

- **GIVEN** Elasticsearch `9.5.0` and prior state `service_settings` with `access_key = "access-1"` and `secret_key = "secret-1"`
- **WHEN** an update plans `secret_key = "secret-2"` and no `access_key`
- **THEN** the `service_settings` of the update request SHALL contain `secret_key` and SHALL NOT contain `access_key`
- **AND** an error returned by the Inference Update API for that request SHALL be included in Terraform diagnostics

#### Scenario: Only the secret key changes

- **GIVEN** Elasticsearch `9.5.0` and prior state `service_settings` with `access_key = "access-1"` and `secret_key = "secret-1"`
- **WHEN** an update plans `secret_key = "secret-2"` and leaves `access_key` unchanged
- **THEN** the update request SHALL contain `service_settings = {"access_key": "access-1", "secret_key": "secret-2"}`

### Requirement: Plan — replace when the Update API cannot apply the change (REQ-028)

When planning an update, the resource SHALL require replacement of `service_settings` or `task_settings` when the plan lacks, or sets to null, a top-level key that prior state holds with a non-null value, or a key inside a `service_settings` object value, of `chunking_settings` when the plan removes it or sets it to JSON `null`, and of `service_settings` when prior state has none. A planned value that is not known yet SHALL require replacement when its known value could.

#### Scenario: Service settings key removed

- **GIVEN** prior state `service_settings` containing `rate_limit`
- **WHEN** the configuration no longer has `rate_limit`
- **THEN** the plan SHALL replace the resource, and `service_settings` SHALL be the attribute that forces it

#### Scenario: Key removed inside adaptive allocations

- **GIVEN** an `elasticsearch` endpoint whose stored `adaptive_allocations` contain `min_number_of_allocations`
- **WHEN** the configuration no longer has `min_number_of_allocations`
- **THEN** the plan SHALL replace the resource

#### Scenario: Task settings removed

- **GIVEN** prior state with `task_settings = {"user": "a"}`
- **WHEN** the configuration has no `task_settings`, or has `task_settings = {}`
- **THEN** the plan SHALL replace the resource

#### Scenario: Service settings not known during planning

- **GIVEN** `service_settings` built from a value that is known only after apply
- **WHEN** Terraform plans the update
- **THEN** the plan SHALL replace the resource

#### Scenario: Task setting changed

- **GIVEN** prior state with `task_settings = {"user": "a"}`
- **WHEN** the configuration has `task_settings = {"user": "b"}`
- **THEN** the plan SHALL update the resource in place

#### Scenario: Chunking settings removed

- **GIVEN** prior state with `chunking_settings`
- **WHEN** the configuration has no `chunking_settings`, or has `chunking_settings = jsonencode(null)`
- **THEN** the plan SHALL replace the resource

### Requirement: Plan — service settings updated in place (REQ-029)

A changed or added top-level `service_settings` key SHALL be planned as an update only when Elasticsearch updates it in place: a credential on every version; `rate_limit` from `9.5.0` for the services known to update it; `num_allocations` of the `elasticsearch` and `elser` services on every version; their `adaptive_allocations` from `9.2.2`. Any other such key SHALL require replacement. Serverless is handled as `9.5.0` or later.

#### Scenario: Rotated credential

- **GIVEN** any supported Elasticsearch version
- **WHEN** only `api_key`, `entra_id`, `client_secret`, `access_key`, `secret_key`, `service_account_json` or `secret_parameters` changes
- **THEN** the plan SHALL update the resource in place

#### Scenario: Changed rate limit

- **GIVEN** an `openai` endpoint whose `rate_limit` changes
- **WHEN** Elasticsearch is `9.5.0` or later
- **THEN** the plan SHALL update the resource in place
- **AND** on an earlier version, which ignores the change, the plan SHALL replace the resource

#### Scenario: Changed model

- **GIVEN** any supported Elasticsearch version
- **WHEN** `model_id` changes
- **THEN** the plan SHALL replace the resource

### Requirement: Plan — chunking settings before 9.5.0 (REQ-030)

Before `9.5.0` the Inference Update API rejects a request that carries `chunking_settings`. On those versions the resource SHALL require replacement when `chunking_settings` is added or its value changes. From `9.5.0` a changed `chunking_settings` object replaces the stored one and SHALL be planned as an update.

#### Scenario: Changed chunking settings

- **GIVEN** prior state with `chunking_settings`
- **WHEN** the configuration changes `max_chunk_size`
- **THEN** the plan SHALL update the resource in place on Elasticsearch `9.5.0` or later, and replace it on an earlier version

### Requirement: Plan — imported state (REQ-031)

After an import, state holds the `service_settings` that Elasticsearch reports, with the defaults it added and without credentials. While state holds those settings, a key of them that the configuration lacks SHALL NOT count as removed. A key whose configured value differs from the reported one SHALL be handled as REQ-029 says. An applied plan SHALL end this when it was made while state held other settings, or when its `service_settings` equal those in state.

#### Scenario: First plan after an import

- **GIVEN** an imported `openai` endpoint whose reported `service_settings` contain `rate_limit`
- **WHEN** the configuration has `api_key` and `model_id` only, with the endpoint's `model_id`
- **THEN** the plan SHALL update the resource in place

#### Scenario: Removal after an apply

- **GIVEN** an imported endpoint whose configuration lists exactly the reported `service_settings`
- **AND** an apply that changed only `timeouts`
- **WHEN** the configuration no longer has one of those keys
- **THEN** the plan SHALL replace the resource
