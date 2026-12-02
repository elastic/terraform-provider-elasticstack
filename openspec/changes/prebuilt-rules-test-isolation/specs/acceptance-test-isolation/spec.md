## ADDED Requirements

### Requirement: Isolated Kibana spaces and no custom-space version skips for prebuilt-rules acceptance tests (REQ-ACC-003)

The `"default"`-named subtest of `TestAccResourcePrebuiltRules` (`internal/kibana/prebuilt_rules`)
SHALL install prebuilt rules into a dedicated, randomly-generated Kibana space created via an
`elasticstack_kibana_space.test` resource in its Terraform fixture, rather than the literal Kibana
`default` space. The install resource in that fixture SHALL reference the space through an attribute
reference (`space_id = elasticstack_kibana_space.test.space_id`), not an independently-read
`var.space_id`, so that Terraform creates the space before installing into it. No test in
`internal/kibana/prebuilt_rules` SHALL be skipped by a version constraint specific to custom spaces.
`TestAccResourcePrebuiltRulesDefaultSpaceID` is unaffected by this requirement and SHALL continue to
target the literal Kibana `default` space.

#### Scenario: Default subtest does not share the Kibana default space

- **GIVEN** `TestAccResourcePrebuiltRules`'s `"default"` subtest
- **WHEN** the fixture is applied
- **THEN** the prebuilt rules install resource SHALL target a dedicated space created by
  `elasticstack_kibana_space.test` in that same fixture, not the literal `"default"` space

#### Scenario: Fixture never targets the literal default space

- **GIVEN** `TestAccResourcePrebuiltRules`'s `"default"` subtest
- **WHEN** its fixture is inspected
- **THEN** the install resource's `space_id` SHALL NOT resolve to the literal `"default"` space

#### Scenario: Install is ordered after space creation

- **GIVEN** any fixture in `internal/kibana/prebuilt_rules` that installs prebuilt rules into a space
  created by the same fixture (including the `"default"` subtest and `TestAccResourcePrebuiltRulesSpaceIDForcesReplace`)
- **WHEN** the fixture is applied on any supported stack version, including 9.4.x and 9.5.x
- **THEN** the space SHALL be created before the install resource runs
- **AND** the test SHALL NOT be skipped by a custom-space version constraint

#### Scenario: `TestAccResourcePrebuiltRulesDefaultSpaceID` is unaffected

- **GIVEN** `TestAccResourcePrebuiltRulesDefaultSpaceID`
- **WHEN** it runs
- **THEN** it SHALL continue to target the literal Kibana `default` space
- **AND** it SHALL NOT apply any custom-space version constraint

### Requirement: Deterministic rule selection and `_status` delta assertion in `deleteSingleDetectionRule` (REQ-ACC-004)

Within the isolated space (REQ-ACC-003), `deleteSingleDetectionRule` SHALL select the rule it
deletes deterministically: it SHALL request a single page of rules (e.g. `per_page=500`) and SHALL select the first rule in the
response whose `immutable` field is `true` or whose `rule_source.type` is `external`. If no such rule is found, the test SHALL fail immediately with a clear
assertion failure (e.g. `require.NotEmpty`) rather than indexing into an empty or arbitrary result.

`TestAccResourcePrebuiltRules` SHALL assert the `_status` counter delta produced by the delete
directly, within the step 2 `PreConfig` (step 2 is `PlanOnly`, so `Check` functions do not run): after `deleteSingleDetectionRule` runs (polling `_status` for up to 30 seconds to tolerate counter lag), `rules_not_installed` SHALL have
increased by exactly 1 and `rules_installed` SHALL have decreased by exactly 1 relative to their
values before the delete, and `rules_not_updated`, `timelines_not_installed`, and
`timelines_not_updated` SHALL be unchanged from their pre-delete values.

#### Scenario: Deterministic rule selection picks a tracked, bundled rule

- **GIVEN** the isolated space contains the full bundled prepackaged rule set and no other rules
- **WHEN** `deleteSingleDetectionRule` runs
- **THEN** it SHALL select and delete a rule with `immutable == true` or `rule_source.type == "external"`
- **AND** the subsequent `_status` read SHALL show `rules_not_installed` increased by exactly 1 and
  `rules_installed` decreased by exactly 1, with `rules_not_updated`, `timelines_not_installed`, and
  `timelines_not_updated` unchanged

#### Scenario: No eligible rule fails the test clearly

- **GIVEN** `FindRules` returns a page with no rule where `immutable == true` or `rule_source.type == "external"`
- **WHEN** `deleteSingleDetectionRule` runs
- **THEN** the test SHALL fail with a descriptive assertion failure (e.g. `require.NotEmpty`)
- **AND** the test SHALL NOT panic with an index-out-of-range error
