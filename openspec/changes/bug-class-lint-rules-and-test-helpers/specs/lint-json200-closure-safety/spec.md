## ADDED Requirements

### Requirement: Unguarded JSON200 field address in a closure is flagged

A custom linter `jsonresponseclosurelint` SHALL flag `&<expr>.JSON200.<Field>` under `internal/` when
the innermost enclosing function literal has no earlier, dominating `if <expr>.JSON200 == nil` guard
whose body exits (return, panic, process exit, or loop `continue`/`break` inside that function literal; `goto` is not
accepted because it can jump past the exit). A guard SHALL dominate the dereference only when it is a
statement of a block enclosing the dereference, earlier than the statement containing it, so that it
lies on every path to the dereference; a guard inside an unrelated `if cond { ... }` branch SHALL NOT
count.

The linter's documented limits are that it SHALL NOT flag non-address dereferences (for example
`resp.JSON200.Items` or `*resp.JSON200`), SHALL NOT check other typed bodies (`JSON201` and similar),
and SHALL NOT flag a dereference wrapped in `if resp.JSON200 != nil { ... }`.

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

#### Scenario: Guard in an unrelated branch does not dominate

- **GIVEN** a closure with `if cond { if resp.JSON200 == nil { return nil } }` followed by
  `return &resp.JSON200.Item` outside that branch
- **WHEN** the linter runs
- **THEN** it SHALL report a diagnostic

#### Scenario: Documented limits are not flagged

- **GIVEN** `resp.JSON200.Items`, `*resp.JSON200`, `&resp.JSON201.Item` or a dereference inside
  `if resp.JSON200 != nil { ... }`
- **WHEN** the linter runs
- **THEN** it SHALL NOT report a diagnostic

#### Scenario: Nested closures are judged by the innermost function literal

- **GIVEN** an outer retry closure containing an inner extract closure that has the exiting guard
- **WHEN** the linter runs
- **THEN** it SHALL NOT report the outer closure, and SHALL report an inner closure that lacks a guard

### Requirement: Linter is independently registered and suppressible

The linter SHALL be its own golangci-lint module plugin named `jsonresponseclosurelint`, so
`//nolint:jsonresponseclosurelint` suppresses its diagnostics in the custom binary.

#### Scenario: Targeted nolint works

- **GIVEN** a fixture package with one flagged site and one site carrying
  `//nolint:jsonresponseclosurelint // reason`
- **WHEN** the custom golangci-lint binary runs over it
- **THEN** the flagged site SHALL be reported, the suppressed diagnostic SHALL NOT, and `nolintlint`
  (enabled in `.golangci.yaml`) SHALL report nothing for that directive

### Requirement: Enabled only on a clean tree

The linter rule, fixtures and wiring MAY merge with the linter disabled. The linter SHALL be enabled in
`.golangci.yaml` only after PR #5653 has merged and `make check-lint` reports zero violations without
any `//nolint:jsonresponseclosurelint`.

#### Scenario: Clean run

- **GIVEN** #5653 is merged and the linter is enabled
- **WHEN** `make check-lint` runs
- **THEN** it SHALL report no `jsonresponseclosurelint` diagnostics
