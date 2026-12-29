## ADDED Requirements

### Requirement: Workflow location and triggers

The `regression-proof` job SHALL live in `.github/workflows/regression-proof.yml`, separate from `provider.yml`. It SHALL be triggered by `pull_request` types `opened`, `synchronize`, `reopened`, `edited`, `labeled`, `unlabeled`, and by `merge_group`.

#### Scenario: Pull request trigger

- **WHEN** a `pull_request` event of type `opened`, `synchronize` or `reopened` runs
- **THEN** the job SHALL NOT take the `merge_group` path and SHALL evaluate the PR

### Requirement: Merge group runs succeed immediately

A `merge_group` run SHALL succeed immediately as `regression-proof`, because the proof ran on the PR.

#### Scenario: Merge group

- **WHEN** a `merge_group` event runs
- **THEN** `regression-proof` SHALL succeed immediately

### Requirement: Permissions and refs

The job SHALL declare `permissions` `contents: read` and `pull-requests: read`. Under `pull_request` the base SHALL be `HEAD^1` and the head SHALL be the checked-out HEAD (the PR merge commit); the PR branch tip SHA SHALL NOT be used.

#### Scenario: Base and head

- **GIVEN** a `pull_request` run with `fetch-depth: 2`
- **THEN** base SHALL be `HEAD^1` and head SHALL be `HEAD`

### Requirement: Required check configuration

Maintainers SHALL configure `regression-proof` (never the no-op name) as a required check for protected branches and the merge queue. Branches whose workflows lack this file (release or backport branches) never report the check, so the requirement SHALL be scoped to branches that have it.

#### Scenario: Branch without the workflow

- **GIVEN** a backport branch without `regression-proof.yml`
- **THEN** its branch protection SHALL NOT require `regression-proof`

### Requirement: Check naming

The job name SHALL be `regression-proof` for `opened`, `synchronize`, `reopened`, `merge_group`, `edited` with a body or base change, and `labeled`/`unlabeled` of `skip-regression-proof`. Any other `labeled`, `unlabeled` or `edited` event SHALL run as `regression-proof (no-op)`, succeed, and run nothing.

#### Scenario: No-op event cannot unblock a failed proof

- **GIVEN** a push whose `regression-proof` run failed
- **WHEN** label `bug` is added
- **THEN** only `regression-proof (no-op)` SHALL report and `regression-proof` SHALL remain failed
- **WHEN** `skip-regression-proof` is then added
- **THEN** a real run SHALL report `regression-proof` as success
- **WHEN** that label is removed
- **THEN** a real run SHALL execute the proof again

### Requirement: Concurrency

Real runs SHALL share a per-PR concurrency group with cancel-in-progress. No-op runs SHALL use a unique group and `merge_group` runs a group derived from the ref.

#### Scenario: Unrelated label during a proof

- **GIVEN** a running proof
- **WHEN** an unrelated label is added
- **THEN** the proof SHALL NOT be cancelled

### Requirement: Applicability by impact

After reading the live labels, the job SHALL read `Customer impact` from the live PR body with `scripts/changelog pr-impact`, built from the base checkout first. Remaining steps SHALL run unless the impact is neither `fix` nor `breaking`. Otherwise (including missing or unparseable) it SHALL build no other tool and succeed.

#### Scenario: Breaking PR labelled bug

- **GIVEN** a PR labeled `bug` whose body says `Customer impact: breaking`
- **THEN** the job SHALL run the proof

#### Scenario: Impact edited

- **GIVEN** a body edited from `enhancement` to `fix`
- **THEN** the job SHALL run the proof

#### Scenario: Other impact

- **GIVEN** a body saying `Customer impact: none`
- **THEN** the job SHALL succeed and run nothing else

### Requirement: Fix-like warning

When the impact is not `fix` but the PR has a `bug` label or `fix` in its title, the job SHALL emit a non-blocking warning annotation and still succeed. The warning SHALL be evaluated on full runs only; title edits and `bug` label changes run as no-op and SHALL NOT re-evaluate it.

