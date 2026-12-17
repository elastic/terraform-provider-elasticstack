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
- The request sent to Elasticsearch before 9.5.0 changes only where it could not succeed: `chunking_settings` is left out, an in-cluster endpoint on 9.2.2 and later gets the changed service settings alone, and `service_settings = null` is rejected before it is sent.
- A change that the Update API cannot apply is planned as a replacement, not reported at apply.

**Non-Goals:**

- A complete list of the service settings Elasticsearch updates in place. The list holds what was verified; everything else is replaced.
- Keeping an update in place when a value it depends on is not known during planning.
- Changing the complete `service_settings` that a service with credentials receives before 9.5.0.
- Updating an in-cluster endpoint that configures `adaptive_allocations` and no `num_allocations` before 9.2.2. Those versions need `num_allocations` in every update of such an endpoint.

## Decisions

### Send the changed top-level keys

Which service settings can be updated in place differs by service and by Elasticsearch version. From 9.5.0 the Update API rejects a request that carries one it cannot update, so the request carries exactly the keys whose value changed. Planning (see below) makes sure those are keys Elasticsearch updates.

A key is compared as a JSON value, so key order and whitespace are not a change. A changed nested value sends its whole top-level key, because the update parsers read top-level keys. A key that is only in prior state is not sent, and neither is a key whose planned value is `null`: Elasticsearch 9.5.6 and 9.6.0 answer an update that sets `rate_limit` or a task setting to `null` with 200 and keep the stored value. `null` is therefore handled as no value, in the request and in planning.

### Gate on the server version

Before 9.5.0 the secret must be present whenever `service_settings` is sent, so a request with only a changed non-secret key would fail there. Those versions also ignore the keys they cannot update, so the complete object works. The changed-keys request is therefore used only when `EnforceMinVersion(9.5.0)` is true. That is always the case on serverless, whatever version it reports. Serverless was not measured: it is handled as 9.5.0 or later by the provider's rule for every version gate (`EnforceMinVersion` is true on serverless), which rests on serverless running newer code than the latest release.

In-cluster endpoints (`elasticsearch`, `elser`) have no credentials, and from 9.2.2 the Update API rejects an update of them that carries `num_threads` (`[num_threads] cannot be updated`), which the complete `service_settings` always do. From 9.2.2 they therefore get the changed-keys request as well. Checked on 9.4.2 with a deployed `.multilingual-e5-small`: the complete object is rejected, `num_allocations` alone and `adaptive_allocations` alone are accepted, and an update without `service_settings` succeeds. On 8.19.23 the same endpoint needs `num_allocations` in every update (`Failed to parse [num_allocations]` otherwise), so before 9.2.2 the complete object stays. The sources of 9.2.1 and 9.2.2 show the change between those two releases; it is in 9.3.0 and not in 9.1.10 or 8.19.26.

Before 9.5.0 the Update API rejects every request that carries `chunking_settings` (`Request contained fields which cannot be updated` on 8.19.23 and 9.4.2), changed or not, and an update without it keeps the stored object. The request therefore leaves `chunking_settings` out on those versions; a change of it is planned as a replacement.

The comparison relies on prior state describing the endpoint. A rejected update does not change state: the framework starts the update response from prior state, and the entitycore write path sets state only after a successful write and read. The acceptance test checks this with a plan-only step after a rejected update.

A key that is `null` in the plan is never sent. On 9.5.0 `{"foo": null}` for a key the service does not know is rejected as unknown to the service, and for a key it knows Elasticsearch keeps the stored value (see above). Setting a stored key to `null` is therefore planned like removing it.

### Fail the update when the version cannot be read

The version lookup fails for a credential without the `monitor` cluster privilege. The update then returns that error without calling the Update API, as create does: create already reads the version, and a credential with only `manage_inference` gets `403 cluster:monitor/main` on create on 8.19.9 and 9.5.0. Every other caller of `EnforceMinVersion` and `EnforceVersionCheck` in the provider returns the lookup error as well.

A credential without the privilege could update an endpoint before 9.5.0 as long as the version was not needed. It no longer can, as it cannot create one.

Leaving unchanged `service_settings` out of the request on every version was considered as well. A request without `service_settings` is accepted on both sides of 9.5.0. It was not done: it changes the request before 9.5.0 for every update that leaves `service_settings` alone, measured there on 9.4.2 only.

Trying the changed-keys request first and repeating with the complete object after a 400 was considered. It needs no version, but it turns one failed update into two requests and makes the outcome depend on which error Elasticsearch returned.

### Send AWS credentials as a pair

Sending only the changed keys would make it impossible to change one of `access_key` and `secret_key` in place, because Elasticsearch accepts them only together and the configuration cannot force the unchanged one into the request. When either key changed, both planned values are sent. This is the one place where the provider knows a rule of a particular service; it is keyed on the setting names, not on the service.

### Skip the request when there is nothing to send

