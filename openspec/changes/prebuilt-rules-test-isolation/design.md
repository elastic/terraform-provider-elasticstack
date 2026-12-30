## Context

`TestAccResourcePrebuiltRules/default` (`internal/kibana/prebuilt_rules/acc_test.go`) fails
deterministically on Elastic Stack 8.14.3, 8.15.5, and 8.16.6 whenever a PR's targeted-testacc
selector places it in the same shard as `internal/fleet/elastic_defend_integration_policy`. Step 2 of
the test (`PlanOnly: true, ExpectNonEmptyPlan: true`, run after `deleteSingleDetectionRule` as a
`PreConfig`) gets an empty refresh plan instead of a non-empty one. `TestAccResourcePrebuiltRules/in_space`
passes under the same conditions because it already runs in its own randomly-named space.

Confirmed in the repo (`acc_test.go:311-344` at research time): `deleteSingleDetectionRule` calls
`FindRulesWithResponse` with empty `kbapi.FindRulesParams{}` — no filter, sort, or paging — then
unconditionally deletes `resp.JSON200.Data[0]`. Kibana's documented defaults (`page=1`, `per_page=20`)
mean only the first 20 rules in the space are visible, and with more rules present (e.g. Defend/EPR
rules alongside the bundled prepackaged set) `Data[0]` is an arbitrary rule from a truncated,
unordered page. `resource.go`'s `ModifyPlan` (lines 60-101) only produces a plan diff when one of
four `_status` counters is nonzero (`rules_not_installed`, `rules_not_updated`,
`timelines_not_installed`, `timelines_not_updated`); deleting a rule the `_status` endpoint doesn't
track as missing/outdated leaves all four at zero, producing the empty-plan failure.

`elastic_defend_integration_policy` and `prebuilt_rules` run as separate test binaries against the
same shared Kibana instance, driven concurrently by gotestsum whenever both land in one shard — so a
Defend-side rule install into `default` can happen at any point during `prebuilt_rules`'s 3-step flow,
independent of which rule `deleteSingleDetectionRule` targets. This is why a selector fix alone,
without removing the shared `default` space, cannot fully close the collision.

This is a test-only fix: neither approach touches the `elasticstack_kibana_install_prebuilt_rules`
resource's schema, state model, or `ModifyPlan` logic. Only
`internal/kibana/prebuilt_rules/acc_test.go` and its `testdata/` fixtures change.

The issue's human direction ("go with approach a and b") adopts both approaches from the research
comment's recommendation as the final scope, with the following refinements that take precedence over
the research comment's own variants where they differ:

- The isolated-space fixture wires `space_id` via an attribute reference
  (`elasticstack_kibana_space.test.space_id`), not the independent `var.space_id` reads the original `in_space`
  fixture used (that fixture has since been removed as a duplicate, see Decision 1), matching the repo's own convention elsewhere (e.g.
  `security_detection_rule`'s `..._QueryMinimalWithSpace` fixture).
- The deterministic rule selector uses a single `FindRules` call with a large `per_page` and picks the
  first eligible rule (`immutable == true` or `rule_source.type == "external"`), failing with a descriptive assertion if none is found. This is narrower
  than the research comment's Approach A write-up, which additionally proposed a page-looping helper
  (to handle spaces with more rules than any single `per_page` value) plus a dedicated unit test for
  that helper. The human direction explicitly places "a paginated-selector helper and its unit test"
  out of scope, so this change relies on a single large-`per_page` request being sufficient to see the
  whole bundled-prebuilt set once the subtest's own space is isolated and contains no other writer —
  consistent with the research comment's own observation that isolation removes the ambiguity that
  motivated the more defensive paginated variant.
- `TestAccResourcePrebuiltRulesDefaultSpaceID` is left unchanged, as both the research comment and the
  human direction agree it should be (it targets the real default space, is create-only, and carries
  no custom-space version constraint).

No contradiction between the issue body/comments and the research comment's recommendation was found;
the human direction narrows implementation choices within the recommended approach rather than
overriding its spine.

## Goals / Non-Goals

**Goals:**
- Remove `TestAccResourcePrebuiltRules/default`'s dependency on the shared Kibana `default` space, so
  it cannot collide with any other acceptance test (in particular `elastic_defend_integration_policy`)
  regardless of shard layout or execution timing.
- Make `deleteSingleDetectionRule`'s rule selection deterministic and safe: always select a rule
  tracked by the `_status` endpoint, and fail the test clearly (not panic with an index-out-of-range)
  when no eligible rule exists.
- Assert the actual `_status` counter deltas the delete/reinstall cycle is supposed to produce, not
  just "the plan is non-empty", so a future regression in rule selection is caught even if some other
  counter happens to produce a nonzero plan diff.
- Remove the 9.4.x/9.5.x `prebuiltRulesInSpaceConstraints` skip: the failure it guarded against was a
  fixture ordering race (see Decision 2), fixed by wiring the install resource to the space resource.

