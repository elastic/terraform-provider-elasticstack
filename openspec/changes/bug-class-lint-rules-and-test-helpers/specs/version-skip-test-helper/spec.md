## ADDED Requirements

### Requirement: Every version-comparing skip helper ignores prerelease segments

`SkipIfUnsupported`, `SkipIfUnsupportedConstraints`, `SkipIfUnsupportedAnyConstraints`,
`CheckIfVersionIsUnsupported`, `CheckIfVersionIsSupported` and `CheckIfVersionMeetsConstraints` in
`internal/versionutils` SHALL compare the release core of the server version (prerelease and build
metadata removed) with the minimum or constraints. Serverless behavior and per-step `SkipFunc`
semantics SHALL be unchanged.

#### Scenario: Snapshot server is not skipped at its own release version

- **GIVEN** a server reporting `9.7.0-SNAPSHOT` and a minimum of `9.7.0`
- **WHEN** any of the six helpers evaluates the gate
- **THEN** it SHALL treat the server as supported

#### Scenario: Older server is still skipped

- **GIVEN** a server reporting `9.6.9` and a minimum of `9.7.0`
- **WHEN** any of the six helpers evaluates the gate
- **THEN** it SHALL treat the server as unsupported

#### Scenario: Serverless remains exempt

- **GIVEN** a serverless cluster
- **WHEN** a skip helper evaluates any minimum version
- **THEN** it SHALL NOT skip on version grounds, as before

### Requirement: Hand-rolled version comparison in test files is flagged

A custom linter `handrolledversioncomparelint`, registered as its own plugin, SHALL flag `Compare`,
`LessThan`, `LessThanOrEqual`, `GreaterThan` and `GreaterThanOrEqual` calls on
`*github.com/hashicorp/go-version.Version` in `_test.go` files outside `internal/versionutils/`. It
SHALL NOT analyze non-test files.

#### Scenario: Test file comparison is flagged

- **GIVEN** a `_test.go` file calling `serverVersion.LessThan(min)`
- **WHEN** the linter runs
- **THEN** it SHALL report a diagnostic

#### Scenario: Production comparison is not flagged

- **GIVEN** a non-test file such as `internal/clients/version_utils.go` calling `GreaterThanOrEqual`
- **WHEN** the linter runs
- **THEN** it SHALL NOT report a diagnostic

#### Scenario: Version construction is not flagged

- **GIVEN** a test calling `version.Must(version.NewVersion("8.10.0"))`
- **WHEN** the linter runs
- **THEN** it SHALL NOT report a diagnostic

### Requirement: Existing test-file sites are classified before enabling

Before the linter is enabled, each existing test-file site SHALL be either migrated (only if it is a
test-level skip gate) or annotated `//nolint:handrolledversioncomparelint` with a reason. Sites that
select expected values, compare constants, implement a step-level `SkipFunc`, or test comparison
logic SHALL NOT be migrated to `SkipIfUnsupported`.

#### Scenario: Clean run

- **GIVEN** the linter is enabled
- **WHEN** `make check-lint` runs
- **THEN** it SHALL report zero unannotated violations
