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
- The fix applies unconditionally, on every supported Stack version — no new minimum-version gate.

**Non-Goals:**

- Adding `Computed` + `Default` schema objects at the `policy.windows`/`policy.mac`/`policy.linux`
  level (Approach B). Rejected by explicit human direction.
- A state upgrader or any migration tooling for existing resources. Existing truncated `mac`/`linux`
  policy data on the server is corrected by the next ordinary `apply`, not by a one-time migration
  step.
- Filing a Kibana issue for the underlying crash message, or any Kibana-side change. Out of scope for
  a Terraform-provider-only fix.
- Changing `advanced_settings` handling (`mergeAdvancedSettingsIntoPolicy`,
  `internal/fleet/elastic_defend_integration_policy/advanced_settings.go:143-173`). The new
  OS-block-defaulting merge happens independently of, and before, the existing advanced-settings
  merge in `buildPolicyPayload`.

## Decisions

### 1. Deep-merge the configured policy onto a Kibana-sourced defaults map, not a per-OS block swap

Add a pure helper (name TBD during implementation, e.g. `mergePolicyDefaults(defaults, configured
map[string]any) map[string]any`) that recursively overlays `configured` onto `defaults`: for each key
present in `configured`, if both sides hold a `map[string]any` at that key, recurse; otherwise the
`configured` value wins outright (including when `configured` explicitly sets a key to a value that
differs in type from `defaults`). Keys present only in `defaults` pass through unchanged. This is a
full deep merge, not just a top-level OS key substitution, so it also naturally fills in any
leaf-level gap between what the typed schema's builders emit and what Kibana's own default object
contains — not only the entirely-missing-OS-key case this issue is about.

Why: the human direction specifies "deep-merge the user's configured policy onto it", and a full deep
merge is more robust than special-casing only the three top-level OS keys — it also covers the (less
likely, but possible) case of an optional leaf within a *configured* OS block that the typed builders
don't emit a value for.

Alternative considered: only substitute an entire OS block's default when that block's builder
returns `nil`, leaving configured OS blocks untouched. Rejected because it does not satisfy "deep
merge" as directed, and a full merge is not meaningfully more code.

### 2. Source the defaults map from the bootstrap response (create) and a pre-PUT GET (update)

- **Create**: `create.go:62` already captures `bootstrapPolicy` from `CreateDefendPackagePolicy` and
  currently discards everything but the id, space IDs, and private-state fields. Extract its typed
  `policy` payload (reusing the same extraction logic `populateModelFromAPI` already uses inline at
  `common.go:171-196`, pulled out into a shared helper — e.g. `extractPolicyDataFromResponse(policy
  *kbapi.PackagePolicy) map[string]any`) and pass it as the defaults base into
  `buildFinalizeInputConfig`/`buildPolicyPayload` for the finalize call at `create.go:93`.
- **Update**: `update.go` does not currently fetch the policy before building the update request — it
  only loads `version`/`artifact_manifest` from private state (`loadPrivateState`, `update.go:61`).
  Add a `fleetclient.GetDefendPackagePolicy` call before `buildFinalizeRequest` (`update.go:81`),
  extract its `policy` payload with the same shared helper, and pass it as the defaults base. This is
  an additional Fleet API call on every update; see
  [Risks / Trade-offs](#risks--trade-offs).

Why: both the bootstrap response and a pre-update GET reflect what Kibana itself considers the correct
default shape for an OS block the user hasn't configured, avoiding any hand-maintained copy of
Kibana's defaults in Go (which Approach B would have required, and which the research comment flagged
as a maintenance burden).

Alternative considered: hard-code the known-good default shape for `memory_protection` and
`behavior_protection` (the two keys confirmed required) directly in Go, skipping the extra GET on
update. Rejected: it reintroduces exactly the kind of hand-maintained Kibana-default duplication this
approach was chosen to avoid, and does not fill in anything beyond the two keys already confirmed —
whereas the real server response may include additional required-but-undiscovered keys on some stack
version, which the probe did not exhaustively enumerate.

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
  (`force`, `description` — `acc_test.go:792-796`); adding the unconfigured OS attributes to that list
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
- **Deep merge touches more than the three top-level OS keys.** Because the merge is a full recursive
  overlay rather than a top-level-key-only substitution, a latent difference between what the typed
  schema's builders emit for a *configured* OS block and what Kibana's own default response contains
  at some nested leaf could silently change the outbound payload for that leaf too. This is intended
  (see Decision 1) but widens the surface somewhat versus a narrower, OS-key-only substitution.
- **Sticky-null Read depends on `model.Policy` always being known and non-null outside of import.**
  This holds today because `policy` is `Required`, but a future schema change that makes any part of
  this optional at a higher level would need to revisit the "import vs. refresh" distinction in
  Decision 3.
- **No state upgrader means existing truncated policies are corrected silently on next apply.** A user
  running `terraform plan` immediately after upgrading the provider (with no config or state change)
  should see no diff, because the correction happens server-side during the finalize/update request
  construction, not in what is read back into state for unconfigured attributes. This needs explicit
  acceptance-test coverage (see `tasks.md`) rather than being asserted here.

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

- The verification probe and the update-path defaulting question are resolved by the human direction's
  root-cause writeup on the issue: replaying the PUT confirmed `windows`/`mac`/`linux` each need
  `memory_protection` and `behavior_protection` present, and that sending the full server-returned
  policy succeeds on both 9.5.x and 9.6.0. `tasks.md` still calls for acceptance coverage that
  exercises this end-to-end against a real stack, since the human direction's probe was manual.
  Confirming the update-specific sequence (create seeds the server, a later update's GET reads back
  what create seeded) end-to-end is part of that acceptance coverage, not a remaining design gap.
- The import/refresh state consistency question is resolved by human direction choosing Approach A
  with the sticky-null Read design in Decision 3 and the explicit, tested asymmetry in Decision 4.
- The version-requirement question (pre-existing vs. 9.6.0-specific) is resolved by human direction's
  versioning guidance: the fix is applied unconditionally on all supported Stack versions regardless of
  the answer, so it does not block implementation. It remains open as a point of historical curiosity
  only.
- Whether to file a Kibana issue for the crash message is out of scope for this Terraform-provider
  change and is left to the issue reporter's discretion.
