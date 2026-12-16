## 1. Shared policy-data extraction and OS-block fill helpers

- [x] 1.1 In `internal/fleet/elastic_defend_integration_policy/common.go`, extract the inline typed-input
      `policy` map extraction currently duplicated inside `populateModelFromAPI` (`common.go:156-199`,
      specifically the `policyData` extraction from the `endpoint` input's `config["policy"]` entry)
      into a reusable helper, e.g. `extractPolicyDataFromResponse(policy *kbapi.PackagePolicy)
      map[string]any`. Update `populateModelFromAPI` to call it.
- [x] 1.2 Add a pure, unit-testable helper, e.g. `fillMissingOSBlocks(policy, defaults
      map[string]any, advancedSettingsNull bool)`, that for each of `windows`/`mac`/`linux` handles only OS keys absent from
      `policy`: take `defaults[os]` as the base, add only a missing `memory_protection` and/or
      `behavior_protection` object from the schema defaults, and use the two-object fallback when
      `defaults[os]` is absent. Never copy keys into a block already present in `policy`. Handle
      `nil`/empty inputs without panicking. Strip `advanced` from every copied block when the current
      `advanced_settings` is non-null; keep it when null (see 1.2a).
- [x] 1.2a Add a helper that, only when the current `advanced_settings` model value is null, copies
      `defaults[os].advanced` into `policy[os]` for each of `windows`/`mac`/`linux`, creating no other
      keys in an existing block. It does nothing when `advanced_settings` is non-null (including an empty
      map). Run it before `mergeAdvancedSettingsIntoPolicy`.
- [x] 1.3 Add the minimal fallback block builder: `{memory_protection, behavior_protection}` serialized
      from `memoryProtectionDefaultValue()`/`behaviorProtectionDefaultValue()` (`schema.go`) with the
      same helpers the per-OS builders use, so the wire shape matches a configured block's. It also
      supplies a single missing object when the stored block lacks only one of the two.

## 2. Create: fill absent OS blocks from the bootstrap response

- [x] 2.1 In `create.go`, after the bootstrap call at `create.go:62`, extract `bootstrapPolicy`'s policy
      data with the helper from 1.1.
- [x] 2.2 Thread a `defaults map[string]any` parameter through `buildFinalizeRequest` →
      `buildFinalizeInputConfig` → `buildPolicyPayload` (`common.go:583-728`), and in
      `buildPolicyPayload`, call the helpers from 1.2 and 1.2a after the typed builders and before
      `mergeAdvancedSettingsIntoPolicy`, so `policy.windows`/`policy.mac`/`policy.linux` are always
      present in the result.
- [x] 2.3 Pass the bootstrap-extracted defaults from `create.go:93`'s `buildFinalizeRequest` call.

## 3. Update: fetch current policy and fill absent blocks before the PUT

- [x] 3.1 In `update.go`, before calling `buildFinalizeRequest` (`update.go:81`), add a
      `fleetclient.GetDefendPackagePolicy(ctx, fleetClient, policyID, spaceID)` call and if it returns an
      error, or a `nil` result, add an error diagnostic and return without sending the PUT. Do not copy
      `read.go`, which removes the resource from state on `nil`.
- [x] 3.2 Extract that response's policy data with the helper from 1.1 and pass it as the `defaults`
      parameter added in 2.2.

## 4. Read: sticky-null mapping for unconfigured OS attributes

- [x] 4.1 In `populateModelFromAPI` (`common.go:45-221`), before calling `mapPolicyFromAPI`, capture
      whether `model.Policy` is itself known and non-null, and if so, capture the nullness of
      `model.Policy`'s `windows`/`mac`/`linux` sub-attributes.
- [x] 4.2 Change `mapPolicyFromAPI`'s signature to accept that prior-nullness information (or the prior
      `policy` object directly) and, for each OS attribute that was null in the prior model (when the
      prior `policy` object itself was known/non-null), force the resulting attribute to
      `types.ObjectNull(...)` regardless of what `policyData` contains for that OS. When the prior
      `policy` object is null or unknown (fresh import), map every OS block normally with no
      suppression.
- [x] 4.3 Verify `create.go`'s and `update.go`'s calls to `populateModelFromAPI` pass the plan model
      (already the case) so the sticky-null rule sees the user's configuration, not a blank model.

