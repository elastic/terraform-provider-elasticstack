## Context

The repo's precedent for a custom lint is `acctestconfigdirlint`: analyzer in
the plugin module root `analysis/acctestconfigdirlintplugin/analyzer.go` (own `go.mod`; its
`plugin/plugin.go` calls `register.Plugin("acctestconfigdirlint", New)`), with `analysis/acctestconfigdirlint/export.go`
as a thin root-module wrapper re-exporting `impl.Analyzer` for `analysistest`, a `replace` and `require` in the root `go.mod`, an entry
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
function literal, is `if <expr>.JSON200 == nil { ... }` (same `<expr>` source text) and the `if` body
exits: its last statement is `return`, a `panic(...)` call, `os.Exit` or `log.Fatal*`, or
or `continue`/`break` when the guard sits inside a loop in that function literal. `goto` is not accepted
(it can jump past the exit into the dereference); only statements that cannot fall through count. A body that only
logs and falls through is flagged. Nested closures are common: the `ConflictRetry` wrappers in
`internal/clients/fleet/managed_integration.go` hold an outer retry closure and an inner extract
closure with the guard, and the outer closure must not be reported for the inner dereference. Scope is
`internal/` non-generated code. Of 22 `&resp.JSON200.<Field>` matches on main, 18 are unguarded and are fixed by PR #5653; 4
(`managed_integration.go` x3, `packages.go` x1) already have exiting guards. S1 must not start until
#5653 has merged. There is no allowlist fallback.

### D2. Version comparison (S2)

The acceptance server version is `version.number` from `GET /` (`clients.AcceptanceServerInfo`),
passed unmodified to the skip helpers, and go-version orders `9.7.0-SNAPSHOT` below `9.7.0`. The
acceptance matrix includes `9.7.0-SNAPSHOT` (`.github/versions/acceptance-test-matrix.json`), and
`security_entity_store/acc_test.go:332` already works around it with `Core()`. No merged fix is a
`-SNAPSHOT` skip bug and no current test gates at or above the snapshot's core, so this fixes a latent
defect, not a past incident.

Fix: compare `Core()` of the server version in all six entry points in
`internal/versionutils/testutils.go`: `checkSkip` (behind `SkipIfUnsupported`,
`SkipIfUnsupportedConstraints`, `SkipIfUnsupportedAnyConstraints`), `skipWhenVersionSupported` (behind
`CheckIfVersionIsSupported`), `CheckIfVersionIsUnsupported` and `CheckIfVersionMeetsConstraints`.
Constraints with a prerelease segment must be reviewed (for example `slo/acc_test.go` passes
`8.10.0-SNAPSHOT`).

Test seam: only `checkSkip` and `skipWhenVersionSupported` accept an injected `serverInfoGetter`;
`CheckIfVersionIsUnsupported` and `CheckIfVersionMeetsConstraints` call `fetchAcceptanceServerInfo`
directly. Extract their comparison into small functions taking the getter so all six are unit-testable.

### D3. Attribute lifecycle helper (S3)

The helper lives in `internal/acctest` and takes the resource address, the attribute path, and four
`ConfigDirectory` step configs. The calling resource's `acc_test.go` owns the Terraform for each state:
`testdata/<TestName>/{unset,empty,set,removed}/` per `coding-standards.md`, referenced through
`acctest.NamedTestCaseDirectory`. The helper does not generate HCL. It builds four steps that each
assert `ExpectEmptyPlan` after apply (`ConfigPlanChecks.PostApplyPostRefresh`) and return them for
embedding in the caller's `resource.TestCase`. Adoption: one Optional, non-computed,
validator-free snapshot-repository attribute, `s3.base_path`, only. `s3.endpoint` is not used: it is
Optional+Computed, validated as a URL (so `""` is rejected), inherits its value from prior state in
`read.go`, and already has unset/removed acceptance coverage. For validator-guarded or computed
attributes the empty step does not apply and the caller omits it. Other resources adopt later.

### D4. State-upgrader conformance (S4)

First step: enumerate the upgraders (`grep -rE 'StateUpgraders|UpgradeState\('` on non-test files lists
18 files today) and record per upgrader whether it declares `PriorSchema` or reads
`req.State`/`req.RawState` and writes `resp.State` or `resp.DynamicValue`. The test discovers
resources from the provider registration surface so new upgraders are covered automatically.
Per-upgrader JSON field lists are explicit test data (resource, version, field names), not inferred from
`types.String`, because correct upgraders keep ordinary empty strings. The harness runs each upgrader
through its real contract: raw-state upgraders get `RawState` JSON, schema-aware ones get a typed
`req.State` built from the prior schema; output is read from whichever of `resp.State` or
`resp.DynamicValue` the upgrader set. An upgrader that is missing from the explicit list fails the test
so new upgraders force an author decision.
