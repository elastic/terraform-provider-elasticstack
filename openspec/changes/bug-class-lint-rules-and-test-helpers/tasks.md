## 1. JSON200 closure lint (`jsonresponseclosurelint`)

- [ ] 1.1 Create `analysis/bugclasslint/jsonresponseclosurelint.go`: a `golang.org/x/tools/go/analysis`
      `Analyzer` named `jsonresponseclosurelint` that walks every `*ast.FuncLit` under the analyzed
      package, finds `*ast.UnaryExpr` nodes with `Op == token.AND` whose `X` is a two-level
      `*ast.SelectorExpr` (`<expr>.JSON200.<Field>`), and reports one diagnostic per match unless the
      enclosing `FuncLit.Body.List[0]` is an `*ast.IfStmt` with condition `<expr>.JSON200 == nil`
      (same `<expr>` source text via `go/printer` or position-independent `ast` comparison).
- [ ] 1.2 Create `analysis/bugclasslint/testdata/src/jsonresponseclosurelint/bad/case.go`: a fixture
      copied from the pre-fix shape of `internal/clients/fleet/package_policy.go`'s
      `GetPackagePolicy` (per #5640's design.md: `func() *kbapi.PackagePolicy { return
      &resp.JSON200.Item }` with no guard) — annotated with a `// want` comment per
      `analysistest` convention. Confirm `go test ./analysis/bugclasslint/...` fails without 1.1 and
      passes with it.
- [ ] 1.3 Create `analysis/bugclasslint/testdata/src/jsonresponseclosurelint/good/case.go`: the
      guarded shape from `internal/clients/fleet/packages.go`'s `GetPackage`, confirming no false
      positive.
- [ ] 1.4 Create `analysis/bugclasslint/export.go` exporting the three analyzers added in this
      change (this one plus 2.1 and 3.2) for the plugin wrapper to import, following
      `analysis/acctestconfigdirlint/export.go`'s existing pattern.
- [ ] 1.5 Check whether `origin/change-factory/issue-5640-*` (or its merged equivalent) has landed.
      If not yet merged, run `grep -rnE '&[a-zA-Z]+\.JSON200\.(Item|Items)' internal/clients/fleet`
      and add one `//nolint:jsonresponseclosurelint // tracked by #5640` per unguarded site it lists
      (`output.go`, `fleet_server_host.go`, `proxy.go`, `agent_policy.go`, `package_policy.go` — see
      `design.md` Decision 1 / Non-Goals). If it has merged, confirm zero violations remain and skip
      this step.
- [ ] 1.6 Run the new analyzer against all of `internal/` (not just `fleet/`) and fix or allowlist
      any other match found.

## 2. Acceptance test structure lint (`accteststructurelint`)

