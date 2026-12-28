## Context

Five new CI gates, grounded in the re-clustering in `proposal.md`. The repo already has one
precedent for "custom static-analysis lint shipped as a golangci-lint v2 module plugin":
`analysis/acctestconfigdirlint` (analyzer logic) + `analysis/acctestconfigdirlintplugin` (the
`golangci-lint` module-plugin wrapper, a separate Go module per golangci-lint v2's module-plugin
system, referenced from the root `go.mod` via a `replace` directive) + `.golangci.yaml`'s
`linters.settings.custom.acctestconfigdirlint` block. `plugin.go`
(`analysis/acctestconfigdirlintplugin/plugin/plugin.go`) shows `BuildAnalyzers()` returns a
`[]*analysis.Analyzer`, so **one registered plugin name can run several analyzers together**. This
proposal uses that to ship the two new lint rules as one new plugin module
(`analysis/bugclasslint` + `analysis/bugclasslintplugin`) exposing two analyzers
(`jsonresponseclosurelint`, `accteststructurelint`) plus a third (`handrolledversioncomparelint`,
see Decision 3) — one new module-plugin pair, not three, to keep `go.mod`/`.golangci.yaml` churn
down.

## Goals / Non-Goals

**Goals:**
- Each of the five rules/helpers fails on a fixture reproducing a real past bug and passes once
  that fixture is fixed, per the issue's "Proof" requirement.
- Landing the two lint rules does not silently start failing `make check-lint` on `main` — every
  current violation is either fixed or carries an explicit, reviewable allowlist entry.
- The version-skip helper and the attribute-lifecycle helper are each **one** shared primitive, not
  a parallel helper per resource package (the whole point is to stop re-deriving the same fix).

**Non-Goals:**
- Fixing the live JSON200 nil-panic bug in `internal/clients/fleet/` — that is sibling issue #5640's
  scope (branch `change-factory/issue-5640-cd8e6e5f13696ca3`), not this issue's. This proposal only
  adds the lint rule #5640's own design.md says is "tracked separately."
  **Coordination note**: if #5640 merges before this change's lint rule lands, its 18 fixed call
  sites simply pass the new lint with no allowlist needed. If this change lands first, `tasks.md`
  Section 1 allowlists exactly the sites #5640's design.md enumerates, each tagged with `#5640` so
  the allowlist entries are easy to delete once #5640 merges. Either order is fine; implementers
  should check whether `change-factory/issue-5640-*` has merged before starting Section 1 and skip
  the allowlist for any site it already fixed.
- Changing `analysis/acctestconfigdirlint` or any resource/data-source behavior, schema, or docs.
- A general-purpose "ban any hand-rolled comparison of any version type anywhere" rule — scoped
  narrowly to `*hashicorp/go-version.Version` comparison methods, per Decision 3.
- Auto-fixing violations (`golangci-lint run --fix`) for any of the three new analyzers — all three
  only report; fixes in `tasks.md` are applied by hand, same as `acctestconfigdirlint`.

## Open questions

None carried over from a research comment (none was present for this issue; title/body plus the
`/change-factory` slash command are the sole authoritative scope per `factory-workflows.md`). Two
implementation-time judgment calls are flagged inline above and in Decisions 2-4 below instead of
left open, because the issue's human direction ("land rules that flag existing code with that code
fixed, or an explicit allowlist") requires the implementer to make a concrete choice before the
lint can land clean. Reviewers may override these at PR review:
- Whether to fix or allowlist each of the ~18 JSON200 closure sites depends on #5640's merge
  status at implementation time (see Non-Goals above).
- Whether the ~18 hand-rolled version-comparison call sites in test code are migrated to the new
  helper or allowlisted is a per-site call in Decision 3 / `tasks.md` Section 3.

## Decisions

### 1. JSON200 closure lint: guard-as-first-statement, not general guarded-call-site analysis

**Rule**: inside any `ast.FuncLit` under `internal/`, flag a `&<expr>.JSON200.<Sel>` (a `UnaryExpr`
with op `&` over a two-level `SelectorExpr` chain ending in a field access on a selector literally
named `JSON200`) **unless** the `FuncLit`'s body's first statement is an `IfStmt` whose condition is
`<expr>.JSON200 == nil` (same `<expr>` text) and whose body returns (a `nil` extract result, as the
callback contract requires). This matches the two already-correct call sites cited in #5640's
design.md (`internal/clients/fleet/packages.go` `GetPackage`, `internal/clients/fleet/
managed_integration.go`) exactly, and is deliberately narrower than a full guard-dominates-use
dataflow analysis: the existing style in this codebase is "guard first, nothing else," so checking
statement position zero is enough and keeps the analyzer's false-positive rate near zero without a
CFG pass.

