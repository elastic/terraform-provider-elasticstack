## ADDED Requirements

### Requirement: Unguarded JSON200 field address in a closure is flagged

A custom linter `jsonresponseclosurelint` SHALL flag `&<expr>.JSON200.<Field>` under `internal/` when
the innermost enclosing function literal has no earlier, dominating `if <expr>.JSON200 == nil` guard
whose body exits (return, panic, process exit, or loop `continue`/`break` inside that function literal; `goto` is not
accepted because it can jump past the exit).

#### Scenario: Unguarded closure is flagged

- **GIVEN** `func() *T { return &resp.JSON200.Item }`
- **WHEN** the linter runs
- **THEN** it SHALL report a diagnostic at `&resp.JSON200.Item`

#### Scenario: Guard that exits is accepted

- **GIVEN** a closure with `if resp.JSON200 == nil { return nil }` before `return &resp.JSON200.Item`
- **WHEN** the linter runs
- **THEN** it SHALL NOT report that closure

#### Scenario: Guard that falls through is flagged

- **GIVEN** a closure whose nil branch only logs, followed by `return &resp.JSON200.Item`
- **WHEN** the linter runs
- **THEN** it SHALL report a diagnostic

#### Scenario: Nested closures are judged by the innermost function literal

- **GIVEN** an outer retry closure containing an inner extract closure that has the exiting guard
- **WHEN** the linter runs
- **THEN** it SHALL NOT report the outer closure, and SHALL report an inner closure that lacks a guard

### Requirement: Linter is independently registered and suppressible

The linter SHALL be its own golangci-lint module plugin named `jsonresponseclosurelint`, so
`//nolint:jsonresponseclosurelint` suppresses its diagnostics in the custom binary.

#### Scenario: Targeted nolint works

- **GIVEN** a flagged site with `//nolint:jsonresponseclosurelint // reason`
- **WHEN** `make check-lint` runs
- **THEN** that diagnostic SHALL be suppressed

### Requirement: Enabled only on a clean tree

The linter SHALL be enabled in `.golangci.yaml` only after PR #5653 has merged and `make check-lint`
reports zero violations without any `//nolint:jsonresponseclosurelint`.

#### Scenario: Clean run

- **GIVEN** #5653 is merged and the linter is enabled
- **WHEN** `make check-lint` runs
- **THEN** it SHALL report no `jsonresponseclosurelint` diagnostics
