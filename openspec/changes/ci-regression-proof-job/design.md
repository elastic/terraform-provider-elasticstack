## Context

Issue #5642 asks for a CI job proving a `fix`/`breaking` PR's regression test fails without the fix
and passes on the head. Code read: `.github/workflows/provider.yml`, `scripts/targeted-testacc/`,
`scripts/changelog/internal/section`, `scripts/version-matrix/` (`envsync.go`, `matrix_flags.go`),
`.github/versions/acceptance-test-matrix.json`, `Makefile`, `.env.template`.

## Goals / Non-Goals

**Goals:** for every `fix`/`breaking` PR, prove at least one new or changed acceptance test fails at
runtime with the production change reverted and passes on the head; bounded cost (one stack); build
failures, skips, infrastructure errors and missing tests never count as proof; one escape hatch, the
`skip-regression-proof` label.

**Non-Goals:** detecting `none` PRs that change behavior; the stack matrix; changing
`scripts/targeted-testacc`; intermediate commits (only base and head are compared).

## Decisions

### 1. Separate workflow

The job lives in its own `.github/workflows/regression-proof.yml`, not in `provider.yml`. Re-running
`provider.yml` on `edited`/`labeled`/`unlabeled` would re-run the whole pipeline (measured at about 56
acceptance-matrix jobs, roughly 1,345 runner-minutes, plus about 35 minutes of other jobs, per run),
any label would trigger it, and `provider.yml` has no concurrency group. A separate workflow also
removes the Provider Gate contradiction and the `load-matrix` dependency, and leaves `Provider Gate`
untouched.

`pull_request` (not `pull_request_target`) is used, so fork PRs get no secrets.

### 2. Triggers and no-op events

Triggers: `pull_request` types `opened`, `synchronize`, `reopened`, `edited`, `labeled`, `unlabeled`,
and `merge_group`. The first step decides:

- `merge_group`: report success immediately with a message that the proof ran on the PR, so the merge
  queue is not stuck on a required check that never reports.
- `labeled`/`unlabeled` for a label other than `skip-regression-proof`, and `edited` without
  `github.event.changes.body`: succeed as a no-op.

Concurrency group is `regression-proof-<PR number>` with `cancel-in-progress: true`, but only for
events that do work. No-op events use a unique group (`github.run_id`) so an unrelated label cannot
cancel a running proof and report a false green.

### 3. Live data and applicability

The job reads the PR body and labels from the live PR through the API at run time, never from the
event payload, so re-running an old run after removing the label cannot reuse a stale override. After
the no-op filter: (a) if the live labels include `skip-regression-proof`, succeed with later steps
skipped; (b) otherwise `pr-impact --pr-number=<n>` (built like `validate-pr-section`, parsed with
`section.Parse`) writes `impact=<fix|enhancement|breaking|none|unknown>`; later steps run only for
`fix` or `breaking`. A new subcommand is needed because `scripts/changelog` internals are not
importable and changing `validate-pr-section` output would break `pr-changelog-check.yml`.

The label is the only override; only maintainers with triage rights can apply it and it is visible in
the PR timeline.

The check this workflow reports (job name `regression-proof`) is the new required check. A maintainer
must add it to branch protection and the merge-queue required checks; the repository cannot set this
from code.

### 4. Stack version and runner

One stack at the latest non-SNAPSHOT version in `.github/versions/acceptance-test-matrix.json`
(currently `9.6.0`; the same rule `version-matrix sync-env` uses for `.env.template`, via `LatestGA`).
A small `version-matrix latest-ga` subcommand reads that file and emits the version and its
`FlagsForVersion` values, so no `needs: load-matrix` or matrix is used. For any 9.x version those flags
are runner `ubuntu-latest`, the default fleet image, no pre-pull and no force-synthetics; the `test`
job also uses `ubuntu-latest` for such versions. The job therefore uses fixed `runs-on:
ubuntu-latest`, omits the pre-pull and synthetics steps, and fails if `latest-ga` reports a runner
other than `ubuntu-latest` or `prePullFleet`/`forceSynthetics` set. Setup steps copied from the `test`
job: Terraform pin, `make vendor`, `make docker-fleet` (with `FLEET_IMAGE` from the output), readiness
wait, ES API key. `timeout-minutes: 60`.

### 5. Selection: function-level diff only

`scripts/targeted-testacc` is not invoked. Selection: `git diff --name-only --no-renames -z
<base>..HEAD -- '*_test.go'`; per file, parse the post-image with `go/parser` for every top-level
declaration's line range, and map each added/changed line (from `git diff -U0`) to its enclosing
declaration. A `TestAcc*` `FuncDecl` is selected when new or when it owns a changed line; helper,
constant or check-function hunks never select a neighboring test. The base SHA is `HEAD^1` of the
checked-out merge commit (`fetch-depth: 2`). An empty set fails the job (Decision 8).

### 6. Tool integrity

`scripts/regression-proof` and `scripts/changelog` are built into binaries from a checkout of the
base commit, before any revert, and the prebuilt binaries run `select`, `revert`, `classify` and
`restore`. Building from the PR head would let a PR change the tool that grades it, and a fix that
touches `scripts/regression-proof` or `go.mod` would be judged by a reverted or skewed tool; building
from base is trusted, at the cost that tool changes are validated by their own unit tests (the
`unit-test` job runs `go test ./scripts/...`), not by their own PR. If base has no such tool yet, the
build fails and the job fails with the label remedy. `go.mod`/`go.sum` changes in a fix PR are reverted
with the other non-test files and may cause a reverted-tree build failure, which fails the job with the
label remedy; the prebuilt binary is unaffected.

### 7. Revert and restore

The CLI reads `git diff --name-status --no-renames -z <base>..<head>` (a rename is a delete plus an
add). Test files (`*_test.go`, `testdata/` paths) stay at head. All other paths, including
`internal/acctest` helpers, `go.mod`, `go.sum` and generated code, are reverted: `git checkout <base>
-- <path>` for `M`/`D`, file removal for `A` (checkout would fail on a path absent at base). Restore is
`git reset --hard <head-sha>` plus `git clean -fd` (recorded before the revert), not an overlay
checkout, which would leave files the PR deleted. `-x` is not used, so ignored caches survive. A
reverted tree that does not build is a build failure (Decision 8).

### 8. Classifying `go test -json` and failure messages

A package-level `fail` without `Test` is emitted for ordinary runtime failures too. A build failure is
any `build-fail` event or package `fail` with `FailedBuild`, in any package; a runtime failure is a
`fail` event whose `Test` is a selected function or subtest. The reverted phase needs no build failure
and at least one runtime failure; skips and failures not attributed to a selected `Test` count for
nothing. Stack readiness is verified first. The head phase needs a `pass` event for every selected
function; skips and missing events fail. Classifier tests cover a runtime failure beside a build
failure in another package, skip-only runs and missing events.

Four distinct failures: no changed `TestAcc*` function; reverted tree does not build; no selected
test failed at runtime on the reverted tree; head phase not fully passing. The first three name
`skip-regression-proof` as the remedy.

### 9. Teardown

`make docker-clean` runs in an `always()` step. `RERUN_FAILS` is not set: a retry would mask the signal.

## Risks / Trade-offs

- A flaky test could fail on the reverted run for the wrong reason; failures are attributed to targeted
  tests and readiness is checked, but flakes are accepted, with no reruns.
- One stack version will not prove a fix that reproduces only on another; skipped version-gated tests
  need the label.
- Strict revert of helpers and `go.mod` can yield build failures requiring the label.
- A required check from a separate workflow depends on a human adding it to branch protection.
