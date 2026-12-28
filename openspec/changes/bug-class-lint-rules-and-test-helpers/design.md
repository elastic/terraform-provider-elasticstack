## Context

The repo's precedent for a custom lint is `acctestconfigdirlint`: analyzer in
`analysis/acctestconfigdirlint/` (with `export.go`), a separate Go module in
`analysis/acctestconfigdirlintplugin/` whose `plugin/plugin.go` calls
`register.Plugin("acctestconfigdirlint", New)`, a `replace` and `require` in the root `go.mod`, an entry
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
several analyzers could only be silenced as a whole. Each analyzer therefore gets its own pair
(`analysis/<name>`, `analysis/<name>plugin`) registered as `<name>`, with its own `.custom-gcl.yml`
entry, root `go.mod` require/replace, and `.golangci.yaml` enable/custom entries. The Makefile needs no
change: `lint-perf` is specific to `acctestconfigdirlint` and is left alone. The first slice must prove
`//nolint:jsonresponseclosurelint` suppresses a diagnostic in the custom binary.

### D1. JSON200 closure lint (S1)

For each `&<expr>.JSON200.<Field>` the analyzer considers only the innermost enclosing `*ast.FuncLit`.
The site is allowed when an earlier statement in a block enclosing the dereference, inside that same
function literal, is `if <expr>.JSON200 == nil { ... }` (same `<expr>` source text) and the `if` body
exits: its last statement is `return`, a `panic(...)` call, `os.Exit` or `log.Fatal*`, or
`continue`/`break`/`goto` when the guard sits inside a loop in that function literal. A body that only
logs and falls through is flagged. Nested closures are common: the `ConflictRetry` wrappers in
`internal/clients/fleet/managed_integration.go` hold an outer retry closure and an inner extract
closure with the guard, and the outer closure must not be reported for the inner dereference. Scope is
`internal/` non-generated code. The 22 existing sites (all in `internal/clients/fleet/`) are fixed by
PR #5653; S1 must not start until it has merged. There is no allowlist fallback.

### D2. Version comparison (S2)

Premise check, done before writing this slice. The acceptance server version is `version.number` from
`GET /` (`clients.AcceptanceServerInfo`, `version.NewVersion(info.Version.Int)`), passed unmodified to
the skip helpers. Evidence that it carries `-SNAPSHOT`: the acceptance matrix
(`.github/versions/acceptance-test-matrix.json`) currently includes `9.7.0-SNAPSHOT`, run with
`continue-on-error` in `provider.yml`; `internal/elasticsearch/cluster/info/acc_test.go` documents
`x.y.z-SNAPSHOT` as an expected `version.number` shape; and `security_entity_store/acc_test.go:332`
already works around it with `Core()`. go-version orders `9.7.0-SNAPSHOT` below `9.7.0`.
Limits: no merged fix PR in the re-clustering is a `-SNAPSHOT` skip bug, and no current test gates on a
version at or above the snapshot's core, so the defect is latent. S2 is therefore scoped to what is
provable: a unit-tested fix and a narrow lint, with no claim of past incidents.

Fix: compare `Core()` of both sides in every version-comparing helper in
`internal/versionutils/testutils.go`: `checkSkip` (used by `SkipIfUnsupported`,
`SkipIfUnsupportedConstraints`, `SkipIfUnsupportedAnyConstraints`) and the step-level `SkipFunc`
helpers `CheckIfVersionIsUnsupported`, `CheckIfVersionIsSupported` (via `skipWhenVersionSupported`) and
`CheckIfVersionMeetsConstraints`, which do not call `checkSkip`. Constraints with a prerelease segment
must be reviewed in the tests (for example `slo/acc_test.go` passes `8.10.0-SNAPSHOT`).

Lint `handrolledversioncomparelint`: flags `Compare`, `LessThan`, `LessThanOrEqual`, `GreaterThan` and
`GreaterThanOrEqual` on `*go-version.Version` in `_test.go` files only, outside `internal/versionutils/`.
Production code legitimately compares versions (`internal/clients/version_utils.go`,
`apikey/capabilities.go`, `apm/source_map/read.go`, `security_exception_item/required_comments.go`,
`fleet/packages.go`) and is never analyzed. Existing test-file sites are classified individually: only
true skip gates move to a `versionutils` helper. Comparisons that pick expected values
(`security_entity_store/acc_test.go:332`), compare two constants (`maxVersion`), implement a
step-level `SkipFunc` (the API-key test) or are themselves the subject under test get
`//nolint:handrolledversioncomparelint` with a reason. No `SkipIfUnsupported` migration is prescribed
for them.

### D3. Attribute lifecycle helper (S3)

The helper lives in `internal/acctest` and takes the resource address, the attribute path, and four
`ConfigDirectory` step configs. The calling resource's `acc_test.go` owns the Terraform for each state:
`testdata/<TestName>/{unset,empty,set,removed}/` per `coding-standards.md`, referenced through
`acctest.NamedTestCaseDirectory`. The helper does not generate HCL. It builds four steps that each
assert `ExpectEmptyPlan` after apply (`ConfigPlanChecks.PostApplyPostRefresh`) and return them for
embedding in the caller's `resource.TestCase`. Adoption: the snapshot-repository S3 `endpoint`
attribute (#3832, #5476) only. Other resources adopt later.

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
