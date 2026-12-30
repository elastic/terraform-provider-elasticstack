## Context

`elasticstack_kibana_dashboard` round-trips an XY data layer's `breakdown_by_json` as a normalized
JSON string (`internal/kibana/dashboard/models/lens_xy.go:37`, `BreakdownByJSON
jsontypes.Normalized`). The read path (`layer_conv.go:222-228` for ES|QL layers,
`layer_conv.go:171-177` for DSL layers) re-marshals whatever Kibana echoes back from
`/api/dashboards` into that field. The write path
(`dataLayerToAPIXyLayerESQL`, `layer_conv.go:294-351`) already round-trips `color` correctly on
the request — Kibana's own OpenAPI contract
(`generated/kbapi/oas.yaml:195429-195447` for ES|QL layers, `:195552-195569` for DSL layers)
defines `color` and `collapse_by` as independent optional properties on `breakdown_by`, with no
documented interaction between them.

Confirmed against a local 9.6.0 stack by POSTing to `/api/dashboards` directly (per the issue), the
`color` key is already missing from the POST response whenever `collapse_by` is also present on
that breakdown — this is Kibana server behavior the client must tolerate, not a client bug:

| `breakdown_by` sent (ES\|QL layer) | Returned |
|---|---|
| `color` (mapping + `unassigned`), no `collapse_by` | `color` kept |
| `color` (empty mapping) + `format` | `color` kept |
| `color` (mapping) + `collapse_by` | `color` dropped |
| `color` (empty mapping) + `collapse_by` | `color` dropped |

Because the Terraform state is built from that read-back, a practitioner who authors `color` and
`collapse_by` together on an ES|QL or DSL XY breakdown sees "Provider produced inconsistent result
after apply" on `.panels[].vis_config.by_value.xy_chart_config.layers[].data_layer.breakdown_by_json`
on every apply.

`alignXYLayerStateFromPlan` (`internal/kibana/dashboard/panel/lensxy/alignment_panels.go:181-223`)
already aligns `BreakdownByJSON` at a single shared call site (lines 185-189, inside the one
`DataLayer` branch at line 185) with two passes:

1. `PreservePlanJSONIfStateAddsOptionalKeys(planLayer.DataLayer.BreakdownByJSON,
   &stateLayer.DataLayer.BreakdownByJSON)` (line 188) — called with no key names, so it is
   currently a plain normalized-JSON comparison with no allowlisted keys (unlike the
   `"time_field", "name"` allowlist used for `DataSourceJSON` on line 186).
2. `PreservePlanNormalizedJSONWithDefaultsIfSemanticallyEqual(...,
   lenscommon.PopulateLensGroupByDefaults)` (line 189) — tolerates Kibana injecting semantic
   defaults for `terms`-operation breakdowns.

Neither pass tolerates Kibana *omitting* a key the plan set. The sibling Y-metric alignment
already has exactly that tolerance: line 193 calls
`lenscommon.PreservePlanJSONIfStateOmitsOptionalKeys(planLayer.DataLayer.Y[j].ConfigJSON,
&stateLayer.DataLayer.Y[j].ConfigJSON, "color")`.

Why the existing semantic-default pass (`PopulateLensGroupByDefaults`,
`internal/kibana/dashboard/lenscommon/populate_lens_charts.go:321-342`) cannot cover this case:
it only injects a `color` default when the breakdown has `operation == "terms"` (lines 326-338).
The issue's reproduction is an ES|QL layer, whose `breakdown_by` shape is
`column`/`collapse_by`/`format`/`color` with no `operation` key at all (per
`Kibana_HTTP_APIs_visXyLayerESQL.breakdown_by`, `generated/kbapi/oas.yaml:195429-195447`), so that
path never matches and only an omit-tolerant helper can fix it.

## Goals / Non-Goals

- **Goal**: Stop "Provider produced inconsistent result after apply" on
  `breakdown_by_json` when Kibana omits `color` from an XY data layer's breakdown that also sets
  `collapse_by`, for both ES|QL and DSL layer shapes.
- **Goal**: Preserve the existing ability to surface a genuine Kibana-side *rewrite* of `color`
  (as opposed to an omission) as drift — the fix must not mask every difference in `color`,
  only its disappearance when the rest of the breakdown still matches.
