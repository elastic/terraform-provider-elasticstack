## ADDED Requirements

### Requirement: Version-skip helper is `-SNAPSHOT`-safe

`internal/versionutils.SkipIfUnsupported`, `SkipIfUnsupportedConstraints`, and
`SkipIfUnsupportedAnyConstraints` SHALL compare the acceptance server's version against a minimum
version or constraint set using each version's release core (prerelease and build-metadata
segments stripped), so that a server reporting a `-SNAPSHOT` prerelease build of a version is
treated as equal to that version's GA release for the purpose of these skip checks.

#### Scenario: A `-SNAPSHOT` server build is not skipped below its own GA version

- **GIVEN** the acceptance Elasticsearch server reports version `9.5.0-SNAPSHOT`
- **AND** a test calls `versionutils.SkipIfUnsupported(t, version.Must(version.NewVersion("9.5.0")),
  versionutils.FlavorAny)`
- **WHEN** the test runs
- **THEN** the test SHALL NOT be skipped

#### Scenario: A server build below the minimum is still skipped

- **GIVEN** the acceptance Elasticsearch server reports version `9.4.9`
- **AND** a test calls `versionutils.SkipIfUnsupported(t, version.Must(version.NewVersion("9.5.0")),
  versionutils.FlavorAny)`
- **WHEN** the test runs
- **THEN** the test SHALL be skipped

#### Scenario: Serverless clusters remain exempt from version checks

- **GIVEN** the acceptance cluster reports a serverless build flavor
- **AND** a test calls `versionutils.SkipIfUnsupported` with any `minVersion`
- **WHEN** the test runs
- **THEN** the test SHALL NOT be skipped on version grounds, matching existing behavior

### Requirement: Ban hand-rolled version comparisons outside the helper package

A `golangci-lint` custom analyzer named `handrolledversioncomparelint` SHALL flag a call to
`Compare`, `LessThan`, `LessThanOrEqual`, `GreaterThan`, or `GreaterThanOrEqual` on a value of type
`*github.com/hashicorp/go-version.Version` in any file outside `internal/versionutils/`.
Construction calls (`version.NewVersion`, `version.Must`) SHALL NOT be flagged.

#### Scenario: Hand-rolled skip-gating comparison is flagged

- **GIVEN** a test file outside `internal/versionutils/` calling `serverVersion.LessThan(minVersion)`
  to decide whether to call `t.Skip(...)`
- **WHEN** `handrolledversioncomparelint` analyzes the enclosing package
- **THEN** the analyzer SHALL report a diagnostic at the `.LessThan(...)` call

#### Scenario: Version construction is not flagged

- **GIVEN** a test file calling `version.Must(version.NewVersion("8.10.0"))` to build a `minVersion`
  value passed to `versionutils.SkipIfUnsupported`
- **WHEN** `handrolledversioncomparelint` analyzes the enclosing package
- **THEN** the analyzer SHALL NOT report a diagnostic for the construction call

#### Scenario: Comparisons inside `internal/versionutils` are not flagged

- **GIVEN** a comparison call inside `internal/versionutils/testutils.go` itself
- **WHEN** `handrolledversioncomparelint` analyzes that package
- **THEN** the analyzer SHALL NOT report a diagnostic, since this package is the one allowed
  implementation of the comparison

### Requirement: Existing violations are migrated or explicitly allowlisted

Every hand-rolled comparison the analyzer currently matches under `internal/` SHALL either be
migrated to call a `versionutils` skip function (when it gates test execution on server version) or
carry a `//nolint:handrolledversioncomparelint` comment with a one-line reason (when the comparison
is itself the subject under test, not a skip gate).

#### Scenario: `make check-lint` passes on `main` the day this change merges

- **GIVEN** `handrolledversioncomparelint` is enabled in `.golangci.yaml`
- **WHEN** `make check-lint` runs against the repository state this change merges on top of
- **THEN** the run SHALL report zero unallowlisted violations
