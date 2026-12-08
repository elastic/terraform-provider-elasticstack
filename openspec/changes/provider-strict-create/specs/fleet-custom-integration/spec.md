# Spec Delta

## ADDED Requirements

### Requirement: Import support

The resource SHALL support `terraform import` of an installed custom package, by an import id naming its name, its version and, for a non-default space, the space. After import, state SHALL hold `package_name`, `package_version` and `space_id` as read from Fleet, and a configuration pointing at that package's archive SHALL plan no creation (it MAY plan an in-place upload, as no checksum is recorded). An id that names no installed package SHALL produce an error diagnostic.

#### Scenario: Import an installed custom package

- **GIVEN** the custom package `acme` version `1.0.0` is installed in Fleet
- **WHEN** it is imported with the import id for that package and version
- **THEN** state holds `package_name = "acme"` and `package_version = "1.0.0"`
- **AND** planning a configuration whose `package_path` points at the `acme` `1.0.0` archive does not propose to create the resource

#### Scenario: Package not installed

- **GIVEN** the package named by the import id is not installed
- **WHEN** the import runs
- **THEN** the import fails with an error diagnostic

#### Scenario: Malformed import id

- **GIVEN** an import id that does not match the documented format
- **WHEN** the import runs
- **THEN** the import fails with an error diagnostic describing the expected format

### Requirement: Existence under strict create

Under `strict_create`, because an upload installs, reinstalls or upgrades the package for the whole stack, the package SHALL count as existing when it is installed at any version, in any space. The "already exists" error SHALL give the import id of the installed version.

#### Scenario: Same package already installed

- **GIVEN** `strict_create = true`
- **AND** the custom package `acme` is installed at version `1.0.0` and not in state
- **WHEN** a configuration whose `package_path` points at an `acme` `1.1.0` archive is planned
- **THEN** the plan fails with the "already exists" error
- **AND** the error gives the import id of `acme` at version `1.0.0`
- **BUT** the installed package is not upgraded

#### Scenario: Installed through another space

- **GIVEN** `strict_create = true`
- **AND** the custom package `acme` is installed at version `1.0.0` through space `ops`
- **WHEN** a configuration with `space_id = "dev"` and a `package_path` pointing at an `acme` archive is planned
- **THEN** the plan fails with the "already exists" error naming `acme`

#### Scenario: Package not installed

- **GIVEN** `strict_create = true`
- **AND** no package `acme` is installed
- **WHEN** a configuration whose `package_path` points at an `acme` archive is planned and applied
- **THEN** the plan and the apply succeed and `acme` is installed

### Requirement: Package identity resolved before upload

Under `strict_create`, the package to check SHALL be the one named in the manifest of the archive at `package_path`, read before anything is uploaded. An unset `space_id` SHALL mean the default space and SHALL NOT skip the plan-time check. When `package_path` is unknown at plan time, only the create-time check SHALL run. When the manifest cannot be read, the check SHALL fail closed and nothing SHALL be uploaded.

#### Scenario: Archive path known only at apply

- **GIVEN** `strict_create = true`
- **AND** `package_path` comes from a value unknown until apply and points at an `acme` archive
- **AND** the custom package `acme` is installed and not in state
- **WHEN** the configuration is planned and applied
- **THEN** the plan succeeds
- **AND** the apply fails with the "already exists" error before anything is uploaded

#### Scenario: Unreadable manifest

- **GIVEN** `strict_create = true`
- **AND** the archive at `package_path` has no readable manifest
- **WHEN** the configuration is applied
- **THEN** the create fails with an error saying the absence of the package could not be verified
- **AND** nothing is uploaded
