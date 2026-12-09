## Why

Issue #5574: `elasticstack_kibana_dashboard` fails with "Provider produced inconsistent result
after apply" when an XY chart data layer's `breakdown_by_json` sets both `collapse_by` and
`color`. On Kibana 9.5.7 and 9.6.0 (confirmed by the issue author via a direct POST against a
local 9.6.0 stack), the Dashboard API's `/api/dashboards` endpoint silently drops the `color` key
from the echoed `breakdown_by` whenever `collapse_by` is also present on that breakdown. This is
server-side Kibana behavior, not a provider marshalling bug. 9.4.10 and 9.7.0-SNAPSHOT are
unaffected; 9.5.5 passed before the acceptance-test matrix bump (#5473) that surfaced this
(whether the regression's exact onset is 9.5.6 or 9.5.7 is unverified and out of scope here — the
fix does not depend on identifying it).

`alignXYLayerStateFromPlan` in `internal/kibana/dashboard/panel/lensxy/alignment_panels.go`
already tolerates the same class of drift for the Y-metric `Y[j].ConfigJSON` field: line 193 calls
`lenscommon.PreservePlanJSONIfStateOmitsOptionalKeys(planLayer.DataLayer.Y[j].ConfigJSON,
&stateLayer.DataLayer.Y[j].ConfigJSON, "color")` so that a Kibana read-back omitting `color` from a
Y metric is restored from the plan. No equivalent call exists for `BreakdownByJSON`
(`alignment_panels.go:185-189`), so the identical omission on the breakdown's `color` key still
surfaces as plan/state drift.

Per explicit human direction on the issue ("implement approach A"), and per the automated
implementation-research comment's recommendation, this change applies the same plan-preservation
approach to `BreakdownByJSON` with `"color"` as the optional key, matching the already-accepted
`Y[j].ConfigJSON` pattern. The existing `PreservePlanJSONIfStateOmitsOptionalKeys` helper cannot be
reused unchanged: it compares without group-by default population, so a DSL `terms` read-back that
omits `color` and also injects `size`/`rank_by` (or an ES|QL read-back that injects `format`) would
not match. This change therefore adds a default-aware sibling helper,
`PreservePlanJSONIfStateOmitsOptionalKeysWithDefaults`, that drops the omitted key from a plan copy,
applies `PopulateLensGroupByDefaults` to both sides, and restores the plan only on semantic
equality. It does not add a Kibana
version gate: the drift's onset is within a 9.5.x patch series rather than at a clean
stack-version boundary, and the existing `Y[j].ConfigJSON` precedent applies unconditionally
across the package's `MinDashboardAPISupport` baseline (9.4.0-SNAPSHOT and later).

This proposal is OpenSpec artifacts only (proposal, design, tasks, delta spec). It does not modify
Go source, provider tests, or documentation outside this change directory.

## What Changes

- `internal/kibana/dashboard/lenscommon/plan_preservation.go`: add
  `PreservePlanJSONIfStateOmitsOptionalKeysWithDefaults`, a default-aware variant of
  `PreservePlanJSONIfStateOmitsOptionalKeys`, with unit tests in `plan_preservation_test.go`.
- `internal/kibana/dashboard/panel/lensxy/alignment_panels.go`: in `alignXYLayerStateFromPlan`,
  call the new helper on `BreakdownByJSON` with `lenscommon.PopulateLensGroupByDefaults` and
  `"color"` alongside the existing `BreakdownByJSON` alignment calls at lines 188-189. Because this
  call site is shared by both the ES|QL and DSL data-layer shapes, the fix covers both layer kinds
  from a single change.
- `internal/kibana/dashboard/panel/lensxy/alignment_panels_test.go`: add unit test cases covering
  the omission-preserved case, the DSL `terms` case where `color` is omitted alongside injected `size`/`rank_by` defaults, the no-op baseline, a server-rewritten (not omitted) `color` that
  must still surface as drift, an omission that coincides with unrelated field drift (must still
  surface), and an empty-mapping `color` object that is present (not absent) and must still be
  preserved.
- `internal/kibana/dashboard/panel/lensxy/acc_test.go` and its fixture
  `testdata/TestAccResourceDashboardXYChart/layers/main.tf`: extend
  `TestAccResourceDashboardXYChart_layers` with steps that apply the `color` + `collapse_by`
  breakdown fixture from the issue, confirm no diff on a follow-up plan, confirm an update that
  changes `color` lands in state, and confirm a practitioner-initiated removal of `color` is not
  resurrected.
- `openspec/specs/kibana-dashboard/spec.md`: add scenarios to REQ-011 covering the
  omitted-by-Kibana `color` preservation, the server-rewritten/unrelated-drift non-masking cases,
  and the practitioner-removal case, mirroring the existing `Y[j].ConfigJSON` scenarios and the
  "rewritten color is not a default" principle already established for ES|QL XY static Y color.

## Capabilities

### New Capabilities

- None. This change extends the existing `kibana-dashboard` capability.

### Modified Capabilities

- `kibana-dashboard`: extends REQ-011 (Panel default normalization and XY-axis drift prevention)
  so that an XY data layer's `breakdown_by_json` tolerates Kibana omitting the practitioner's
  `color` key when `collapse_by` is also set, the same way it already tolerates omitted `color` on
  Y-metric `config_json`.

## Impact

- **Changed code** (follow-up implementation change, not this proposal):
  `internal/kibana/dashboard/lenscommon/plan_preservation.go` (new default-aware helper) and
  `internal/kibana/dashboard/panel/lensxy/alignment_panels.go` (`alignXYLayerStateFromPlan`).
- **Changed tests** (follow-up implementation change):
  `internal/kibana/dashboard/lenscommon/plan_preservation_test.go`,
  `internal/kibana/dashboard/panel/lensxy/alignment_panels_test.go`,
  `internal/kibana/dashboard/panel/lensxy/acc_test.go`,
  `internal/kibana/dashboard/panel/lensxy/testdata/TestAccResourceDashboardXYChart/layers/main.tf`.
- **Changed specs** (follow-up implementation change): `openspec/specs/kibana-dashboard/spec.md`
  (REQ-011), synced from this change's delta spec once implemented.
- **Out of scope**: any fix to Kibana's server-side behavior itself; a Kibana-version gate on the
  workaround; the matrix-bump PR's other 9.6.0 acceptance-test failures (#5473); issue #4959 (a
  separate ES|QL XY static-color issue in the same test); analogous `collapse_by`/color drops on
  other partition chart types (pie/treemap/mosaic/waffle) — flagged as a possible follow-up, not
  investigated here; filing an upstream Kibana issue for the drop itself.
