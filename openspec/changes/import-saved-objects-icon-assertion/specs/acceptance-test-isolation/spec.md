## ADDED Requirements

### Requirement: No exact-value assertion on `errors[].meta.icon` in the import-saved-objects acceptance test (REQ-ACC-006)

`TestAccResourceImportSavedObjects`'s `missing_ref` step
(`internal/kibana/import_saved_objects/acc_test.go`) SHALL NOT assert an exact expected value for
`errors.0.meta.icon`. `errors[].meta.icon` is Kibana-runtime presentation metadata with no
documented API contract and no provider-side logic that computes or validates it; the step's
partial-import-success coverage SHALL instead rely on its other assertions: `success`, `errors.#`,
`errors.0.error.type`, `errors.0.title`, and `errors.0.meta.title`.

This requirement does not apply to `success_results.0.meta.icon`, which continues to assert its
exact (empty-string) value for the step's successfully-imported object.

#### Scenario: A Kibana-side icon value change does not fail the test

- **GIVEN** the `missing_ref` step's fixture import, where one object fails due to a missing
  reference
- **WHEN** the connected Kibana version returns a different `errors.0.meta.icon` value than a
  previously-connected version (for example `"chartMix"` on Kibana 9.6.0 versus `"visualizeApp"`
  on earlier versions, following `elastic/kibana#297408`)
- **THEN** the test SHALL continue to pass, because it does not assert any specific value for
  `errors.0.meta.icon`

#### Scenario: Partial-import success is still fully verified

- **GIVEN** the `missing_ref` step's fixture import
- **WHEN** the step's `Check` runs
- **THEN** it SHALL assert `success = "false"`, `errors.# = "1"`, `errors.0.error.type` is set,
  `errors.0.title` matches the version-appropriate expected title, and `errors.0.meta.title`
  matches the fixture object's title
- **AND** it SHALL NOT assert any value for `errors.0.meta.icon`

#### Scenario: `success_results.0.meta.icon` is unaffected

- **GIVEN** the `missing_ref` step's fixture import, where one object imports successfully
- **WHEN** the step's `Check` runs
- **THEN** it SHALL continue to assert `success_results.0.meta.icon == ""`
