## ADDED Requirements

### Requirement: Shared helper drives unset, empty, set and removed steps

`internal/acctest` SHALL provide a helper that, given a resource address, an attribute path and four
`ConfigDirectory` configs supplied by the calling resource, returns four sequential test steps
(unset, empty, set, removed). Each step SHALL assert an empty plan after apply and refresh, and a
failure SHALL name the step.

#### Scenario: Drift-free attribute passes

- **GIVEN** an attribute that round-trips through all four states
- **WHEN** the steps run
- **THEN** every post-apply plan SHALL be empty and the test SHALL pass

#### Scenario: Drift fails and names the step

- **GIVEN** a fixture that stores an unset attribute as an empty value (the #2759 shape)
- **WHEN** the steps run
- **THEN** the unset step SHALL fail and the message SHALL identify it

### Requirement: Resource tests own their configs

Configs SHALL live in the calling resource's `testdata/<TestName>/{unset,empty,set,removed}/` and be
referenced through `acctest.NamedTestCaseDirectory`. The helper SHALL NOT generate HCL.

#### Scenario: Snapshot repository adopts the helper

- **GIVEN** the snapshot-repository `s3.base_path` attribute
- **WHEN** its acceptance test uses the helper
- **THEN** it SHALL contain no hand-written empty-plan checks for those four steps
