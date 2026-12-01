## ADDED Requirements

### Requirement: Isolated Kibana space for `TestAccResourcePrebuiltRules/default` (REQ-ACC-003)

The `"default"`-named subtest of `TestAccResourcePrebuiltRules` (`internal/kibana/prebuilt_rules`)
SHALL install prebuilt rules into a dedicated, randomly-generated Kibana space created via an
`elasticstack_kibana_space.test` resource in its Terraform fixture, rather than the literal Kibana
`default` space. The install resource in that fixture SHALL reference the space through an attribute
reference (`space_id = elasticstack_kibana_space.test.space_id`), not an independently-read
`var.space_id`. The `"default"` table entry SHALL apply the same version constraints as the
`"in_space"` table entry (`prebuiltRulesInSpaceConstraints`), since both now install the full
prepackaged rule set into a new custom space. `TestAccResourcePrebuiltRulesDefaultSpaceID` is
unaffected by this requirement and SHALL continue to target the literal Kibana `default` space with
no custom-space version constraint.

#### Scenario: Default subtest does not share the Kibana default space

- **GIVEN** `TestAccResourcePrebuiltRules`'s `"default"` table entry
- **WHEN** the fixture is applied
- **THEN** the prebuilt rules install resource SHALL target a dedicated space created by
  `elasticstack_kibana_space.test` in that same fixture, not the literal `"default"` space

#### Scenario: Concurrent Defend test does not perturb the isolated subtest

- **GIVEN** `TestAccResourcePrebuiltRules/default` and `internal/fleet/elastic_defend_integration_policy`'s
  acceptance test run concurrently in the same shard against one shared Kibana instance
- **WHEN** the Defend test installs or modifies detection rules in the literal `default` space
- **THEN** `TestAccResourcePrebuiltRules/default`'s isolated space SHALL NOT be affected, since its
  fixture never targets `default`

#### Scenario: `in_space`-style version constraint applies to the converted default entry

- **GIVEN** the Elastic Stack version under test matches 9.4.x or 9.5.x (the known custom-space
  install-failure range, `elastic/kibana#285497`)
- **WHEN** `TestAccResourcePrebuiltRules`'s `"default"` table entry would otherwise run
- **THEN** the subtest SHALL be skipped, identically to how `"in_space"` is skipped on those versions

#### Scenario: `TestAccResourcePrebuiltRulesDefaultSpaceID` is unaffected

- **GIVEN** `TestAccResourcePrebuiltRulesDefaultSpaceID`
- **WHEN** it runs
- **THEN** it SHALL continue to target the literal Kibana `default` space
- **AND** it SHALL NOT apply `prebuiltRulesInSpaceConstraints` or any other custom-space version
  constraint

### Requirement: Deterministic rule selection and `_status` delta assertion in `deleteSingleDetectionRule` (REQ-ACC-004)

Within the isolated space (REQ-ACC-003), `deleteSingleDetectionRule` SHALL select the rule it
deletes deterministically: it SHALL request rules with a `per_page` large enough to return the full
bundled prepackaged rule set in a single page, and SHALL select the first rule in the response whose
`immutable` field is `true`. If no such rule is found, the test SHALL fail immediately with a clear
assertion failure (e.g. `require.NotEmpty`) rather than indexing into an empty or arbitrary result.

`TestAccResourcePrebuiltRules` SHALL assert the `_status` counter delta produced by the delete
directly: immediately after `deleteSingleDetectionRule` runs, `rules_not_installed` SHALL have
increased by exactly 1 and `rules_installed` SHALL have decreased by exactly 1 relative to their
values before the delete, and `rules_not_updated`, `timelines_not_installed`, and
`timelines_not_updated` SHALL be unchanged from their pre-delete values.

#### Scenario: Deterministic rule selection picks a tracked, bundled rule

- **GIVEN** the isolated space contains the full bundled prepackaged rule set and no other rules
- **WHEN** `deleteSingleDetectionRule` runs
- **THEN** it SHALL select and delete a rule with `immutable == true`
- **AND** the subsequent `_status` read SHALL show `rules_not_installed` increased by exactly 1 and
  `rules_installed` decreased by exactly 1, with `rules_not_updated`, `timelines_not_installed`, and
  `timelines_not_updated` unchanged

#### Scenario: No eligible rule fails the test clearly

- **GIVEN** `FindRules` returns a page with no rule where `immutable == true`
- **WHEN** `deleteSingleDetectionRule` runs
- **THEN** the test SHALL fail with a descriptive assertion failure (e.g. `require.NotEmpty`)
- **AND** the test SHALL NOT panic with an index-out-of-range error
