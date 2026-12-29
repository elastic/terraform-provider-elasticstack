## Context

Issue #5642 asks for a CI job proving a `fix`/`breaking` PR's regression test fails without the fix
and passes on the head.

## Goals / Non-Goals

**Goals:** prove, for every `fix`/`breaking` PR, that at least one new or changed test (unit or
acceptance) fails at runtime with the production change reverted and passes on head; at most one stack;
build failures, skips, timeouts, kills and missing tests never count; one maintainer escape hatch, the label.

**Non-Goals:** detecting `none` PRs that change behavior; the stack matrix; intermediate commits.

## Decisions

### 1. Separate workflow

Re-running `provider.yml` on `edited`/`labeled`/`unlabeled` would repeat the whole pipeline (about 56
acceptance jobs, roughly 1,345 runner-minutes), and it has no concurrency group. A separate workflow
also removes the Provider Gate contradiction. `pull_request` (not `pull_request_target`) gives fork PRs
no secrets.

### 2. Triggers and check naming

One job, triggered by `pull_request` (`opened`, `synchronize`, `reopened`, `edited`, `labeled`,
`unlabeled`) and `merge_group`, whose `name:` is an expression on the event:

| Event | Job name | Result |
| --- | --- | --- |
| `opened`, `synchronize`, `reopened`; `edited` with `changes.body` or `changes.base`; `labeled`/`unlabeled` of `skip-regression-proof` | `regression-proof` | full evaluation |
| other `labeled`/`unlabeled`; other `edited` | `regression-proof (no-op)` | success, nothing run |
| `merge_group` | `regression-proof` | immediate success (proof ran on the PR) |

Only `regression-proof` is required. A no-op run under that name would be the newest check run for the
head SHA and could turn a red proof green (push, proof red, label `bug` added, no-op green, merge
unblocked without the override). A job-level `if:` does not help: a skipped job reports a skipped check
run, which passes a required check. A different name keeps no-op runs off the required check without
depending on whether a later same-name run replaces an earlier one. The real-run sequence (red proof,
then the override label gives green) does rely on that, which is unverified. Verifying it, and the
`name:` expression, on a throwaway PR is a gating task (3.6) that MUST complete before the check is
added to branch protection (4.1). Fallback if a later run does not replace an earlier red one: a single
aggregator job (always runs, needs the proof job, fails if it failed and no override) as the only
required check, or the commit status API to post `regression-proof` explicitly.

Under `pull_request` the checked-out HEAD is the merge commit of the PR into base. Base is `HEAD^1`
and head is that checked-out HEAD (never the PR branch tip SHA). `merge_group` evaluates against the PR
merge ref only.

Concurrency: `regression-proof-<PR number>` with `cancel-in-progress` for real `pull_request` runs;
`regression-proof-<github.ref>` without cancelling for `merge_group`; `github.run_id` for no-op runs,
so an unrelated label cannot cancel a running proof.

### 3. Live data and applicability

The first step reads the live labels with `gh api`, never the event payload, so an old re-run cannot
reuse a stale override. Permissions are `contents: read` and `pull-requests: read`. With `skip-regression-proof` present the job
succeeds with later steps skipped. Otherwise only `pr-impact` is built, from the base checkout (one
small binary, cheaper and less drift-prone than parsing the body in shell), and writes
`impact=<fix|enhancement|breaking|none|unknown>` from the live body via `section.Parse`. Other tools
are built and the stack started only for `fix` or `breaking`, so unrelated PRs pay for neither. Changing
`validate-pr-section` output would break `pr-changelog-check.yml`, hence a new subcommand.

If title or labels suggest a fix (a `bug` label, `fix` in the title) but impact is not `fix`, the job
emits a non-blocking warning annotation. A maintainer must add `regression-proof` to branch protection and the merge-queue required checks once
it has reported.

### 4. Stack version and runner

When a `TestAcc*` function is selected, one stack starts at the latest non-SNAPSHOT version in
`.github/versions/acceptance-test-matrix.json` (currently `9.6.0`). A
`version-matrix latest-ga` subcommand emits the version and its `FlagsForVersion`; for 9.x these mean
`ubuntu-latest`, no fleet pre-pull, no forced synthetics, so the job uses fixed `ubuntu-latest` and
fails (with a clear message) if the flags say otherwise (non-ubuntu runner, fleet pre-pull, synthetics). Setup is copied
from the `test` job. Unit-only selections skip all stack steps (`latest-ga`, `docker-fleet`).

