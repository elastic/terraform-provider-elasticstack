## 1. Extend plan/state alignment for breakdown_by_json

- [x] 1.1 In `internal/kibana/dashboard/lenscommon/plan_preservation.go`, add
      `PreservePlanJSONIfStateOmitsOptionalKeysWithDefaults(plan, state, defaults func(map[string]any) map[string]any, optionalKeys ...string)`
      (non-generic, since it deletes map keys):
      delete optional keys from a plan copy when state lacks them, apply `defaults` to both sides,
      compare via `NormalizeXYPlanComparisonJSON`, and restore the plan only on equality
- [x] 1.2 In `internal/kibana/dashboard/lenscommon/plan_preservation_test.go`, add unit tests for the new
      helper: omission restored, omission plus injected defaults restored, rewritten key not restored,
      key absent from plan inert, unrelated drift not restored
- [x] 1.3 In `internal/kibana/dashboard/panel/lensxy/alignment_panels.go`, inside
      `alignXYLayerStateFromPlan`, call the new helper on `BreakdownByJSON` with
      the local `populateXYBreakdownDefaults` wrapper (adds the XY `limit` default on top of
      `lenscommon.PopulateLensGroupByDefaults`) and `"color"`, placed before the existing
      `BreakdownByJSON` alignment calls at lines 188-189, mirroring the `Y[j].ConfigJSON` precedent
      where the omit pass runs first (line 193)
- [x] 1.4 Confirm the existing `PreservePlanJSONIfStateAddsOptionalKeys` and
      `PreservePlanNormalizedJSONWithDefaultsIfSemanticallyEqual` passes on `BreakdownByJSON` remain
      compatible (the new pass is a superset for the omission case and a no-op when `color` is not omitted).
      Two deliberate changes: the semantic-defaults pass also uses `populateXYBreakdownDefaults`, and the
      `PreservePlanJSONIfStateAddsOptionalKeys` pass now takes `"color"`, so a Kibana-added default `color`
      (seen on 9.4) is treated as absent when the plan omitted it

## 2. Unit test coverage

- [x] 2.1 In `internal/kibana/dashboard/panel/lensxy/alignment_panels_test.go`, alongside
      `TestAlignXYLayerStateFromPlan_omittedAxisPreservesPlanConfigJSON` and
      `TestAlignXYLayerStateFromPlan_staticYColorIsNotNormalizedToAuto`, add a test where plan
      `breakdown_by` has `collapse_by` + `color` and state (simulating Kibana's response) has
      `collapse_by` and the same authored `format` with `color` omitted — assert
      state is restored to the planned JSON
- [x] 2.2 Add a test where plan `breakdown_by` has `color` but no `collapse_by` and state matches
      exactly — assert no change (baseline, nothing to preserve)
- [x] 2.3 Add a test where plan has `color` A and state has a different, non-absent `color` B
      (server-rewritten, not omitted) — assert state is left as B, not overwritten with the
      plan's `color`, mirroring `TestAlignXYLayerStateFromPlan_staticYColorIsNotNormalizedToAuto`
- [x] 2.4 Add a test where plan has `color` and `collapse_by`, state omits `color` AND has an
      unrelated field drift (e.g. a changed `column`) — assert the helper does not fire because
      the rest of the JSON doesn't compare equal, so the unrelated drift still surfaces
- [x] 2.5 Add a test where plan `color` has an empty `mapping` array (present but empty, not
      absent) plus `collapse_by` set, and state omits `color` entirely — assert the empty-mapping
      `color` is still restored from plan
- [x] 2.6 Add a DSL `terms` test where plan has `collapse_by` + custom `color` and no `limit`/`rank_by`,
      and state omits `color` while injecting `limit` and `rank_by` defaults — assert state is
      restored to the planned JSON (combined omission + injected-defaults case)
- [x] 2.7 Add a test where plan has `collapse_by` and no `color` and state has no `color` but injected
      defaults — assert the plan is preserved and no inconsistency arises

## 3. Acceptance test coverage

- [x] 3.1 Extend `TestAccResourceDashboardXYChart_layers` in
      `internal/kibana/dashboard/panel/lensxy/acc_test.go` and its fixture
      `testdata/TestAccResourceDashboardXYChart/layers/main.tf` to apply the existing `color` +
      `collapse_by` breakdown fixture and assert via
      `checks.TestCheckResourceAttrJSONSubset`/`xyChartDataLayerBreakdownExpected` that
      `breakdown_by_json` in state still contains the authored `color`
- [x] 3.2 Add a second step with no configuration changes (`terraform plan` expecting no diff) to
      confirm idempotency once `color` is preserved
- [x] 3.3 Add an update step that changes the `color` mapping and re-applies, asserting the new
      `color` lands in state (the preservation only triggers on omission, not on legitimate
      updates)
- [x] 3.4 Add an update step that removes `color` from a previously-`color`-and-`collapse_by`
      configuration and re-applies; assert state reflects the `color`-less plan, not a
      resurrected prior `color`, followed by a no-diff plan to confirm the removal is stable
- [x] 3.5 Add a case with `breakdown_by_json` set to `collapse_by` only, no `color`, to confirm
      the preservation path is inert when there is no planned `color` to preserve
- [x] 3.6 Add a case with `color.mapping = []` (empty mapping, still present) plus `collapse_by`
      set, matching the issue's reported "empty mapping + collapse_by" combination
- [x] 3.7 Run `TF_ACC=1 go test ./internal/kibana/dashboard/panel/lensxy -run TestAccResourceDashboardXYChart_layers`
      against a Kibana 9.5.7 or 9.6.0 stack to confirm the reported failure is resolved
- [x] 3.8 Add a DSL (non-ES|QL) `terms` breakdown case with `collapse_by` + `color` to cover omission
      combined with injected `limit`/`rank_by` defaults

## 4. Spec sync

- [ ] 4.1 Sync this change's `specs/kibana-dashboard/spec.md` delta into
      `openspec/specs/kibana-dashboard/spec.md` (REQ-011) once implementation lands, via the
      `openspec-sync-specs` skill or `openspec archive`

## 5. Validate

- [x] 5.1 Run `make build`
- [x] 5.2 Run `go test ./internal/kibana/dashboard/panel/lensxy/...`
- [x] 5.3 Run `OPENSPEC_TELEMETRY=0 ./node_modules/.bin/openspec validate preserve-xy-breakdown-color-on-collapse --type change` and resolve any reported issues
