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
- `entitycore.WriteRequest.Prior` gives the update callback the prior state, and `ElasticsearchScopedClient.EnforceMinVersion` reports whether the server is at least a given version (always true on serverless). It reads the cluster info (`GET /`), which needs the `monitor` cluster privilege. An API key with only `manage_inference` gets a 403 for it on 9.4.2 and 9.5.6; before this change an update with such a key worked on 9.4.2.
- On 9.5.6 the `amazonbedrock` service rejects an update that carries one of `access_key` and `secret_key` without the other (`[access_key] and [secret_key] must be updated together`).

## Goals / Non-Goals

**Goals:**

- In-place updates work on Elasticsearch 9.5.0 and later.
- The request sent to Elasticsearch before 9.5.0 does not change.
- No list of updatable settings per inference service in the provider.
- An update with a credential that cannot read the Elasticsearch version keeps working where it worked before.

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

When the `service_settings` in prior state is null or unknown there is nothing to compare with, and the complete object is sent.

### Send the complete object when the version cannot be read

The version lookup fails for a credential without the `monitor` cluster privilege. Failing the update there would break updates that worked before this change on versions older than 9.5.0. The resource therefore falls back to the complete object, the request it sent before it needed the version. On 9.5.0 and later Elasticsearch rejects that request as it did before; when the Update API returns an error the resource adds a warning that names the privilege, so that error is not left unexplained. The resource does not know the version, so the warning says when it applies and does not claim to be the cause. A successful update adds no warning.

Trying the changed-keys request first and repeating with the complete object after a 400 was considered. It needs no version, but it turns one failed update into two requests and makes the outcome depend on which error Elasticsearch returned.

### Send AWS credentials as a pair

Sending only the changed keys would make it impossible to change one of `access_key` and `secret_key` in place, because Elasticsearch accepts them only together and the configuration cannot force the unchanged one into the request. When either key changed, both planned values are sent. This is the one place where the provider knows a rule of a particular service; it is keyed on the setting names, not on the service.

### Skip the request when there is nothing to send

On 9.5.0 and later an update that changes only `timeouts` or the connection block produces an empty request when the endpoint configures neither `task_settings` nor `chunking_settings`. The Update API answers an empty body with a 400, so the resource does not call it; the read that follows refreshes state as usual and can still report an error. An endpoint that configures `task_settings` or `chunking_settings` still sends them on such an update, as described below, and Elasticsearch handles that request as any other update.

### Leave `task_settings` and `chunking_settings` as they are

They are sent whenever they are configured, as before. All of their keys are accepted by the Update API on both sides of 9.5.0, so narrowing them would add risk without fixing anything.

## Risks / Trade-offs

- A change to a setting that Elasticsearch cannot update in place is reported at apply, not at plan. On 9.5.0 and later the error names the setting. The `service_settings` description now says to replace the resource for such a change.
- Another service whose update parser needs two keys together would receive only the changed one. `access_key` and `secret_key` are the only such pair found in the Elasticsearch sources; a further pair would be added to the same list.
- A credential without the `monitor` privilege on 9.5.0 and later still cannot update in place. That was the case before this change, and the warning now says which privilege is missing.
- A key removed from `service_settings` is not reported at apply: nothing is sent for it and the endpoint keeps its value. A warning for keys that are in prior state and absent from the plan was considered and rejected. After an import, prior state holds the settings Elasticsearch returns, including defaults the configuration never had (`rate_limit` for `openai`), so the warning could not tell a removed key from an adopted default and would fire on the first apply after every import. The `service_settings` description states that a removal needs a replacement.
- JSON numbers are compared and sent after decoding into Go values, as the create request does, so two integers that differ only beyond 2^53 are treated as equal. Sending numbers verbatim would also stop normalising a value such as `100.0` to `100`, which Elasticsearch parses as an integer today; no inference setting is known to need such a range.
- The successful update steps of the acceptance tests still need a real API key, because Elasticsearch validates an update against the service. The request shape is covered by the unit test, and the empty-update path by an acceptance test that needs no key.
