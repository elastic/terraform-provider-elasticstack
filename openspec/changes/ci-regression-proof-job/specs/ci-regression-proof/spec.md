## ADDED Requirements

### Requirement: Workflow and triggers

The `regression-proof` job SHALL live in `.github/workflows/regression-proof.yml`, separate from `provider.yml`, triggered by `pull_request` types `opened`, `synchronize`, `reopened`, `edited`, `labeled`, `unlabeled`, and by `merge_group`. Maintainers SHALL configure the check `regression-proof` (only) as required for branches and the merge queue. A `merge_group` run SHALL succeed immediately as `regression-proof`.

The job SHALL declare `permissions` `contents: read` and `pull-requests: read`. Under `pull_request` the base SHALL be `HEAD^1` and the head SHALL be the checked-out HEAD (the PR merge commit); the PR branch tip SHA SHALL NOT be used.

#### Scenario: Merge group

- **WHEN** a `merge_group` event runs
- **THEN** `regression-proof` SHALL succeed immediately

#### Scenario: Non-merge_group trigger

- **WHEN** a `pull_request` event of type `opened`, `synchronize` or `reopened` runs
- **THEN** the job SHALL NOT take the immediate-success `merge_group` path and SHALL evaluate the PR

### Requirement: Check naming

The job name SHALL be `regression-proof` for `opened`, `synchronize`, `reopened`, `merge_group`, `edited` with a body or base change, and `labeled`/`unlabeled` of `skip-regression-proof`. Any other `labeled`/`unlabeled` or `edited` event SHALL run as `regression-proof (no-op)`, succeed without running anything, and SHALL NOT report as `regression-proof`.

#### Scenario: No-op event cannot unblock a failed proof

- **GIVEN** a push whose `regression-proof` run failed
- **WHEN** label `bug` is added
- **THEN** only `regression-proof (no-op)` SHALL report and `regression-proof` SHALL remain failed
- **WHEN** `skip-regression-proof` is then added
- **THEN** a real run SHALL report `regression-proof` as success
- **WHEN** that label is removed
- **THEN** a real run SHALL execute the proof again

### Requirement: Concurrency

Real runs SHALL share a per-PR concurrency group with cancel-in-progress; no-op runs a unique group; `merge_group` runs a group derived from the ref.

#### Scenario: Unrelated label during a proof

- **GIVEN** a running proof
- **WHEN** an unrelated label is added
- **THEN** the proof SHALL NOT be cancelled

### Requirement: Applicability

After reading the live labels, the job SHALL read `Customer impact` from the live PR body via `scripts/changelog pr-impact`, built from the base checkout before any other tool. Remaining steps SHALL run only for `fix` or `breaking`; for any other value, including missing or unparseable, they SHALL be skipped, no other tool built, and the job SHALL succeed. A body `edited` event SHALL re-evaluate. When the impact is not `fix` but the PR has a `bug` label or `fix` in its title, the job SHALL emit a non-blocking warning annotation and still succeed.

#### Scenario: Fix-like PR with other impact

- **GIVEN** a PR labeled `bug` whose body says `Customer impact: none`
- **THEN** the job SHALL succeed with a warning and run nothing else

#### Scenario: Impact edited

- **GIVEN** a body edited from `enhancement` to `fix`
- **THEN** the job SHALL run the proof

### Requirement: Skip label override

The job SHALL read the PR labels from the live PR via the API, not from the event payload. If `skip-regression-proof` is present, it SHALL skip all remaining steps without starting a stack and succeed. This label is the only override that needs a maintainer; no PR-body marker SHALL be honored. The author-controlled `Customer impact:` line remains an accepted bypass (see Applicability).

#### Scenario: Label removed, old run re-run

- **GIVEN** a run created while the label was present, and the label since removed
- **WHEN** that run is re-run
- **THEN** the job SHALL NOT apply the override and SHALL run the proof

