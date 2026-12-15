## Context

`elasticstack_fleet_elastic_defend_integration_policy` builds its create-finalize and update request
payloads from `buildPolicyPayload` (`internal/fleet/elastic_defend_integration_policy/common.go:686-728`),
which includes a top-level `policy.<os>` key only when the corresponding builder
(`buildWindowsPolicyPayload`, `buildMacPolicyPayload`, `buildLinuxPolicyPayload`) returns non-nil —
which it does not for a null plan object. Any configuration that leaves one or more of
`policy.windows`/`policy.mac`/`policy.linux` unconfigured sends a payload missing that key entirely.

Kibana's policy validation (`validatePolicyAgainstLicense`) reads `policy.<os>.memory_protection.*`
unconditionally for all three OS keys. On Stack <= 9.5, Fleet swallows the resulting server-side
exception and persists the truncated payload — silently dropping `mac`, `linux`, `meta`, and the
`global_*` keys from storage. On 9.6.0, Kibana instead returns an HTTP 400
(`"Invalid Elastic Defend policy configuration: Cannot read properties of undefined (reading
'memory_protection')"`), which is what
`TestAccResourceElasticDefendIntegrationPolicy_policyIDReplace` now surfaces at its initial create step
(issue [#5586](https://github.com/elastic/terraform-provider-elasticstack/issues/5586)). A replay of
the finalize request against a live Kibana confirmed that each of `windows`, `mac`, `linux` must be
present with at least `memory_protection` and `behavior_protection`, and that sending the full
server-returned policy (as returned by a bootstrap POST or a GET) succeeds on both 9.5.x and 9.6.0.

Human direction on the issue selected **Approach A** from the implementation-research comment
(synthesize missing OS blocks from Kibana's own response data at request-build time) and explicitly
rejected Approach B (parent-level `Computed` + `Default` schema objects for
`windows`/`mac`/`linux`). That direction is the final say for this design and supersedes the research
comment's own (provisional, low-confidence) recommendation of Approach B — see
[Deviation from the research comment's recommendation](#deviation-from-the-research-comments-recommendation)
below.

One part of that direction was narrowed after review: it worded the merge as a recursive
"deep-merge" of configured policy onto Kibana data. Decision 1 fills only absent top-level OS blocks,
because the finalize/update PUT replaces the stored policy and a recursive overlay would resurrect
nested fields the practitioner removed from configuration. Approach A itself is unchanged.

## Goals / Non-Goals

**Goals:**

- Every finalize (create) and update request SHALL include all three top-level `policy` OS blocks,
  each containing at minimum `memory_protection` and `behavior_protection`, regardless of which OS
  blocks the Terraform configuration sets.
- No schema change to `policy.windows`/`policy.mac`/`policy.linux` — they remain `Optional`-only, with
  no object-level default and no `Computed`.
- A freshly created or updated resource's Terraform state SHALL continue to show `null` for any
  top-level OS attribute the configuration does not set, even though Kibana now stores a real object
  for it. No spurious plan diff is introduced by this change for existing passing configurations.
- `terraform import` SHALL populate whatever OS blocks the server actually has, since there is no
  prior configuration to stick to; the resulting asymmetry versus a freshly-created resource with a
  partial config is explicit, documented, and handled in acceptance tests via
  `ImportStateVerifyIgnore`.
- The fix applies unconditionally, on every Stack version the resource supports — no new minimum-version gate. It was verified on 9.5.5 and 9.6.0 only.

**Non-Goals:**

- Adding `Computed` + `Default` schema objects at the `policy.windows`/`policy.mac`/`policy.linux`
  level (Approach B). Rejected by explicit human direction.
- A state upgrader or any migration tooling for existing resources, or an explicit mechanism that
  forces a repair `PUT` on an otherwise empty plan. Existing truncated `mac`/`linux` policy data on
  the server is corrected by the next apply that performs an update, not by a one-time migration step.
- Filing a Kibana issue for the underlying crash message, or any Kibana-side change. Out of scope for
  a Terraform-provider-only fix.
- Changing `mergeAdvancedSettingsIntoPolicy` itself
  (`internal/fleet/elastic_defend_integration_policy/advanced_settings.go:143-173`). Decision 2a adds a
  null-map carry-over around it and so changes one observable behavior (removing `advanced_settings` no
  longer clears server values), but the helper's own logic and the semantics of a non-null map are
  unchanged. The OS-block filling runs before it in `buildPolicyPayload`.
- Preserving top-level `policy` keys other than `windows`/`mac`/`linux` (`meta`,
  `global_manifest_version`, `global_telemetry_enabled`). The PUT already drops them on every
  create/update; this is unchanged. They are optional for Kibana's validation (verified), and only
  `mac`/`linux` are restored by this change.

## Decisions

### 1. Fill only absent top-level OS blocks; never merge into a configured OS block

Add a pure helper (name TBD during implementation, e.g. `fillMissingOSBlocks(policy, defaults
map[string]any)`) that, for each of `windows`, `mac` and `linux`, adds that block to the outbound
`policy` map **only when the key is absent** from the map `buildPolicyPayload` produced. A block that
is present is sent exactly as the typed builders produced it; no key from `defaults` is copied
into it, with the single exception of the stored `advanced` subtree described in Decision 2a.

Why: the finalize/update `PUT` replaces the stored policy (verified on Kibana 9.6.0: sending a
`windows` block without `device_control` after one with it leaves `device_control` absent). A
recursive overlay onto server data would copy a previously stored `device_control` (or any other
Optional-only nested object) back into the payload after the practitioner removed it from
configuration. The server would keep it, the read path would map it back while the plan holds null, and
the result would be an "inconsistent result after apply" error or permanent drift. It would also
contradict REQ-006, which keeps optional nested objects out of the payload unless configured. Configured
OS blocks are already complete for the two keys Kibana requires, because `memory_protection` and
`behavior_protection` are `Computed` with schema defaults on every OS, so nothing inside a configured
block needs filling.

Alternative considered: a full recursive deep merge of the configured policy onto the Kibana-sourced
defaults, as the original human direction on the issue worded it. Rejected for the reasons above. The
intent of that direction (use Kibana's own data rather than a hand-maintained copy of its defaults) is
preserved for absent blocks; only the merge depth changes.

### 2. An unconfigured OS block is unmanaged: keep what Kibana holds, add only what is missing

Resolve each OS block that the configured payload omits as follows:

1. Take the stored block as the base. On **create** that is the block from the bootstrap response's
   `policy` payload. `create.go:62` already holds `bootstrapPolicy` and discards everything but the id,
   space IDs and private-state fields. Extract its typed `policy` payload (reusing the extraction
   `populateModelFromAPI` already performs inline at `common.go:171-196`, pulled into a shared helper,
   e.g. `extractPolicyDataFromResponse(policy *kbapi.PackagePolicy) map[string]any`) and pass it as
   `defaults` for the finalize call at `create.go:93`. On **update** it is the block from a
   `GetDefendPackagePolicy` call made before `buildFinalizeRequest` (`update.go:81`; `update.go`
   currently loads only `version`/`artifact_manifest` from private state at `update.go:61`).
2. If the stored block exists but lacks `memory_protection` or `behavior_protection`, add **only the
   missing object(s)**, built from the provider's schema defaults (`memoryProtectionDefaultValue`,
   `behaviorProtectionDefaultValue` in `schema.go`) serialized with the helpers the builders use. Every
   other stored key and value in that block is preserved.
3. If there is no stored block at all (a legacy truncated policy), send a minimal block containing
   exactly `memory_protection` and `behavior_protection` from the same defaults.

The `advanced` subtree inside a copied block follows Decision 2a, not this list: it is kept when
`advanced_settings` is null and **removed from the copied block** when `advanced_settings` is non-null
(including `{}`). Otherwise a copied stored block would reintroduce the carried-key leak that 2a avoids.
In the non-null case `mergeAdvancedSettingsIntoPolicy` then owns `advanced` for any OS it references,
exactly as today. This applies equally to a block copied from the bootstrap response, which can contain
an empty or default `advanced` object.

There is deliberately no "removed from configuration" case. Stored state cannot distinguish an OS
block the practitioner removed from one that `terraform import` populated (REQ-011 maps every server
block on import, and REQ-020 documents that asymmetry). Treating a non-null prior state with a null
plan as a removal would, on the first apply after importing into a windows-only configuration, replace
the stored `mac` and `linux` blocks with the sparse fallback, whose protection modes are all `off`. That
silently lowers effective protection for OSes the practitioner never configured. Instead an
unconfigured OS block is unmanaged, as `description` and unset `advanced_settings` already are: the
provider leaves the server value in place and the attribute becomes (or stays) null in state. A
practitioner who removes a configured OS block therefore keeps that OS's stored settings on the
server; to change them they must configure the block.

Why: a `GET` returns what is stored, not Kibana's defaults, so it cannot be the only source. For a
legacy truncated policy both the configured payload and the `GET` response lack `mac` and `linux`, so a
`GET`-only design would still send an incomplete payload and get a 400 on 9.6.0 (review finding on this
proposal). Steps 2 and 3 close that gap using the two keys the probes confirmed Kibana requires: Kibana
9.6.0 accepts a block containing only those two keys, and rejects a block missing either one.

Helper contract: the fill runs first and takes the current `advanced_settings` null-ness, e.g.
`fillMissingOSBlocks(policy, defaults map[string]any, advancedSettingsNull bool)`, because it must strip
`advanced` from copied blocks when the map is non-null. The `advanced` carry-over (Decision 2a) runs
after it, so it never creates an `advanced`-only block. The two-object fallback is produced by calling
the existing `buildCommonPolicyPayloadFields` (`common.go:328`) with the default `memory_protection` and
`behavior_protection` objects, since there is no standalone serializer for them.

Failure modes on update: if the pre-update `GetDefendPackagePolicy` returns an error, or a nil result
(policy not found), the update fails with an error diagnostic and sends no `PUT`. This differs from Read,
which removes the resource from state on nil (`read.go:60-62`); an update has no basis for assuming the
policy was deleted, and `create.go` likewise errors.

Cost: an additional Fleet API call on every update; see [Risks / Trade-offs](#risks--trade-offs).

Alternative considered: always send the fallback on update and skip the `GET`. Rejected: it would
reduce a fully-populated `mac`/`linux` block created at bootstrap to a sparse one on the first update
of every windows-only resource, losing stored defaults for no reason.

Alternative considered: treat prior-non-null, plan-null as a removal and reset the block to the
fallback. Rejected for the import reason above.

### 2a. One exception: carry the stored `advanced` subtree when `advanced_settings` is null

REQ-015 requires that server-only advanced settings survive an update when `advanced_settings` is unset.
The replace-style `PUT` does not do that on its own: a probe on Kibana 9.6.0 showed that sending
`policy.windows` without `advanced` deletes a previously stored `windows.advanced` subtree, even though
the OS block is configured. `mergeAdvancedSettingsIntoPolicy` returns immediately when the current
settings are nil, so today nothing carries the stored subtree over.

So, when `advanced_settings` is **null** in the current configuration (including when it was set in
prior state and has just been removed), copy the stored `policy.<os>.advanced` subtree (from the
bootstrap response or the pre-update `GET`) into the outbound block for every OS, whether or not that OS
block is otherwise configured. Run this before `mergeAdvancedSettingsIntoPolicy`, which is a no-op in
this case. `advanced` is the only key ever copied into a configured block.

When `advanced_settings` is **non-null** (including an empty map), do not carry anything over, and
strip `advanced` from any OS block copied under Decision 2 (see the paragraph there).
`mergeAdvancedSettingsIntoPolicy` keeps owning the `advanced` subtrees exactly as today, and this change
does not alter `advanced_settings` semantics.

Why the carry-over stops at null: `populateModelFromAPI` maps `advanced_settings` into state only when
the planned map is known, and then flattens every advanced setting the server returns
(`common.go:212-218`). Carrying server-only keys into the request while the map is configured would put
those keys into state and fail with "inconsistent result after apply", for example when a server-only
`windows` key exists and the practitioner configures `advanced_settings = {}`. When the map is null it is
not mapped into state at all, so carried keys are invisible to Terraform. A non-null map therefore
owns the advanced settings of every OS, which is the existing behavior: only its keys are sent, so a
server-only advanced setting on any OS is removed by the replace-style PUT. REQ-015 previously described
absent keys as "unmanaged within the advanced-settings surface", which was never true on the wire; the
modified REQ-015 now states whole-map ownership explicitly instead of promising preservation that
cannot coexist with a known-map Read.

This reaches the stored subtree through the same `defaults` map as Decision 2, so no extra request is
made.

"Null" here includes unknown: `advancedSettingsMapFromTerraform` already treats an unknown map as nil, and
all values are known at apply time.

### 3. Sticky-null Read: force an OS attribute null when it was null in the model passed into `populateModelFromAPI`, unless the whole `policy` object is absent (import)

`populateModelFromAPI(ctx, model, policy)` is called with `model` being the plan model (create,
update) or the prior state model (read/refresh) — in every case except a fresh import, `model.Policy`
is already known and non-null (the schema's `policy` attribute is `Required`). Before overwriting
`model.Policy`, capture `model.Policy`'s per-OS attribute nullness (`Windows`/`Mac`/`Linux`), and pass
that into `mapPolicyFromAPI` so it forces the corresponding attribute to `types.ObjectNull(...)`
regardless of what the API response contains — *unless* `model.Policy` itself is null or unknown
(the import case, where there is no prior configuration to stick to), in which case every OS block the
server returns is mapped normally.

Why: this is the only read-time signal available that distinguishes "configuration intentionally
leaves this OS unconfigured" from "import has no configuration yet" without adding new private state
or schema. It reuses the existing in-resource pattern of consulting the incoming model before
overwriting a field (e.g. the `Description` handling at `common.go:76-78`), rather than introducing a
new mechanism.

Alternative considered: track "which OS blocks were ever configured" in provider-managed private
state, refreshed on every write, and consult that on read instead of the incoming model's nullness.
Rejected as unnecessary complexity — the incoming model already carries exactly this information in
every call site that matters (plan model on write, state model on refresh), and private state would
only be needed if some call site lost access to prior configuration, which none does.

### 4. Import/refresh asymmetry is accepted and tested explicitly, not resolved by special-casing import

A freshly imported resource has no prior `policy` to stick to, so its first read populates every OS
block the server has — while a resource created from a config that leaves some OS block unconfigured
keeps that block null forever (every subsequent read is sticky against its own prior state). Importing
the exact same remote policy therefore produces a different `policy.{mac,linux}` shape than creating
it did. This is accepted as correct, documented behavior (not a bug to eliminate), because:

- There is no principled way for an import-triggered read to know what the *original* Terraform
  configuration intended, since none exists at import time.
- `ImportStateVerify` already carries a small set of attribute exceptions for comparable reasons
  (`force`, `description`, already in the `ImportStateVerifyIgnore` list of the import step in `acc_test.go`); adding the unconfigured OS attributes to that list
  for tests whose fixtures only configure a subset of OSes is consistent with existing precedent.

## Deviation from the research comment's recommendation

The research comment's own `### Recommendation` section leaned toward Approach B (parent-level
`Computed` + `Default` objects), rating it "a safer spine to hand to implementation" while explicitly
flagging that rating as low-confidence and provisional pending unresolved blocking questions (import
consistency, the exact default payload, compatibility). Human direction on the issue explicitly
selects Approach A instead and explicitly forbids Approach B's `Computed` + `Default` parent objects.
Per the workflow's rules, explicit human direction is the final say and overrides the research
comment's recommendation; this design follows Approach A throughout, and the "Open questions" section
below is retained verbatim from the research comment with the understanding that human direction has
already resolved several of them (see notes after the list).

## Risks / Trade-offs

- **Update now makes an extra Fleet API call.** Adding a `GET` before every update's `PUT` is a real
  latency/cost increase on every update, not just ones that touch OS-level policy settings. No
  alternative that avoids this was identified without reintroducing hand-maintained Kibana defaults
  (see Decision 2).
- **The fallback block uses the schema defaults, whose protection modes are `off`.** It applies only
  when no stored block exists (a legacy truncated policy) or the stored block lacks a required object;
  create takes full blocks from the bootstrap response. Kibana 9.6.0 accepts and stores it, and Fleet
  passes it to the agent policy unchanged. How the Endpoint agent treats the keys such a block omits was
  not tested.
- **Removing a configured OS block leaves its server settings in place.** The block becomes null in
  state (sticky-null), but its stored values are not reset, because an unconfigured OS block is
  unmanaged (Decision 2). After `terraform import` into a configuration that sets fewer OSes, the first
  plan shows `mac`/`linux` going to null (the REQ-020 asymmetry); applying it sends the stored blocks
  back unchanged and leaves state null, with no protection change.
- **The pre-update `GET` and the `PUT` are not atomic.** `update.go` already sends no `version`
  (`updateReq.Version = nil`, last-write-wins). A change made by someone else between the `GET` and the
  `PUT` is overwritten by the stale stored `mac`/`linux`/`advanced` data for blocks the configuration does
  not manage. The window is small, the resource already has the same last-write-wins exposure for every
  other field, and adding optimistic concurrency here was not judged worth it.
- **Removing `advanced_settings` no longer clears server values.** It used to, as a side effect of the
  replace-style PUT, contradicting REQ-015. Decision 2a makes the behavior match REQ-015, so a
  practitioner relying on removal to clear settings must now set `advanced_settings = {}` instead.
- **Sticky-null Read depends on `model.Policy` always being known and non-null outside of import.**
  This holds today because `policy` is `Required`, but a future schema change that makes any part of
  this optional at a higher level would need to revisit the "import vs. refresh" distinction in
  Decision 3.
- **No state upgrader, and no repair without an update.** Terraform does not call `Update` for an
  empty plan, and Read only maps state, so an existing truncated policy is repaired by the next apply
  that actually changes the resource, not by an unchanged `terraform apply`. Practitioners who want to
  repair immediately can make any configuration change that produces an update, such as a trivial change to `description`. `terraform apply -replace` is unsuitable because it destroys and recreates the policy.
  A `terraform plan` after upgrading shows no diff either way.

## Open questions

_Copied verbatim from the issue's implementation-research comment. Several of these are resolved by
the explicit human direction above; resolution notes are appended after the list rather than edited
into the original text._

- **Verification probe (blocking):** Capture the finalize request for the failing test, replay against
  9.6.0 Kibana with only the missing OS object(s) added, and confirm which key is responsible and that
  adding it clears the `400`.
- **Import/refresh state consistency (blocking):** For whichever approach is chosen, decide and test
  how a freshly-created resource's state compares to `terraform import` of the same remote policy —
  Approach A's sticky-null Read and Approach B's always-present default resolve this differently; this
  needs a decision before implementation, not during it.
- **Update-path defaulting (blocking for Approach A only):** Confirm, via an actual create-then-update
  sequence against 9.6.0, that a pre-`PUT` `GET` on update does return the OS objects seeded at create
  time, closing the loop described above.
- **Version requirement (non-blocking):** Elastic's docs confirm only that memory-protection
  *features* became GA in 9.6, not a payload-validation change, so this is likely a pre-existing
  Kibana requirement first exercised by the new 9.6.0 matrix shard (#5473); confirm by running the
  fixed test against an older supported stack version too.
- Should a Kibana issue also be filed for the crash message itself ("Cannot read properties of
  undefined")? _(non-blocking)_

**Resolution notes (from human direction, not part of the original research comment):**

- The verification probe is resolved by the human direction's root-cause writeup on the issue: replaying
  the PUT confirmed `windows`/`mac`/`linux` each need `memory_protection` and `behavior_protection`
  present, and that sending the full server-returned policy succeeds on both 9.5.x and 9.6.0. A further
  probe on 9.6.0 confirmed that a block containing only those two keys is accepted and stored.
- The update-path defaulting question is **not** resolved by a pre-`PUT` `GET` alone: a `GET` returns
  only what is stored, so for a legacy truncated policy it cannot supply the missing blocks (review
  finding on this proposal). Decision 2 therefore defines a minimal fallback block for that case.
  `tasks.md` still calls for acceptance coverage of the create-then-update sequence on a real stack.
- The import/refresh state consistency question is resolved by human direction choosing Approach A
  with the sticky-null Read design in Decision 3 and the explicit, tested asymmetry in Decision 4.
- The version-requirement question (pre-existing vs. 9.6.0-specific) is resolved by human direction's
  versioning guidance: the fix is applied unconditionally on all supported Stack versions regardless of
  the answer, so it does not block implementation. It remains open as a point of historical curiosity
  only.
- Whether to file a Kibana issue for the crash message is out of scope for this Terraform-provider
  change and is left to the issue reporter's discretion.
