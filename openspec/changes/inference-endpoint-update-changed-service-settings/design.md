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

- Before 9.5.0 the update action has no check for service settings it did not consume. In the sources of 8.18.0 and 8.19.9 it reads the secret, `num_allocations` and the task settings and nothing else; in 9.4.9 it passes the service settings to the service's updater and stores the result. A changed `model_id` is therefore ignored on those versions, as measured on 9.4.2.
- Measured with an `openai` `text_embedding` endpoint: an update that carries `chunking_settings` returns 200 on 9.5.6, also when the object is unchanged, and a changed object replaces the stored one. On 9.4.2 every such update returns 400 (`Request contained fields which cannot be updated`), changed or not. The update request parser knows `chunking_settings` from 9.5.0; the sources of 8.18.0, 8.19.9, 9.4.2 and 9.4.9 reject it as an unknown field. An update without `chunking_settings` leaves the stored object in place on both versions.
- On both versions an update is validated with a call to the inference service before it is stored, also when `xpack.inference.skip_validate_and_start` is set. A key the service rejects fails the update and leaves the endpoint as it was.
- `entitycore.WriteRequest.Prior` gives the update callback the prior state, and `ElasticsearchScopedClient.EnforceMinVersion` reports whether the server is at least a given version (always true on serverless). It reads the cluster info (`GET /`), which needs the `monitor` cluster privilege. An API key with only `manage_inference` gets a 403 for it on 9.4.2 and 9.5.6; before this change an update with such a key worked on 9.4.2.
- On 9.5.6 the `amazonbedrock` service rejects an update that carries one of `access_key` and `secret_key` without the other (`[access_key] and [secret_key] must be updated together`).

## Goals / Non-Goals

**Goals:**

- In-place updates work on Elasticsearch 9.5.0 and later.
- The request sent to Elasticsearch before 9.5.0 does not change. The one exception is `service_settings = null`, which those versions rejected and the resource now rejects before sending it.
- No list of updatable settings per inference service in the provider.
- An update with a credential that cannot read the Elasticsearch version keeps working where it worked before.

**Non-Goals:**

- Deciding at plan time which service settings need a replacement.
- Detecting settings that Elasticsearch before 9.5.0 ignores.
- Removing keys from stored settings.
- Updating an endpoint that configures `chunking_settings` on Elasticsearch before 9.5.0. Those versions reject every update that carries it, so such an update fails before this change and after it.

## Decisions

### Send the changed top-level keys, not a list of updatable keys

Which service settings can be updated in place differs by service and by Elasticsearch version (secrets everywhere; from 9.5.0 also, for `openai`, settings such as `rate_limit`, `organization_id` and `max_input_tokens`). A list in the provider would have to follow every service and release. Sending exactly the keys the user changed needs no such list: Elasticsearch accepts the ones it can update and names the ones it cannot in its error.

A key is compared as a JSON value, so key order and whitespace are not a change. A changed nested value sends its whole top-level key, because the update parsers read top-level keys. A key that is only in prior state is not sent: the API merges and cannot remove it, which is the behaviour before this change as well.

### Gate on the server version

Before 9.5.0 the secret must be present whenever `service_settings` is sent, so a request with only a changed non-secret key would fail there. Those versions also ignore the keys they cannot update, so the complete object works. The changed-keys request is therefore used only when `EnforceMinVersion(9.5.0)` is true. That is always the case on serverless, whatever version it reports. Serverless was not measured: it is handled as 9.5.0 or later by the provider's rule for every version gate (`EnforceMinVersion` is true on serverless), which rests on serverless running newer code than the latest release.

When the `service_settings` in prior state is null or unknown there is nothing to compare with, and the complete object is sent.

### Send the complete object when the version cannot be read

The version lookup fails for a credential without the `monitor` cluster privilege. Failing the update there would break updates that worked before this change on versions older than 9.5.0. The resource therefore falls back to the complete object, the request it sent before it needed the version. On 9.5.0 and later Elasticsearch rejects that request as it did before; when the Update API returns an error the resource adds a warning that names the privilege, so that error is not left unexplained. The resource does not know the version, so the warning says when it applies and does not claim to be the cause. A successful update adds no warning.

Leaving unchanged `service_settings` out of the request on every version was considered as well. A request without `service_settings` is accepted on both sides of 9.5.0, so a credential without `monitor` could then change `task_settings` or `timeouts` on 9.5.0 and later. It was not done: it changes the request before 9.5.0 for every update that leaves `service_settings` alone, measured there on 9.4.2 only, and a key rotation with such a credential would still fail on 9.5.0 and later.

Trying the changed-keys request first and repeating with the complete object after a 400 was considered. It needs no version, but it turns one failed update into two requests and makes the outcome depend on which error Elasticsearch returned.

### Send AWS credentials as a pair

Sending only the changed keys would make it impossible to change one of `access_key` and `secret_key` in place, because Elasticsearch accepts them only together and the configuration cannot force the unchanged one into the request. When either key changed, both planned values are sent. This is the one place where the provider knows a rule of a particular service; it is keyed on the setting names, not on the service.

### Skip the request when there is nothing to send

