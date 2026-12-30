## 1. Update request

- [x] 1.1 Add `MinVersionPartialServiceSettingsUpdate` (9.5.0) and the version of the in-cluster change (9.2.2) to `internal/elasticsearch/inference/inferenceendpoint/modify_plan.go`
- [x] 1.2 Add `changedServiceSettings` to `models.go` (top-level keys of the plan whose JSON value differs from prior state; nil when none) and make `toUpdateModel` take the prior model and use it when asked to
- [x] 1.3 In `update.go`, select the request shape by server version and service, leave `chunking_settings` out before 9.5.0, and return without calling the Update API when the request carries no `service_settings`, `task_settings` or `chunking_settings`
- [x] 1.4 When the version cannot be read, return the error and send no update, as create does
- [x] 1.5 Send the planned `access_key` and `secret_key` together when either of them changed
- [x] 1.6 Reject `service_settings` that is JSON `null` in `toAPIModel`, for create and update
- [x] 1.7 Plan a replacement when prior state has no `service_settings`
- [x] 1.8 Do not count a key that is `null` in the plan and absent from prior state as changed
- [x] 1.9 Plan a replacement, in `ModifyPlan`, for a removed `service_settings` or `task_settings` key (a `null` value counts as removed), removed `chunking_settings`, a changed or added service setting that is not updated in place, `chunking_settings` that change before 9.5.0, and a value that is not known yet where the known value could need one; record in `PostRead` when state takes `service_settings` from Elasticsearch, so that the settings it reports are not counted as removed after an import
- [x] 1.10 Report a known settings value that is not a JSON object as an error in `ModifyPlan` when the settings change, before a replacement could delete the endpoint (`service_settings` must not be JSON `null` either)
- [x] 1.11 Count `task_settings` and `chunking_settings` that are JSON `null` as no settings when planning
- [x] 1.12 Drop the import record from the planned private state when state holds other settings or the planned `service_settings` equal those in state; keep `task_settings` that are JSON `null` on read
- [x] 1.13 Read the version during planning through the connection in state while the planned `elasticsearch_connection` is not fully known

## 2. Tests

- [x] 2.1 Unit test `TestUpdateInferenceEndpoint_RequestBody` against a fake Elasticsearch: rotated secret, unchanged service settings with changed `task_settings`, key order and whitespace, nested value, added and removed keys, `chunking_settings`, nothing to send, serverless, and both cases before 9.5.0; confirm it fails before the change
- [x] 2.2 Acceptance test `TestAccResourceInferenceEndpointUpdateWithoutSettingsChange` (9.5.0 and later, fake API key): change only `timeouts.update`; confirm it fails with the 400 before the change and passes with it
- [x] 2.3 Change the `update` step of `TestAccResourceInferenceEndpoint` from `model_id`, which Elasticsearch cannot update in place, to `rate_limit`, and assert the stored value
- [x] 2.4 Run the package's acceptance tests with the fake API key against Elasticsearch 8.19.23, 9.4.2, 9.5.6 and 9.6.0 (the plan checks expect a replacement before 9.5.0 where they expect an update from it), and `terraform plan` / `apply` with the built provider against a local OpenAI-compatible server on the same four versions
- [x] 2.5 Unit tests for a failed version lookup (error, no update request), the AWS credential pair, a key that is `null` in the plan, `chunking_settings` before 9.5.0, in-cluster endpoints on both sides of 9.2.2, and settings that are not a JSON object
- [x] 2.6 Confirm with an API key that has only `manage_inference` that an update on 9.4.2 fails with a 403 before task 1.4 and succeeds with it, and on 9.5.6 with `amazonbedrock` that an update of `secret_key` alone is rejected by Elasticsearch before task 1.5
- [x] 2.7 Unit tests for `service_settings = null`: no Update API request on 9.5.0 and before it, and an error from the conversion shared with create; confirm on Elasticsearch 9.5.6 that it rejects `"service_settings": null` on create and on update
- [x] 2.8 Unit test that a rejected update returns the API error; confirm on Elasticsearch 9.5.6 that an update cannot remove a stored `task_settings` key
- [x] 2.9 Unit tests for the changes planned as a replacement (`TestSettingsRequiringReplace`), the settings updated in place per service and version (`TestUpdatesInPlace`), the request shape per service and version (`TestChangedServiceSettingsOnly`), the version read (`TestReadUpdateSupport`) and the import record (`TestPostReadInferenceEndpoint`); acceptance tests with plan checks: `TestAccResourceInferenceEndpointSettingsReplacement`, `TestAccResourceInferenceEndpointImportedSettings`, and the removal steps of the task settings and chunking settings tests
- [x] 2.10 Acceptance test `TestAccResourceInferenceEndpointUpdateReachesServiceValidation` (9.5.0 and later, no real key): the endpoint `url` points at a closed local port; rotating `api_key` and changing `task_settings` must fail at the validation call, not with settings unknown to the service, and a plan-only step after the rejected rotation must be empty; confirm it fails before the change
- [x] 2.11 Unit tests `TestValidatePlannedSettings`, JSON `null` `task_settings` and `chunking_settings` in `TestSettingsRequiringReplace`, `TestImportRecord`, `TestFromAPIModel_TaskSettingsJSONNull` and `TestPlanningConnection`

## 3. Documentation and validation

- [x] 3.1 Leave the resource and attribute descriptions as they are: the plan shows the replacement
- [x] 3.2 Run `make check-openspec`, the unit tests and golangci-lint
