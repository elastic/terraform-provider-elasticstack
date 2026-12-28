## ADDED Requirements

### Requirement: Every version-comparing skip entry point ignores prerelease segments

`SkipIfUnsupported`, `SkipIfUnsupportedConstraints`, `SkipIfUnsupportedAnyConstraints`,
`CheckIfVersionIsUnsupported`, `CheckIfVersionIsSupported` and `CheckIfVersionMeetsConstraints` in
`internal/versionutils` SHALL compare the release core of the server version (prerelease and build
metadata removed) with the minimum or constraints. Flavor handling and per-step `SkipFunc` semantics
SHALL be unchanged.

#### Scenario: Snapshot server is not skipped at its own release version

- **GIVEN** a server reporting `9.7.0-SNAPSHOT` and a minimum of `9.7.0`
- **WHEN** any of the six entry points evaluates the gate
- **THEN** it SHALL treat the server as supported

#### Scenario: Older server is still skipped

- **GIVEN** a server reporting `9.6.9` and a minimum of `9.7.0`
- **WHEN** any of the six entry points evaluates the gate
- **THEN** it SHALL treat the server as unsupported

#### Scenario: Serverless handling is unchanged

- **GIVEN** a serverless cluster
- **WHEN** a `SkipIfUnsupported*` helper evaluates a minimum version
- **THEN** it SHALL NOT skip on version grounds, as before
- **AND** `CheckIfVersionIsSupported` SHALL still skip on serverless, as before