**Non-Goals:**
- Hard-coding a known bundled `rule_id` (explicitly out of scope per human direction).
- A reusable paginated-rule-selector helper or a unit test for one (explicitly out of scope per human
  direction).
- Any change to the targeted-testacc shard planner (`scripts/targeted-testacc/`) to co-locate or
  separate specific packages (explicitly out of scope per human direction and the issue's own framing
  — this would mask the test's non-determinism rather than fix it).
- Any change to `elastic_defend_integration_policy`'s install/configuration behavior — the suspected
  side effect (installing detection rules into `default`) is Kibana-server behavior, not something
  this provider's Defend resource controls.
- Any change to `internal/clients/kibanaoapi/prebuilt_rules.go`'s `_find`/`prepackaged` API wrappers —
  no evidence the wrappers themselves are wrong; the bug is confined to the acceptance-test helper.

## Decisions

### 1. Convert the `"default"` table entry to an isolated-space fixture, wired by attribute reference

Add `elasticstack_kibana_space.test` to
`testdata/TestAccResourcePrebuiltRules/default/create/main.tf` and update the install resource in
that fixture to reference `elasticstack_kibana_space.test.space_id` instead of `var.space_id`
directly. `testAccResourcePrebuiltRules(t, spaceID)` continues to receive a `spaceID` value (now a
randomly-generated one, `"security_rules" + sdkacctest.RandStringFromCharSet(...)`) and passes it through
`ConfigVariables` as today; the only fixture-level change is that the space itself is now
provider-created rather than assumed to pre-exist.

Using an attribute reference rather than two independent `var.space_id` reads (as `in_space`'s
original fixture did) gives Terraform an explicit dependency edge between the space and the install
resource, matching the convention already used by `security_detection_rule`'s
`..._QueryMinimalWithSpace` fixture and the APM `source_map` space fixture. This also means the
`"default"` subtest's name no longer refers to the Kibana `default` space. It keeps its name (it is
referenced by name in the issue and CI history) and gets a code comment noting it no longer targets
the Kibana `default` space.

The `"in_space"` table entry is removed: once `"default"` runs in its own random space with the same
fixture, the two were byte-identical and ran the same three-step scenario twice, doubling the cost for
no extra coverage.

Why: this directly removes the shared-space dependency that makes the collision possible in the first
place, independent of execution timing between the two test binaries, and reuses the
existing in-package pattern (random space ID plus a space resource) rather than inventing a new one.

Trade-off, acknowledged: after this change, no test in this package exercises a prebuilt-rule
delete-and-reinstall cycle against the literal Kibana `default` space.
`TestAccResourcePrebuiltRulesDefaultSpaceID` still exercises default-space *install* behavior, but it
is single-step and create-only. This loss is accepted because reproducing the collision safely in the
real default space (with Defend potentially present) is the exact problem being fixed.

### 2. Remove `prebuiltRulesInSpaceConstraints`; fix the root cause with an attribute reference

`prebuiltRulesInSpaceConstraints` (`< 9.4.0` or `>= 9.6.0-0`) skipped the `"in_space"` entry (since removed as a duplicate) and
`TestAccResourcePrebuiltRulesSpaceIDForcesReplace` on 9.4.x/9.5.x, attributing a 400 from
`PUT /s/{space}/api/detection_engine/rules/prepackaged` to a Kibana bug (`elastic/kibana#285497`).
Investigation showed the 400 ("deprecated rule stub ... is not a valid detection engine rule") is what
Kibana returns when the target space does not exist. It reproduces on 9.5.5 and 9.6.0 with a plain
`PUT` to a missing space, while the same call to an existing space returns 200 on both. The old
`in_space` fixture read `var.space_id` independently for `elasticstack_kibana_space.test` and the
install resource, so Terraform could run the install before the space was created. Using
`space_id = elasticstack_kibana_space.test.space_id` in the remaining `default` fixture creates the
dependency edge, and the version guard is no longer needed. `TestAccResourcePrebuiltRulesSpaceIDForcesReplace` already used
`depends_on`, so only its guard is removed.

### 3. Deterministic rule selection: single large-`per_page` request, first eligible rule, explicit failure on none found

Replace the unfiltered `FindRulesWithResponse(ctx, &kbapi.FindRulesParams{}, ...)` call and
`Data[0]` index with a single call using `PerPage` of `500`, then iterate `resp.JSON200.Data` and
select the first entry whose `rule_source.type` is `external` or whose `immutable` field (deprecated in the generated client; the
`rule_source` check is the fallback if a Kibana version stops returning it) (accessed the same way the existing code already accesses `id` — marshal the
union-typed `SecurityDetectionsAPIRuleResponse` entry to JSON and unmarshal into a `map[string]any`,
since the generated client models this field as a discriminated union with no direct struct field
access) is `true`. If no such rule is found, fail the test immediately with a descriptive assertion (e.g. `require.True` or `require.NotEmpty`; or an
equivalent assertion with a descriptive message identifying the space and rule count), replacing the
current unchecked `Data[0]` access that would otherwise panic with an index-out-of-range on an empty
page.

