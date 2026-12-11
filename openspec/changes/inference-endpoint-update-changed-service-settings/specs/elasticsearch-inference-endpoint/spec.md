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

On create and update, the resource SHALL parse `service_settings`, `task_settings`, and `chunking_settings` from Terraform JSON strings into API request objects. If any configured value is not valid JSON, or is a JSON array, string, number or boolean, the resource SHALL return an error diagnostic and SHALL NOT call the Inference Put API or the Inference Update API. A `service_settings` value that is JSON `null` SHALL be rejected in the same way. JSON `null` in `task_settings` or `chunking_settings` is not rejected by the resource. The create request SHALL include `service`, and MAY include `task_type`, `service_settings`, `task_settings`, and `chunking_settings`. The update request SHALL omit immutable `service` from the request body, SHALL carry `service_settings` as defined in REQ-024 and REQ-027, and MAY include `task_settings` and `chunking_settings`.

#### Scenario: Invalid service settings JSON

- GIVEN `service_settings` contains invalid JSON
- WHEN create or update runs
- THEN the provider SHALL return an error diagnostic before calling the Inference Put API or the Inference Update API

#### Scenario: Settings that are not a JSON object

- GIVEN `service_settings = []`
- WHEN update runs
- THEN the provider SHALL return an error diagnostic
- AND it SHALL NOT call the Inference Update API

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

On serverless Elasticsearch, or on version `9.5.0` or later, the `service_settings` of the update request SHALL contain only the top-level keys whose planned JSON value differs from prior state, plus the keys REQ-027 adds. A key absent from prior state counts as changed unless its planned value is null. A key only in prior state SHALL NOT be sent. When no key differs, the request SHALL omit `service_settings`. On other versions it SHALL contain the complete planned `service_settings`.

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

#### Scenario: Removed key is not sent

- **GIVEN** Elasticsearch `9.5.0` and prior state `service_settings` containing `organization_id`
- **WHEN** an update plans `service_settings` without `organization_id` and with a new key `max_input_tokens = 512`
- **THEN** the update request SHALL contain `service_settings = {"max_input_tokens": 512}`

#### Scenario: Serverless

- **GIVEN** a serverless Elasticsearch that reports version `8.11.0` and an update that changes only `api_key`
- **WHEN** the update request body is built
- **THEN** the `service_settings` of the request SHALL contain only `api_key`

#### Scenario: Before 9.5.0

- **GIVEN** Elasticsearch `9.4.9` that is not serverless and an update that changes only `api_key`
- **WHEN** the update request body is built
- **THEN** the request body SHALL contain the complete planned `service_settings`

#### Scenario: Key that is null in the plan and absent from prior state

- **GIVEN** Elasticsearch `9.5.0` and prior state `service_settings` without `organization_id`
- **WHEN** an update plans `organization_id = null` and changes `api_key`
- **THEN** the update request SHALL contain `service_settings = {"api_key": ...}` without `organization_id`

#### Scenario: Prior service settings are null or unknown

- **GIVEN** Elasticsearch `9.5.0` and prior state whose `service_settings` is null or unknown
- **WHEN** update runs
- **THEN** the resource SHALL return an error diagnostic that says to refresh the state or replace the resource
- **AND** it SHALL NOT call the Inference Update API

#### Scenario: Prior service settings are null before 9.5.0

- **GIVEN** Elasticsearch `9.4.9` that is not serverless and prior state whose `service_settings` is null
- **WHEN** the update request body is built
- **THEN** the request body SHALL contain the complete planned `service_settings`

### Requirement: Update — no request when there is nothing to send (REQ-025)

When the update request would contain none of `service_settings`, `task_settings` and `chunking_settings`, the resource SHALL NOT call the Inference Update API. It SHALL then perform the read that follows every update, and SHALL complete the update without an error unless that read fails. Planned `task_settings` and `chunking_settings` are part of every update request, so this applies only when the plan has neither. That includes an update that removes them from the configuration: nothing is sent for the removal, the endpoint keeps them, and REQ-028 applies.

#### Scenario: Only the update timeout changes

- **GIVEN** Elasticsearch `9.5.0` and an endpoint without `task_settings` and `chunking_settings`
- **WHEN** an update changes only `timeouts.update`
- **THEN** no Inference Update API request SHALL be sent
- **AND** the resource SHALL read the endpoint and persist the refreshed state

#### Scenario: Task settings removed from the configuration

- **GIVEN** Elasticsearch `9.5.0` and prior state with `task_settings = {"user": "a"}`
- **WHEN** an update plans no `task_settings` and no `chunking_settings` and leaves `service_settings` as in prior state
- **THEN** no Inference Update API request SHALL be sent

### Requirement: Update — Elasticsearch version cannot be read (REQ-026)

The resource SHALL read the Elasticsearch version before it builds the update request, as it does on create. When the version cannot be read, for example because the credential lacks the `monitor` cluster privilege, the resource SHALL return the error and SHALL NOT call the Inference Update API.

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

### Requirement: Update — warn about removed settings (REQ-028)

The Inference Update API cannot remove settings. When an update succeeds and the plan lacks a top-level key of `service_settings` or `task_settings` that prior state holds with a non-null value, or lacks `chunking_settings` that prior state holds, the resource SHALL add one warning that names them, states that the endpoint keeps them and that replacing the resource removes them. Keys removed from a configured `chunking_settings` SHALL NOT be reported.

#### Scenario: Service settings key removed

- **GIVEN** prior state `service_settings` containing `organization_id = "org-1"`
- **WHEN** an update plans `service_settings` without `organization_id`
- **THEN** the update SHALL succeed with a warning that names `organization_id`

#### Scenario: Task settings removed

- **GIVEN** prior state with `task_settings = {"user": "a"}`
- **WHEN** an update plans no `task_settings`
- **THEN** the update SHALL succeed with a warning that names `user`

#### Scenario: Rejected update

- **GIVEN** an update that removes a `task_settings` key and that the Inference Update API rejects
- **WHEN** update runs
- **THEN** Terraform diagnostics SHALL include the API error and SHALL NOT include the warning