On 9.5.0 and later an update that changes only `timeouts` or the connection block produces an empty request when the endpoint configures neither `task_settings` nor `chunking_settings`. The Update API answers an empty body with a 400, so the resource does not call it; the read that follows refreshes state as usual and can still report an error. An endpoint that configures `task_settings` or `chunking_settings` still sends them on such an update, as described below, and Elasticsearch handles that request as any other update.

### Plan a replacement for what the Update API cannot change

The Update API merges an update into the stored settings and cannot remove a key, and it updates only some service settings. State takes the planned value, so a change the API did not apply would not show in later plans. `ModifyPlan` therefore marks the attribute as requiring replacement when: a top-level key that prior state holds with a non-null value is missing from the planned `service_settings` or `task_settings`; `chunking_settings` is removed or set to JSON `null`; a changed or added `service_settings` key is not updated in place; `chunking_settings` change or are added before 9.5.0, where the Update API rejects them; or prior state has no `service_settings`. A changed or added `task_settings` key is merged in, and from 9.5.0 a changed `chunking_settings` object replaces the stored one, so both stay updates. A key removed inside a service setting that is an object counts as well: Elasticsearch merges `adaptive_allocations` field by field (on 9.4.2, 9.5.6 and 9.6.0 an update without `min_number_of_allocations` returns 200 and the endpoint and its deployment keep the stored value). A planned value that is not known yet requires replacement where the known value could (see Risks). The version is read during planning only when one of the three attributes changes, through the planned `elasticsearch_connection`, or through the one in state while the planned one is not fully known (a password that another resource replaced in the same apply creates, for example): the refresh has just used that one.

Updated in place are: the credentials (`api_key`, `entra_id`, `client_secret`, `access_key`, `secret_key`, `service_account_json`, `secret_parameters`) on every supported version; `rate_limit` from 9.5.0 for 22 services; `num_allocations` of the `elasticsearch` and `elser` services on every version, and their `adaptive_allocations` from 9.2.2. From 9.5.0 the list was checked against Elasticsearch 9.5.6 and 9.6.0 for every task type of each service, with update requests that carry one setting and one unknown key: the error lists the settings that were not consumed, and no request leaves Elasticsearch (services with a strict update parser were asked with a value of the wrong type instead). `deepseek` rejects `rate_limit`. `amazonbedrock` `text_embedding` cannot be created without AWS; it shares its update code with the service's other task types. The update methods of 9.5.0 and 9.5.5 are identical in the sources. Before 9.5.0 the sources of 8.18.0, 8.19.23, 9.0.8, 9.1.10, 9.2.8, 9.3.8 and 9.4.8 replace the secret settings from the request, and on 8.19.23 and 9.4.2 an update that changes `model_id` and `rate_limit` of an `openai` endpoint returns 200 and stores neither. A setting that is not on the list is replaced, also when Elasticsearch could update it (`openai` `organization_id` and `max_input_tokens` from 9.5.0, for example). A key removed inside a task setting is not a removal: Elasticsearch replaces a task setting that is an object as a whole (checked with the `openai` task setting `headers` on 9.5.6 and 9.6.0).

After an import, prior state holds the `service_settings` Elasticsearch returns: the defaults it added (`rate_limit` for `openai`) and no credentials. A key of those settings that the configuration lacks was not removed from it. The read that takes `service_settings` from Elasticsearch because state has none records a fingerprint of them in private state (`PostRead`), and `ModifyPlan` does not count such keys as removed while state still holds settings with that fingerprint. A replacement starts without a record. Planning drops it from the planned private state when state holds other settings (an update wrote them; without this the record would match again once the configuration goes back to the reported string) and when the configuration is byte for byte what Elasticsearch reported; Terraform keeps the planned private state once that plan is applied (a change of `timeouts`, for example). The update itself does not drop it: when the read after the update fails, the framework keeps the prior state, and the record has to stay with it. A key removed from such a configuration before any apply is planned once as an update that sends nothing. A state imported before this change has no record, so its first plan can still be a replacement. Read does not take `task_settings` or `chunking_settings` from Elasticsearch, so before 9.5.0 the first plan after an import is a replacement when the configuration has `chunking_settings`.

### Sources to check when the in-place lists change

The published Update API documentation covers only the outline: the API modifies `task_settings`, secrets within `service_settings`, or `num_allocations`, depending on the service and task type. It says nothing about `rate_limit`, merge semantics, removing keys, or when `chunking_settings` became updatable, so the lists in `modify_plan.go` rest on the measurements described above and on the Elasticsearch sources. Check a change of those lists against, on the branch of the version in question (`9.5` here):

