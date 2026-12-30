## Context

The repo's precedent for a custom lint is `acctestconfigdirlint`: analyzer in
the plugin module root `analysis/acctestconfigdirlintplugin/analyzer.go` (own `go.mod`; its
`plugin/plugin.go` calls `register.Plugin("acctestconfigdirlint", New)`), with `analysis/acctestconfigdirlint/export.go`
as a thin root-module wrapper re-exporting `impl.Analyzer`, which also holds `analyzer_test.go` and `testdata/src` for `analysistest` (the plugin module is a separate go module, so root `./...` would not see tests there and golangci-lint skips `testdata`), a `replace` and `require` in the root `go.mod`, an entry
in `.custom-gcl.yml` (which builds `bin/golangci-lint-custom` via `make golangci-lint-custom`), and
`.golangci.yaml` entries under `linters.enable` and `linters.settings.custom` (`type: module`).

## Goals / Non-Goals

**Goals:** each slice is one reviewable implementation PR that lands `make check-lint` clean; each
rule or helper has a fixture reproducing a real past bug.

**Non-Goals:** fixing the JSON200 panic sites (PR #5653); changing `acctestconfigdirlint`; the
acceptance-test structure lint (see the follow-up paragraph in `proposal.md`); auto-fix.

## Decisions

### D0. One plugin per analyzer

golangci-lint matches `//nolint:<name>` against the registered linter name, so one plugin exposing
several analyzers could only be silenced as a whole. Each analyzer therefore gets its own pair registered as `<name>`: the analyzer in
`analysis/<name>plugin/` and a re-export wrapper in `analysis/<name>/` (the root `go.mod` requires the
plugin module, so putting the analyzer in `analysis/<name>/` would create a module cycle), with its own `.custom-gcl.yml`
entry, root `go.mod` require/replace, and `.golangci.yaml` enable/custom entries. The Makefile needs no
change: `lint-perf` is specific to `acctestconfigdirlint` and is left alone. The first slice must prove
`//nolint:jsonresponseclosurelint` suppresses a diagnostic in the custom binary.

### D1. JSON200 closure lint (S1)

For each `&<expr>.JSON200.<Field>` the analyzer considers only the innermost enclosing `*ast.FuncLit`.
The site is allowed when an earlier statement in a block enclosing the dereference, inside that same
function literal, is `if <expr>.JSON200 == nil { ... }` (same `<expr>` source text and the same variable bindings, so a shadowing loop variable is not covered by an outer guard) and the `if` body
exits: its last statement is `return`, a `panic(...)` call, `os.Exit` or `log.Fatal*` (callees resolved through type information, so a local look-alike is not terminating), or
`continue`/`break` when the guard sits inside a loop in that function literal. `goto` is not accepted
(it can jump past the exit into the dereference); only statements that cannot fall through count. A body that only
logs and falls through is flagged. Nested closures are common: the `ConflictRetry` wrappers in
`internal/clients/fleet/managed_integration.go` hold an outer retry closure and an inner extract
closure with the guard, and the outer closure must not be reported for the inner dereference. Scope is
`internal/` non-generated code. Of 22 `&resp.JSON200.<Field>` matches on main, 18 are unguarded and are fixed by PR #5653; 4
(`managed_integration.go` x3, `packages.go` x1) already have exiting guards. Enabling S1 waits for
#5653 to merge; the rule, fixtures and wiring may land earlier with the linter disabled. There is no
allowlist fallback.

A guard is dominating when it lies on every path from the start of the function literal to the
dereference: it is a statement of a block that encloses the dereference, earlier than the statement
containing it. A guard inside an unrelated `if cond { ... }` branch does not dominate and the site is
flagged. Guard recognition is deliberately narrow: `||` conditions, `else`-exit forms
(`if x != nil {} else { return }`) and a guard in an outer closure before an inner closure that
captures the response are not counted (innermost function literal only), so such sites are flagged.
A site with no enclosing function literal is out of scope, consistent with the rule's closure focus.

Known limits (documented, not detected): only address-of field expressions `&<expr>.JSON200.<Field>`
are checked, so non-address dereferences such as `resp.JSON200.Items` or `*resp.JSON200` are not
flagged; other typed bodies (`JSON201`, `JSON404`, ...) are not checked; and a dereference inside the body of
`if <expr>.JSON200 != nil { ... }` is not flagged. The analyzer special-cases this: a site lexically
inside the then-body of such an `if` (a plain `!= nil` condition, same `<expr>` text, no `||`) is
treated as guarded. Further limits found in review: deeper addresses such as
`&resp.JSON200.Item.Sub.X` and `&resp.JSON200.Items[0]` are not flagged (only
`&<expr>.JSON200.<Field>` is matched); `if resp.JSON200 != nil && cond { return &resp.JSON200.Item }`
IS flagged, a false positive on a common safe form (use the early-return form, or
`//nolint:jsonresponseclosurelint` with a reason); and reassigning the response variable after the
guard is not detected. `nolintlint` is enabled in `.golangci.yaml`, so each
`//nolint:jsonresponseclosurelint` must carry a reason and name an active linter; the fixture-level
check below exercises this.

### D2. Attribute lifecycle helper (S2)

The helper lives in `internal/acctest` and takes the resource address, the attribute path
(for example `description`), four `ConfigDirectory` step configs, and optional `ConfigVariables`
(for example `space_id`) and `ProtoV6ProviderFactories`, which it sets on every returned step. The calling resource's
`acc_test.go` owns the Terraform for each state: `testdata/<TestName>/{unset,empty,set,removed}/` per
`coding-standards.md`, referenced through `acctest.NamedTestCaseDirectory`. The helper does not
generate HCL.

The framework already runs an implicit empty post-apply plan check, so empty plans alone prove little.
Each step therefore also carries a per-step value assertion built from the attribute path, using
`statecheck.ExpectKnownValue` on the resource address and path: unset -> null in state; empty -> `""`;
set -> the caller-supplied value; removed (config reverts to unset after set) -> null in state. Each
state check is wrapped in a custom `statecheck.StateCheck` that prefixes the step name to any error, so
failures identify the step; the unit test in task 2.1 calls the wrapper with a fake
`CheckStateRequest` and relies on that prefix. Each
step also keeps `ExpectEmptyPlan` after apply and refresh. The `empty` step is valid only for
attributes that accept `""`.

Computed attributes (Optional+Computed, such as `s3.base_path` in
`internal/elasticsearch/snapshot/repository/schema.go`, which also has no default) legitimately take
a server-provided value when unset or removed, so "removed -> empty plan" proves nothing for them and
null-in-state is wrong. The helper is therefore scoped: for a computed attribute the caller uses the
unset and set steps only and supplies its own expected value for unset; the removed and empty steps
are for Optional-only attributes.

First adopter: `spaces` `description` in `internal/kibana/spaces` (`resource_schema.go`, Optional only,
no Computed, no validators), which has an existing acceptance test file but no lifecycle test for it.
Adoption adds a new acceptance test (`TestAccResourceSpace_DescriptionLifecycle`) and four fixture
directories; it is not infrastructure-only. If the test exposes a real drift bug, fixing it is
in scope for that PR only if small, otherwise it is filed as a follow-up and the failing step is
recorded in the task. The set->removed step is the risky one: `update.go` sends a nil `description`
and relies on the Kibana PUT dropping it, so a failure there becomes a follow-up issue unless the fix
is small. Other resources adopt later.

### D3. State-upgrader conformance (S3)

Its value is the registry-wide completeness guard: any registered upgrader without an explicit entry
fails CI, so the empty-string JSON class cannot recur silently. The existing per-resource
`state_upgrade_test.go` files (ILM, API key, alerting, templates) already assert individual
upgraders; the conformance test reuses their input builders and assertions rather than duplicating
them.

First step: enumerate the upgraders (`grep -rE 'StateUpgraders|UpgradeState\('` on non-test files lists
18 files today) and record per upgrader whether it declares `PriorSchema` or reads
`req.State`/`req.RawState` and writes `resp.State` or `resp.DynamicValue`. The test discovers
resources from the provider registration surface so new upgraders are covered automatically.
Upgraders found non-conforming and not trivially fixable go on an issue-scoped allowlist (each entry
requires an issue number; the test fails once the upgrader conforms, forcing removal). Per-upgrader JSON field lists are explicit test data (resource, version, field names), not inferred from
`types.String`, because correct upgraders keep ordinary empty strings. The harness runs each upgrader
through its real contract: raw-state upgraders get `RawState` JSON, schema-aware ones get a typed
`req.State` decoded from the same case input into the prior schema (a prior schema that models a legacy JSON field as a plain string therefore carries the `""`; the output path is checked against the current schema and an unknown output is not accepted as null); output is read from whichever of `resp.State` or
`resp.DynamicValue` the upgrader set. An upgrader that is missing from the explicit list fails the test
so new upgraders force an author decision.
