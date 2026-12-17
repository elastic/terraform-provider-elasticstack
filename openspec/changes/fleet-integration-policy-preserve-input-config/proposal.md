## Why

`elasticstack_fleet_integration_policy` updates package policies through the Fleet "simplified" (mapped-inputs) API. That request shape only carries `enabled`, `vars`, `streams` and `condition` for each input; Kibana rebuilds every input from the package template plus those values and discards whatever was stored in the input-level (and stream-level) `config` object.

`config` is not user configuration managed by this resource. It is written by Kibana itself or by other Kibana features, and losing it silently breaks those features:

- **Osquery Manager**: packs assigned to an agent policy are stored in `inputs[].config.osquery.value.packs`; every update removes all packs from the agent policy (elastic/terraform-provider-elasticstack#5480).
- **Any other `config`**: whatever Kibana or another Kibana feature stores in input- or stream-level `config` is removed in the same way.
- **Elastic APM, on older stacks**: when the APM integration is created, Kibana's APM plugin stores two API keys in `inputs[].config["apm-server"].value` (`rum.source_mapping.elasticsearch.api_key` and `agent.config.elasticsearch.api_key`). After a Terraform update of the policy the keys are gone, APM Server falls back to the Fleet output API key (which cannot read `.apm-source-map` or `.apm-agent-configuration`), and RUM source mapping and central agent configuration stop working with a `403 security_exception`. Kibana fixed this on its side in elastic/kibana#274647 (8.19.18, 9.3.7, 9.4.4 and 9.5.0): the APM plugin puts the keys back after an update. Stacks without that fix are still affected.

The root cause is in Kibana: the simplified update format cannot carry `config`, and Fleet does not keep the existing `config` of the inputs it matches (elastic/kibana#310037). This change is a workaround until that is fixed; elastic/terraform-provider-elasticstack#5570 tracks removing it.

Because the attribute is not modeled, users cannot work around the problem from configuration: no value of `vars` can reproduce data that lives in `config`.

## What Changes

- **Preserve** input-level and stream-level `config` across updates. Before sending the simplified update, the resource reads the current policy in the typed (non-simplified) format and records each input's and stream's `config`. After the simplified update, it re-reads the policy and, if any previously stored `config` value is now missing, writes it back with a single typed update that carries only the agent policy assignment (`policy_id`, `policy_ids`) and `output_id`, both sent back as read because Kibana 8.x clears them otherwise, the `version` token of the re-read, and the `inputs` array.
- **Merge, do not overwrite.** Restoration is a deep fill: keys that the update (or a Kibana callback that ran during it) wrote are kept as-is; only keys that were present before and are absent after are restored. Lists and scalar values are treated as leaves.
- **Send the inputs as read.** The restoring update sends the re-read `inputs` as JSON, not re-encoded through the generated typed request type, which would drop fields it does not model (fields newer Kibana versions add to inputs or streams, `config` entries not shaped `{value, type, frozen}`).
- **Warn about concurrent writes.** The simplified update ignores the `version` token, so it cannot be made conditional on the snapshot. Kibana bumps the policy `revision` by one on every update, so when something needs restoring and the re-read's `revision` is not the snapshot's plus one, the policy was also written in between, by another client (for example Osquery deleting a pack) or by Kibana in the background. One revision per update is not a documented contract, so the resource adds a warning and still writes back the `config`, instead of failing after the simplified update already removed it. The warning says that `config` removed by the other write may have come back.
- **Do not overwrite a concurrent write with the restoring update.** The restoring update replaces the whole `inputs` array, so a write by another client between the re-read and the restoring update (for example Osquery assigning a pack) would be replaced. With the `version` token, Kibana 9.6.0 rejects the restoring update with 409 instead; the resource then re-reads, merges again on top of the other write, and resends, up to 5 times. Kibana before 9.6.0 accepts an outdated token, so there the loss cannot be prevented: the resource detects it from the `revision` of the restoring update's response and reports an error after saving state.
- **Fail closed before the update, save state after it.** If the read before the update fails or does not find the policy, the update is not sent. If restoring fails after the update, the resource saves the state from the simplified update's response, then reports an error saying that the removed `config` was not written back and that re-running apply does not restore it.
- **No extra writes** when nothing was lost: policies with no `config`, or whose `config` survived the update, get no additional write. Every update adds one read before the simplified update, and one read after it when that read recorded `config`.
- **Mark the workaround.** An update that removed `config` creates two package policy revisions and two agent policy revisions, and agents can briefly receive the first one without the `config`. The code references elastic/kibana#310037 and carries a `TODO(#5570)`; the resource page is unchanged.

Not breaking: no schema change and no state change. Policies without input `config` are updated as before, apart from the additional read. An update of a policy with `config` can now fail when writing the `config` back fails, where it previously lost that `config` silently; the state still reflects the applied update.

Out of scope: modeling `config` as a Terraform attribute (it is owned by Kibana, not by the user), and `elasticstack_fleet_elastic_defend_integration_policy`, which already uses the typed API and manages its `config` explicitly.

## Capabilities

### New Capabilities

_None — this changes the update behaviour of an existing resource._

### Modified Capabilities

- `fleet-integration-policy`: adds requirements that updates preserve input-level and stream-level `config` written outside Terraform, warn when the snapshot may be stale, and report when it could not be restored or when the restoring update overwrote a concurrent write.

## Impact

- `internal/clients/fleet/package_policy.go`: generic typed-format `GetPackagePolicyTyped` / `UpdatePackagePolicyTyped` helpers, which the existing Defend helpers delegate to, `UpdatePackagePolicyTypedJSON`, a typed-format update that takes the request body as JSON, which `UpdatePackagePolicyTyped` delegates to, and `UpdatePackagePolicyTypedJSONOnce`, the same without the retry on 409.
- `internal/fleet/integration_policy/`: new `input_config.go` (snapshot, deep-fill merge, revision check, restoring request construction, and `updatePackagePolicyPreservingInputConfig`, which runs snapshot → simplified update → restore and returns the restore diagnostics separately) called from `update.go`, which saves state before it reports them.
- Tests: unit tests for snapshot, merge and request construction, and for the update sequence against a fake Fleet API (failed snapshot read, failed simplified update, restore, concurrent pack removal, a pack added just before the restoring update on stacks that reject and that accept an outdated `version`, retries, restore failure); acceptance tests that inject input and stream `config` out of band, apply a Terraform update and assert the `config` survived; that add input `config` just before the restoring update and assert both survive from 9.6.0 on and the apply reports the overwrite before 9.6.0; that make the restoring update fail and assert the state of the applied update was saved; and that use the APM integration's API keys on stacks without elastic/kibana#274647.
