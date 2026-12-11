## Context

- `Update` (`internal/fleet/integration_policy/update.go`) builds a `PackagePolicyRequestMappedInputs` body with `toAPIModel` and sends it with `fleet.UpdatePackagePolicy` (`PUT /api/fleet/package_policies/{id}?format=simplified`).
- In the simplified format Kibana regenerates each input from the package template (`simplifiedPackagePolicytoNewPackagePolicy`), so fields that are not part of the mapped-input shape are dropped. The generated `PackagePolicyRequestMappedInput` type has no `config` field; `PackagePolicyRequestTypedInput` and `PackagePolicyRequestTypedInputStream` do.
- The underlying problem is in Kibana: the simplified format cannot carry `config`, and Fleet does not keep the existing `config` of the inputs it matches (elastic/kibana#310037). This change is a workaround; elastic/terraform-provider-elasticstack#5570 tracks removing it, and the code marks it with `TODO(#5570)`.
- For APM, Kibana fixed the symptom itself in elastic/kibana#274647 (8.19.18, 9.3.7, 9.4.4, 9.5.0): the APM plugin's update callback puts its API keys back. Osquery packs and any other `config` are still removed on every version.
- Verified against Kibana 9.4.2 (without elastic/kibana#274647): after creating an APM package policy, Kibana's APM plugin writes `inputs[0].config["apm-server"].value.{rum.source_mapping,agent.config}.elasticsearch.api_key` (revision 2). A simplified PUT (revision 3) leaves `config["apm-server"].value` in place but without both `elasticsearch` objects. A subsequent typed PUT carrying only `policy_id`, `policy_ids` and `inputs` (with the keys restored) keeps every other top-level field (name, namespace, description, policy ids, package) and the values the simplified PUT set.
- `fleet.GetDefendPackagePolicy` / `fleet.UpdateDefendPackagePolicy` already perform typed-format GET/PUT for the Defend resource.

## Goals / Non-Goals

**Goals:**

- Never lose input- or stream-level `config` on update, regardless of package.
- Keep the simplified API as the primary write path so package upgrades, var defaults and stream generation keep their current behaviour.
- Add no writes when nothing needs restoring.

**Non-Goals:**

- Exposing `config` as an attribute or detecting drift in it.
- Changing create or read. Kibana callbacks populate `config` after create; read does not model it.

## Decisions

### Restore after the simplified update instead of replacing it with a typed update

A single typed update built from the current policy plus the plan would avoid a second revision, but it would have to re-implement what Kibana does for simplified requests: mapping `<policy_template>-<type>` input ids and dataset-keyed stream ids to typed inputs, filling package defaults for new vars, adding streams introduced by a package upgrade, and handling secret references. Keeping the simplified update and repairing only `config` reuses Kibana's own logic and limits the new code to a well-defined merge.

Cost: when `config` was lost there are two package policy revisions, and two agent policy revisions, in quick succession. Agents can briefly receive the first one, without the `config` (for example without the Osquery packs), before they converge on the second one. For packages without `config` (the large majority) there is no second revision. The code states this cost next to `TODO(#5570)`.

### Match inputs by type and policy template, streams by dataset

Input ids change when a policy moves from the typed to the simplified representation (for example `<package-policy-id>` becomes `apm-apmserver-<package-policy-id>`), so ids are not stable. An input is identified by `type` plus `policy_template`; a stream within it by `data_stream.dataset`. These are the same identities the simplified format derives its keys from. Identities are counted over all inputs and streams, with or without `config`, both before and after the update; only identities that are unique on both sides are restored, so `config` can never land on the wrong element or on more than one.

### Deep fill, current values win

For each matched input/stream, every key of the prior `config` that is missing in the current `config` is copied over, including keys whose prior value is null; a key that is null now is replaced by a non-null prior value; when both sides hold objects the merge recurses; when both sides hold a value the current one is kept. Because the inputs are sent as read (see below), a restored null is sent as null. This restores data that the update dropped without undoing anything the update (or a Kibana callback that ran during it, such as the APM plugin rewriting `rum.source_mapping.metadata`) wrote.

### Send only the agent policy assignment, `output_id` and `inputs` in the restoring request

Kibana merges a typed update body over the stored policy, so omitting other fields leaves them untouched. There are two exceptions on 8.x: Kibana 8.x clears `policy_id` on a typed update that omits `policy_ids`, and Kibana before 9.0.0 clears an omitted `output_id`. `policy_id`, `policy_ids` and `output_id` are therefore sent back exactly as read. Checked on 8.19.23 with a restore-shaped typed PUT: `output_id` is the only other top-level field it resets (name, namespace, description and policy-level `vars` are kept). Compiled fields (`compiled_input`, `compiled_stream`) are stripped from the request.

The request carries no `version` token. Kibana 9.6.0 answers a typed PUT that carries a stale `version` with 409 (8.19.23, 9.4.2 and 9.5.6 accept it and overwrite the newer write). With the token of the restoring read, a write by another client between that read and the restoring write would fail the restore on every retry, after the simplified update has already removed the `config`. Without it the last write wins, as in `elastic_defend_integration_policy`, which omits the token on update for the same reason. A write in that window, which lasts one request, is not detected.

The `inputs` are sent as read, as JSON (`fleet.UpdatePackagePolicyTypedJSON`), not re-encoded through the generated `kbapi.PackagePolicyRequestTypedInput` type. That type drops anything it does not model: fields Kibana adds to inputs or streams before the client is regenerated, and `config` entries not shaped `{value, type, frozen}`. Sending the inputs as read keeps them. Kibana validates the body against its input schema, so an input it cannot accept back fails the restoring write with an error instead of losing data silently.

### Warn about concurrent writes, detected by revision

The snapshot is read before the simplified update, so another client could change `config` in between, for example Osquery deleting a pack. Restoring from the snapshot would then bring the deleted pack back. The simplified update cannot be made conditional on the snapshot: the generated `PackagePolicyRequestMappedInputs` type has no `version` field, and Kibana's `simplifiedPackagePolicytoNewPackagePolicy` does not carry `version` through to the saved-object update. In testing, Kibana increments `revision` by exactly one on every package policy update (callbacks such as the APM plugin's mutate the policy inside that same write). So when a restoring write is needed and the restoring read's `revision` is not the snapshot's plus one, another write happened after the snapshot, either before or after the simplified update.

That is not a documented contract, and Kibana does write package policies in the background (the Defend resource stopped sending the `version` token on update for that reason). Failing the apply on a mismatch would turn such a background write into a hard error after the simplified update has already removed the `config`. The resource therefore adds a warning on a mismatch and still writes back the `config`: the warning names the revisions and says that `config` removed by the other write may have come back.

### Snapshot failures are errors

If the typed read before the update fails or does not find the policy, the update is not attempted: proceeding would risk exactly the silent data loss this change prevents. A failure after the simplified update has been applied (the restoring read, a policy that is no longer found, or the restoring write) is reported as an error. At that point any `config` the simplified update removed is gone from the server, and a later apply cannot bring it back because its snapshot is taken from the stripped policy. The resource therefore adds an error that says so, so the user knows to check and recreate the `config` (for example re-assign Osquery packs).

The simplified update has been applied in that case, so `updatePackagePolicyPreservingInputConfig` returns its response together with the restore diagnostics, separately from the errors that stop the update. `Update` saves the private state (secret references) and the Terraform state from that response, as for a successful update, and only then appends the restore diagnostics. Terraform keeps the state a provider returns with an error, so the state matches the server, in the same way `elastic_defend_integration_policy` saves state after its bootstrap write. After a successful `Update`, the framework replaces new values that are semantically equal to the planned ones with the planned values; it skips that step when `Update` reports an error. `Update` therefore does the same for `inputs` and `vars_json` itself when restoring failed (only with fully known planned values), so the saved state is the one a successful update saves and the next plan is empty.

## Risks / Trade-offs

- An extra GET on every update. Fleet package policy reads are cheap compared with the write and package-info lookups `Update` already performs.
- A Kibana callback or background task that wrote the package policy a second time during an update would bump the revision by two. The resource then warns and restores; nothing is lost. A real concurrent write that removed `config` on purpose (for example deleting an Osquery pack) is undone by the restore; the warning tells the user to check.
- An update that removed `config` creates two package policy and two agent policy revisions, and agents can briefly run the first one without the `config`. This lasts until elastic/kibana#310037 is fixed and the workaround is removed (#5570).
- If Kibana intentionally removes a `config` key during an update, this change re-adds it. No such behaviour exists today for simplified updates (the simplified path never computes `config`), and Kibana callbacks that do manage `config` keep their freshly written values because current values win.
