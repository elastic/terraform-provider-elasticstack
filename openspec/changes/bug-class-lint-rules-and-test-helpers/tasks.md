Slices are sequential; each is one implementation PR and must leave `make check-lint` and
`make build` green. Start a slice only when the previous one has merged.

## S1. `jsonresponseclosurelint` (starts only after PR #5653 / issue #5640 merges)

- [ ] 1.1 Confirm #5653 is merged and `grep -rnE '&[A-Za-z_.]+\.JSON200\.[A-Za-z]+' internal` shows no
      unguarded site. If not merged, stop.
- [ ] 1.2 Add `analysis/jsonresponseclosurelint/` (analyzer, `export.go`, `analysistest` fixtures) per
      design D1. Bad fixtures: unguarded closure; guard that only logs; unguarded inner closure inside a
      guarded outer one. Good fixtures: exiting guard; nested outer retry closure with guarded inner.
- [ ] 1.3 Add `analysis/jsonresponseclosurelintplugin/` (own `go.mod`, `plugin/plugin.go` registering
      `jsonresponseclosurelint`, `LICENSE`) following `acctestconfigdirlintplugin`.
- [ ] 1.4 Wire it: `.custom-gcl.yml` plugin entry, root `go.mod` require and replace, `.golangci.yaml`
      `linters.enable` and `linters.settings.custom` (`type: module`).
- [ ] 1.5 Build with `make golangci-lint-custom`, prove a violating line is reported and that
      `//nolint:jsonresponseclosurelint` suppresses it, then run `make check-lint` on `internal/`.

## S2. Version-skip helpers and test-file lint

- [ ] 2.1 In `internal/versionutils/testutils.go` compare `Core()` in `checkSkip` and in
      `CheckIfVersionIsUnsupported`, `skipWhenVersionSupported` and `CheckIfVersionMeetsConstraints`.
      Unit tests use injected server info for `9.7.0-SNAPSHOT` vs `9.7.0` and `9.6.9` vs `9.7.0` for each
      of the six entry points, plus serverless.
- [ ] 2.2 Review existing callers that pass prerelease minimums or constraints (for example
      `slo/acc_test.go`, `tag/acc_test.go`) and confirm behavior is unchanged.
- [ ] 2.3 Add `analysis/handrolledversioncomparelint/` and `analysis/handrolledversioncomparelintplugin/`
      (type info load mode), analyzing `_test.go` files only, exempting `internal/versionutils/`. Fixtures
      cover flagged, construction not flagged, and a non-test file not flagged. Wire as in 1.4.
- [ ] 2.4 Inventory current `_test.go` sites
      (`grep -rnE '\.(LessThan|LessThanOrEqual|GreaterThan|GreaterThanOrEqual|Compare)\(' internal
      --include='*_test.go'`), classify each per design D2, migrate only true skip gates, and annotate
      the rest with `//nolint:handrolledversioncomparelint // <reason>`. Then enable the linter.

## S3. Attribute-lifecycle helper

- [ ] 3.1 Add the helper in `internal/acctest` per design D3, with a unit test using a fake that stores
      unset as empty, proving it fails and names the step.
- [ ] 3.2 Adopt it in the snapshot-repository S3 `endpoint` acceptance test with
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
