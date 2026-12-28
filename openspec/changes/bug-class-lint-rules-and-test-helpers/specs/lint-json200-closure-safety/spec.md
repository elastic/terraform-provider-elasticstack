## ADDED Requirements

### Requirement: Ban unguarded `&x.JSON200.<field>` inside closures

A `golangci-lint` custom analyzer named `jsonresponseclosurelint` SHALL flag any Go function
literal (closure) under `internal/` that takes the address of a field selected through a
`JSON200`-named selector (`&<expr>.JSON200.<Field>`) unless that function literal's first statement
is a guard of the shape `if <expr>.JSON200 == nil { ... }` (same `<expr>`).

#### Scenario: Unguarded closure is flagged

- **GIVEN** a closure `func() *T { return &resp.JSON200.Item }` passed as an extract callback
- **WHEN** `jsonresponseclosurelint` analyzes the enclosing package
- **THEN** the analyzer SHALL report a diagnostic at the `&resp.JSON200.Item` expression

#### Scenario: Guarded closure is not flagged

- **GIVEN** a closure `func() *T { if resp.JSON200 == nil { return nil }; return &resp.JSON200.Item
  }`
- **WHEN** `jsonresponseclosurelint` analyzes the enclosing package
- **THEN** the analyzer SHALL NOT report a diagnostic for that closure

#### Scenario: Guard present but not as the first statement is still flagged

- **GIVEN** a closure that logs a message before checking `if resp.JSON200 == nil { return nil }`,
  then returns `&resp.JSON200.Item`
- **WHEN** `jsonresponseclosurelint` analyzes the enclosing package
- **THEN** the analyzer SHALL report a diagnostic, since the guard is not the closure's first
  statement

### Requirement: Existing violations are fixed or explicitly allowlisted

The analyzer SHALL be enabled in `.golangci.yaml` only once every site it currently matches under
`internal/` is either fixed (guard added) or carries a `//nolint:jsonresponseclosurelint` comment
with a one-line reason referencing the tracking issue.

#### Scenario: `make check-lint` passes on `main` the day this change merges

- **GIVEN** `jsonresponseclosurelint` is enabled in `.golangci.yaml`
- **WHEN** `make check-lint` runs against the repository state this change merges on top of
- **THEN** the run SHALL report zero unallowlisted violations