- **Non-Goal**: Gate the fix behind a Kibana version check (see Decision below).
- **Non-Goal**: Investigate or fix the analogous `collapse_by`/color interaction on other chart
  types (pie/treemap/mosaic/waffle `group_by`/`group_breakdown_by` shapes) — flagged as a possible
  follow-up in Open questions, not addressed here.
- **Non-Goal**: File an upstream Kibana issue for the drop itself.

## Decision

Add a default-aware omission pass for `BreakdownByJSON` in `alignXYLayerStateFromPlan`. The
existing `PreservePlanJSONIfStateOmitsOptionalKeys` helper compares with `NormalizeXYPlanComparisonJSON`
only, so it cannot tolerate a read-back that both omits `color` and carries injected group-by
defaults (DSL `terms` read-backs inject `limit` and `rank_by` (XY DSL breakdowns use `limit`, not `size`)). ES|QL breakdowns have no `operation` key,
so no group-by defaults are injected for them and `format` is practitioner-authored, present on both
sides; the ES|QL reproduction needs only the plain omission tolerance, and the default-aware helper is
justified by the DSL `terms` case.
Conversely, `PreservePlanNormalizedJSONWithDefaultsIfSemanticallyEqual` with
`PopulateLensGroupByDefaults` rejects the missing `color`. Neither pass alone restores the plan for the
combined case, regardless of ordering.

Introduce a sibling helper in `internal/kibana/dashboard/lenscommon/plan_preservation.go`:

```go
PreservePlanJSONIfStateOmitsOptionalKeysWithDefaults(plan jsontypes.Normalized, state *jsontypes.Normalized, defaults func(map[string]any) map[string]any, optionalKeys ...string)
```

It (1) deletes each named optional key from a *copy* of the plan only when state lacks that key,
(2) applies `defaults` to both the trimmed plan copy and the state, (3) compares them with
`NormalizeXYPlanComparisonJSON`, and (4) restores the original plan JSON into state only when they are
equal. It is deliberately non-generic: it unmarshals into `map[string]any` because it deletes
top-level keys, and `PopulateLensGroupByDefaults` already has that shape. It is called from `alignXYLayerStateFromPlan` as:

```go
lenscommon.PreservePlanJSONIfStateOmitsOptionalKeysWithDefaults(planLayer.DataLayer.BreakdownByJSON, &stateLayer.DataLayer.BreakdownByJSON, lenscommon.PopulateLensGroupByDefaults, "color")
```

placed alongside the existing `BreakdownByJSON` alignment calls (`alignment_panels.go:188-189`).
The `Y[j].ConfigJSON` call is unchanged. Properties:

- With `color` absent from state and plan, nothing is deleted, so the pass reduces to the existing
  default-aware comparison: a color-less plan whose read-back matches succeeds, and one that genuinely
  differs is left alone to surface as drift. The pass is inert when there is no planned `color`.
- A server-side *rewrite* of `color` (as opposed to an omission) leaves `color` present in state, so
  nothing is deleted from the plan copy and the comparison fails; that drift still surfaces,
  consistent with `openspec/specs/kibana-dashboard/spec.md:895-899`.
- Any other field difference remaining after default population also prevents a match, so it still
  surfaces. Defaults injected by Kibana for DSL `terms` breakdowns (`limit`, `rank_by`) are tolerated
  because `populateXYBreakdownDefaults` (adds the XY `limit` default on top of `PopulateLensGroupByDefaults`) populates them on both sides. An unplanned `format` key is
  NOT tolerated: `NormalizeXYPlanComparisonJSON` only canonicalizes the value of an existing
  `format` key and never adds or strips the key.

This call site is shared by both the ES|QL and DSL data-layer shapes
(`models.DataLayerModel`, populated from either `layer_conv.go:93-94` or `layer_conv.go:80-81`),
so the fix covers both layer kinds without a second call site. The issue's reproduction is
ES|QL-specific; the DSL shape (`Kibana_HTTP_APIs_visXyLayerNoESQL.breakdown_by`) carries the same
`collapse_by`/`color` keys and gets the same tolerance once applied (see Open questions for the
unverified DSL-specific confirmation).

### Rejected: version-gate the workaround (Approach B)

