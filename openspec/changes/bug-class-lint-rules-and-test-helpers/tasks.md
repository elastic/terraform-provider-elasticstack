Four independent slices, each one implementation PR that must leave `make check-lint` and
`make build` green. Only S1 is gated, on PR #5653 merging; S2-S4 may start any time.

## S1. `jsonresponseclosurelint` (starts only after PR #5653 / issue #5640 merges)

- [ ] 1.1 Confirm #5653 is merged. Acceptance is that the lint reports nothing on the tree (not a grep
      count: 4 guarded sites still match any grep). If not merged, stop.
- [ ] 1.2 Add the analyzer in `analysis/jsonresponseclosurelintplugin/` (plugin module root, with
      `analysistest` fixtures) per design D1. Bad fixtures: unguarded closure; guard that only logs; unguarded inner closure inside a
      guarded outer one; `goto` as the guard exit. Good fixtures: exiting guard; nested outer retry closure with guarded inner.
- [ ] 1.3 Give that module its own `go.mod`, `plugin/plugin.go` registering `jsonresponseclosurelint`
      and `LICENSE`, plus a thin `analysis/jsonresponseclosurelint/export.go` re-exporting `impl.Analyzer`,
      following `acctestconfigdirlint`.
- [ ] 1.4 Wire it: `.custom-gcl.yml` plugin entry, root `go.mod` require and replace, `.golangci.yaml`
      `linters.enable` and `linters.settings.custom` (`type: module`).
- [ ] 1.5 Build with `make golangci-lint-custom`, prove a violating line is reported and that
      `//nolint:jsonresponseclosurelint` suppresses it, then run `make check-lint` on `internal/`.

## S2. Version-skip `Core()` normalization

- [ ] 2.1 Add a seam: extract the comparison in `CheckIfVersionIsUnsupported` and
      `CheckIfVersionMeetsConstraints` into functions taking a `serverInfoGetter`, as
      `checkSkip` and `skipWhenVersionSupported` already do.
- [ ] 2.2 Compare `Core()` in `checkSkip`, `skipWhenVersionSupported`, `CheckIfVersionIsUnsupported` and
      `CheckIfVersionMeetsConstraints`. Unit tests with injected server info cover `9.7.0-SNAPSHOT` vs
      `9.7.0` and `9.6.9` vs `9.7.0` for all six entry points, plus serverless.
- [ ] 2.3 Review callers that pass prerelease minimums or constraints (for example `slo/acc_test.go`,
      `tag/acc_test.go`) and confirm behavior is unchanged.

## S3. Attribute-lifecycle helper

- [ ] 3.1 Add the helper in `internal/acctest` per design D3, with a unit test using a fake that stores
      unset as empty, proving it fails and names the step.
- [ ] 3.2 Adopt it in the snapshot-repository `s3.base_path` acceptance test (not `endpoint`, see design D3) with
      `testdata/<TestName>/{unset,empty,set,removed}/`; keep existing coverage.
- [ ] 3.3 Add a short "Attribute lifecycle coverage" note to `dev-docs/high-level/testing.md`.

## S4. State-upgrader conformance test

- [ ] 4.1 Enumerate every upgrader (`grep -rE 'StateUpgraders|UpgradeState\('`, non-test files) and
      record, per upgrader, `PriorSchema` or raw-state input and `resp.State` or `resp.DynamicValue`
      output.
- [ ] 4.2 Add the test per design D4 with an explicit per-upgrader JSON-field list, covering templates,
      ILM, API keys and alerting first (#3914, #4167, #4173, #4166).
- [ ] 4.3 Add a harness test with one `PriorSchema` upgrader and one raw-state upgrader, proving neither
      is skipped, and a case where an unlisted upgrader fails the test.
- [ ] 4.4 Fix any upgrader the test shows as non-conforming, in the same PR.

## Validation (every slice)

- [ ] V.1 `make build`, `make check-lint`, `go test ./analysis/...` where relevant.
- [ ] V.2 `openspec validate bug-class-lint-rules-and-test-helpers --type change --strict`.
