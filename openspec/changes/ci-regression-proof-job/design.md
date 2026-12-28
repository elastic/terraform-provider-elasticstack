## Context

Issue #5642 asks for a CI job proving a `fix`/`breaking` PR's regression test fails without the fix.
The maintainer direction: research the stack provisioning and `targeted-testacc` questions first,
then propose a job that triggers on `Customer impact: fix` or `breaking`, runs only the added or
changed tests against the reverted code requiring a runtime failure, then requires a pass on the PR
head. Both research questions are answered in `proposal.md` and neither blocks the job.

Code read: `.github/workflows/provider.yml` (jobs, `gate`, `pull_request` types),
`.github/scripts/workflows/lib/{gate-provider,runners/gate}.js`, `scripts/targeted-testacc/`
(`classifier.go`, `acctestpackages.go`), `scripts/changelog/internal/section` (the
`Customer impact:` parser), `Makefile`, `docker-compose.yml`, `.env.template`.

## Goals / Non-Goals

**Goals:**

- For every `fix`/`breaking` PR, prove at least one new or changed acceptance test fails at runtime
  with the production change reverted and passes on the head.
- Keep cost bounded (one stack version) and the result unambiguous: build failures, skips,
  infrastructure errors and missing tests are never accepted as proof.
- Give maintainers exactly one visible escape hatch, the `skip-regression-proof` label.

**Non-Goals:** detecting `none` PRs that change behavior; running the stack matrix; changing
`scripts/targeted-testacc`; handling intermediate commits (only base and head are compared).

## Decisions

### 1. Applicability, label and triggers

The job runs on every `pull_request` event with `provider_changes=true` and decides applicability in
its first step, so its result is never `skipped` on a PR (which keeps the gate simple, Decision 7).
That step (a) exits successfully with later steps skipped if the PR carries `skip-regression-proof`,
and (b) runs `go run ./scripts/changelog pr-impact --pr-number=<n>`, which fetches the live PR body
(not the possibly stale event payload) with the same plumbing as `validate-pr-section`, parses it
with `section.Parse`, and writes `impact=<fix|enhancement|breaking|none|unknown>` to `$GITHUB_OUTPUT`;
later steps are gated on `fix` or `breaking`. A new subcommand is used because `validate-pr-section`
does not expose the parsed value and changing its output would break `pr-changelog-check.yml`;
`scripts/changelog` internals are not importable, so `scripts/regression-proof` does not reuse them.

Triggers: `provider.yml` currently uses `[opened, synchronize, reopened]`, so a body edit or label
change would leave an old result in the gate. The types become `[opened, synchronize, reopened,
edited, labeled, unlabeled]`, as `pr-changelog-check.yml` already does. The simplest consistent
option is that every job re-runs on these events, so the gate always reflects the same run (skipping
the others would make `gate` see unexpected skips). The cost is extra CI minutes per label or body
edit; accepted, and revisit if it proves noisy. A re-run of an old workflow run reuses its stale
label payload, but each label change starts a fresh run.

The label is the only override. A label (not a PR-body marker) is used because only maintainers with
triage rights can apply it, and it is visible in the PR timeline.

### 2. Placement

New top-level job `regression-proof`, `needs: [classify, build]`, `if: provider_changes == 'true' &&
github.event_name == 'pull_request'`, `timeout-minutes: 60` (two short phases on one stack; the
matrix job allows 75 for a whole shard). It does not use `load-matrix`. Setup steps (Terraform pin,
`make vendor`, fleet image pre-pull and force-synthetics flags, readiness wait, ES API key) are
copied from the matrix `test` job, not re-specified here.

### 3. Selection: function-level diff only

`scripts/targeted-testacc` is not invoked. `classifier.go` maps every changed `.go` path to its own
directory, so a changed `_test.go` already identifies its package; running the selector and
intersecting would only re-derive that. Selection is therefore: `git diff --name-only --no-renames
-z <base>..HEAD -- '*_test.go'`; for each file, parse the post-image with `go/parser` to get every
top-level declaration's line range, and map each added/changed line (from `git diff -U0`) to its
enclosing declaration. A `TestAcc*` `FuncDecl` is selected when it is new (absent from the base
file) or owns a changed line. Hunks inside helpers, constants or check functions are not attributed
to a neighboring test (a "nearest preceding `TestAcc`" heuristic would misattribute them). The base
SHA is `HEAD^1` of the checked-out merge commit (`fetch-depth: 2`), passed explicitly. An empty set
fails the job (Decision 6).

