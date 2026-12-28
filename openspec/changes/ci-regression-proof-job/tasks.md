## 1. `scripts/changelog`: expose the parsed impact value

- [ ] 1.1 Add a new `pr-impact` subcommand to `scripts/changelog/main.go` that fetches the PR body the
      same way `validate-pr-section` does (reusing `githubx`/the existing `pullRequestFetcher`), runs
      it through `section.Parse`, and writes `impact=<fix|enhancement|breaking|none|unknown>` to
      `$GITHUB_OUTPUT` (`unknown` when parsing fails or no changelog section exists).
- [ ] 1.2 Unit-test `pr-impact` against the existing `section`/`prcheck` test fixtures for each impact
      value plus the missing/unparseable case.

## 2. `scripts/regression-proof`: new CLI for test-function diff selection

- [ ] 2.1 Scaffold `scripts/regression-proof/main.go` as a standalone `package main` (following the
      `scripts/targeted-testacc` and `scripts/auto-approve` convention), accepting `--base`,
      `--packages-json` (or re-invoking `scripts/targeted-testacc` itself — decide during
      implementation which is cleaner) and emitting a JSON result: targeted function names, their
      packages, and a `-run` regex.
- [ ] 2.2 Implement the `_test.go` diff walk: `git diff --name-only --no-renames <base>..HEAD --
      '*_test.go'`, then per file, `git diff -U0 <base>..HEAD -- <file>` hunk parsing, attributing
      each added line to its nearest preceding top-level `func TestAcc\w+\(` in the post-image
      content; a function is "added or changed" if it has no pre-image counterpart or any hunk
      touches its line range.
- [ ] 2.3 Invoke `go run ./scripts/targeted-testacc/... --base=<base> --total-shards=1` as a
      subprocess and parse `selected_packages` from its JSON output.
- [ ] 2.4 Intersect: keep only functions from 2.2 whose package (derived from the `_test.go` file's
      directory, matching `scripts/targeted-testacc/classifier.go`'s `packageDir` convention) is in
      2.3's selected set.
- [ ] 2.5 Fail (non-zero exit, descriptive stderr) when the intersection is empty.
- [ ] 2.6 Unit tests covering: new function, changed function body, unchanged function with an
      unrelated nearby diff hunk (must NOT be selected), function outside the targeted-testacc
      package set (must be excluded), and the empty-result failure path.

## 3. Revert/verify execution script or Makefile target

- [ ] 3.1 Add a `make regression-proof` target (or a dedicated shell script under
      `.github/scripts/`) that: reverts non-test files (`git diff --name-only <base>..HEAD | grep -v
      -E '(^|/)testdata/' | grep -v -E '_test\.go$' | xargs -r git checkout <base> --`), runs
      `go test -json -run '<regex>' <packages...>` under `TF_ACC=1` against the already-running
      stack, and classifies the `test2json` event stream per the build-failure-vs-runtime-failure
      rule in `design.md` Decision 5.
- [ ] 3.2 On a satisfied reverted-code phase, restore the PR-head tree (`git checkout HEAD -- .`) and
      re-run the same `-run` regex/packages, requiring every targeted function to pass.
- [ ] 3.3 Surface the three distinct failure modes (build failure, no-runtime-failure, PR-head still
      failing) as distinct, human-readable job failure messages.
- [ ] 3.4 Explicitly do not set `RERUN_FAILS`/gotestsum rerun flags for this invocation (see
      `design.md` Risks).

## 4. `provider.yml`: wire the new job

- [ ] 4.1 Add the `regression-proof` job: `needs: [classify, build]`; `if:` gated on
      `provider_changes=true` and `github.event_name == 'pull_request'`; first step runs
      `scripts/changelog pr-impact` and gates remaining steps on `impact == 'fix' || impact ==
      'breaking'`.
- [ ] 4.2 Checkout with `fetch-depth: 2` (matching `load-matrix`'s existing convention for resolving
      `HEAD^1`); resolve and pass the PR base SHA explicitly to `scripts/regression-proof` (do not
      rely on `targeted-testacc`'s own `HEAD^1` fallback inside this job).
- [ ] 4.3 Provision the stack via `make docker-fleet` using `.env.template`'s pinned `STACK_VERSION`
      (read it the same way the `lint`/`unit-test` jobs read `.terraform-version`).
- [ ] 4.4 Run the selection (task 2), then the revert/verify execution (task 3).
- [ ] 4.5 Add an `always()` teardown step running `make docker-clean`.
- [ ] 4.6 Add Docker Compose failure-diagnostics logging on failure, mirroring the matrix `test`
      job's existing `Docker compose logs` step.

## 5. Provider Gate wiring

- [ ] 5.1 Extend `.github/scripts/workflows/lib/runners/gate.js` (or its equivalent) to accept
      `regression-proof`'s result and the PR's impact applicability, following the same
      "intentionally skipped vs. unexpectedly skipped" pattern already used for the
      `provider_changes=false` case.
- [ ] 5.2 Add the new `PROVIDER_GATE_REGRESSION_PROOF_RESULT` env wiring in the `gate` job step,
      alongside the existing `PROVIDER_GATE_*` env vars.

## 6. Documentation and specs

- [ ] 6.1 At implementation time, run
      `OPENSPEC_TELEMETRY=0 ./node_modules/.bin/openspec validate ci-regression-proof-job --type
      change` and resolve any reported issues.
- [ ] 6.2 After implementation and verification against a live Elastic Stack (not part of this
      proposal-only change), sync the delta spec under
      `openspec/changes/ci-regression-proof-job/specs/ci-regression-proof/spec.md` into
      `openspec/specs/ci-regression-proof/spec.md` and archive the change.