#### Scenario: Fix-like PR with other impact

- **GIVEN** a PR labeled `bug` whose body says `Customer impact: none`, on a full run
- **THEN** the job SHALL succeed with a warning and run nothing else

### Requirement: Skip label override

The job SHALL read the PR labels from the live PR via the API, not from the event payload. If `skip-regression-proof` is present it SHALL skip all remaining steps, start no stack and succeed. No PR-body marker SHALL be honored.

#### Scenario: Label removed, old run re-run

- **GIVEN** a run created while the label was present, and the label since removed
- **WHEN** that run is re-run
- **THEN** the job SHALL NOT apply the override and SHALL run the proof

### Requirement: Override authority

The `skip-regression-proof` label SHALL be applicable by anyone with triage or write access, including the PR author. The author-controlled `Customer impact:` line is an accepted bypass; human review remains the control.

#### Scenario: Author applies the label

- **GIVEN** a PR author with triage access
- **WHEN** they add `skip-regression-proof`
- **THEN** a real run SHALL succeed without running the proof

### Requirement: Tool integrity

The job SHALL build `scripts/regression-proof` and `scripts/changelog` from a base-commit checkout into a directory outside the workspace (such as `$RUNNER_TEMP`) before any revert, and run those binaries for every later step. This is not a security control.

#### Scenario: Fix changes the tool

- **GIVEN** a fix PR that modifies `scripts/regression-proof`
- **THEN** `classify` and `restore` SHALL run from the base-built binary

### Requirement: Tools missing on base

If the tools do not exist on base, the job SHALL fail with the `skip-regression-proof` remedy.

#### Scenario: Bootstrap

- **GIVEN** a base without `scripts/regression-proof`
- **THEN** the build SHALL fail and the job SHALL fail naming the label

### Requirement: Test-function selection

The job SHALL select top-level `Test*` functions (except `TestMain`) that are added or have a changed line in their declaration range in the PR's `_test.go` files, identified by package directory plus function name. `TestAcc*` names are acceptance tests, others unit tests.

#### Scenario: New or changed function

- **GIVEN** a PR that adds `TestAccFoo_regression` and edits the body of `TestFoo`
- **THEN** both SHALL be selected, one acceptance and one unit

#### Scenario: Same name in another package

- **GIVEN** `TestFoo` changed in package `a` and an unchanged `TestFoo` in package `b`
- **THEN** only `a.TestFoo` SHALL be selected and a `fail` of `b.TestFoo` SHALL NOT count

### Requirement: Diff hunk attribution

Each changed line of `git diff -U0` SHALL map to its enclosing top-level declaration in the post-image, so a helper, constant or check-function hunk never selects a neighbor. A pure-deletion hunk (zero-length new range) SHALL attribute to the declaration enclosing its new-side position, and to none if between declarations.

#### Scenario: Neighboring helper changed

- **GIVEN** a hunk inside a helper declared after an unchanged `TestBar`
- **THEN** `TestBar` SHALL NOT be selected

#### Scenario: Pure deletion inside a test

- **GIVEN** a hunk deleting lines inside `TestBaz` with a zero-length new range
- **THEN** `TestBaz` SHALL be selected

#### Scenario: Package-level declaration change

- **GIVEN** a change to a package-level `var` or table used by tests
- **THEN** no test SHALL be selected by it

### Requirement: No test function changed

If no function is selected, including when the only test change is a `testdata/` fixture, the job SHALL fail naming `skip-regression-proof` as the remedy.

#### Scenario: No test changed

- **GIVEN** a `fix` PR that changes no `Test*` function, or only a `testdata/*.tf` fixture
- **THEN** the job SHALL fail stating the PR changes no test function

### Requirement: Unit-only selections need no stack

A selection of only unit tests SHALL start no stack and SHALL be able to pass without the label.

#### Scenario: Unit-test-only PR

