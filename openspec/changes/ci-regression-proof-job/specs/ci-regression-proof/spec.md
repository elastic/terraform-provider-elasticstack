## ADDED Requirements

### Requirement: Workflow and triggers

The `regression-proof` job SHALL live in `.github/workflows/regression-proof.yml`, separate from `provider.yml`, triggered by `pull_request` types `opened`, `synchronize`, `reopened`, `edited`, `labeled`, `unlabeled`, and by `merge_group`. It SHALL have its own concurrency group per PR with cancel-in-progress. Maintainers SHALL configure its check as required for branches and the merge queue.

#### Scenario: Merge group

- **GIVEN** a `merge_group` event
- **WHEN** the job runs
- **THEN** it SHALL succeed immediately, stating the proof ran on the PR

#### Scenario: Unrelated event

- **GIVEN** a `labeled` event for another label, or an `edited` event without a body change
- **WHEN** the job runs
- **THEN** it SHALL succeed as a no-op, without cancelling a running proof

### Requirement: Applicability

After the no-op filter, the job SHALL read the `Customer impact` value from the live PR body via `scripts/changelog pr-impact`. Remaining steps SHALL run only for `fix` or `breaking`; otherwise they SHALL be skipped and the job SHALL succeed.

#### Scenario: Fix or breaking PR

- **GIVEN** a PR whose body contains `Customer impact: fix` (or `breaking`)
- **WHEN** the job runs
- **THEN** selection, stack provisioning and test execution SHALL run

#### Scenario: Other impact values

- **GIVEN** an impact of `enhancement`, `none`, missing or unparseable
- **WHEN** the job runs
- **THEN** its remaining steps SHALL be skipped and the job SHALL succeed

#### Scenario: Impact edited

- **GIVEN** a green PR whose body changes from `enhancement` to `fix`
- **WHEN** the `edited` event fires
- **THEN** the job SHALL run the proof

### Requirement: Skip label override

The job SHALL read the PR labels from the live PR via the API at run time, not from the event payload. If `skip-regression-proof` is present, it SHALL skip all remaining steps without starting a stack and succeed. This label is the only override; no PR-body marker or other bypass SHALL be honored.

#### Scenario: Label present

- **GIVEN** a `fix` PR labeled `skip-regression-proof`
- **WHEN** the job runs
- **THEN** no stack SHALL be provisioned and the job SHALL succeed

#### Scenario: Label removed, old run re-run

- **GIVEN** a run created while the label was present, and the label since removed
- **WHEN** that run is re-run
- **THEN** the job SHALL NOT apply the override and SHALL run the proof

### Requirement: Tool integrity

The job SHALL build `scripts/regression-proof` and `scripts/changelog` into binaries from a checkout of the base commit before any revert, and SHALL run the prebuilt binaries for every later step. It SHALL NOT rebuild them from the reverted tree.

#### Scenario: Fix changes the tool

- **GIVEN** a fix PR that modifies `scripts/regression-proof`
- **WHEN** the revert runs
- **THEN** `classify` and `restore` SHALL still run from the base-built binary

### Requirement: Test-function selection

The job SHALL select top-level `TestAcc*` functions that are added, or have a changed line in their declaration range, in the PR's `_test.go` files (base to head). Each changed line SHALL be attributed to its enclosing top-level declaration via `go/parser`, so helper or constant changes SHALL NOT select a function. Packages to run are the selected functions' file directories.

#### Scenario: New or changed function

- **GIVEN** a PR that adds `TestAccFoo_regression` and edits the body of `TestAccFoo`
- **WHEN** the job selects functions
- **THEN** both SHALL be selected, in their file's package directory

#### Scenario: Neighboring helper changed

- **GIVEN** a hunk inside a helper declared after an unchanged `TestAccBar`
- **WHEN** the job selects functions
- **THEN** `TestAccBar` SHALL NOT be selected

### Requirement: No acceptance test changed

If no function is selected, the job SHALL fail, stating the PR changes no acceptance test and naming `skip-regression-proof` as the remedy.

