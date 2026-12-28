## ADDED Requirements

### Requirement: Every acceptance test includes an import-state step

A `golangci-lint` custom analyzer named `accteststructurelint` SHALL flag any call to
`resource.Test` (from `github.com/hashicorp/terraform-plugin-testing/helper/resource`) whose
`TestCase.Steps` contains no step with `ImportState: true`. Calls to `resource.UnitTest` SHALL NOT
be flagged by this requirement.

#### Scenario: Acceptance test missing an import step is flagged

- **GIVEN** a `resource.Test(t, resource.TestCase{Steps: []resource.TestStep{{Config: cfg}}})` call
  with no step setting `ImportState: true`
- **WHEN** `accteststructurelint` analyzes the enclosing package
- **THEN** the analyzer SHALL report a diagnostic at the `resource.Test` call

#### Scenario: Acceptance test with an import step is not flagged for this requirement

- **GIVEN** the same call with an additional step setting `ImportState: true`
- **WHEN** `accteststructurelint` analyzes the enclosing package
- **THEN** the analyzer SHALL NOT report the import-step diagnostic

### Requirement: Every acceptance test ends with a re-plan (empty-plan) check

The analyzer SHALL additionally flag a `resource.Test` call whose last step is neither
`ImportState: true` nor a step that re-applies the immediately preceding step's `Config` (by AST
text) with `PlanOnly: true`, nor a step whose `ConfigPlanChecks` includes
`plancheck.ExpectEmptyPlan()`.

#### Scenario: Missing trailing re-plan step is flagged

- **GIVEN** a `resource.Test` whose steps apply two different configs in sequence with no further
  step
- **WHEN** `accteststructurelint` analyzes the enclosing package
- **THEN** the analyzer SHALL report a diagnostic at the `resource.Test` call

#### Scenario: Trailing same-config `PlanOnly` step satisfies the requirement

- **GIVEN** a `resource.Test` whose last step repeats the previous step's `Config` with
  `PlanOnly: true`
- **WHEN** `accteststructurelint` analyzes the enclosing package
- **THEN** the analyzer SHALL NOT report the re-plan diagnostic

#### Scenario: Trailing step with a different config does not satisfy the requirement

- **GIVEN** a `resource.Test` whose last step sets `PlanOnly: true` but a `Config` that differs from
  the immediately preceding step's `Config`
- **WHEN** `accteststructurelint` analyzes the enclosing package
- **THEN** the analyzer SHALL report a diagnostic, since a plan-only check against a new
  configuration is not a re-plan check against already-applied state

#### Scenario: `ConfigPlanChecks.ExpectEmptyPlan` on the last step satisfies the requirement

- **GIVEN** a `resource.Test` whose last step sets `ConfigPlanChecks:
  resource.ConfigPlanChecks{PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}}`
- **WHEN** `accteststructurelint` analyzes the enclosing package
- **THEN** the analyzer SHALL NOT report the re-plan diagnostic

### Requirement: Existing violations are fixed or explicitly allowlisted

The analyzer SHALL be enabled in `.golangci.yaml` only once every site it currently matches under
`internal/` is either fixed (step added) or carries a `//nolint:accteststructurelint` comment with
a one-line reason (for example, a resource that is not importable, or a data-source-only test).

#### Scenario: `make check-lint` passes on `main` the day this change merges

- **GIVEN** `accteststructurelint` is enabled in `.golangci.yaml`
- **WHEN** `make check-lint` runs against the repository state this change merges on top of
- **THEN** the run SHALL report zero unallowlisted violations
