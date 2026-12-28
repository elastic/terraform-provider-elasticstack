## Why

Nothing today proves a `fix` or `breaking` PR's new or changed test would have caught the bug it
fixes. A test can look relevant yet pass just as well without the fix, so fixes merge with tests that
never fail without the change. This gives no signal for the KPI "share of fixes needing a follow-up
fix" (issue #5642).

## What Changes

- Add a required `regression-proof` check in its own workflow, `.github/workflows/regression-proof.yml`.
  It applies to PRs whose body says `Customer impact: fix` or `breaking`, read by a new `pr-impact`
  subcommand of `scripts/changelog`. `provider.yml` and `Provider Gate` are not changed.
- A new standalone CLI, `scripts/regression-proof`, finds the `TestAcc*` functions the PR adds or
  changes (function-level diff of its `_test.go` files); `scripts/targeted-testacc` is not invoked.
- On one stack (the latest non-SNAPSHOT version in the acceptance matrix), the job reverts the PR's
  non-test changes to the base commit, runs only those functions, and requires a real runtime failure
  (not a build failure, skip or infrastructure error). It then restores the PR head and requires every
  function to pass.
- A PR that changes no `TestAcc*` function, or whose reverted tree does not build, fails the job.
- The only override is a maintainer-applied `skip-regression-proof` label.
- A maintainer must add the new check to the branch-protection and merge-queue required checks (a
  repository setting, not part of the code change).

## Out of Scope

- Flagging `Customer impact: none` PRs that actually change behavior.
- Running the proof across the stack-version matrix.
- Changes to `scripts/targeted-testacc`, `provider.yml` or `Provider Gate`.

## Capabilities

### New Capabilities

- `ci-regression-proof`: the workflow's triggers, applicability, label override, selection,
  revert/verify execution, tool integrity, failure classification and stack lifecycle.

## Research: the issue's two blocking questions

**Can a second stack run in parallel?** Yes. Every job runs on its own GitHub-hosted runner, so a new
job's stack on fixed `127.0.0.1` ports cannot collide with the matrix `test` job's stacks.

**How does `scripts/targeted-testacc` behave when non-test changes are reverted?** It is not needed.
Its classifier maps each changed `.go` path to that file's own directory, so function-level diff
detection alone yields the packages to test.

## Impact

- New `.github/workflows/regression-proof.yml`; new `pr-impact` subcommand in `scripts/changelog`; new
  `latest-ga` subcommand in `scripts/version-matrix`; new CLI `scripts/regression-proof/`.
- No change to provider source, generated clients, existing acceptance tests, `provider.yml` or the
  gate.
