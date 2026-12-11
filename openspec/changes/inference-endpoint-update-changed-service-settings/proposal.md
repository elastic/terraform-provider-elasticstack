## Why

`elasticstack_elasticsearch_inference_endpoint` sends the complete planned `service_settings` object to the Inference Update API on every update. From Elasticsearch 9.5.0 that API rejects a request carrying service settings it cannot update in place, such as `model_id` or `url`. Those settings are required when the endpoint is created, so they are always present, and every in-place update fails (elastic/terraform-provider-elasticstack#5546):

```
Error: Unable to update inference endpoint
status: 400, failed: [status_exception], reason: Configuration contains
settings [{model_id=gpt-4o}] unknown to the [openai] service
```

This affects rotating an API key, changing `task_settings` or `chunking_settings`, and changing only `timeouts`. Users cannot work around it from configuration, other than by replacing the endpoint on every change.

The acceptance tests do not catch it. Elasticsearch validates an update against the inference service, so every update step is skipped when the tests run with the fake API key, which is how CI runs them.

## What Changes

- **Send only what changed.** On Elasticsearch 9.5.0 and later, and on serverless, the `service_settings` of the update request contains only the top-level keys whose planned value differs from prior state. When none differ, `service_settings` is omitted.
- **Send nothing when there is nothing to send.** When the update request would carry no `service_settings`, `task_settings` or `chunking_settings`, the resource does not call the Update API, which rejects an empty request.
- **Keep the complete object before 9.5.0 where it works.** Those versions require the service's credentials whenever `service_settings` is present, so they keep receiving the complete object. Two requests that could not succeed change: `chunking_settings` is left out before 9.5.0, where the Update API rejects it, and an in-cluster endpoint gets the changed service settings alone from 9.2.2, where the API rejects the `num_threads` of the complete object.
- **Read the version, as create does.** Reading the Elasticsearch version needs the `monitor` cluster privilege, which create already needs. When it cannot be read, the update fails with that error.
- **Treat `null` like an absent key.** Elasticsearch ignores a `null` in an update, so a key whose planned value is `null` is not sent, and setting a stored key to `null` is planned like removing it.
- **Plan a replacement for what the Update API cannot change.** The Update API merges an update into the stored settings, so it cannot remove a key, and it updates only some service settings. A removed `service_settings` or `task_settings` key, removed `chunking_settings`, a changed or added service setting that is not updated in place, and `chunking_settings` that change before 9.5.0 are planned as a replacement of the resource. Updated in place are the credentials on every version, `rate_limit` from 9.5.0 for the services verified to update it, `num_allocations` of the in-cluster services, and their `adaptive_allocations` from 9.2.2. A value that is not known during planning is planned as a replacement where the known value could need one. After an import, the settings Elasticsearch reports and the configuration does not list are not treated as removed.
- **Send AWS credentials as a pair.** Elasticsearch accepts `access_key` and `secret_key` only together, so both are sent when either changed.
- **Reject `service_settings` that is JSON `null`.** It decodes without an error and has no changed key, so an update would send nothing and report success. The provider now rejects it on create and update, as Elasticsearch does.
- **Leave the documentation as it is.** The plan shows a replacement where one is needed, so the resource and attribute descriptions are unchanged.

No schema change, and no change of the state's attributes; a read that takes `service_settings` from Elasticsearch adds a private-state record. On Elasticsearch before 9.5.0 the update request is what it was for every `service_settings` that is a JSON object, except for the two cases above. An update now needs the `monitor` cluster privilege, which create already needs, and so does planning a change of the three settings attributes; before this change, a credential without it could update an endpoint before 9.5.0. `service_settings = jsonencode(null)`, which Elasticsearch rejected on create and on update, is now rejected by the provider before a request is sent, on every version. A change that was planned as an update and then ignored or rejected by Elasticsearch, or that left the removed setting on the endpoint, is now planned as a replacement.

Out of scope:

- A list of every service setting Elasticsearch updates in place. A setting that is not on the verified list is planned as a replacement, also when Elasticsearch could update it.
- Keeping an update in place when its value is not known during planning. Such a change is planned as a replacement where the known value could need one.
- Updating an in-cluster endpoint that has `adaptive_allocations` and no `num_allocations` before 9.2.2, where Elasticsearch needs `num_allocations` in every update.

## Capabilities

### New Capabilities

_None — this changes the update behaviour of an existing resource._

### Modified Capabilities

- `elasticsearch-inference-endpoint`: the update request carries only the changed service settings on Elasticsearch 9.5.0 and later, no Update API request is sent when there is nothing to update, and a change of the endpoint's settings that the Update API cannot apply is planned as a replacement.

## Impact

- `internal/elasticsearch/inference/inferenceendpoint/`: `update.go` selects the request shape by server version, returns the error when the version cannot be read and skips an empty update; `models.go` builds the changed-keys `service_settings`, ignores a planned `null` for a key prior state lacks, and rejects `service_settings` that is JSON `null`; `modify_plan.go` holds the settings that are updated in place, the `ModifyPlan` that plans a replacement for the others and the `PostRead` that records imported settings; `resource.go` wires both.
- Tests: unit tests that assert the Update API request body against a fake Elasticsearch for each case and server version, including a failed version lookup; unit tests for the changes that are planned as a replacement, per service and version; acceptance tests with plan checks for a rotated credential, a changed `rate_limit` and `model_id`, removed `service_settings` and `task_settings` keys, changed and removed `chunking_settings`, and an imported endpoint, all without a real API key; an acceptance test for an update that changes no settings; an acceptance test that rotates the API key and changes `task_settings` of an endpoint whose `url` points at a closed local port.