### Requirement: Tool integrity

The job SHALL build `scripts/regression-proof` and `scripts/changelog` from a checkout of the base commit into a directory outside the workspace (such as `$RUNNER_TEMP`), so `git clean -fd` cannot delete them, before any revert and run those binaries for every later step. This prevents skew from the revert; it is not a security control. If the tools do not exist on base, the job SHALL fail with the `skip-regression-proof` remedy.

#### Scenario: Fix changes the tool

- **GIVEN** a fix PR that modifies `scripts/regression-proof`
- **THEN** `classify` and `restore` SHALL run from the base-built binary

### Requirement: Test-function selection

The job SHALL select top-level `Test*` functions (except `TestMain`) that are added or have a changed line in their declaration range in the PR's `_test.go` files, attributing each changed line to its enclosing top-level declaration via `go/parser`. `TestAcc*` names are acceptance tests, others unit tests.

#### Scenario: New or changed function

- **GIVEN** a PR that adds `TestAccFoo_regression` and edits the body of `TestFoo`
- **THEN** both SHALL be selected, one acceptance and one unit

#### Scenario: Neighboring helper changed

- **GIVEN** a hunk inside a helper declared after an unchanged `TestBar`
- **THEN** `TestBar` SHALL NOT be selected

### Requirement: No test function changed

If no function is selected, including when the only test change is a `testdata/` fixture, the job SHALL fail, stating the PR changes no test function and naming `skip-regression-proof` as the remedy. A PR selecting only unit tests SHALL be able to pass without the label.

#### Scenario: No test changed

- **GIVEN** a `fix` PR that changes no `Test*` function, or only a `testdata/*.tf` fixture
- **THEN** the job SHALL fail with that message

#### Scenario: Unit-test-only PR

- **GIVEN** a `fix` PR whose only changed tests are unit tests that fail on the reverted tree and pass on head
- **THEN** no stack SHALL be started and the job SHALL succeed without the label

### Requirement: Revert and restore

The job SHALL record the head (the checked-out HEAD) and list changes with `git diff --name-status --no-renames -z <base>..<head>`, base being `HEAD^1`. Test files (`*_test.go`, paths with a `testdata/` segment) SHALL stay at head. All other paths, including `internal/acctest`, `go.mod`, `go.sum` and generated code, SHALL be reverted: `git checkout <base> -- <path>` for `M` and `D`, file removal for `A`. Afterwards, and before teardown, the head tree SHALL be restored with `git reset --hard <head>` and `git clean -fd`.

#### Scenario: Modified, added and deleted files

- **GIVEN** a PR that modifies `create.go`, adds `new_helper.go`, deletes `old.go`, and changes `acc_test.go` and a fixture
- **THEN** after the revert `create.go` and `old.go` SHALL match base, `new_helper.go` SHALL be absent, and test and fixture SHALL stay at head

### Requirement: Test execution

The pinned Terraform CLI install SHALL run unconditionally. Each phase SHALL run unit functions first with `go test -json -run <regex> -timeout 5m`, without a stack or `TF_ACC`, then acceptance functions with `TF_ACC=1`, `-timeout 15m`, `-p 1` (packages run sequentially and share the one stack) and stack readiness verified first, classifying both outputs together. `-timeout` is per package binary and excludes compile time, so the job SHALL bound the whole test phase with a wrapper `timeout` and SHALL fail when the number of selected packages exceeds a configured cap, naming `skip-regression-proof` as the remedy.

#### Scenario: Unit-only selection

- **WHEN** only non-`TestAcc` functions are selected
- **THEN** the pinned Terraform CLI install SHALL still run
- **AND** `latest-ga` and `make docker-fleet` SHALL NOT run

#### Scenario: Too many packages

- **WHEN** the selected packages exceed the cap
- **THEN** the job SHALL fail naming the label

#### Scenario: Stack readiness

