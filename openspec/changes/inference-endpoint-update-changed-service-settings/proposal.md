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
- **Keep the request unchanged before 9.5.0.** Those versions require the service's secret whenever `service_settings` is present, so they keep receiving the complete object.
- **Read the version, as create does.** Reading the Elasticsearch version needs the `monitor` cluster privilege, which create already needs. When it cannot be read, the update fails with that error. On 9.5.0 and later, an update without prior `service_settings` to compare with fails with an error that says to refresh the state or replace the resource.
- **Treat `null` like an absent key.** A key that is `null` in the plan and absent from prior state is not sent.
- **Warn about removed settings.** The Update API cannot remove settings. When the configuration drops a `service_settings` or `task_settings` key that prior state holds, or `chunking_settings`, the apply succeeds with a warning that the endpoint keeps them.
- **Send AWS credentials as a pair.** Elasticsearch accepts `access_key` and `secret_key` only together, so both are sent when either changed.
- **Reject `service_settings` that is JSON `null`.** It decodes without an error and has no changed key, so an update would send nothing and report success. The provider now rejects it on create and update, as Elasticsearch does.
- **Document** on `service_settings` that which settings Elasticsearch updates in place depends on the service and the version, on `service_settings`, `task_settings` and `chunking_settings` that a removal does not change the endpoint and is reported with a warning, and on the resource that reading the version needs the `monitor` cluster privilege.

Not breaking: no schema change and no state change. On Elasticsearch before 9.5.0 the request is byte-for-byte what it was for every `service_settings` that is a JSON object. An update now needs the `monitor` cluster privilege, which create already needs; before this change, a credential without it could update an endpoint before 9.5.0. `service_settings = jsonencode(null)`, which Elasticsearch rejected on create and on update, is now rejected by the provider before a request is sent, on every version. On 9.5.0 and later an update that failed now succeeds, or fails with an error that names only the setting Elasticsearch cannot update.

Out of scope:

- Planning a replacement when a setting that Elasticsearch cannot update in place changes. Which settings those are depends on the service and the Elasticsearch version. Elasticsearch 9.5.0 and later reject such a change with an error; earlier versions ignore it, as before.
- Removing a key from `service_settings` or `task_settings` in place. The Update API merges the request into the stored settings and cannot remove a key; the resource warns about it instead.
- Updating an endpoint that configures `chunking_settings` on Elasticsearch before 9.5.0. Those versions reject every update that carries `chunking_settings`, and the resource sends it whenever it is configured, as before.

## Capabilities

### New Capabilities

_None — this changes the update behaviour of an existing resource._

### Modified Capabilities

- `elasticsearch-inference-endpoint`: the update request carries only the changed service settings on Elasticsearch 9.5.0 and later, and no Update API request is sent when there is nothing to update.

## Impact

- `internal/elasticsearch/inference/inferenceendpoint/`: `update.go` selects the request shape by server version, returns the error when the version cannot be read, skips an empty update and warns about removed settings; `models.go` builds the changed-keys `service_settings`, ignores a planned `null` for a key prior state lacks, fails without prior `service_settings` on 9.5.0 and later, and rejects `service_settings` that is JSON `null`; `schema.go` adds the version constant and the attribute descriptions.
- Tests: unit tests that assert the Update API request body against a fake Elasticsearch for each case and server version, including a failed version lookup and removed settings; an acceptance test for an update that changes no settings, which runs with the fake API key; an acceptance test that rotates the API key and changes `task_settings` of an endpoint whose `url` points at a closed local port, which also needs no real key; the existing update step now changes a setting Elasticsearch can update in place and asserts the stored value.
- Docs: `docs/resources/elasticsearch_inference_endpoint.md` regenerated via `make docs-generate`.
