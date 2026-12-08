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

Under `strict_create`, the existence check SHALL consider the package's installation for the whole stack, not only the target space, since only a package's Kibana assets belong to a space. A package installed in the target space, at any version, SHALL count as existing, and the "already exists" error SHALL give the import id of the installed version and space. On a stack without space-aware Fleet, any installation SHALL count as existing. A lookup error SHALL fail closed.

#### Scenario: Installed at another version

- **GIVEN** `strict_create = true`
- **AND** the `system` package is installed at version `1.59.0` and not in state
- **WHEN** a configuration declaring `system` at version `1.60.0` is planned
- **THEN** the plan fails with the "already exists" error
- **AND** the error gives the import id of `system` at version `1.59.0`
- **BUT** the installed package is not upgraded

### Requirement: Installation in another space under strict create

Under `strict_create`, on a stack with space-aware Fleet, a package installed only in other spaces SHALL count as existing when its installed version differs from the configured one, or when `force` is true, because the create would change that installation. The error SHALL name the installed version and its space. At the configured version without `force`, it SHALL count as absent: the create adds the target space's assets and leaves the installed version unchanged.

#### Scenario: Installed in another space at another version

- **GIVEN** `strict_create = true` on a stack with space-aware Fleet
- **AND** the `nginx` package is installed at version `1.20.0` by space `ops` and has no assets in space `dev`
- **WHEN** a configuration declaring `nginx` at version `1.21.0` in space `dev` is planned
- **THEN** the plan fails with the "already exists" error naming version `1.20.0` and space `ops`
- **BUT** the package installed for `ops` is not upgraded

#### Scenario: Installed in another space at the configured version

- **GIVEN** `strict_create = true` on a stack with space-aware Fleet
- **AND** the `nginx` package is installed at version `1.20.0` by space `ops` and has no assets in space `dev`
- **WHEN** a configuration declaring `nginx` at version `1.20.0` in space `dev`, without `force`, is planned and applied
- **THEN** the plan and the apply succeed and the package's assets are added to space `dev`
- **AND** the installed version stays `1.20.0`

#### Scenario: Forced install over another space's installation

- **GIVEN** `strict_create = true` on a stack with space-aware Fleet
- **AND** the `nginx` package is installed at version `1.20.0` by space `ops`
- **WHEN** a configuration declaring `nginx` at version `1.20.0` in space `dev` with `force = true` is planned
- **THEN** the plan fails with the "already exists" error

### Requirement: Unset space under strict create

Under `strict_create`, a `space_id` left unset in the configuration SHALL mean the default space for the existence check, not an unknown identity: the plan-time check SHALL still run.

#### Scenario: Auto-installed package without space_id

- **GIVEN** `strict_create = true`
- **AND** Fleet has installed the `system` package at version `1.60.0` by itself, and it is not in state
- **WHEN** a configuration declaring `system` at version `1.60.0` without `space_id` is planned
- **THEN** the plan fails with the "already exists" error and its import id

### Requirement: Remedy for a package installed by another space

Under `strict_create`, when the package counts as existing only because of its installation in another space, importing cannot resolve the conflict. The "already exists" error SHALL then give no import id and SHALL tell the user to configure the installed version or to manage the package from the space that installed it.

#### Scenario: Error for another space's installation

- **GIVEN** `strict_create = true` on a stack with space-aware Fleet
- **AND** the `nginx` package is installed at version `1.20.0` by space `ops`
- **WHEN** a configuration declaring `nginx` at version `1.21.0` in space `dev` fails the plan
- **THEN** the error names version `1.20.0` and space `ops`
- **AND** the error gives no import id and names the two remedies