- **GIVEN** a `fix` PR whose only changed tests are unit tests that fail on the reverted tree and pass on head
- **THEN** no stack SHALL be started and the job SHALL succeed

### Requirement: Revert scope

The job SHALL list changes with `git diff --name-status --no-renames -z <base>..<head>` and revert every path except test files. Test files (`*_test.go`, paths with a `testdata/` segment) SHALL stay at head. `internal/acctest`, `go.mod`, `go.sum` and generated code SHALL be reverted.

#### Scenario: Modified, added and deleted files

- **GIVEN** a PR that modifies `create.go`, adds `new_helper.go`, deletes `old.go`, and changes `acc_test.go` and a fixture
- **THEN** after the revert `create.go` and `old.go` SHALL match base, `new_helper.go` SHALL be absent, and test and fixture SHALL stay at head

### Requirement: Revert mechanics

Reverting SHALL use `git checkout <base> -- <path>` for `M` and `D` and file removal for `A`.

#### Scenario: Odd file names

- **GIVEN** a changed path containing spaces or non-ASCII characters
- **THEN** it SHALL be reverted correctly

### Requirement: Restore

The job SHALL restore the head tree with `git reset --hard <head>` and `git clean -fd`, before the head phase and before teardown.

#### Scenario: Restored tree

- **GIVEN** a reverted tree
- **WHEN** restore runs
- **THEN** the tree SHALL equal head, including files the PR deleted

### Requirement: Terraform CLI install

The pinned Terraform CLI install SHALL run for every selection kind, but only after applicability passes (a real `fix` or `breaking` run without the override).

#### Scenario: Unit-only selection

- **WHEN** only non-`TestAcc` functions are selected
- **THEN** the pinned Terraform CLI install SHALL run and `latest-ga` and `make docker-fleet` SHALL NOT

#### Scenario: Not applicable

- **GIVEN** `Customer impact: none` or the override label
- **THEN** the install SHALL NOT run

### Requirement: Test commands

Every `go test` SHALL use `-json` and `-count=1`. Unit functions SHALL run first with `-run <regex> -timeout 5m` and no stack or `TF_ACC`. Acceptance functions SHALL run next with `TF_ACC=1`, `-timeout 15m`, `-p 1`, after stack readiness is verified. Both outputs SHALL feed one `classify`.

#### Scenario: Stack readiness

- **GIVEN** a selected `TestAcc*` function
- **WHEN** the stack is started
- **THEN** the job SHALL verify readiness before acceptance tests and fail otherwise

#### Scenario: Cached results

- **GIVEN** an identical earlier run
- **THEN** `-count=1` SHALL prevent a cached result being used

### Requirement: Overall test budget

Each test phase (reverted and head) SHALL run under `timeout -k 30s 20m` covering unit and acceptance together, within `timeout-minutes: 60`. When the wrapper fires, the job SHALL fail as inconclusive naming `skip-regression-proof`.

#### Scenario: Wrapper fires

- **GIVEN** a phase still running after 20 minutes
- **THEN** it SHALL be terminated (SIGKILL after 30 more seconds, so orphans die) and the job SHALL fail as inconclusive

### Requirement: Package cap

`select` SHALL fail when more than 6 unit packages or more than 3 acceptance packages are selected, naming `skip-regression-proof` as the remedy.

#### Scenario: Too many packages

- **WHEN** 7 unit packages, or 4 acceptance packages, are selected
- **THEN** the job SHALL fail naming the label
- **WHEN** 6 unit and 3 acceptance packages are selected
- **THEN** the cap SHALL NOT fail the job

### Requirement: Failure classification

The job SHALL classify `go test -json` events, not text, keying every result by package plus test name. A build failure is any `build-fail` event or package `fail` with `FailedBuild`. A runtime failure is a `fail` event for a selected function or subtest.

#### Scenario: Runtime failure

