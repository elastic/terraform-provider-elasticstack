## Why

Nothing today proves a `fix` or `breaking` PR's new or changed test would have caught the bug it
fixes. A test can look relevant yet pass just as well without the fix, so fixes merge with tests that
never fail without the change. This gives no signal for the KPI "share of fixes needing a follow-up
fix" (issue #5642).

## What Changes

- Add a required `regression-proof` job to `.github/workflows/provider.yml` (Provider CI) and to the
  `Provider Gate`. It applies to PRs whose body says `Customer impact: fix` or `Customer impact:
  breaking`, read by a new `pr-impact` subcommand of `scripts/changelog`.
- A new standalone CLI, `scripts/regression-proof`, finds the `TestAcc*` functions the PR adds or
  changes (function-level diff of its `_test.go` files). Their packages are the directories of those
  files, so `scripts/targeted-testacc` is not invoked.
- On one single-version Elastic Stack, on its own runner, the job reverts the PR's non-test changes
  to the base commit, runs only those functions, and requires a real runtime failure (not a build
  failure, skip or infrastructure error). It then restores the PR head and requires every function
  to pass.
- A PR that changes no `TestAcc*` function, or whose reverted tree does not build, fails the job.
- The only override is a maintainer-applied `skip-regression-proof` label. There is no PR-body marker
  or other bypass.
- `provider.yml` also reacts to `edited`, `labeled` and `unlabeled` PR events, so impact or label
  changes after a green run re-evaluate the job and the gate.

## Out of Scope

- Flagging `Customer impact: none` PRs that actually change behavior (left to review tooling).
- Running the proof across the stack-version matrix.
- Changes to `scripts/targeted-testacc`.
- Sharing diff-to-function extraction with other tooling; the CLI stays standalone, like
  `scripts/targeted-testacc` and `scripts/auto-approve`.

## Capabilities

### New Capabilities

- `ci-regression-proof`: the `regression-proof` job's applicability, label override, selection,
  revert/verify execution, failure classification and stack lifecycle.

### Modified Capabilities

- `ci-build-lint-test`: the "Provider gate job" requirement gains `regression-proof` as a required
  input. A `skipped` result is accepted only for non-`pull_request` events or when
  `provider_changes=false`.

## Research: the issue's two blocking questions

**Can a second stack run in parallel?** Yes, so nothing blocks the job. The matrix `test` job starts
its stack with `make docker-fleet` on fixed `127.0.0.1` ports, but every job and matrix entry runs on
its own GitHub-hosted runner, and `provider.yml` has no `concurrency:` group. A new job's stack
cannot collide with them.

**How does `scripts/targeted-testacc` behave when non-test changes are reverted?** It is not needed.
It diffs `base..HEAD` from an explicit `--base`, and its classifier maps each changed `.go` path to
that file's own directory (`classifier.go` `packageDir`). A changed `_test.go` therefore already maps
to its package, so function-level diff detection alone yields the packages to test. Reverting
happens later against the working tree and does not affect any diff.

## Impact

- New job `regression-proof` and new `pull_request` types in `.github/workflows/provider.yml`.
- New `pr-impact` subcommand in `scripts/changelog`; new CLI `scripts/regression-proof/`.
- `Provider Gate` (`gate-provider.js`, `gate.js`, `gate` job env) gains `regression-proof` and the
  event name.
- No change to provider source, generated clients or existing acceptance tests.
