## Why

Issue #5641: the same classes of bug keep shipping and are caught late, by reviewers rather than CI.
The empty-string JSON state-upgrade bug alone was fixed four separate times for four resources
(templates #3914, ILM #4167, API keys #4173, alerting #4166) before anyone noticed it was one bug
class, not four.

Per the issue's human direction, the first step is to re-cluster the real merged `fix`-titled pull
requests since 2025-01-01 by bug class, instead of relying on the issue's own rough title-keyword
estimate. This proposal re-ran that count against the GitHub API (`gh api
repos/elastic/terraform-provider-elasticstack/pulls?state=closed&...`, paginated back to
2025-01-01, 2,649 merged PRs in range), then filtered to the 319 PRs with `fix` in the title and
classified them by keyword/semantic pattern in the title (the same method the issue itself used,
applied to the real data instead of a guess). 136 are dependency bumps, CI/changelog/docs-only
fixes, or tooling fixups and are excluded as not relevant to a resource/provider bug class. Of the
remaining 183 substantive fixes:

| Bug class | Count | Representative merged PRs |
|---|---|---|
| Empty / null / default / omitted / removed attribute mix-ups | 50 | #2448, #2682/#2691, #2759, #3357/#3360, #3832, #4718, #4750, #4766/#4768, #5435, #5495, #5500 |
| Unknown-value handling / inconsistent-result-after-apply errors | 31 | #2160, #2980/#2981, #2999/#3001, #3401/#3411, #4172/#4176, #5497/#5564, #5578 |
| Drift / normalization (semantic equality, round-trip, scalar-vs-string) | 26 | #2572, #2964, #2979, #3014, #3151, #3657/#3722, #3998, #4538, #4718 |
| Version gating (stack/serverless-version-specific behavior) | 15 | #2003, #3021/#3023, #4048/#4059, #4050/#4055, #4107, #4128, #4160, #5589/#5603 |
| State-upgrade conformance (schema version upgraders) | 8 | #1355, #3898/#3914, #4164/#4167, #4166, #4170/#4173 |
| Other (one-off validation/API-sequencing/data-loss bugs not matching the above) | 53 | — |

(Methodology note: several bug classes have a paired OpenSpec "proposal" PR and a separate
implementation PR for the same underlying fix — e.g. #4164 proposes and #4167 implements the ILM
state-upgrader fix. Both are listed where that happened; they are one bug, not two, but the count
column counts fix-titled PRs as the issue's own baseline did, for comparability.)

The shape matches the issue's rough estimate (empty/null largest, then unknown/inconsistent, then
drift, then version gating, then state-upgrade last and smallest) even though the exact counts
differ (52/27/25/23/14 guessed vs. 50/31/26/15/8 measured, against a larger and more precisely
scoped `fix`-titled population of 183 vs. the issue's rough 220). The five candidate rules named in
the issue map directly onto the five largest classes, so this proposal keeps all five:

1. **JSON200 closure lint** — targets the unknown-value/inconsistent-result class's panic subtype.
   A live example exists right now: sibling issue #5640 (branch
   `change-factory/issue-5640-cd8e6e5f13696ca3`, not yet merged) proposes fixing ~18+ call sites in
   `internal/clients/fleet/*.go` of the exact shape `func() *kbapi.T { return &resp.JSON200.Item }`
   with no nil guard on `resp.JSON200`, which panics instead of surfacing the existing "Failed to
   parse response" diagnostic. That proposal's design.md explicitly defers the lint rule to this
   issue: *"A lint rule enforcing this pattern automatically... is tracked separately."* This
   proposal is that tracked follow-up.
2. **Acceptance test import + re-plan step lint** — targets the drift and inconsistent-result
   classes at the test-coverage level. #3357/#3360 (`elasticsearch_index` import didn't hydrate all
   settings) is a bug that only an import step could have caught before release; the empty-string
   state-upgrade bugs and several "preserve X on read-back" fixes (#2448, #2759, #3832, #5146) are
   bugs a dedicated re-plan (second, unchanged-config, `PlanOnly: true`) step would have caught,
   because the provider's default post-apply plan check only exercises the plan that follows that
   same step's apply, not a materially later plan against already-settled state.
3. **One `-SNAPSHOT`-safe version-skip helper** — targets the version-gating class.
   `internal/versionutils.SkipIfUnsupported` (`internal/versionutils/testutils.go:131`) compares the
   raw server version with `hashicorp/go-version`'s `LessThan`, which treats a prerelease suffix like
   `9.5.0-SNAPSHOT` as *less than* the release `9.5.0` (semver prerelease ordering) — so a cluster
   running a `9.5.0-SNAPSHOT` build of a feature that shipped in 9.5.0 incorrectly skips the test.
   The codebase already has one place that works around this correctly by comparing
   `serverVersion.Core()` instead of the raw version
   (`internal/kibana/security_entity_store/acc_test.go:332`), and the project has previously worked
   around the same underlying problem operationally rather than in code (`ci(provider): promote
   9.5.0-SNAPSHOT to GA in acceptance matrix`, #4404). Meanwhile at least 18 other sites hand-roll
   `.LessThan(...)` / `.GreaterThanOrEqual(...)` / `.GreaterThan(...)` directly against
   `hashicorp/go-version` instead of going through any shared helper (e.g.
   `internal/elasticsearch/security/apikey/resource/acc_test.go:345`,
   `internal/fleet/agentpolicy/acc_test.go:1587`,
   `internal/kibana/security_entity_store/acc_test.go:332` itself).
4. **Empty/null/set/removed attribute helper** — targets the largest class directly (50 PRs). The
   recurring shape across #2448, #2682/#2691, #2759, #3832, #4718, #4766/#4768, #5435/#5500, #5495
   is exactly "an optional attribute behaves differently across unset → empty → set → removed," each
   fixed one resource at a time with a bespoke acceptance test, because no shared helper drives all
   four states and asserts an empty plan after each.
5. **State-upgrader conformance test** — targets the state-upgrade class directly and is the
   motivating example in the issue body: the same `""` (empty string in a JSON-typed field) →
   `null` upgrade bug was independently found and fixed four times (#3914 templates, #4167 ILM,
   #4173 API keys, #4166 alerting) because no single test iterates every registered state upgrader
   and asserts the conversion holds for all of them.

## What Changes

- Add two new custom `go/analysis`-based golangci-lint module plugins, following the existing
  `analysis/acctestconfigdirlint` + `analysis/acctestconfigdirlintplugin` pattern (a `golangci-lint
  run --enable-only=<name>` module plugin, wired into `.golangci.yaml`'s `linters.settings.custom`):
  - `jsonresponseclosurelint`: flags `&<expr>.JSON200.<field>` taken inside a Go function literal
    (closure) anywhere under `internal/` unless that function literal's first statement is a guard
    of the shape `if <expr>.JSON200 == nil { ... }`.
  - `accteststructurelint`: flags a `resource.Test(...)` call (acceptance test, as opposed to
    `resource.UnitTest`) whose `Steps` contain no step with `ImportState: true` and no step with
    `PlanOnly: true` positioned after the last mutating (non-import) config step.
- Add one new shared test helper package, `internal/acctest/versionskip` (or extend
  `internal/versionutils` directly — see `design.md` for the choice), exposing a single
  `-SNAPSHOT`-safe comparison primitive that every version-gated skip goes through, and ban direct
  `hashicorp/go-version` comparison methods (`LessThan`, `GreaterThan`, `GreaterThanOrEqual`,
  `Compare`) outside that package's implementation and outside already-allowlisted call sites, via a
  third lint rule (`handrolledversioncomparelint`) or a `depguard` rule — see `design.md` for which.
- Add one new shared acceptance-test helper, `internal/acctest.AssertOptionalAttributeLifecycle` (or
  similar; see `design.md`), that drives a named optional attribute through unset → empty → set →
  removed against a caller-supplied config template and asserts an empty plan after each transition.
- Add one new conformance test, `TestAllStateUpgradersNullifyEmptyStringJSONFields` (or similar) in
  a shared location, that discovers every registered `resource.StateUpgrader` across the provider's
  resources and asserts each upgrader converts `""` to `null` for every field the upgrader's schema
  marks as JSON-typed.
- Each rule ships with a failing fixture copied from the pre-fix state of one of the PRs cited
  above, proven to fail on the fixture and pass once the fixture is corrected (per rule — see
  `tasks.md`).
- Existing code that the two lint rules would flag today is fixed or explicitly allowlisted — see
  `design.md` for the per-rule disposition, since #5640's sibling fix for the JSON200 panic sites has
  not merged as of this proposal.
- Not changed: `analysis/acctestconfigdirlint` (existing lint, explicitly out of scope per the
  issue), resource/data source behavior, and any other provider code.

## Capabilities

### New Capabilities

- `lint-json200-closure-safety`: a golangci-lint module plugin bans unguarded
  `&resp.JSON200.<field>` address-of expressions inside closures under `internal/`.
- `lint-acceptance-test-structure`: a golangci-lint module plugin requires every acceptance test
  (`resource.Test`) to include an import-state step and a trailing re-plan (empty-plan) step.
- `version-skip-test-helper`: one `-SNAPSHOT`-safe version-comparison helper for test version
  gating, with hand-rolled alternatives banned outside an explicit allowlist.
- `attribute-lifecycle-test-helper`: one shared acceptance-test helper that exercises an optional
  attribute's unset/empty/set/removed lifecycle and asserts an empty plan at each transition.
- `state-upgrader-null-conformance-test`: one conformance test over all registered state upgraders
  asserting `""` JSON-typed fields upgrade to `null`.

### Modified Capabilities

- None — this proposal adds new test/lint infrastructure; it does not change any resource or data
  source's documented schema or behavior contract.

## Impact

- **Code**: new `analysis/jsonresponseclosurelint/`, `analysis/jsonresponseclosurelintplugin/`,
  `analysis/accteststructurelint/`, `analysis/accteststructurelintplugin/` module-plugin pairs (or a
  combined plugin exposing multiple analyzers — see `design.md`); a version-skip helper under
  `internal/versionutils` or a new `internal/acctest/versionskip` package; a new helper function
  under `internal/acctest`; a new conformance test under `internal/acctest` or
  `internal/provider`/equivalent; `.golangci.yaml` and `go.mod` updates to register the new module
  plugins; per-rule allowlist entries or fixes for existing violations (see `design.md`).
- **Tests**: one failing-then-passing fixture test per rule (5 total), plus unit tests for each new
  analyzer and helper.
- **CI**: `make check-lint` gains two new enabled linters; no new CI jobs, no Elastic Stack
  provisioning.
- **Users**: none — this is provider test/CI infrastructure only.
