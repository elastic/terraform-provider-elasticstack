## Why

`TestAccResourcePrebuiltRules/default` (`internal/kibana/prebuilt_rules`) fails deterministically on
Elastic Stack 8.14.3, 8.15.5 and 8.16.6 whenever the targeted-testacc selector places it in the same
shard as `internal/fleet/elastic_defend_integration_policy`:

```
acc_test.go:119: Step 2/3 error: Expected a non-empty plan, but got an empty refresh plan
```

Two bugs combine to cause this:

1. The `default` subtest runs against the literal Kibana `default` space, which `elastic_defend_integration_policy`'s
   acceptance test also writes into (installing Elastic Defend causes additional detection rules to
   appear in `default` on 8.14–8.16). When both packages run concurrently in one shard — which
   happens whenever a PR trips `forceAllPrefixes` in the targeted-testacc selector and the resulting
   2-way split happens to co-locate them — `prebuilt_rules`'s test and Defend's test both mutate the
   same space.
2. `deleteSingleDetectionRule` (`internal/kibana/prebuilt_rules/acc_test.go`) calls `FindRulesWithResponse`
   with no filter, sort, or paging, and unconditionally deletes `Data[0]`. With more than one rule
   present (e.g. Defend/EPR-installed rules alongside the bundled prepackaged set), `Data[0]` is an
   arbitrary rule from the first (default `per_page=20`) page — not necessarily a bundled prebuilt
   rule the `_status` endpoint tracks. Deleting the wrong rule leaves all four `ModifyPlan`-relevant
   counters at zero, so step 2's `ExpectNonEmptyPlan: true` gets an empty plan.

`TestAccResourcePrebuiltRules/in_space` already uses an isolated, randomly-named space and does not
hit this; only the `default`-named subtest is affected.

Any PR that trips force-all shard selection can hit this depending on how the 2-way split lands,
blocking the `Provider Gate` for unrelated changes (re-running does not help, since the failure is
deterministic given the shard layout).

## What Changes

- Move the `"default"`-named subtest of `TestAccResourcePrebuiltRules` off the literal Kibana
  `default` space and onto its own isolated space, created in the fixture via
  `elasticstack_kibana_space.test` and wired to the install resource through an attribute reference
  (`space_id = elasticstack_kibana_space.test.space_id`), the same pattern already used by
  `security_detection_rule`'s `..._QueryMinimalWithSpace` fixture. This removes the shared-space
  dependency with `elastic_defend_integration_policy` entirely, regardless of install/execution
  timing.
- Remove the `prebuiltRulesInSpaceConstraints` version guard (`< 9.4.0` or `>= 9.6.0-0`) from the
  prebuilt-rules acceptance tests. The 9.4.x/9.5.x "custom-space install failure"
  (`elastic/kibana#285497`) was a Terraform ordering race: the `in_space` fixture read
  `var.space_id` for both the space and the install resource, so the install could run before the
  space existed, and Kibana returns that 400 for a non-existent space. Wiring the install resource to
  `elasticstack_kibana_space.test.space_id` in both fixtures removes the race, so the tests run on
  all supported versions (verified on 9.5.5 and 9.6.x).
- Make `deleteSingleDetectionRule` select a rule deterministically: request a single page
  (e.g. `per_page=500`), and pick the first rule with `immutable == true` or
  `rule_source.type == "external"`, failing the test with a
  descriptive assertion message instead of indexing `Data[0]` directly. This is correct
  once the subtest's own space is no longer also written to by anything else.
- Strengthen the subtest's assertions around the delete/reinstall cycle to check the `_status` delta
  directly, inside the step 2 `PreConfig`: after `deleteSingleDetectionRule` runs, `rules_not_installed` increases by exactly 1 and
  `rules_installed` decreases by exactly 1 relative to the pre-delete values, and the other `_status`
  counters (`rules_not_updated`, `timelines_not_installed`, `timelines_not_updated`) are unchanged —
  rather than only checking that the plan is non-empty.
- `TestAccResourcePrebuiltRulesDefaultSpaceID` is left unchanged: it already targets the real default
  space and is create-only (no destructive delete/reinstall cycle).

Not breaking: this is an acceptance-test-only change. No Terraform schema, resource behavior, or
version-support contract of `elasticstack_kibana_install_prebuilt_rules` changes.

## Out of Scope

- Hard-coding a known bundled `rule_id` as an alternative selection strategy.
- Extracting a reusable paginated-rule-selector helper (and a unit test for it) for use beyond this
  test.
- Changing the targeted-testacc shard planner (`scripts/targeted-testacc/`) to keep
  `elastic_defend_integration_policy` and `prebuilt_rules` on separate shards. That would mask the
  test's non-determinism rather than remove it.

## Capabilities

### New Capabilities

_None — this adds an acceptance-test isolation requirement to an existing test-practices capability._

### Modified Capabilities

- `acceptance-test-isolation`: adds REQ-ACC-003 (`TestAccResourcePrebuiltRules`'s `"default"` subtest
  runs against an isolated, dedicated Kibana space wired by attribute reference, not the literal
  `default` space, and no prebuilt-rules test is skipped by a custom-space version constraint; the
  redundant `"in_space"` entry is removed) and REQ-ACC-004 (`deleteSingleDetectionRule` selects
  a rule deterministically and the test asserts the resulting `_status` counter delta).

## Impact

- `internal/kibana/prebuilt_rules/acc_test.go`: `deleteSingleDetectionRule` deterministic selection
  and an explicit failure path; `TestAccResourcePrebuiltRules`'s `"default"` table entry is
  isolated, and the `prebuiltRulesInSpaceConstraints` guard and its unit test are removed (the tests
  now run on 9.4.x/9.5.x too); `testAccResourcePrebuiltRules` gains `_status`
  delta assertions around the delete step.
- `internal/kibana/prebuilt_rules/testdata/TestAccResourcePrebuiltRules/default/create/main.tf`: adds
  an `elasticstack_kibana_space.test` resource and wires the install resource's `space_id` to
  `elasticstack_kibana_space.test.space_id`.
- No changes to `internal/kibana/prebuilt_rules/resource.go`, `models.go`, or any other provider
  source.
