## ADDED Requirements

### Requirement: Shared helper drives unset, empty, set and removed steps

`internal/acctest` SHALL provide a helper that, given a resource address, an attribute path and four
`ConfigDirectory` configs supplied by the calling resource, returns four sequential test steps
(unset, empty, set, removed). The attribute path SHALL be used to build a per-step state assertion on
that attribute in the given resource. Each step SHALL assert an empty plan after apply and refresh in
addition to its value assertion, and a failure SHALL name the step.

#### Scenario: Drift-free attribute passes

- **GIVEN** an Optional-only attribute that round-trips through all four states
- **WHEN** the steps run
- **THEN** every post-apply plan SHALL be empty and the test SHALL pass

#### Scenario: Per-step values are asserted

- **GIVEN** the four steps for an Optional-only attribute
- **WHEN** they run
- **THEN** the unset step SHALL require the attribute to be null in state
- **AND** the empty step SHALL require `""`
- **AND** the set step SHALL require the caller-supplied value
- **AND** the removed step SHALL require the attribute to be null in state again

#### Scenario: Drift fails and names the step

- **GIVEN** a fixture that stores an unset attribute as an empty value (the #2759 shape)
- **WHEN** the steps' state checks run, whether in a unit test over the returned steps with a fake
  state or in an acceptance test
- **THEN** the unset step SHALL fail and the message SHALL identify it

### Requirement: Helper SHALL be scoped for computed attributes

The helper SHALL document that the empty and removed steps apply only to Optional-only attributes.
For an Optional+Computed attribute (for example `s3.base_path`) the caller SHALL use the unset and set
steps only and supply its own expected value for unset, because null-in-state and an empty plan after
removal do not prove drift-freedom for a server-populated value.

#### Scenario: Computed attribute is not given a removed step

- **GIVEN** an attribute that is Optional and Computed
- **WHEN** a caller adopts the helper
- **THEN** it SHALL NOT use the removed step as evidence of correctness for that attribute

### Requirement: Resource tests own their configs

Configs SHALL live in the calling resource's `testdata/<TestName>/{unset,empty,set,removed}/` and be
referenced through `acctest.NamedTestCaseDirectory`. The helper SHALL NOT generate HCL.

#### Scenario: Spaces resource adopts the helper

- **GIVEN** the Optional-only `description` attribute of `elasticstack_kibana_space`
- **WHEN** a new acceptance test uses the helper
- **THEN** it SHALL contain no hand-written empty-plan checks for those four steps
