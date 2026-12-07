# Spec Delta

## ADDED Requirements

### Requirement: Import support

The resource SHALL support `terraform import` of an installed integration package, identified by an import id that names the package, its version and, when space-aware installation applies, its space. After import, state SHALL hold the package `name`, `version` and `space_id` as read from Fleet, so that a matching configuration plans no change. An import id that does not name an installed package SHALL produce an error diagnostic.

#### Scenario: Import an installed package

- **GIVEN** the `system` package version `1.60.0` is installed in Fleet
- **WHEN** it is imported with the import id for that package and version
- **THEN** state holds `name = "system"` and `version = "1.60.0"`
- **AND** planning a configuration that declares the same package and version shows no changes

#### Scenario: Import a package installed in a non-default space

- **GIVEN** a package is installed in Fleet for space `ops` on a stack with space-aware Fleet
- **WHEN** it is imported with the import id naming the package, version and space `ops`
- **THEN** state holds that package, version and `space_id = "ops"`

#### Scenario: Package not installed

- **GIVEN** the package named by the import id is not installed
- **WHEN** the import runs
- **THEN** the import fails with an error diagnostic

#### Scenario: Malformed import id

- **GIVEN** an import id that does not match the documented format
- **WHEN** the import runs
- **THEN** the import fails with an error diagnostic describing the expected format

### Requirement: Existence under strict create

Under `strict_create`, the package SHALL count as existing when it is installed under the configured name (and space) at any version. The "already exists" error SHALL give the import id of the installed version.

#### Scenario: Installed at another version

- **GIVEN** `strict_create = true`
- **AND** the `system` package is installed at version `1.59.0` and not in state
- **WHEN** a configuration declaring `system` at version `1.60.0` is planned
- **THEN** the plan fails with the "already exists" error
- **AND** the error gives the import id of `system` at version `1.59.0`
- **BUT** the installed package is not upgraded