- **GIVEN** a reverted tree that builds, a `fail` for `TestAccFoo_regression`, then a package `fail` with empty `Test`
- **THEN** it SHALL report a runtime failure and no build failure

#### Scenario: Build failure beside runtime failure

- **GIVEN** a build failure in one package and a runtime failure in another
- **THEN** the build failure SHALL count

### Requirement: Panic attribution

In a package whose output has a `panic:` line other than `panic: test timed out`, a selected test SHALL be attributed a runtime failure only if it has no terminal `pass` or `skip` event (a `fail`, or no terminal event). A passing test that logged a recovered panic SHALL NOT be credited.

#### Scenario: Goroutine panic counts as runtime failure

- **GIVEN** a selected test whose spawned goroutine panics: `run`, `output` with `panic:`, a package `fail` with empty `Test`, no test-level `fail`
- **THEN** a runtime failure SHALL be attributed to that test

#### Scenario: Parallel siblings in flight

- **GIVEN** several selected parallel tests with `run` and no terminal event, and `panic:` (not `test timed out`) in the package output when the package `fail` arrives
- **THEN** each SHALL be attributed a runtime failure

#### Scenario: Recovered panic in a passing test

- **GIVEN** a selected test that logged a recovered panic and has a `pass` event
- **THEN** it SHALL NOT be attributed a runtime failure

### Requirement: Killed process is inconclusive

A selected test with no terminal event and no `panic:` line in its package output (OOM, SIGKILL) SHALL NOT be attributed a runtime failure, and the job SHALL fail as inconclusive, not as a proof. `panic: test timed out` SHALL NOT count as a runtime failure.

#### Scenario: Killed process

- **GIVEN** a selected test with `run` and no terminal event, and a package `fail` with no `panic:` line
- **THEN** the job SHALL fail as inconclusive

#### Scenario: Timeout

- **GIVEN** a package `fail` with `panic: test timed out`
- **THEN** it SHALL NOT be a runtime failure

#### Scenario: Real failure beside a killed package

- **GIVEN** one package with a real runtime failure and another whose process was killed
- **THEN** the inconclusive outcome SHALL win and the job SHALL fail

### Requirement: Reverted-phase proof criteria

The reverted phase SHALL be satisfied only with no build failure, no inconclusive outcome and at least one attributed runtime failure. Skipped, version-gated or unattributed tests SHALL NOT count. Otherwise the job SHALL fail naming the outcome and `skip-regression-proof`.

#### Scenario: Build failure or no failure

- **GIVEN** a build failure, or only skips or passes, on the reverted tree
- **THEN** the job SHALL fail with a message naming the outcome and the label

### Requirement: Head verification phase

After a satisfied reverted phase the job SHALL restore the head tree and re-run the same functions. It SHALL pass only with no build failure or `fail` event and a `pass` event for every selected package plus test; a skip or missing event SHALL NOT count.

#### Scenario: Head skips

- **GIVEN** a satisfied reverted phase
- **WHEN** a selected function skips on the head tree
- **THEN** the job SHALL fail

### Requirement: Stack lifecycle

Only when a `TestAcc*` function is selected, the job SHALL start one stack with `make docker-fleet` at the latest non-SNAPSHOT version in `.github/versions/acceptance-test-matrix.json`, read via `version-matrix latest-ga`, without `needs: load-matrix`. It SHALL NOT set `RERUN_FAILS`.

#### Scenario: Teardown after failure

- **GIVEN** either phase failed
- **WHEN** the job finishes
- **THEN** the head tree SHALL be restored and `make docker-clean` SHALL still run

### Requirement: Runner and stack flags

The job SHALL run on `ubuntu-latest` with `timeout-minutes: 60` and SHALL fail if the `latest-ga` flags require another runner, a fleet pre-pull or forced synthetics.

#### Scenario: Stack flags mismatch

- **GIVEN** `latest-ga` flags requiring a non-ubuntu runner, a fleet pre-pull or synthetics
- **THEN** the job SHALL fail naming the flag, before starting the stack