- [ ] 2.1 Create `analysis/bugclasslint/accteststructurelint.go`: an `Analyzer` named
      `accteststructurelint` that finds `*ast.CallExpr` nodes calling `resource.Test` (by resolved
      package path `github.com/hashicorp/terraform-plugin-testing/helper/resource`, not
      `resource.UnitTest`), extracts the `Steps` field of the `resource.TestCase` composite literal
      argument, and reports when no step sets `ImportState: true`, or when the last step is not
      (`ImportState: true`) and not (`PlanOnly: true` with `Config` AST-text-equal to the previous
      step's `Config`, or a `ConfigPlanChecks` containing `plancheck.ExpectEmptyPlan()`).
- [ ] 2.2 Fixture: copy the pre-fix test shape from #3360's issue (`elasticsearch_index` import
      hydration, #1587) — a `resource.Test` with no `ImportState` step — into
      `analysis/bugclasslint/testdata/src/accteststructurelint/bad/case.go`; confirm it fails. Add a
      `good/case.go` fixture with both steps present that passes.
- [ ] 2.3 Register the analyzer in `export.go` (1.4).
- [ ] 2.4 Run the analyzer against `internal/...`, which currently has 134 files calling
      `resource.Test(` against 297 `ImportState: true` and 301 `PlanOnly: true` occurrences spread
      unevenly. For each violation: add the missing step when the resource is importable and a
      same-config re-plan is meaningful; otherwise add
      `//nolint:accteststructurelint // <reason, e.g. data-source-only / not importable>`.

## 3. Version-skip helper and lint (`handrolledversioncomparelint`)

- [ ] 3.1 In `internal/versionutils/testutils.go`, change `checkSkip`
      (`internal/versionutils/testutils.go:80`) to compare `serverVer.Core()` against
      `minVersion.Core()` (guard `minVersion != nil`) and `constraints.Check(serverVer.Core())`
      instead of the raw versions, so a `-SNAPSHOT` server build compares equal to its release
      version. Add a doc comment on `checkSkip` noting this is deliberate and the one place this
      normalization happens.
- [ ] 3.2 Create `analysis/bugclasslint/handrolledversioncomparelint.go`: an `Analyzer` named
      `handrolledversioncomparelint`, loaded with `register.LoadModeTypesInfo`, that flags a
      `*ast.CallExpr` selector call to `Compare`, `LessThan`, `LessThanOrEqual`, `GreaterThan`, or
      `GreaterThanOrEqual` where the receiver's type (via `pass.TypesInfo.TypeOf`) is
      `*github.com/hashicorp/go-version.Version`, in any file whose package path is not
      `internal/versionutils`.
- [ ] 3.3 Fixture: a `bad/case.go` copying one hand-rolled comparison (e.g. the shape at
      `internal/elasticsearch/security/apikey/resource/acc_test.go:345`) and a `good/case.go`
      calling `versionutils.SkipIfUnsupported` instead; register in `export.go`.
- [ ] 3.4 Add `internal/versionutils/testutils_test.go` coverage: a server version
      `9.5.0-SNAPSHOT` with `minVersion` `9.5.0` must not skip (regression test for 3.1); keep
      existing `TestEnforceMinVersion_ServerlessShortCircuit` /
      `TestEnforceMinVersion_Satisfied`-style cases passing.
- [ ] 3.5 Migrate the skip-gating call sites to `versionutils.SkipIfUnsupported` /
      `SkipIfUnsupportedConstraints`: `internal/elasticsearch/security/apikey/resource/acc_test.go:345`,
      `internal/kibana/security_entity_store/acc_test.go:332`,
      `internal/fleet/agentpolicy/acc_test.go:1587`, and any other skip-gating site the analyzer
      finds in `internal/...` once built.
- [ ] 3.6 Allowlist the version-comparison-semantics unit tests identified in `design.md` Decision 3
      (`internal/clients/version_utils_test.go`, `internal/entitycore/version_requirements_test.go`,
      `internal/fleet/managedintegration/entitycore_contract_test.go`,
      `internal/fleet/agentdownloadsource/version_requirements_test.go`,
      `internal/fleet/serverhost/ssl_unit_test.go`, `internal/elasticsearch/index/ilm/expand_test.go`,
      `internal/clients/kibana_scoped_client_test.go`,
      `internal/clients/kibana_scoped_client_cache_test.go`,
      `internal/clients/elasticsearch_scoped_client_test.go`,
      `internal/fleet/managedintegration/acc_package_helpers_test.go`) with
      `//nolint:handrolledversioncomparelint // asserts version-comparison semantics directly, not a
      skip gate`. Re-run the analyzer after 3.5 and 3.6 and confirm zero unallowlisted violations.

## 4. Attribute lifecycle test helper

- [ ] 4.1 Add a helper to `internal/acctest` (name and exact signature decided here, e.g.
      `CheckOptionalAttributeLifecycle`) that takes a `*testing.T`, a `resource.TestCase`-level
      provider-factories value (reusing the package's existing setup), and four config sources
      (unset / empty / set / removed — via `NamedTestCaseDirectory`-style `testdata/` subdirectories
      per `coding-standards.md` §Testing), and runs a four-step `resource.Test` asserting an empty
      plan after every step (`ConfigPlanChecks.ExpectEmptyPlan()` on each step, consistent with
      Decision 2's mechanism).
- [ ] 4.2 Unit test the helper itself against a minimal fake resource/provider fixture (no live
      Elastic Stack) proving it fails when a transition leaves a non-empty plan and passes when it
      doesn't — the fixture is a deliberately-reintroduced copy of one of the pre-fix bugs (e.g.
      #2759's "store nil metadata as JSON null instead of empty object": a fake field that round-
      trips `{}` instead of `null` on the "unset" step) to prove the helper actually catches this
      class.
- [ ] 4.3 Adopt the helper in one real resource's `acc_test.go` as a demonstration + regression
      guard for a past bug in this class — `internal/elasticsearch/snapshot/repository`'s S3
      `endpoint` attribute (#3832, #3438/#3447) is a good candidate since it already has `unset`,
      `empty`, `set`, and prior-value test steps to consolidate. Do not remove existing coverage;
      add the helper alongside or refactor onto it, whichever keeps the acceptance suite green.
- [ ] 4.4 Document the helper's usage pattern in `dev-docs/high-level/testing.md` (a short
      "Attribute lifecycle coverage" subsection) so future resource authors discover it instead of
      hand-rolling a fifth copy.

## 5. State-upgrader conformance test

- [ ] 5.1 Add a conformance test (e.g. `TestAllStateUpgradersNullifyEmptyStringJSONFields` in a new
      `internal/stateutil/conformance_test.go` or `provider/state_upgrade_conformance_test.go` —
      wherever `provider.New(...)`'s `Resources(ctx)` is already importable without an import cycle)
      that: iterates `p.Resources(ctx)`, constructs each, type-asserts to
      `resource.ResourceWithUpgradeState`, and for each entry in its `UpgradeState(ctx)` map,
      synthesizes a minimal prior-state JSON payload (from `PriorSchema`) with `""` for every
      `types.String`/JSON-typed (`jsontypes.Normalized`-style) attribute the prior schema declares,
      invokes the registered `StateUpgrader` function via a synthetic
      `resource.UpgradeStateRequest{RawState: &tfprotov6.RawState{JSON: ...}}`, and asserts every one
      of those fields is `null` (not `""`) in the resulting `resp.DynamicValue.JSON`.
- [ ] 5.2 Confirm the test fails against a reverted copy of one of the four fixes (e.g. temporarily
      stub `stateutil.NullifyEmptyString` to a no-op in a throwaway local build) to prove it would
      have caught #3914/#4167/#4166/#4173, then confirm it passes against current `main` (all four
      already call `stateutil.NullifyEmptyString` per the fixes that landed). Capture this proof in
      the test's own doc comment rather than a throwaway script, since there's nothing to commit
      from a local revert.
- [ ] 5.3 Audit the four already-fixed upgraders (`componenttemplate`, `template`, `ilm`,
      `security/apikey/resource`(API key), `kibana/alertingrule`) plus every other
      `state_upgrade.go` found by `grep -rl "StateUpgraders:" internal/` (`cluster/settings`,
      `snapshot/repository`, `transform`, `kibana/slo`, `kibana/security_exception_item`,
      `kibana/security_role`, and any others) against the new conformance test; fix any upgrader the
      test newly catches (this is the test's whole purpose — expect it may find one the four
      original fixes didn't cover).

## 6. Wiring and validation

- [ ] 6.1 Create `analysis/bugclasslintplugin/` (go.mod, `plugin/plugin.go`,
      `LICENSE`) mirroring `analysis/acctestconfigdirlintplugin/`, registering plugin name
      `bugclasslint` and returning all three analyzers (1.1, 2.1, 3.2) from `BuildAnalyzers()`.
- [ ] 6.2 Add `github.com/elastic/terraform-provider-elasticstack/analysis/bugclasslintplugin` to the
      root `go.mod` with a `replace` directive to `./analysis/bugclasslintplugin`, matching the
      existing `acctestconfigdirlintplugin` entry.
- [ ] 6.3 Add `bugclasslint` to `.golangci.yaml`'s `linters.enable` list and a
      `linters.settings.custom.bugclasslint` block (`type: module`, a one-line `description`).
- [ ] 6.4 Run `golangci-lint-custom run --enable-only=bugclasslint ./...` (per the
      `make check-lint-acctestconfigdirlint`-style target already in the `Makefile`, mirrored for
      this plugin) and confirm zero unallowlisted violations.
- [ ] 6.5 Run `go test ./analysis/bugclasslint/... ./internal/versionutils/... ./internal/acctest/...
      ./internal/stateutil/...` and confirm all new and existing tests pass.
- [ ] 6.6 Run `OPENSPEC_TELEMETRY=0 ./node_modules/.bin/openspec validate
      bug-class-lint-rules-and-test-helpers --type change` and fix any reported issue.
