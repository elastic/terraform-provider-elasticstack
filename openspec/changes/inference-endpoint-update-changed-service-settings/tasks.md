## 1. Update request

- [x] 1.1 Add `MinVersionPartialServiceSettingsUpdate` (9.5.0) to `internal/elasticsearch/inference/inferenceendpoint/schema.go`
- [x] 1.2 Add `changedServiceSettings` to `models.go` (top-level keys of the plan whose JSON value differs from prior state; nil when none) and make `toUpdateModel` take the prior model and use it when asked to
- [x] 1.3 In `update.go`, select the request shape with `EnforceMinVersion` and return without calling the Update API when the request carries no `service_settings`, `task_settings` or `chunking_settings`
- [x] 1.4 When the version cannot be read, return the error and send no update, as create does (an earlier fallback to the complete `service_settings` with a warning naming the `monitor` privilege was removed in review)
- [x] 1.5 Send the planned `access_key` and `secret_key` together when either of them changed
- [x] 1.6 Reject `service_settings` that is JSON `null` in `toAPIModel`, for create and update
- [x] 1.7 On 9.5.0 and later, fail an update whose prior `service_settings` is null or unknown, with an error that says to refresh the state or replace the resource
- [x] 1.8 Do not count a key that is `null` in the plan and absent from prior state as changed
- [x] 1.9 After a successful update, warn about `service_settings` and `task_settings` keys and `chunking_settings` that prior state holds and the plan dropped

## 2. Tests

- [x] 2.1 Unit test `TestUpdateInferenceEndpoint_RequestBody` against a fake Elasticsearch: rotated secret, unchanged service settings with changed `task_settings`, key order and whitespace, nested value, added and removed keys, `chunking_settings`, nothing to send, unknown prior value, serverless, and both cases before 9.5.0; confirm it fails before the change
- [x] 2.2 Acceptance test `TestAccResourceInferenceEndpointUpdateWithoutSettingsChange` (9.5.0 and later, fake API key): change only `timeouts.update`; confirm it fails with the 400 before the change and passes with it
- [x] 2.3 Change the `update` step of `TestAccResourceInferenceEndpoint` from `model_id`, which Elasticsearch cannot update in place, to `rate_limit`, and assert the stored value on 9.5.0 and later
- [x] 2.4 Run the package's acceptance tests against Elasticsearch 9.5.6 with the fake API key, and the update steps against a local OpenAI-compatible mock on 9.5.6 and 9.4.2
- [x] 2.5 Unit tests for a failed version lookup (error, no update request), the AWS credential pair, null and unknown prior `service_settings` (error on 9.5.0, complete object before it), a key that is `null` in the plan and absent from prior, and settings that are not a JSON object
- [x] 2.6 Confirm with an API key that has only `manage_inference` that an update on 9.4.2 fails with a 403 before task 1.4 and succeeds with it, and on 9.5.6 with `amazonbedrock` that an update of `secret_key` alone is rejected by Elasticsearch before task 1.5
- [x] 2.7 Unit tests for `service_settings = null`: no Update API request on 9.5.0 and before it, and an error from the conversion shared with create; confirm on Elasticsearch 9.5.6 that it rejects `"service_settings": null` on create and on update
- [x] 2.8 Unit tests that a removed `task_settings` sends no request and that a rejected update returns the API error; confirm on Elasticsearch 9.5.6 that an update cannot remove a stored `task_settings` key
- [x] 2.9 Unit tests for the removed-settings warning: removed `service_settings` and `task_settings` keys, removed `task_settings` and `chunking_settings` (also `chunking_settings` held as `{}`), before 9.5.0, no warning for null prior values, keys removed from `chunking_settings`, nothing removed, and a rejected update
- [x] 2.10 Acceptance test `TestAccResourceInferenceEndpointUpdateReachesServiceValidation` (9.5.0 and later, no real key): the endpoint `url` points at a closed local port; rotating `api_key` and changing `task_settings` must fail at the validation call, not with settings unknown to the service, and a plan-only step after the rejected rotation must be empty; confirm it fails before the change

## 3. Documentation and validation

- [x] 3.1 Describe in-place updates and key removal on the `service_settings` attribute, and removal on `task_settings` and `chunking_settings`, and regenerate docs with `make docs-generate`
- [x] 3.2 Run `make check-openspec`, the unit tests and golangci-lint