This is correct without pagination because, after Decision 1, the subtest's own space is isolated: the
install resource's prepackaged install is the only writer of rules into that space for the duration of
the test, so the first page is expected to contain an eligible rule. Pagination
and a dedicated selector-helper unit test (to exercise a multi-page scenario) remain available as a
future enhancement but are out of scope per human direction.

Why `immutable` and not `rule_source` or a hard-coded `rule_id`: `immutable` is already present on the
rule-response schema, requires no new hard-coded data point that must stay valid across 8.14.3,
8.15.5, and 8.16.6, and — critically — the ambiguity the research comment raised about whether
`immutable` also matches EPR/Fleet-installed rules (and thus wouldn't safely distinguish "bundled" from
"EPR-installed" in a *shared* space) does not apply here, because Decision 1 already removes any
EPR/Fleet-installed rule from this subtest's space entirely. The selector only needs to be correct
relative to the bundled prepackaged set itself, not robust against third-party rules — see Open
question on whether `immutable`/`rule_source` distinguish the two, which remains unresolved but
non-blocking for this reason.

### 4. Assert the `_status` delta directly around the delete step

Inside the step 2 `PreConfig` (step 2 is `PlanOnly`, so `Check` functions do not run), before calling
`deleteSingleDetectionRule`, read `_status` (via `kibanaoapi.GetPrebuiltRulesStatus` with the client
from `clients.NewAcceptanceTestingKibanaScopedClient()`, scoped to the subtest's space) and capture
all five counters. After the delete, poll `_status` (for up to 30 seconds, to tolerate counter lag behind the
rule delete) until it shows:
`rules_not_installed` increased by exactly 1, `rules_installed` decreased by exactly 1, and
`rules_not_updated`, `timelines_not_installed`, and `timelines_not_updated` unchanged from their
pre-delete values, failing with the last mismatch otherwise. This supplements the current
step 2 assertion, which only checks `ExpectNonEmptyPlan: true` via the Terraform plan.

Why: this is what actually proves the selected rule was a tracked, bundled prebuilt rule — not merely
that *some* diff appeared, which the empty-plan bug demonstrated is an insufficient check. Step 3's
existing post-reinstall assertions (counters return to their pre-delete values) are unaffected by this
change.

## Risks / Trade-offs

- **No multi-page defense.** If a future change to the bundled prepackaged rule set, or to Kibana's
  default install behavior, ever pushes the bundled rule count above the chosen `per_page` value, the
  single-request selector could miss an eligible rule that exists only on a later page and
  fail the test with "no eligible rule found" even though one exists. This is accepted per the
  human-direction scope cut (no paginated-selector helper); a sufficiently large `per_page` (e.g. 500)
  makes this practically unlikely for the foreseeable bundled rule-set size.
- **Isolated space no longer covers the literal Kibana `default` space for the delete/reinstall flow**,
  as noted in Decision 1 — accepted trade-off, already covered above.
- **The underlying causal mechanism (Defend → EPR rule installation into `default`) remains
  unconfirmed** — see Open questions. The fix (isolating `prebuilt_rules`'s own calls to a dedicated
  space) is correct regardless of the exact mechanism, since it removes this subtest's exposure to any
  default-space side effect from any source, not just the suspected one.

## Open questions

- Does installing `elastic_defend_integration_policy` on Stack 8.14–8.16 actually cause Kibana to
  install `security_detection_engine`/"Endpoint Security (Elastic Defend)" prebuilt rules into the
  `default` space? Neither the repo nor current elastic.co docs confirm this; it is inferred only
  from the issue author's CI log excerpt. Not blocking for Approach B (space isolation is correct
  regardless of the exact mechanism, since it removes shared-space exposure to any default-space
  side effect), but it does matter for Approach A alone, whose value is otherwise just "delete a
  better-chosen rule in a space something else might still be mutating."
- Is there a bundled prebuilt `rule_id` guaranteed to exist across 8.14.3, 8.15.5, and 8.16.6 that
  Approach A could hard-code, or must the fix instead filter `FindRules`'s `Data` client-side on
  `immutable`/`rule_source`? Not covered by the OpenAPI spec (data-dependent, not schema-defined).
- Do `immutable` and `rule_source` reliably distinguish "bundled prebuilt" from "Fleet/EPR-package
  prebuilt" rules, or do EPR-delivered rules also report `immutable: true` / `rule_source:
  external` (same as CLI/UI-installed prebuilt rules)? The spec's prose suggests the latter, which
  would mean Approach A's filter-based variant still needs a `rule_id`- or `tags`-based
  distinguisher, not just `immutable`.
- Is the `rules_not_installed` behavior of `_status` after deleting a non-bundled (e.g.
  EPR-installed) rule actually "unchanged" (producing the empty plan), as the issue theorizes, or
  could the empty plan instead stem from a different mechanism (e.g. `Data[0]` being a duplicate
  rule_id that the resource's refresh dedupes)? Not confirmed by docs or repo; would benefit from a
  reproduction against a real 8.14–8.16 stack with Defend installed.