On 9.5.0 and later an update that changes only `timeouts` or the connection block produces an empty request when the endpoint configures neither `task_settings` nor `chunking_settings`. The Update API answers an empty body with a 400, so the resource does not call it; the read that follows refreshes state as usual and can still report an error. An endpoint that configures `task_settings` or `chunking_settings` still sends them on such an update, as described below, and Elasticsearch handles that request as any other update.

### Reject `service_settings` that is JSON null

`jsonencode(null)` is a known string for Terraform and decodes into a nil Go map without an error. Compared with prior state it has no changed key, so on 9.5.0 and later the update would send nothing, succeed, and record `null` in state while the endpoint keeps its settings. The conversion shared by create and update therefore rejects it. Elasticsearch rejects `"service_settings": null` on both requests itself, on 9.4.2 and on 9.5.6 (`Missing required field [service_settings]` on create, `Unable to parse` on update), so nothing that worked is refused. `task_settings` and `chunking_settings` are left alone: Elasticsearch 9.5.6 accepts `"task_settings": null` on create, so rejecting it could refuse a configuration that works, and answers it with a 400 on update (`Unable to parse`, on 9.4.2 as well), which the resource reports.

### Leave `task_settings` and `chunking_settings` as they are

They are sent whenever they are configured, as before. On 9.5.0 and later the Update API accepts both when they are JSON objects, changed or not (measured with the `openai` service on 9.5.6), so narrowing them would add risk without fixing anything. JSON `null` is the exception described above: `task_settings = jsonencode(null)` is sent as `null`, which the Update API rejects, so every update of such an endpoint fails, also one that changes only `timeouts`. That is the case before this change as well. Before 9.5.0 it accepts `task_settings` and rejects `chunking_settings` altogether (see Context). Leaving unchanged `chunking_settings` out of the request there would let such an endpoint update its other settings. That is a second defect with its own cause, on versions this change otherwise leaves alone, and is not part of this change.

## Risks / Trade-offs

- A change to a setting that Elasticsearch cannot update in place is reported at apply, not at plan. On 9.5.0 and later the error names the setting. That includes a key added to the configuration with the value Elasticsearch already stores as a default: prior state holds the configured keys only, so the key counts as changed and is sent. The `service_settings` description now says to replace the resource for such a change.
- Another service whose update parser needs two keys together would receive only the changed one. `access_key` and `secret_key` are the only such pair found in the Elasticsearch sources; a further pair would be added to the same list.
- A credential without the `monitor` privilege on 9.5.0 and later still cannot update in place. That was the case before this change, and the warning now says which privilege is missing.
- A key removed from `service_settings` is not reported at apply: nothing is sent for it and the endpoint keeps its value. A warning for keys that are in prior state and absent from the plan was considered and rejected. After an import, prior state holds the settings Elasticsearch returns, including defaults the configuration never had (`rate_limit` for `openai`), so the warning could not tell a removed key from an adopted default and would fire on the first apply after every import. The `service_settings` description states that a removal needs a replacement.
- Removing a key from `task_settings`, or removing `task_settings` or `chunking_settings` altogether, applies without an error and leaves the endpoint as it was. The Update API merges: on 9.4.2 and 9.5.6 an update with `"task_settings": {}` keeps every stored key, and so does one with other keys only on 9.5.6. Before this change that was already the outcome before 9.5.0; it is now the outcome on 9.5.0 and later too, where the update used to fail for the reason this change fixes. The two descriptions now say that a removal needs a replacement.
- JSON numbers are compared and sent after decoding into Go values, as the create request does, so two integers that differ only beyond 2^53 are treated as equal. Sending numbers verbatim would also stop normalising a value such as `100.0` to `100`, which Elasticsearch parses as an integer today; no inference setting is known to need such a range.
- The version lookup runs under the deadline of the update, like the version checks of the provider's shared write path and of its other resources. A lookup that hangs until `timeouts.update` expires leaves no time for the update. A shorter deadline for the lookup alone was considered and rejected: it is one request to the node that also serves the Update API, its result is cached for the client, and no other version check in the provider has a deadline of its own.
- When `elasticsearch_connection` is changed to point at a different cluster that has an endpoint with the same `inference_id`, prior state describes the endpoint of the old cluster and is compared all the same. The provider does not check for any resource that the connection still leads to the cluster recorded in `id`. Before this change such an update sent the planned settings to the new cluster and kept the old `id` as well. Comparing the cluster UUID would need the cluster info, which this resource cannot rely on (see the decision on an unreadable version), and it belongs in the shared write path.
- During a rolling upgrade across 9.5.0 the version is that of the node which answers the cluster info, while the update is executed by the elected master (`TransportUpdateInferenceModelAction` is a master node action), which can be on the other side of 9.5.0. The request then has the shape for the wrong version and the master rejects it: a 9.4 master when the changed keys do not include the secret, a 9.5 master when the complete object is sent. Both are errors before anything is stored, and the same apply succeeds once the upgrade is complete. Every version gate in the provider reads the version of the responding node; asking for the master's version would add a request and a privilege to each update for a state that lasts as long as the upgrade.
- The successful update steps of the acceptance tests still need a real API key, because Elasticsearch validates an update against the service. The request shape is covered by the unit test, and the empty-update path by an acceptance test that needs no key.
