## ADDED Requirements

### Requirement: Shared helper drives unset/empty/set/removed with an empty plan at each step

`internal/acctest` SHALL expose one shared acceptance-test helper that, given a target optional
attribute and caller-supplied configuration for each of four states (unset, empty, set, removed),
runs those four states as sequential Terraform apply steps and asserts the plan is empty
immediately after each step's apply.

#### Scenario: Helper passes when every transition is drift-free

- **GIVEN** a resource whose optional attribute round-trips correctly through unset, empty, set,
  and removed
- **WHEN** the helper runs the four-step sequence against that resource
- **THEN** every step's post-apply plan SHALL be empty and the overall test SHALL pass

#### Scenario: Helper fails when a transition leaves a non-empty plan

- **GIVEN** a resource whose optional attribute is stored as an empty object instead of null when
  unset (the bug class fixed by, for example, #2759)
- **WHEN** the helper runs the four-step sequence against that resource
- **THEN** the "unset" step's post-apply plan SHALL be non-empty and the helper SHALL fail the test
  with a message identifying which of the four steps produced drift

#### Scenario: Helper covers the removed-attribute transition

- **GIVEN** a resource previously applied with the attribute set to a non-default value
- **WHEN** the helper's "removed" step applies a configuration that omits the attribute entirely
- **THEN** the post-apply plan SHALL be empty, confirming the attribute's removal is reconciled the
  same way as never having set it (matching the bug class fixed by, for example, #5495)

### Requirement: Helper is reusable without per-resource boilerplate

A resource's `acc_test.go` SHALL be able to invoke the helper by supplying only resource-specific
configuration (for example, via the existing `testdata/<test>/<step>` directory convention), without
re-implementing the four-step sequence or its empty-plan assertions.

#### Scenario: Adopting resource needs no custom plan-check code

- **GIVEN** a resource's acceptance test calls the shared helper with its four config variants
- **WHEN** the test is reviewed
- **THEN** the test file SHALL contain no bespoke `ConfigPlanChecks` or manual plan-diff assertions
  duplicating the helper's own empty-plan checks