#### Scenario: No acceptance test changed

- **GIVEN** a `fix` PR that changes no `TestAcc*` function
- **WHEN** the job selects functions
- **THEN** the job SHALL fail with that message

### Requirement: Non-test revert boundary

The job SHALL record the head SHA and list changes with `git diff --name-status --no-renames -z <base>..<head>`. Test files (`*_test.go`, paths with a `testdata/` segment) SHALL stay at head. All other paths, including `internal/acctest`, `go.mod`, `go.sum` and generated code, SHALL be reverted: `git checkout <base> -- <path>` for `M` and `D`, file removal for `A`.

#### Scenario: Modified, added and deleted files

- **GIVEN** a PR that modifies `create.go`, adds `new_helper.go`, deletes `old.go`, and changes `acc_test.go` and a `testdata/` fixture
- **WHEN** the job reverts
- **THEN** `create.go` and `old.go` SHALL match base, `new_helper.go` SHALL be absent, and test and fixture SHALL stay at head

### Requirement: Head tree restoration

After the reverted phase the job SHALL restore the head tree with `git reset --hard <head>` and `git clean -fd`.

#### Scenario: Head tree restored

- **GIVEN** the reverted phase has finished
- **WHEN** the head tree is restored
- **THEN** `git status --porcelain` SHALL be empty and the tree SHALL equal the head SHA

### Requirement: Reverted-phase failure classification

The job SHALL run the selected functions on the reverted tree with `go test -json` and classify from events, not text. A build failure is any `build-fail` event or package `fail` event with `FailedBuild`. A runtime failure is a `fail` event whose `Test` is a selected function or subtest. A package `fail` with empty `Test` and no `FailedBuild` is an ordinary summary. Stack readiness SHALL be verified before the run.

#### Scenario: Runtime failure

- **GIVEN** a reverted tree that builds, a `fail` event for `TestAccFoo_regression`, then a package `fail` with empty `Test`
- **WHEN** the job classifies the run
- **THEN** it SHALL report a runtime failure and no build failure

#### Scenario: Build failure

- **GIVEN** a reverted tree that does not compile
- **WHEN** the job classifies the run
- **THEN** it SHALL report a build failure, even if another package had a runtime failure

### Requirement: Reverted-phase proof criteria

The reverted phase is satisfied only with no build failure and at least one runtime failure; skips and failures not attributed to a selected `Test` SHALL NOT count. Otherwise the job SHALL fail, stating which outcome occurred (build failure or no runtime failure) and naming `skip-regression-proof` as the remedy.

#### Scenario: Build failure or no failure

- **GIVEN** a build failure, or only skips or passes, on the reverted tree
- **WHEN** the phase is evaluated
- **THEN** the job SHALL fail with a message naming the outcome and the label

### Requirement: Head verification phase

After a satisfied reverted phase the job SHALL restore the head tree and re-run the same functions on the same stack. It SHALL pass only with no build failure or `fail` event and a `pass` event for every selected function; a skip or missing event SHALL NOT count.

#### Scenario: Head passes

- **GIVEN** a satisfied reverted phase
- **WHEN** every selected function has a `pass` event on the head tree
- **THEN** the job SHALL succeed

#### Scenario: Head skips or fails

- **GIVEN** a satisfied reverted phase
- **WHEN** a selected function fails, skips or has no event on the head tree
- **THEN** the job SHALL fail

### Requirement: Stack lifecycle and runner

The job SHALL start one stack with `make docker-fleet` at the latest non-SNAPSHOT version in `.github/versions/acceptance-test-matrix.json`, read via `version-matrix latest-ga`, without `needs: load-matrix`. It SHALL run on `ubuntu-latest`, fail if the version's flags require another runner, a fleet pre-pull or forced synthetics, use `timeout-minutes: 60`, not set `RERUN_FAILS`, and run `make docker-clean` in an always-run step.

#### Scenario: Teardown after failure

- **GIVEN** either phase failed
- **WHEN** the job finishes
- **THEN** `make docker-clean` SHALL still run