### 4. Revert and restore mechanics

Revert is implemented in Go (`scripts/regression-proof`) so it is unit-testable. It reads
`git diff --name-status --no-renames -z <base>..<head>` (NUL-separated, so unusual file names are
safe; `--no-renames` reports a rename as a delete plus an add, so both paths are handled). Test files
(`*_test.go`, `**/testdata/**`) stay at head. Everything else is reverted, including `internal/acctest`
helpers, `go.mod`/`go.sum` and generated code. `M` and `D` entries use `git checkout <base> --
<path>`; `A` entries do not exist at base, so the file is removed (`git checkout` would error).
Reverting shared helpers or `go.mod` can make the tree stop building; that is a build failure
(Decision 5) and the job fails with the label remedy, the accepted trade-off of a strict boundary.

Restore is `git reset --hard <head-sha>` plus `git clean -fd`, where `<head-sha>` was recorded before
the revert. Unlike `git checkout HEAD -- .` (overlay mode), `reset --hard` also removes files the
revert brought back that the PR deleted, so the head phase runs on exactly the head tree. `-x` is not
used, so ignored caches survive.

### 5. Classifying `go test -json` output

Verified against `go test -json` behavior: a package-level `{"Action":"fail","Package":"x"}` with no
`Test` is emitted for ordinary runtime failures too, so an empty `Test` cannot mean a build failure.
Real build failures emit `build-output` and `build-fail` events (with `ImportPath`) and the package
`fail` event carries `FailedBuild`. The classifier therefore treats as build failure any `build-fail`
event or package `fail` with `FailedBuild`, in any package, and as runtime failure a `fail` event
whose `Test` is a selected function or subtest. Package summaries without `FailedBuild` are ignored.

Anti-vacuity rules: the reverted phase needs at least one runtime failure; skips (version gates,
missing env) and failures not attributed to a selected `Test` count for nothing. Infrastructure
errors are kept out by verifying stack readiness before the reverted run and by requiring
test-level attribution. The head phase needs a `pass` event for every selected function; skips and
absent events fail. Classifier unit tests cover a runtime failure in one package beside a build
failure in another, skip-only runs and missing events.

### 6. Failure modes and messages

Four distinct failures, each with its own message: no changed `TestAcc*` function; reverted tree does
not build; reverted tree built but no selected test failed at runtime (including all-skipped); head
phase not fully passing. The first three name `skip-regression-proof` as the remedy, since the label
is the only escape hatch. Not-applicable cases are not a pass because the KPI requires 100% of
fix/breaking PRs to carry proof.

### 7. Gate integration

The existing "Provider gate job" requirement in `ci-build-lint-test` is MODIFIED (not defined only in
the new capability) to add `regression-proof` and the event name. `gate.js` only receives job
results and cannot know the impact value, so the contract is: on `pull_request` events with
`provider_changes=true` the job always runs and `skipped` is a gate failure; `skipped` is accepted
only on non-`pull_request` events (e.g. `merge_group`, `push`) or when `provider_changes=false`.
Implementation adds `PROVIDER_GATE_REGRESSION_PROOF_RESULT` and `PROVIDER_GATE_EVENT_NAME` to the
`gate` step env and to `gate-provider.js`.

### 8. Stack

One stack at `.env.template`'s `STACK_VERSION` (currently `9.6.0`), on the job's own runner; the
matrix job already covers cross-version correctness on head. Teardown is `make docker-clean` in an
`always()` step. The job does not set `RERUN_FAILS`: a retry pass would mask the signal.

## Risks / Trade-offs

- A flaky or environment-dependent test could fail on the reverted run for the wrong reason. Failures
  are attributed to targeted tests and the stack is checked first, but a flake is not detected;
  accepted, with no reruns.
- A single stack version will not prove a fix that reproduces only on another version; version-gated
  tests that skip are rejected as proof and need the label.
- Strict revert of helpers and `go.mod` can yield build failures requiring the label.
- Every `edited`/`labeled`/`unlabeled` event re-runs the whole workflow (Decision 1).
- Extra minutes and a stack boot per `fix`/`breaking` PR, bounded by one version.

## Open questions

- Should PRs touching many packages fan out per package like the matrix job? The design runs one
  combined pass; revisit if that becomes slow.
