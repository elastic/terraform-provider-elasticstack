## ADDED Requirements

### Requirement: Unguarded JSON200 field address in a closure is flagged

A custom linter `jsonresponseclosurelint` SHALL flag an unguarded `&<expr>.JSON200.<Field>` in a function literal under `internal/`.

#### Scenario: Unguarded closure is flagged

- **GIVEN** `func() *T { return &resp.JSON200.Item }`
- **WHEN** the linter runs
- **THEN** it SHALL report a diagnostic at `&resp.JSON200.Item`

#### Scenario: Nested closures are judged by the innermost function literal

- **GIVEN** an outer retry closure containing an inner extract closure that has the exiting guard
- **WHEN** the linter runs
- **THEN** it SHALL NOT report the outer closure, and SHALL report an inner closure that lacks a guard

### Requirement: A dominating exiting guard makes a site allowed

The linter SHALL treat a site as guarded only when an earlier `if <expr>.JSON200 == nil` with the same `<expr>` (same text and variables) dominates it within the innermost function literal and its body exits.

An exit is a `return`, a loop `continue`/`break`, or a call to a terminating function resolved by callee identity, never by spelling. `goto` SHALL NOT count. A guard dominates only as an earlier statement of a block enclosing the dereference; a guard in an unrelated `if cond { ... }` branch SHALL NOT count.

#### Scenario: Terminating calls count as exits

- **GIVEN** a nil branch that ends in `panic(...)`, `os.Exit`, `runtime.Goexit`, `log.Fatal*`, `log.Panic*`, or a `testing` `Fatal*`, `FailNow` or `Skip*` call
- **WHEN** the linter runs
- **THEN** it SHALL treat that branch as exiting
- **AND** a local function or method that merely shares such a name SHALL NOT count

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

#### Scenario: goto is not an exit

- **GIVEN** a guard whose nil branch ends in `goto`, followed by `return &resp.JSON200.Item`
- **WHEN** the linter runs
- **THEN** it SHALL report a diagnostic

### Requirement: Documented limits are not flagged

The linter SHALL NOT flag non-address dereferences (for example `resp.JSON200.Items` or `*resp.JSON200`), SHALL NOT check other typed bodies (`JSON201` and similar), and SHALL NOT flag a site inside the body of `if <expr>.JSON200 != nil { ... }`.

#### Scenario: Documented limits are not flagged

- **GIVEN** `resp.JSON200.Items`, `*resp.JSON200`, `&resp.JSON201.Item` or `&resp.JSON200.Item` inside
  `if resp.JSON200 != nil { ... }`
- **WHEN** the linter runs
- **THEN** it SHALL NOT report a diagnostic

### Requirement: Guard recognition is deliberately narrow

The linter SHALL consider only the innermost function literal and SHALL ignore sites with no enclosing function literal. It SHALL NOT count a `||` condition, an `else`-exit form, or a guard in an outer closure that precedes an inner closure capturing the response.

#### Scenario: Unsupported guard forms are flagged

- **GIVEN** a guard written as `if resp.JSON200 == nil || x { return }`, as `if resp.JSON200 != nil {} else { return }`, or placed in an outer closure before an inner closure that dereferences
- **WHEN** the linter runs
- **THEN** it SHALL report a diagnostic at the dereference

#### Scenario: Site outside any function literal is out of scope

- **GIVEN** `&resp.JSON200.Item` in a plain function body with no enclosing function literal
- **WHEN** the linter runs
- **THEN** it SHALL NOT report a diagnostic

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
