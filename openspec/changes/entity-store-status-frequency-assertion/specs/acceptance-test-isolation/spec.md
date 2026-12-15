## ADDED Requirements

### Requirement: Type-keyed engine frequency assertions in the entity-store status acceptance test (REQ-ACC-005)

`TestAccDataSourceKibanaSecurityEntityStoreStatus_basic`
(`internal/kibana/security_entity_store/acc_test.go`) SHALL assert each entity-store engine's
`frequency` by the engine's `type` attribute, using
`resource.TestCheckTypeSetElemNestedAttrs(statusDS, "engines.*", map[string]string{"type": "<t>", "frequency": "<f>"})`,
rather than by a fixed `engines.0.frequency` index. This SHALL cover all four entity types
(`host`, `user`, `service`, `generic`) every time the step runs.

`host` and `user` SHALL always be asserted at `"1m"`. `service` and `generic`'s expected values are
version/flavor-dependent (see scenarios below) and SHALL be resolved via a helper that calls
`clients.AcceptanceServerInfo`.

The test's install fixture SHALL continue to omit any `log_extraction` override, so the assertions
check the connected server's real per-type defaults rather than an explicit override round-trip.

#### Scenario: Engine order does not affect the outcome

- **GIVEN** an installed entity store with all four engine types and no `log_extraction` override
- **WHEN** `GET /api/security/entity_store/status` returns the four engines in any order
- **THEN** the test SHALL locate each engine by its `type` attribute and assert its `frequency`
  SHALL NOT fail merely because a non-`host`/`user` type happens to be returned at index 0

#### Scenario: `host` and `user` are always `1m`

- **GIVEN** a connected cluster on any supported stack version or flavor
- **WHEN** the test asserts the `host` and `user` engines' `frequency`
- **THEN** both SHALL be asserted at `"1m"`

#### Scenario: `service` and `generic` below Elastic Stack 9.6 (stateful)

- **GIVEN** a connected stateful cluster reporting a version below `9.6.0`
- **WHEN** the test asserts the `service` and `generic` engines' `frequency`
- **THEN** both SHALL be asserted at `"1m"`

#### Scenario: `service` and `generic` at or above Elastic Stack 9.6, or on Serverless

- **GIVEN** a connected cluster that is either Serverless or reports a stateful version of `9.6.0`
  or above (pre-release/build suffixes stripped, so `9.6.0-SNAPSHOT` counts as `9.6.0`)
- **WHEN** the test asserts the `service` and `generic` engines' `frequency`
- **THEN** `service` SHALL be asserted at `"10m"`
- **AND** `generic` SHALL be asserted at `"30m"`

#### Scenario: Version lookup failure fails the test, not a silent default

- **GIVEN** `clients.AcceptanceServerInfo` returns diagnostics with an error
- **WHEN** the test's version-resolution helper runs
- **THEN** the test SHALL fail immediately (e.g. via `t.Fatalf`)
- **AND** SHALL NOT proceed with an assumed default expected value
