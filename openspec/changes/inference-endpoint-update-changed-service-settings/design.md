## Context

- `updateInferenceEndpoint` (`internal/elasticsearch/inference/inferenceendpoint/update.go`) builds its request with `toUpdateModel`, which is `toAPIModel`: the complete planned `service_settings`, `task_settings` and `chunking_settings`. `UpdateInferenceEndpoint` (`internal/clients/elasticsearch/inference.go`) sends them to `PUT _inference/{task_type}/{inference_id}/_update` and already omits the immutable `service`.
- Elasticsearch 9.5.0 changed the update action (`TransportUpdateInferenceModelAction`) in two ways. It rejects every service setting the service's update parser did not consume (`validateConsumedUpdateSettings`), and it no longer requires the secret in `service_settings`.
- Measured with an `openai` `completion` endpoint whose `url` points at a local OpenAI-compatible mock:

  | `_update` request body | 9.4.2 | 9.5.6 |
  |---|---|---|
  | all of `service_settings`, `api_key` changed | 200 | 400, settings unknown to the service |
  | only `api_key` | 200 | 200 |
  | all of `service_settings`, `model_id` changed | 200, `model_id` not changed | 400, settings unknown to the service |
  | only `model_id` | 400, `api_key` required | 400, settings unknown to the service |
  | only `rate_limit` | not tested | 200 |
  | only `task_settings` | 200 | 200 |
  | `task_settings` and all of `service_settings` | 200 | 400, settings unknown to the service |
  | empty body | not tested | 400, request body is empty |

- On both versions an update is validated with a call to the inference service before it is stored, also when `xpack.inference.skip_validate_and_start` is set. A key the service rejects fails the update and leaves the endpoint as it was.
- `entitycore.WriteRequest.Prior` gives the update callback the prior state, and `ElasticsearchScopedClient.EnforceMinVersion` reports whether the server is at least a given version (always true on serverless).

## Goals / Non-Goals

**Goals:**

- In-place updates work on Elasticsearch 9.5.0 and later.
- The request sent to Elasticsearch before 9.5.0 does not change.
- No knowledge of individual inference services in the provider.

**Non-Goals:**

- Deciding at plan time which service settings need a replacement.
- Detecting settings that Elasticsearch before 9.5.0 ignores.
- Removing keys from stored settings.

## Decisions

### Send the changed top-level keys, not a list of updatable keys

Which service settings can be updated in place differs by service and by Elasticsearch version (secrets everywhere; from 9.5.0 also, for `openai`, settings such as `rate_limit`, `organization_id` and `max_input_tokens`). A list in the provider would have to follow every service and release. Sending exactly the keys the user changed needs no such list: Elasticsearch accepts the ones it can update and names the ones it cannot in its error.

A key is compared as a JSON value, so key order and whitespace are not a change. A changed nested value sends its whole top-level key, because the update parsers read top-level keys. A key that is only in prior state is not sent: the API merges and cannot remove it, which is the behaviour before this change as well.

### Gate on the server version

Before 9.5.0 the secret must be present whenever `service_settings` is sent, so a request with only a changed non-secret key would fail there. Those versions also ignore the keys they cannot update, so the complete object works. The changed-keys request is therefore used only when `EnforceMinVersion(9.5.0)` is true, which includes serverless.

When prior state has no `service_settings` there is nothing to compare with, and the complete object is sent.

### Skip the request when there is nothing to send

An update that changes only `timeouts` or the connection block now produces an empty request on 9.5.0 and later. The Update API answers an empty body with a 400, so the resource does not call it and completes the update; the read that follows refreshes state as usual.

### Leave `task_settings` and `chunking_settings` as they are

They are sent whenever they are configured, as before. All of their keys are accepted by the Update API on both sides of 9.5.0, so narrowing them would add risk without fixing anything.

## Risks / Trade-offs

- A change to a setting that Elasticsearch cannot update in place is reported at apply, not at plan. On 9.5.0 and later the error names the setting. The `service_settings` description now says to replace the resource for such a change.
- A service whose update parser needs two keys together would receive only the changed one. No such pair is known, and the request before this change was rejected in full on these versions.
- The successful update steps of the acceptance tests still need a real API key, because Elasticsearch validates an update against the service. The request shape is covered by the unit test, and the empty-update path by an acceptance test that needs no key.
