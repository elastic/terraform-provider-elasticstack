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
SHALL feed `""` for each listed field and assert `null` afterwards, for `PriorSchema` upgraders as well as raw-state ones (typed prior state is decoded from the same input). Each output path SHALL name an attribute of the current schema, and an unknown value SHALL NOT count as null. Other string fields SHALL NOT be
asserted, and ordinary empty strings MAY be preserved.

#### Scenario: Conforming upgrader passes

- **GIVEN** an upgrader that nullifies its listed fields
- **WHEN** the test runs
- **THEN** it SHALL pass

#### Scenario: Non-conforming upgrader fails with a cause

- **GIVEN** an upgrader that leaves a listed field as `""`
- **WHEN** the test runs
- **THEN** it SHALL fail naming the resource, version and field

### Requirement: Known-nonconforming upgraders use an issue-scoped allowlist

The test data SHALL provide an allowlist of known-nonconforming upgraders, where each entry SHALL carry a tracking issue number. The test SHALL fail if an allowlisted upgrader now conforms, so the entry is removed once the upgrader is fixed.

#### Scenario: Allowlisted upgrader is tolerated

- **GIVEN** a non-conforming upgrader with an allowlist entry naming an issue
- **WHEN** the test runs
- **THEN** it SHALL NOT fail for that upgrader

#### Scenario: Entry without an issue is rejected

- **GIVEN** an allowlist entry with no issue number
- **WHEN** the test runs
- **THEN** it SHALL fail

#### Scenario: Fixed upgrader forces entry removal

- **GIVEN** an allowlisted upgrader that now conforms
- **WHEN** the test runs
- **THEN** it SHALL fail and name the stale entry
