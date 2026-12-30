Three independent slices, each one implementation PR that must leave `make check-lint` and
`make build` green. Only enabling the S1 linter is gated, on PR #5653 merging; everything else may
start any time. (The former version-skip slice was dropped; see `proposal.md`.)

## S1. `jsonresponseclosurelint` (rule may land disabled; enabling waits for PR #5653 / issue #5640)

- [x] 1.1 Before enabling the linter in `.golangci.yaml`, confirm #5653 is merged. Acceptance is that
      the lint reports nothing on the tree (not a grep count: 4 guarded sites still match any grep).
      If #5653 is not merged, do not stop: land tasks 1.2-1.5 with the linter wired but not enabled
      (or rebase onto #5653's branch), and enable it in a follow-up commit or PR once it merges.
- [x] 1.2 Add the analyzer in `analysis/jsonresponseclosurelintplugin/` (plugin module root) per
      design D1. Following `acctestconfigdirlint`, the `analysistest` tests live in the root-module
      wrapper: `analysis/jsonresponseclosurelint/analyzer_test.go` with fixtures under
      `analysis/jsonresponseclosurelint/testdata/src/` (a fixture package inside the separate plugin
      module would not be seen by root `./...`, and golangci-lint skips `testdata`). Stub `JSON200`
      types are supplied by small stub packages in `testdata/src/` (hand-written response structs with
      a `JSON200 *struct{ Item T }` field), as the existing wrapper does for `acctest` stubs. Run with
      `go test ./analysis/jsonresponseclosurelint/...`. Bad fixtures: unguarded closure; guard that
      only logs; unguarded inner closure inside a guarded outer one; `goto` as the guard exit; guard
      inside an unrelated `if cond { ... }` branch; `||` guard; `else`-exit form; guard only in an
      outer closure before an inner capturing closure. Good fixtures: exiting guard; nested outer
      retry closure with guarded inner; `&resp.JSON200.Item` inside `if resp.JSON200 != nil { ... }`
      (the analyzer special-cases this per D1); a site with no enclosing function literal. Document
      the non-address and `JSON201`/typed-body limits in a fixture comment. Do not put
      `//nolint:jsonresponseclosurelint` in these fixtures: `analysistest` does not apply golangci
      suppression (nolint is tested only in task 1.5).
- [x] 1.3 Give that module its own `go.mod`, `plugin/plugin.go` registering `jsonresponseclosurelint`
      and `LICENSE`, plus a thin `analysis/jsonresponseclosurelint/export.go` re-exporting `impl.Analyzer`,
      following `acctestconfigdirlint`.
- [x] 1.4 Wire it: `.custom-gcl.yml` plugin entry, root `go.mod` require and replace, `.golangci.yaml`
      `linters.settings.custom` (`type: module`, with a `description:` field as for
      `acctestconfigdirlint`), and `linters.enable` only once task 1.1 is satisfied.
- [x] 1.5 Fixture-level check that `//nolint:jsonresponseclosurelint` works: build with
      `make golangci-lint-custom` and run it over a small fixture package (kept outside
      `testdata` so golangci-lint sees it, for example `analysis/jsonresponseclosurelintplugin/nolintcheck/`,
      inside the plugin module so root `./...` does not build it) containing one flagged line and one suppressed line
      (`nolintlint` is enabled, so the suppression carries a reason); the flagged line is reported and
      the suppressed one is not, and `nolintlint` reports nothing. Then run `make check-lint` on
      `internal/` (enabled state only).

## S2. Attribute-lifecycle helper

- [x] 2.1 Add the helper in `internal/acctest` per design D2: it takes optional `ConfigVariables` and `ProtoV6ProviderFactories` and returns steps with per-step
      value assertions (each check wrapped to prefix the step name) (null for unset, `""` for empty, caller value for set, null for removed) plus
      `ExpectEmptyPlan`. Unit-test it without the Terraform CLI as a pure test over the returned
      `[]resource.TestStep`: assert there are four steps in order, that each has the expected
      `ConfigStateChecks`/`ConfigPlanChecks` and `ConfigDirectory`, and run the state checks directly
      against a fake `statecheck.CheckStateRequest` (a hand-built `tfjson.State`) for a "wrong" case
      where unset is stored as `""` (the #2759 shape), proving the check fails and its message names
      the step.
- [x] 2.2 Adopt it in a new `TestAccResourceSpace_DescriptionLifecycle` in
      `internal/kibana/spaces/acc_test.go` for the Optional-only `description` attribute, with
      `testdata/TestAccResourceSpace_DescriptionLifecycle/{unset,empty,set,removed}/`. This is a new
      test plus fixtures, not infrastructure-only; existing coverage (including
      `TestAccResourceSpace_ClearEmptyFields`) stays. Do not use `s3.base_path` (Optional+Computed,
      see design D2). Result of the first run: the `unset`, `empty` and `set` steps pass; the
      `removed` step (set -> unset) fails with "Provider produced inconsistent result after apply:
      .description: was null, but now \"lifecycle description\"" because `update.go` sends a nil
      description and the Kibana PUT keeps the stored value. Fixing it needs a behavior decision
      (send `""` and reconcile `""` versus null on read, which must not break
      `TestAccResourceSpace_ClearEmptyFields`), so it is a follow-up. All four steps run: the
      fourth step sets `ExpectError` for "inconsistent result after apply" to pin this KNOWN BUG,
      and the test must be flipped (drop the `ExpectError`) when the provider is fixed.
- [x] 2.3 Add a short "Attribute lifecycle coverage" note to `dev-docs/high-level/testing.md`,
      including the Optional-only versus computed scoping.

## S3. State-upgrader conformance test

- [x] 3.1 Enumerate every upgrader (`grep -rE 'StateUpgraders|UpgradeState\('`, non-test files) and
      record, per upgrader, `PriorSchema` or raw-state input and `resp.State` or `resp.DynamicValue`
      output.
- [x] 3.2 Add the test per design D3 with an explicit per-upgrader JSON-field list, covering templates,
      ILM, API keys and alerting first (#3914, #4167, #4173, #4166). The existing per-resource
      `state_upgrade_test.go` helpers are unexported and live in `_test.go` files of other packages,
      so they cannot be imported; the test data instead mirrors the prior-state shapes those tests
      assert, and the shared `stateutil` helpers are exercised through the real upgraders.
- [x] 3.3 Add a harness test with one `PriorSchema` upgrader and one raw-state upgrader, proving neither
      is skipped, and a case where an unlisted upgrader fails the test.
- [x] 3.4 If the test shows a non-conforming upgrader, fix it in the same PR only when the fix is
      trivial (a few lines, no schema or behavior change); otherwise open a follow-up issue per
      upgrader and add it to the issue-scoped known-nonconforming allowlist (entry requires the issue
      number; the test fails once the upgrader is fixed so the entry must be removed). Keep the PR
      scoped to the test. No unbounded scope. Result: every listed upgrader conforms, so the allowlist
      ships empty. Two upgraders are recorded in the table with a reason rather than asserted:
      `kibana_security_role` `metadata` (checked against the pre-migration SDKv2 resource: it was
      validated with `StringIsJSON`, which rejects `""`, and read only set it when the API returned
      metadata, so a legacy `""` cannot be stored and no nullification is needed) and SLO v0 (no legacy JSON-string
      attribute was identified in the v0 schema, but the v0 schema was not exhaustively diffed against
      the current one).

## Validation (every slice)

- [x] V.1 `make build`, `make check-lint`, `go test ./analysis/...` where relevant.
- [x] V.2 `openspec validate bug-class-lint-rules-and-test-helpers --type change --strict`.