- **GIVEN** a selected `TestAcc*` function
- **WHEN** the stack is started
- **THEN** the job SHALL verify the stack is ready before running acceptance tests and fail otherwise

### Requirement: Failure classification

The job SHALL classify `go test -json` events, not text. A build failure is any `build-fail` event or package `fail` with `FailedBuild`. A runtime failure is a `fail` event whose `Test` is a selected function or subtest. A build failure anywhere SHALL count even beside a runtime failure in another package.

#### Scenario: Runtime failure

- **GIVEN** a reverted tree that builds, a `fail` event for `TestAccFoo_regression`, then a package `fail` with empty `Test`
- **THEN** it SHALL report a runtime failure and no build failure

### Requirement: Panic attribution

When a package `fail` has no `FailedBuild` and no `fail` for a selected test, each selected test in that package with `panic:` in its output SHALL be attributed a runtime failure, and each selected test with a `run` event but no `pass`, `skip` or `fail` event SHALL be attributed only if a `panic:` line (excluding `panic: test timed out`) appears in that package's output. A killed process (OOM, SIGKILL) with no `panic:` line is not proof: the job SHALL fail as an infrastructure error (inconclusive). `panic: test timed out` SHALL NOT count.

#### Scenario: Goroutine panic counts as runtime failure

- **GIVEN** a selected test whose spawned goroutine panics: `run`, `output` with `panic:`, a package `fail` with empty `Test`, no test-level `fail`
- **THEN** it SHALL attribute a runtime failure to that test

#### Scenario: Parallel siblings in flight

- **GIVEN** several selected parallel tests with `run` and no terminal event when the package `fail` arrives
- **THEN** each SHALL be attributed a runtime failure

#### Scenario: Killed process

- **GIVEN** a selected test with `run` and no terminal event, and a package `fail` with no `panic:` line (OOM or SIGKILL)
- **THEN** it SHALL NOT be attributed a runtime failure and the job SHALL fail as an infrastructure error, not as a proof

#### Scenario: Timeout

- **GIVEN** a package `fail` with `panic: test timed out`
- **THEN** it SHALL NOT be a runtime failure

### Requirement: Reverted-phase proof criteria

The reverted phase is satisfied only with no build failure and at least one attributed runtime failure; skipped or version-gated tests and unattributed failures SHALL NOT count and need the label. Otherwise the job SHALL fail, naming the outcome and `skip-regression-proof` as the remedy.

#### Scenario: Build failure or no failure

- **GIVEN** a build failure, or only skips or passes, on the reverted tree
- **THEN** the job SHALL fail with a message naming the outcome and the label

### Requirement: Head verification phase

After a satisfied reverted phase the job SHALL restore the head tree and re-run the same functions. It SHALL pass only with no build failure or `fail` event and a `pass` event for every selected function; a skip or missing event SHALL NOT count.

#### Scenario: Head skips

- **GIVEN** a satisfied reverted phase
- **WHEN** a selected function skips on the head tree
- **THEN** the job SHALL fail

### Requirement: Stack lifecycle and runner

Only when a `TestAcc*` function is selected, the job SHALL start one stack with `make docker-fleet` at the latest non-SNAPSHOT version in `.github/versions/acceptance-test-matrix.json`, read via `version-matrix latest-ga`, without `needs: load-matrix`. It SHALL run on `ubuntu-latest`, fail if the flags require another runner, a fleet pre-pull or forced synthetics, use `timeout-minutes: 60` and not set `RERUN_FAILS`.

#### Scenario: Stack flags mismatch

- **GIVEN** `latest-ga` flags requiring a non-ubuntu runner, a fleet pre-pull or synthetics
- **THEN** the job SHALL fail with a message naming the flag, before starting the stack

#### Scenario: Teardown after failure

- **GIVEN** either phase failed
- **WHEN** the job finishes
- **THEN** the head tree SHALL be restored and `make docker-clean` SHALL still run
