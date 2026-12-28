## Why

Nothing today proves a `fix` or `breaking` PR's new or changed test would have caught the bug it
fixes, so fixes merge with tests that pass just as well without the change. This gives no signal for
the KPI "share of fixes needing a follow-up fix" (issue #5642).

## What Changes

- Add a required `regression-proof` check in its own workflow, `.github/workflows/regression-proof.yml`,
  for PRs whose live body says `Customer impact: fix` or `breaking` (read by a new `pr-impact`
  subcommand of `scripts/changelog`). `provider.yml` and `Provider Gate` are unchanged.
- A new CLI, `scripts/regression-proof`, finds the `Test*` functions the PR adds or changes
  (function-level diff of its `_test.go` files), unit and acceptance (`TestAcc*`) alike.
- The job reverts the PR's non-test changes to base, runs only those functions, and requires a real
  runtime failure (not a build failure, skip, timeout or infrastructure error). It then restores head
  and requires every function to pass. One stack (latest non-SNAPSHOT version in the acceptance
  matrix) starts only when a `TestAcc*` function is selected.
- A PR that changes no `Test*` function (even one editing a `testdata/` fixture), or whose reverted
  tree does not build, fails the job.
- Events that cannot change the outcome (unrelated labels, edits to neither body nor base) run under
  the job name `regression-proof (no-op)`, so they never replace the required check's result.
- The only override is a maintainer-applied `skip-regression-proof` label.
- A maintainer must add the check to branch protection and the merge queue (a repository setting).
  The implementing PR needs the label until the tools exist on base.

## Out of Scope

- Flagging `Customer impact: none` PRs that change behavior; running across the version matrix.

## Capabilities

### New Capabilities

- `ci-regression-proof`: the regression-proof workflow's triggers, selection, execution and classification.

## Research: the issue's two blocking questions

A second stack can run in parallel: each job has its own runner, so fixed `127.0.0.1` ports cannot
collide. `scripts/targeted-testacc` is not needed: function-level diff detection yields the packages.

## Impact

- New workflow, `pr-impact` in `scripts/changelog`, `latest-ga` in `scripts/version-matrix`, and
  `scripts/regression-proof/`. No provider source, test, `provider.yml` or gate changes.
