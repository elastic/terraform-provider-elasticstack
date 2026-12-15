## Why

`TestAccResourceElasticDefendIntegrationPolicy_policyIDReplace` fails on Elastic Stack 9.6.0 at its
initial create step, before any `policy_id` replace happens
([#5586](https://github.com/elastic/terraform-provider-elasticstack/issues/5586)):

```
Error: Unexpected status code from server: got HTTP 400
{"statusCode":400,"error":"Bad Request","message":"Invalid Elastic Defend policy configuration: Cannot read properties of undefined (reading 'memory_protection')"}
```

The failing fixture configures only `policy.windows`; `policy.mac` and `policy.linux` are left unset.
`buildPolicyPayload` (`internal/fleet/elastic_defend_integration_policy/common.go:686-728`) includes a
top-level OS key only when its builder returns non-nil, and each builder
(`windows.go:112-116`, `mac.go:79-83`, `linux.go:76-80`) returns `nil` for a null plan object — so
`policy.mac` and `policy.linux` are entirely absent from the finalize/update request whenever they are
not configured. Kibana's `validatePolicyAgainstLicense` reads `policy.<os>.memory_protection.*`
unconditionally for all three OS keys and throws when one is missing.

On Elastic Stack 9.5 and earlier, Fleet swallows that server-side error and persists the truncated
payload anyway — silently dropping `mac`, `linux`, `meta`, and the `global_*` keys from the stored
policy. On 9.6.0, Kibana wraps the same validation failure into an HTTP 400, which is what this test
now surfaces. Replaying the finalize request confirms that each of `windows`, `mac`, and `linux` must
be present with `memory_protection` and `behavior_protection`; everything else is optional, and
sending the full server-returned policy succeeds on both versions. This is not specific to
`policy_id` replace, and it is not caused by the simplified-PUT `inputs[].config` theory in the
original bug report.

## What Changes

Adopts **Approach A** from the issue's implementation-research comment (synthesizing missing OS
blocks from Kibana's own data at request-build time), per explicit human direction on the issue.
Approach B (parent-level `Computed` + `Default` schema objects for `windows`/`mac`/`linux`) is
explicitly rejected for this change.

- **Create**: capture the bootstrap POST response's policy data (currently discarded after the
  bootstrap call in `create.go:93`). For each top-level OS block (`windows`, `mac`, `linux`) the user's
  configured `policy` payload omits, add that block from the bootstrap response to the finalize PUT.
  Configured OS blocks are sent exactly as built and are never merged with server data.
- **Update**: do the same for omitted OS blocks, sourcing them from a `GET` of the current policy
  performed before the `PUT`. An unconfigured OS block is treated as unmanaged: its stored block is sent
  back unchanged, adding only a missing `memory_protection` or `behavior_protection` object built from
  the schema defaults. When no stored block exists (a legacy truncated policy), a minimal
  `{memory_protection, behavior_protection}` block is sent. Kibana 9.6.0 accepts and stores such a
  block.
- **Advanced settings**: the replace-style PUT deletes a stored `policy.<os>.advanced` subtree that is
  not sent (verified on 9.6.0), which contradicts REQ-015 when `advanced_settings` is unset. When
  `advanced_settings` is null, the stored subtree is carried into every OS block. When it is non-null,
  nothing is carried and existing handling is unchanged, because Read flattens every returned advanced
  setting into a known map. This is the only server data copied into a configured block.
- **Read and state**: no schema change. `policy.windows`/`policy.mac`/`policy.linux` remain
  Optional-only with no default. When a top-level OS attribute is null in the model passed into
  `populateModelFromAPI` (the plan model on create/update, the prior state model on a refresh read),
  the corresponding block returned by the API is **not** mapped into state — the attribute stays null
  ("sticky null"), even though Kibana's stored policy now has a real object there. This prevents the
  synthesized defaults from showing up as spurious plan diffs on every subsequent read.
- **Import**: import has no prior state to stick to, so the import-triggered read populates whatever
  OS blocks the server actually has. This creates a deliberate asymmetry versus a freshly-created
  resource with the same config (which keeps unconfigured OS attributes null): `ImportStateVerify`
  must ignore the OS attributes a test's create fixture leaves unconfigured. This mirrors the existing
  `ImportStateVerifyIgnore` entries for `force`/`description` in
  the import step of `acc_test.go` and is documented in the delta spec rather than left implicit.
- **Versioning**: the fix applies unconditionally on all supported Stack versions — the payload gap is
  also present on 9.5.x (verified on 9.5.5, where the policy is silently truncated), and 9.6.0 only started
  surfacing it as an error. `integration_version` (the Defend
  endpoint package version, e.g. `"8.14.0"`) remains unrelated to and distinct from the Kibana/Stack
  version used for `EnforceVersionRequirements` gating.
- **Compatibility**: no state upgrader. Existing policies created or last updated on Stack <= 9.5 may
  already have truncated `mac`/`linux` server-side (the silent-drop bug above). The next apply that
  performs an update (any configuration change that produces one, for example a trivial change to
  `description`; `-replace` would destroy and recreate the policy) writes
  those blocks server-side; an apply with an empty plan sends no request and repairs nothing, because
  Terraform does not call `Update`. Terraform state for those attributes does not change, because they
  were — and remain — null in configuration and state.

Behavior change to note: removing `advanced_settings` from configuration after it was set used to clear
the server values as a side effect of the replace-style PUT, contrary to REQ-015. It now leaves them in
place, as REQ-015 already specified. A practitioner who wants to clear them sets `advanced_settings = {}`.
REQ-015's sentence that absent keys are "unmanaged" when the map is configured is corrected to whole-map
ownership, which is what the provider already does: a configured map, including `{}`, removes any advanced
setting not in it, for every OS.

Spec corrections: the main spec's REQ-009 and REQ-010 say `artifact_manifest` SHALL NOT be sent and that
`version` is resent on update. The code does the opposite (`common.go` echoes `artifact_manifest`, which
Kibana requires; `update.go` sets `Version = nil`). REQ-012 repeats the same claims. Because this change restates
those requirements in full, they are corrected to match shipped behavior. No code change is implied.

Review note: the issue's direction worded the merge as a recursive "deep-merge". That was narrowed to
filling absent top-level OS blocks only, because the PUT replaces the stored policy and a recursive
overlay would resurrect nested fields removed from configuration (see design Decision 1).

Mostly non-breaking: no schema change, no new version gate, and no plan diff for configurations that already
apply cleanly today. Configurations that configure only a subset of `policy.{windows,mac,linux}` start
applying successfully on 9.6.0 (and continue to apply successfully on earlier versions) instead of
failing or silently losing `mac`/`linux` data. Top-level `policy` keys other than the three OS blocks
(`meta`, `global_*`) are still not sent, as today. Two behaviors do change for existing
configurations, both stated in this proposal: removing `advanced_settings` no longer clears server
values, and `artifact_manifest`/`version` handling in REQ-009/REQ-010 is corrected to match what the
resource already does.

## Capabilities

### New Capabilities

_None — this fixes the request/state handling of the existing Defend policy capability._

### Modified Capabilities

- `fleet-elastic-defend-integration-policy`:
  - REQ-009 (create finalize) and REQ-010 (update) now fill any unconfigured top-level OS block from
    Kibana-sourced data (or a minimal fallback) before sending the finalize/update request.
  - REQ-006 and REQ-012 are modified for consistency only: REQ-006 notes that a stored `device_control` in a
    copied OS block is sent as stored; REQ-012 states how `version` and `artifact_manifest` are used.
  - REQ-011 (read/import mapping) now keeps an unconfigured top-level OS attribute null in state
    ("sticky null") instead of mapping the server's synthesized default object back, except on import,
    which has no prior state to stick to.
  - REQ-015 (advanced settings) is modified: with `advanced_settings` null the stored `advanced`
    subtree is carried into the payload so the replace-style PUT no longer deletes it, and a configured
    map is stated to own the advanced settings of every OS.
  - New requirements cover the payload-completeness guarantee (all three OS blocks always present with
    `memory_protection` and `behavior_protection`), the import/refresh state asymmetry and its test
    handling, the unconditional version-gating decision, and upgrade compatibility for existing
    truncated policies.

## Impact

- **Changed code**:
  - `internal/fleet/elastic_defend_integration_policy/common.go`: extract the typed-input `policy` map
    from a `*kbapi.PackagePolicy` response into a reusable helper (shared with the existing extraction
    inline in `populateModelFromAPI`); add a helper that fills absent top-level OS blocks from a
    Kibana-sourced defaults map or a minimal fallback block; thread a `defaults map[string]any` parameter through
    `buildFinalizeInputConfig`/`buildPolicyPayload`; change `mapPolicyFromAPI` to accept the prior
    `policy` object and apply the sticky-null rule per OS attribute.
  - `internal/fleet/elastic_defend_integration_policy/create.go`: extract policy data from
    `bootstrapPolicy` and pass it as the defaults source for the finalize request.
  - `internal/fleet/elastic_defend_integration_policy/update.go`: add a `GetDefendPackagePolicy` call
    before building the update request; pass its policy data as the defaults source. An error or a nil
    result fails the update with no PUT.
  - `internal/fleet/elastic_defend_integration_policy/read.go`: no behavioral change beyond what
    `populateModelFromAPI`'s new sticky-null handling already provides; the import-vs-refresh
    distinction is based on whether the incoming model's `policy` object is itself known/non-null.
- **New/changed tests**:
  - Unit tests for the OS-block fill helper (including truncated-source and partial-block fallback, and `advanced` stripping)
    and for sticky-null mapping (import-shaped null `policy` vs.
    refresh-shaped model with some OS attributes null).
  - Unit test asserting the finalize/update payload always contains all three OS blocks, each with
    `memory_protection` and `behavior_protection` present, and one for the update failure path (a failed
    or empty pre-update fetch sends no PUT).
  - Acceptance test updates to `TestAccResourceElasticDefendIntegrationPolicy_policyIDReplace`, a
    linux-only case, a configure-then-remove case, and a legacy-truncated-policy upgrade case that
    runs only on Stack versions that still accept a truncated PUT (< 9.6), per the delta spec scenarios.
- **Docs**: schema reference docs for `policy.windows`/`policy.mac`/`policy.linux` gain a note on the
  sticky-null/import asymmetry, and the `advanced_settings` description states the removal, `{}` and
  whole-map-ownership behavior; no schema shape change.
- **Out of scope**: any `Computed`+`Default` schema change to `policy.windows`/`policy.mac`/
  `policy.linux` (Approach B, explicitly rejected); any Kibana-side fix to the validation crash itself.
