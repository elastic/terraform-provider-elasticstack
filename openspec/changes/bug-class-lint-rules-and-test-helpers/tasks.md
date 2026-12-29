Three independent slices, each one implementation PR that must leave `make check-lint` and
`make build` green. Only enabling the S1 linter is gated, on PR #5653 merging; everything else may
start any time. (The former version-skip slice was dropped; see `proposal.md`.)

## S1. `jsonresponseclosurelint` (rule may land disabled; enabling waits for PR #5653 / issue #5640)

- [ ] 1.1 Before enabling the linter in `.golangci.yaml`, confirm #5653 is merged. Acceptance is that
      the lint reports nothing on the tree (not a grep count: 4 guarded sites still match any grep).
      If #5653 is not merged, do not stop: land tasks 1.2-1.5 with the linter wired but not enabled
      (or rebase onto #5653's branch), and enable it in a follow-up commit or PR once it merges.
- [ ] 1.2 Add the analyzer in `analysis/jsonresponseclosurelintplugin/` (plugin module root, with
      `analysistest` fixtures) per design D1. Bad fixtures: unguarded closure; guard that only logs;
      unguarded inner closure inside a guarded outer one; `goto` as the guard exit; guard inside an
      unrelated `if cond { ... }` branch that does not dominate the dereference. Good fixtures:
      exiting guard; nested outer retry closure with guarded inner; a site carrying
      `//nolint:jsonresponseclosurelint // reason`. Document the non-address, `JSON201`/typed-body and
      `if resp.JSON200 != nil { ... }` limits in a fixture comment.
- [ ] 1.3 Give that module its own `go.mod`, `plugin/plugin.go` registering `jsonresponseclosurelint`
      and `LICENSE`, plus a thin `analysis/jsonresponseclosurelint/export.go` re-exporting `impl.Analyzer`,
      following `acctestconfigdirlint`.
- [ ] 1.4 Wire it: `.custom-gcl.yml` plugin entry, root `go.mod` require and replace, `.golangci.yaml`
      `linters.settings.custom` (`type: module`), and `linters.enable` only once task 1.1 is satisfied.
- [ ] 1.5 Fixture-level check that `//nolint:jsonresponseclosurelint` works: build with
      `make golangci-lint-custom` and run it over a small fixture package (kept under
      `analysis/jsonresponseclosurelintplugin/`) containing one flagged line and one suppressed line
      (`nolintlint` is enabled, so the suppression carries a reason); the flagged line is reported and
      the suppressed one is not, and `nolintlint` reports nothing. Then run `make check-lint` on
      `internal/` (enabled state only).

## S2. Attribute-lifecycle helper

- [ ] 2.1 Add the helper in `internal/acctest` per design D2: it returns steps with per-step value
      assertions (null for unset, `""` for empty, caller value for set, null for removed) plus
      `ExpectEmptyPlan`. Unit-test it without the Terraform CLI as a pure test over the returned
      `[]resource.TestStep`: assert there are four steps in order, that each has the expected
      `ConfigStateChecks`/`ConfigPlanChecks` and `ConfigDirectory`, and run the state checks directly
      against a fake `statecheck.CheckStateRequest` (a hand-built `tfjson.State`) for a "wrong" case
      where unset is stored as `""` (the #2759 shape), proving the check fails and its message names
      the step.
- [ ] 2.2 Adopt it in a new `TestAccResourceSpace_DescriptionLifecycle` in
      `internal/kibana/spaces/acc_test.go` for the Optional-only `description` attribute, with
      `testdata/TestAccResourceSpace_DescriptionLifecycle/{unset,empty,set,removed}/`. This is a new
      test plus fixtures, not infrastructure-only; existing coverage (including
      `TestAccResourceSpace_ClearEmptyFields`) stays. Do not use `s3.base_path` (Optional+Computed,
      see design D2).
- [ ] 2.3 Add a short "Attribute lifecycle coverage" note to `dev-docs/high-level/testing.md`,
      including the Optional-only versus computed scoping.

## S3. State-upgrader conformance test

- [ ] 3.1 Enumerate every upgrader (`grep -rE 'StateUpgraders|UpgradeState\('`, non-test files) and
      record, per upgrader, `PriorSchema` or raw-state input and `resp.State` or `resp.DynamicValue`
      output.
- [ ] 3.2 Add the test per design D3 with an explicit per-upgrader JSON-field list, covering templates,
      ILM, API keys and alerting first (#3914, #4167, #4173, #4166), reusing helpers from the existing
      `state_upgrade_test.go` files (ILM, API key, alerting) instead of duplicating them.
- [ ] 3.3 Add a harness test with one `PriorSchema` upgrader and one raw-state upgrader, proving neither
      is skipped, and a case where an unlisted upgrader fails the test.
- [ ] 3.4 If the test shows a non-conforming upgrader, fix it in the same PR only when the fix is
      trivial (a few lines, no schema or behavior change); otherwise open a follow-up issue per
      upgrader, list it as an expected failure with the issue number in the test data, and keep the
      PR scoped to the test. No unbounded scope.

## Validation (every slice)

- [ ] V.1 `make build`, `make check-lint`, `go test ./analysis/...` where relevant.
- [ ] V.2 `openspec validate bug-class-lint-rules-and-test-helpers --type change --strict`.