- [`RestUpdateInferenceModelAction`](https://github.com/elastic/elasticsearch/blob/9.5/x-pack/plugin/inference/src/main/java/org/elasticsearch/xpack/inference/rest/RestUpdateInferenceModelAction.java): the request parsing, which knows `chunking_settings` from 9.5.0.
- [`TransportUpdateInferenceModelAction`](https://github.com/elastic/elasticsearch/blob/9.5/x-pack/plugin/inference/src/main/java/org/elasticsearch/xpack/inference/action/TransportUpdateInferenceModelAction.java): how the update is merged into the stored endpoint and which settings it rejects as not consumed.
- The `services/<service>/` package of each service under [`x-pack/plugin/inference/.../inference/services`](https://github.com/elastic/elasticsearch/tree/9.5/x-pack/plugin/inference/src/main/java/org/elasticsearch/xpack/inference/services), for example `OpenAiService`, `OpenAiServiceSettings` and `OpenAiTaskSettings`: the per-service update methods that decide whether `rate_limit` and the other service settings are applied.

### Reject `service_settings` that is JSON null

`jsonencode(null)` is a known string for Terraform and decodes into a nil Go map without an error. Compared with prior state it has no changed key, so on 9.5.0 and later the update would send nothing, succeed, and record `null` in state while the endpoint keeps its settings. The conversion shared by create and update therefore rejects it. Elasticsearch rejects `"service_settings": null` on both requests itself, on 9.4.2 and on 9.5.6 (`Missing required field [service_settings]` on create, `Unable to parse` on update), so nothing that worked is refused. When an update changes the settings, planning reports a value that is not a JSON object, and `service_settings` that is JSON `null`, as an error: a replacement would delete the endpoint before create rejects the value. `task_settings` and `chunking_settings` are left alone: Elasticsearch 9.5.6 accepts `"task_settings": null` on create, so rejecting it could refuse a configuration that works, and answers it with a 400 on update (`Unable to parse`, on 9.4.2 as well), which the resource reports.

### Leave `task_settings` and `chunking_settings` as they are

`task_settings` is sent whenever it is configured, as before, and so is `chunking_settings` from 9.5.0. On 9.5.0 and later the Update API accepts both when they are JSON objects, changed or not (measured with the `openai` service on 9.5.6), so narrowing them would add risk without fixing anything. `task_settings = jsonencode(null)` is still sent as `null`, which the Update API rejects, so every update of such an endpoint fails as before. Planning counts it as no task settings, so when prior state holds some, the endpoint is replaced instead.

## Risks / Trade-offs

- A change to a service setting that Elasticsearch could update in place and that is not on the list is replaced. Replacing deletes the endpoint, which Elasticsearch refuses while an index or pipeline uses it.
- Another service whose update parser needs two keys together would receive only the changed one. `access_key` and `secret_key` are the only such pair found in the Elasticsearch sources; a further pair would be added to the same list.
- A credential without the `monitor` privilege cannot update in place on any version, as it cannot create. Before this change it could update an endpoint created with another credential on versions before 9.5.0.
- A planned value that is not known during planning requires replacement when the known value could (always for `service_settings`; for `task_settings` and `chunking_settings` when something stored could be removed or, before 9.5.0, `chunking_settings` could be added). So rotating a credential through a value that is only known after apply replaces the endpoint. Planning it as an update is not an option: Terraform plans again once the value is known, and fails with `Provider produced inconsistent final plan` when that plan turns the update into a replacement (reproduced on 9.6.0).
- JSON numbers are compared and sent after decoding into Go values, as the create request does, so two integers that differ only beyond 2^53 are treated as equal. Sending numbers verbatim would also stop normalising a value such as `100.0` to `100`, which Elasticsearch parses as an integer today; no inference setting is known to need such a range.
- The version lookup runs under the deadline of the update, like the version checks of the provider's shared write path and of its other resources. A lookup that hangs until `timeouts.update` expires leaves no time for the update. A shorter deadline for the lookup alone was considered and rejected: it is one request to the node that also serves the Update API, its result is cached for the client, and no other version check in the provider has a deadline of its own.
- When `elasticsearch_connection` is changed to point at a different cluster that has an endpoint with the same `inference_id`, prior state describes the endpoint of the old cluster and is compared all the same. The provider does not check for any resource that the connection still leads to the cluster recorded in `id`. Before this change such an update sent the planned settings to the new cluster and kept the old `id` as well. The update now reads the cluster info, so the cluster UUID would be available, but such a check belongs in the shared write path, since no resource has one.
- During a rolling upgrade across 9.5.0 the version is that of the node which answers the cluster info, while the update is executed by the elected master (`TransportUpdateInferenceModelAction` is a master node action), which can be on the other side of 9.5.0. The request then has the shape for the wrong version and the master rejects it: a 9.4 master when the changed keys do not include the secret, a 9.5 master when the complete object is sent. Both are errors before anything is stored, and the same apply succeeds once the upgrade is complete. Every version gate in the provider reads the version of the responding node; asking for the master's version would add a request and a privilege to each update for a state that lasts as long as the upgrade.
- The successful update steps of the acceptance tests still need a real API key, because Elasticsearch validates an update against the service. The request shape is covered by the unit test, the empty-update path by an acceptance test that needs no key, and the request content on 9.5.0 and later by an acceptance test whose endpoint `url` points at a closed local port: an update Elasticsearch accepts then fails at its validation call with a connection error, and one that carries unchanged settings it cannot update in place fails earlier with a different error.