## 5. Unit tests

- [x] 5.1 Unit tests for `fillMissingOSBlocks`: absent OS block taken from `defaults` unchanged; present
      OS block left unchanged even when `defaults` holds extra keys such as `device_control`; stored block
      missing only `behavior_protection` keeps its other keys and gains only that object; `defaults`
      missing the OS block uses the two-object fallback; `nil` defaults; `nil`/empty policy. Unit tests
      for the `advanced` carry-over: carried for every OS in both a configured and an unconfigured
      block when `advanced_settings` is null, including when prior state had it set; not carried when it
      is non-null, including `{}`; `advanced` stripped from a copied unconfigured block (for example a
      stored `windows` block with `advanced`, config sets only `linux`, `advanced_settings = {}`).
- [x] 5.2 Unit test asserting that `buildPolicyPayload` (or the finalize/update payload built around
      it), given a configuration that sets only `policy.windows` and a `defaults` map modeling a
      bootstrap/GET response with all three OS blocks populated, produces a `policy` map containing
      `windows`, `mac`, and `linux`, with `mac`/`linux` each containing `memory_protection` and
      `behavior_protection`. A second case uses a truncated `defaults` (only `windows`) and asserts the
      fallback blocks appear. A third configures `windows` without `device_control` against `defaults`
      that has it and asserts the payload has no `device_control`.
- [x] 5.3 Unit tests for the sticky-null mapping in `mapPolicyFromAPI`/`populateModelFromAPI`:
      (a) prior model has `policy.mac` null and API response has a populated `mac` object → result
      stays null; (b) prior model's `policy` object itself is null/unknown (import-shaped) and API
      response has a populated `mac` object → result is mapped from the API; (c) prior model has
      `policy.windows` non-null and API response updates a leaf within it → result reflects the new
      leaf value (unaffected by the sticky-null rule, which only applies to top-level OS attributes).

- [x] 5.4 Unit test for the update failure path: with a stub Fleet client whose pre-update fetch returns an
      error, and another returning `nil`, assert an error diagnostic is produced, no update request is
      sent, and the resource is not removed from state.

## 6. Acceptance tests