**Scope**: `internal/clients/fleet/` is #5640's scope and the primary target, but the analyzer
pattern-matches anywhere under `internal/`, not just that package, since the issue's rule text
("no `&resp.JSON200.` inside closures") is not scoped to Fleet and a second occurrence elsewhere
should also be caught. `diagutil.UnwrapJSON200`-style status-then-dereference call sites (the
"Additional sites" shape in #5640's proposal.md, which is not a closure at all) are out of scope
for this analyzer — they're a different AST shape (no enclosing `FuncLit`, no address-of) and
already have their own helper; a second analyzer for that shape is not one of the issue's five
named candidates.

**Existing-code disposition**: see Non-Goals coordination note above. `tasks.md` Section 1 lists the
exact sites to allowlist if #5640 hasn't merged yet.

### 2. Acceptance test structure lint: last-step `PlanOnly`, any-step `ImportState`

**Rule**: flag a `resource.Test(t, resource.TestCase{...})` call (not `resource.UnitTest`, which is
for provider-internal unit tests that don't talk to a live API and routinely skip import since
there's nothing to import) whose `Steps` slice:
- contains no element with `ImportState: true`, **or**
- does not end with an element that is either `ImportState: true` or has `PlanOnly: true` **and**
  the same `Config` (by AST text, not runtime value — see below) as the immediately preceding step.

The second clause is deliberately conservative to avoid false positives: comparing `Config` by AST
text equality (ignoring whitespace) between the last two steps, both identified by the shared
variable name or literal, is good enough to catch "there is no re-plan step at all" without
requiring the analyzer to resolve what the config template renders to. A step with `PlanOnly: true`
plus a visibly *different* `Config` from the preceding step doesn't satisfy the rule — the point of
the re-plan step is confirming no drift against the **same** already-applied config, not checking a
plan for a new one. `ConfigPlanChecks: resource.ConfigPlanChecks{PostApplyPostRefresh:
[]plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}}` on the *last* step also satisfies the rule (an
alternate, equally valid idiom already used by `terraform-plugin-testing`).

**Why not rely on the framework's implicit per-step empty-plan check?** `terraform-plugin-testing`
already fails a step if applying its config produces a non-empty plan on the *next* internal plan
check tied to that same apply. What it does not do by default is re-plan against an **unchanged**
config as a distinct, later check — which is exactly the shape of the bugs this rule targets (state
that looks consistent immediately after apply, but drifts on a later, independent plan because of a
server-side round-trip default, e.g. #3832, #2759, #5146, #4750). A dedicated trailing step makes
that check explicit and resource-author-visible instead of implicit framework behavior that's easy
to defeat by accident (e.g. setting `ExpectNonEmptyPlan: true` broadly to silence an unrelated
failure).

**Existing-code disposition**: of 134 files calling `resource.Test(`, 297 steps across the codebase
already set `ImportState: true` and 301 set `PlanOnly: true`, but coverage is uneven per test
function. `tasks.md` Section 2 requires running the new analyzer against `internal/...` once
implemented and recording the resulting violation count; each violation gets either an added step
(fix) or a `//nolint:accteststructurelint` with a one-line reason (e.g. a resource genuinely not
importable, or a data-source-only test where import doesn't apply) as an explicit allowlist,
consistent with `acctestconfigdirlint`'s existing use of `//nolint` for its own narrow exceptions.

### 3. Version-skip helper: fix `internal/versionutils` in place, don't add a new package

**Decision**: make `internal/versionutils.checkSkip` (`internal/versionutils/testutils.go:80`)
SNAPSHOT-safe by comparing `serverVer.Core()` against `minVersion.Core()` (and `constraints`
against `serverVer.Core()`) instead of the raw versions. `Core()` (part of `hashicorp/go-version`)
strips prerelease and build-metadata segments, so `9.5.0-SNAPSHOT`, `9.5.0+build1`, and `9.5.0` all
compare equal — matching the existing correct workaround already in the codebase at
`internal/kibana/security_entity_store/acc_test.go:332`
(`serverVersion.Core().GreaterThanOrEqual(entityStoreFrequencyDefaultsMinVersion)`). This is the
"one `-SNAPSHOT`-safe version-skip helper" the issue asks for: `SkipIfUnsupported` /
`SkipIfUnsupportedConstraints` / `SkipIfUnsupportedAnyConstraints` are already the canonical,
single entry points (three functions sharing one `checkSkip` core) — fixing `checkSkip` once fixes
all three and requires no caller migration for correctness. A brand-new package was considered and
rejected: it would just be a fourth place with the same responsibility, working against the issue's
own goal of consolidation.

**Rule** (`handrolledversioncomparelint`): flag a method call `X.Compare(...)`, `X.LessThan(...)`,
`X.LessThanOrEqual(...)`, `X.GreaterThan(...)`, or `X.GreaterThanOrEqual(...)` where `X`'s static
type (via the analyzer's `types.Info`, loaded with `register.LoadModeTypesInfo` — already the mode
`acctestconfigdirlint` uses) is `*github.com/hashicorp/go-version.Version`, in any file outside
`internal/versionutils/`. Construction calls (`version.NewVersion`, `version.Must`) are never
flagged — callers must still be able to build a `*version.Version` to pass into the helper.

**Existing-code disposition**: the ~18 call sites found by
`grep -rn "\.Compare(\|\.LessThan(\|\.GreaterThan(\|\.GreaterThanOrEqual(" --include=*_test.go
internal/ | grep -v internal/versionutils` split into two groups:
- **Skip-gating a live acceptance test against a minimum server version** (e.g.
  `internal/elasticsearch/security/apikey/resource/acc_test.go:345`,
  `internal/kibana/security_entity_store/acc_test.go:332`,
  `internal/fleet/agentpolicy/acc_test.go:1587`): migrate to call `versionutils.SkipIfUnsupported`
  (or `SkipIfUnsupportedConstraints` for the two-sided `apikey` case) instead — this is the actual
  bug class, so these get fixed, not allowlisted.
- **Unit tests that assert version-comparison semantics as their test subject** (e.g.
  `internal/clients/version_utils_test.go`, `internal/entitycore/version_requirements_test.go`,
  `internal/fleet/managedintegration/entitycore_contract_test.go`,
  `internal/fleet/agentdownloadsource/version_requirements_test.go`,
  `internal/fleet/serverhost/ssl_unit_test.go`, `internal/elasticsearch/index/ilm/expand_test.go`,
  `internal/clients/kibana_scoped_client_test.go`, `internal/clients/
  kibana_scoped_client_cache_test.go`, `internal/clients/elasticsearch_scoped_client_test.go`,
  `internal/fleet/managedintegration/acc_package_helpers_test.go`): these aren't skip-gating
  anything, they're testing comparison logic directly (several already construct a literal
  `9.5.0-SNAPSHOT` to assert `Core()`-style behavior, e.g.
  `internal/fleet/managedintegration/entitycore_contract_test.go:94-96`) — allowlist with
  `//nolint:handrolledversioncomparelint // asserts version-comparison semantics directly, not a
  skip gate`.

### 4. Attribute lifecycle helper: one function in `internal/acctest`, caller supplies config variants

Add `acctest.CheckOptionalAttributeLifecycle` (exact name decided during implementation) to
`internal/acctest`, alongside the existing shared helpers there (`SkipIfNotAcceptanceTest`,
`NamedTestCaseDirectory`). Signature sketch (refined in `tasks.md`): the caller supplies four
`resource.TestStep`-shaped config fragments (unset, empty, set, removed) via `ConfigDirectory`
(following the repo's existing `testdata/<test>/<step>` convention, `coding-standards.md` §Testing)
or a config-template function; the helper builds the four-step `resource.TestCase` and asserts an
empty plan after each step (`PlanOnly` re-apply or `ConfigPlanChecks.ExpectEmptyPlan()` — same
mechanism as Decision 2, reused here for consistency). This is a helper to call from a resource's
own `acc_test.go`, not a lint rule — it doesn't retroactively enforce anything on existing tests,
so there is no existing-code disposition question for this capability: no fixture code needs fixing
or allowlisting, only the new helper plus one demonstration test need to exist.

### 5. State-upgrader conformance test: registry-driven, not a hand-maintained list

Add one test that enumerates every `resource.StateUpgrader` the provider registers (via each
resource's `UpgradeState` method / `schema.Schema.StateUpgraders` — location decided during
implementation by whichever registration surface the Plugin Framework and SDKv2 resources in this
codebase expose uniformly; `internal/provider` is the likely discovery point since that's where
resources are assembled into the provider) and, for each upgrader, feeds a minimal prior-schema-
version payload with `""` in every JSON-typed field the target schema's type information identifies,
asserting every one upgrades to `null`. This must be registry-driven (iterate what's registered)
rather than a hand-maintained list of resource names, or it has the same blind spot as the bug it's
testing: a fifth resource added after this test lands would silently need a fifth manual entry,
repeating the exact failure mode (#3914/#4167/#4166/#4173 four separate human-discovered instances)
this conformance test exists to prevent.
