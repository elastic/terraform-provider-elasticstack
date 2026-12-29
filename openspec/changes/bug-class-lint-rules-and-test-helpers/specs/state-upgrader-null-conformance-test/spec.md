## ADDED Requirements

### Requirement: Every registered state upgrader is exercised

A registry-wide conformance test SHALL discover state upgraders from the provider's registered resources and run each
through its real contract, supporting both `PriorSchema`-based upgraders (typed `req.State`) and
raw-state upgraders (`req.RawState`), and reading the result from `resp.State` or `resp.DynamicValue`,
whichever the upgrader sets.

#### Scenario: New upgrader is noticed

- **GIVEN** a resource gains a state upgrader that has no entry in the test's field list
- **WHEN** the test runs
- **THEN** it SHALL fail and name the resource and version

### Requirement: Listed JSON fields upgrade from empty string to null

For each upgrader the test data SHALL list explicitly which fields are legacy JSON fields. The test
SHALL feed `""` for each listed field and assert `null` afterwards. Other string fields SHALL NOT be
asserted, and ordinary empty strings MAY be preserved.

#### Scenario: Conforming upgrader passes

- **GIVEN** an upgrader that nullifies its listed fields
- **WHEN** the test runs
- **THEN** it SHALL pass

#### Scenario: Non-conforming upgrader fails with a cause

- **GIVEN** an upgrader that leaves a listed field as `""`
- **WHEN** the test runs
- **THEN** it SHALL fail naming the resource, version and field