Detect the Kibana version and only apply the `color`-omission tolerance for affected releases,
using the package's existing version-detection plumbing
(`MinDashboardAPISupport`/`MinControlByFieldEsqlUnionSupport` in
`internal/kibana/dashboard/dashboardacctest/dashboardacctest.go:24-26,52`).

Rejected because:

- The issue establishes 9.5.5 passing and 9.5.7 failing, but does not establish whether 9.5.6 (the
  first release in between) is affected — the exact onset is unknown, not just unconfirmed between
  two named versions.
- Any gate would need its own version-matrix validation (extending the acceptance matrix to
  include 9.5.6 or an equivalent direct probe) before a boundary could be set confidently, and
  9.6.0 staying broken while 9.7.0-SNAPSHOT recovers means a second boundary would also need
  establishing on the fixed end.
- This adds state (a version comparison) that the already-established sibling pattern
  (`Y[j].ConfigJSON`) does not need, for a workaround whose only downside is already accepted
  elsewhere in this package (see Risks below).
- Per explicit human direction on the issue ("implement approach A"), Approach A is the final
  design decision regardless of this tradeoff analysis.

## Risks / Trade-offs

- When `color` is present in the plan and absent in state with everything else matching, this fix
  makes that specific omission unobservable: the provider can no longer distinguish "Kibana
  silently dropped `color`" from "Kibana legitimately defaults `color` to absent under
  `collapse_by`" without a corresponding code change. This is the same trade-off the project
  already accepted for `Y[j].ConfigJSON`, and is judged acceptable for the same reason: a
  practitioner-authored `color` should round-trip, and the alternative (surfacing permanent drift
  on every apply) is strictly worse for every known use case.
- If Kibana ever legitimately *needs* to clear `color` server-side when `collapse_by` is set (as
  opposed to a bug), that clearing would now be silently overridden back to the plan's `color` on
  every apply. No such legitimate-clearing behavior is known or reported; if one is found, it
  would need a follow-up change narrowing the preservation (e.g. only when `collapse_by`'s value
  is unchanged from a prior apply).

## Migration Plan

No migration needed. This is a plan/state alignment fix with no schema change, no API payload
change on write, and no attribute rename. Existing configurations with `color` and `collapse_by`
set together on an XY breakdown will simply stop producing "Provider produced inconsistent result
after apply" after this change ships; no practitioner action is required.

## Open questions

- Does the same `color`-drop also occur on the non-ESQL (DSL) `breakdown_by` shape
  (`Kibana_HTTP_APIs_visXyLayerNoESQL`, `generated/kbapi/oas.yaml:195552-195569`), or only on
  ES|QL layers as reproduced in the issue? The alignment code path is shared
  (`alignment_panels.go:188-189` covers both layer kinds), so the fix applies to both
  automatically, but only the ES|QL case is confirmed by direct reproduction.
- Which exact Kibana patch release introduces the drop? The issue establishes 9.5.5 passing and
  9.5.7/9.6.0 failing but not whether 9.5.6 is affected — this is UNVERIFIED and does not change
  the recommended (version-independent) fix, but would matter if an upstream Kibana report is
  filed.
- Kibana's 9.5.6/9.6.0 release notes document a related but distinct fix — "the dashboard API
  dropping ES|QL Lens panels whose color mapping assigns colors to boolean, null, multi-value, or
  open-ended range values" (#298850) — landing in the same window where this issue's drift
  appeared. Whether that change (or a related, undocumented one) is the actual cause of the
  `collapse_by`-triggered drop is UNVERIFIED; it doesn't change the recommended fix but would be
  useful context for an upstream Kibana report.
- Should an upstream Kibana issue be filed for the `color`-drop-on-`collapse_by` behavior? Not
  found in Kibana's known-issues or breaking-changes release-note pages, so it does not appear to
  be tracked there yet. Out of scope for this provider-side fix either way.
- Do other `collapse_by`-bearing shapes elsewhere in the dashboard schema (e.g., pie/treemap/
  mosaic/waffle, which Kibana 9.6.0 release notes mention fixing a separate
  `collapse_by`-group-misapplication bug for, #304907) exhibit an analogous color/key drop that
  would need the same alignment treatment? Not investigated; flagged here as a possible follow-up,
  not blocking this fix.