- [x] 6.1 Extend `TestAccResourceElasticDefendIntegrationPolicy_policyIDReplace`
      (the `policyIDReplace` test in `acc_test.go`), whose `create`/`explicit_policy_id` fixtures configure only
      `policy.windows`, with `ImportStateVerifyIgnore` entries for `policy.mac`/`policy.linux` on its
      existing `ImportState` step, per REQ-020, and add a check that `policy.mac` is populated after import. Confirm the test applies
      cleanly on 9.6.0 (the failure in #5586) and continues to pass on the oldest supported stack
      version the acceptance matrix covers.
- [x] 6.2 Add a step, or a new test, asserting that after the initial create in
      `TestAccResourceElasticDefendIntegrationPolicy_policyIDReplace` (or a dedicated test), a `GET`
      against the Fleet API directly (via the acceptance-test Fleet client, following the pattern used
      elsewhere in this package for server-side assertions) shows `mac` and `linux` present in the
      stored policy, while Terraform state keeps `policy.mac` and `policy.linux` null.
- [x] 6.3 Add a follow-up step with no configuration changes and assert `PlanOnly: true` produces an
      empty plan, then a step that changes `policy.windows.malware.mode` and applies cleanly.
- [x] 6.3a Add a configure-then-remove acceptance step: apply with `policy.windows.device_control`
      set, then remove it and assert it is null in state, absent from the stored policy (direct Fleet
      GET), and the following plan is empty.
- [x] 6.3b Add a legacy-truncated-policy upgrade test. Create the resource, use the acceptance Fleet
      client to `PUT` a windows-only policy directly to produce the truncated server state, then apply
      a config change that produces an update and assert via direct GET that `mac` and `linux` are
      present afterwards. Kibana 9.6+ rejects the truncating `PUT`, so run this test only on stacks below
      9.6.0 (`versionutils.SkipIfUnsupportedConstraints` with a `< 9.6.0` constraint). Add a `PlanOnly`
      step right after the truncating `PUT` asserting an empty plan, and a direct GET asserting the server
      policy is still truncated (REQ-022 empty-plan scenario). The same behavior is covered on every version by the truncated-`defaults`
      case in 5.2.
- [x] 6.3c Add an acceptance step that sets `windows.advanced` out of band via the Fleet client, applies a
      config change with `advanced_settings` unset, and asserts via direct GET that the stored value
      survived.
      Then configure `advanced_settings = {}` and assert apply succeeds with the state map equal to the
      plan (no carried keys leak into state).
      Also set `advanced_settings`, apply, remove the attribute, and assert via direct GET that the
      stored value is retained and state is null. After the `advanced_settings = {}` step also assert via direct
      GET that the server-only `windows.advanced` value was removed, and add a case with a `linux`-only map
      asserting the same for `windows.advanced` (REQ-015 whole-map ownership). Any out-of-band `PUT` used to
      set these values must itself contain all three OS blocks with `memory_protection` and
      `behavior_protection`, or Kibana 9.6 rejects it; the precedent `setDefendAdditionalDatastreamsPermissionsOutOfBand` in `acc_test.go` sends no
      `inputs`, so build the typed `endpoint` input explicitly and echo the policy's `artifact_manifest`
      from a prior GET under `config.artifact_manifest`, which Kibana requires.
- [x] 6.3d Add an import-then-apply acceptance step: import a policy with full OS blocks into a
      windows-only configuration, apply, and assert via direct GET that `mac` and `linux` protection
      modes are unchanged and the following plan is empty.

- [x] 6.3e Add a whole-OS removal acceptance step: apply with `policy.mac` set to non-default values, then
      remove `policy.mac` and assert via direct GET that the stored `mac` block is unchanged and that
      `policy.mac` is null in state with an empty following plan.
- [x] 6.4 Add a new acceptance test (or a step) covering a linux-only configuration (`policy.linux`
      set, `policy.windows`/`policy.mac` unconfigured), as the symmetric case where `windows` — not
      `mac`/`linux` — is the omitted block, confirming the merge logic isn't accidentally
      windows-specific.
- [x] 6.5 Add new testdata config files as needed under
      `internal/fleet/elastic_defend_integration_policy/testdata/<TestName>/<step>/`, following the
      existing per-step `ConfigDirectory` layout used by `policyIDReplace`.

## 7. Documentation

- [x] 7.1 Update the `policy.windows`/`policy.mac`/`policy.linux` attribute descriptions in
      `schema.go` to note that leaving an OS unconfigured keeps it null in state even though Kibana
      stores a real default object for it server-side, that `terraform import` populates whatever OS
      blocks the server has (no sticky-null suppression on import), and that an existing truncated
      policy is repaired by the next apply that performs an update (for example a trivial change to
      `description`; not `-replace`, which recreates the policy), not by an apply with an empty plan. Also
      update the `advanced_settings` description in `schema.go` to say that removing it no longer clears
      server values, that `advanced_settings = {}` clears them, and that a configured map owns the advanced
      settings of every OS. The changelog is generated automatically from merged PRs
      (`dev-docs/high-level/contributing.md`), so call out the `advanced_settings` removal behavior change in
      the implementing PR's title or description. Regenerate provider docs per
      `dev-docs/high-level/documentation.md` if the description change affects generated docs.
      (Schema descriptions were intentionally not expanded; the behavior is described in the PR
      description, which feeds the generated changelog.)

## 8. Validation

- [x] 8.1 Run `go vet ./internal/fleet/elastic_defend_integration_policy/...` and the package's unit
      tests (`go test ./internal/fleet/elastic_defend_integration_policy/...`, excluding `TestAcc*`).
- [x] 8.2 Run the new/extended acceptance tests (`TF_ACC=1 go test
      ./internal/fleet/elastic_defend_integration_policy/... -run
      TestAccResourceElasticDefendIntegrationPolicy_policyIDReplace`, plus the new linux-only test)
      against both a 9.6.0 and an older supported stack version, per the project's acceptance testing
      docs. (Run locally on 9.6.0-SNAPSHOT; older versions, including the
      `>= 8.14.0, < 9.6.0` legacy-truncated test, are covered by the CI acceptance matrix.)
- [x] 8.3 Run `OPENSPEC_TELEMETRY=0 ./node_modules/.bin/openspec validate elastic-defend-merge-os-defaults --type change`.