The pinned Terraform CLI install runs unconditionally, not only for acceptance selections: unit tests
using `resource.UnitTest` also run Terraform, and an unpinned parallel download fails (see #5610).
Only stack steps are conditional on a selected `TestAcc*`.

### 5. Selection: function-level diff only

`go/parser` gives each top-level declaration's line range in the post-image of changed `_test.go`
files; each changed line (`git diff -U0`) maps to its enclosing declaration, so helper, constant or
check-function hunks never select a neighbor. A `testdata/` change selects nothing by itself. Base is
`HEAD^1` and head is the checked-out HEAD, the merge commit (`fetch-depth: 2`).

### 6. Tool integrity

`scripts/regression-proof` and `scripts/changelog` are built from the base commit before any revert,
into `$RUNNER_TEMP` (outside the workspace, so `git clean -fd` cannot delete them).
This is not a security control: under `pull_request` the workflow file comes from the PR merge commit,
so a PR author can edit it or tamper with binaries; the runner is ephemeral with no secrets, so this
only allows forging the check, and merging still needs human review. Building from base only
prevents accidental skew, so a fix that edits `scripts/regression-proof` or `go.mod` is not graded by a
reverted tool. Bootstrap: until the tools
exist on base the build fails and the job fails with the label remedy, so the implementing PR needs
`skip-regression-proof`. Reverted `go.mod`/`go.sum` may break the build, which also needs the label.

### 7. Restore

Restore is `git reset --hard <head>` (the checked-out HEAD merge commit) plus `git clean
-fd`, not an overlay checkout, which would leave files the PR deleted.

### 8. Running and classifying `go test -json`

Per phase: unit functions (`-timeout 5m`, no stack), then acceptance functions (`TF_ACC=1`,
`-timeout 15m`), `-p 1` so packages run sequentially and share the one stack. Go's `-timeout` is per
package test binary and excludes compile time, so it does not bound the job: N packages can take N times
the value. Overall budget: the whole test phase runs under a wrapper `timeout` (for both phases and
the stack setup combined, leaving room for teardown within `timeout-minutes: 60`), and `select` fails
when the number of selected packages exceeds a cap (acceptance and unit separately), with the
`skip-regression-proof` remedy. `ACCTEST_TIMEOUT` (120m) is not used. Both outputs go to one `classify`.

- Build failure: any `build-fail` event or package `fail` with `FailedBuild`, in any package.
- Runtime failure: a `fail` event whose `Test` is a selected function or subtest.
- Panics: a panic in the test goroutine or a subtest emits `fail` with `Test`. A panic in a goroutine
  the test spawned (provider handlers run in gRPC goroutines) emits only `output` lines and a package
  `fail` with empty `Test` and no `FailedBuild`; verified in scratch modules (go1.27). Under
  `t.Parallel()` the `panic:` output can be labeled with a sibling, and every in-flight test is left
  with `run` but no terminal event. Rule (see the spec): in-flight selected tests are attributed only if a `panic:` line is in the
  package output; `panic:`-carrying selected tests are attributed. The reverted phase counts if at least one is; sibling over-attribution is tolerated
  because the head phase must pass every selected test. `panic: test timed out` is not a runtime failure.
- Killed process: an in-flight test (run, no terminal event) is attributed only when a `panic:` line
  (not `test timed out`) appears in that package's output. OOM or SIGKILL leaves no panic, so it is not
  proof: the job fails as an infrastructure error (inconclusive), not as a proof.
- Skips and unattributed failures count for nothing. Head phase: every selected function must `pass`.

Four failures: no changed `Test*` function; reverted tree does not build; no selected test failed at
runtime on the reverted tree; head phase not fully passing. The first three name the label.

### 9. Teardown

An `always()` step restores the head tree, then runs `make docker-clean`, since it uses the Makefile
and compose file of whatever tree is checked out. Before teardown, verify that compose and `.env`
handling survives `git clean -fd` (untracked, non-ignored generated files); the step fails loudly otherwise. `RERUN_FAILS` is not set.

## Risks / Trade-offs

- Flaky tests could fail the reverted run for the wrong reason; accepted, no reruns.
- One stack version cannot prove a fix specific to another; skipped or version-gated tests need the label.
- Strict revert of helpers and `go.mod` can yield build failures requiring the label.
- The `Customer impact:` line is author-controlled, so an author can bypass the job by not writing
  `fix`/`breaking`; only the label is maintainer-gated. Mitigated by a non-blocking warning and review.
- Body `edited` events re-run (and cancel) a proof in progress; accepted cost.
- `merge_group` evaluates against the PR merge ref only and does not re-prove against the queue head.
