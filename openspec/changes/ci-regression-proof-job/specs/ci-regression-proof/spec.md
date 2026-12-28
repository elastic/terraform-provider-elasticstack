## ADDED Requirements

### Requirement: Applicability

On every `pull_request` event where `classify` reports `provider_changes=true`, the `regression-proof` job SHALL run and decide applicability in its first step, reading the `Customer impact` value from the live PR body via `scripts/changelog pr-impact`. Remaining steps SHALL run only for `fix` or `breaking`; otherwise they SHALL be skipped and the job SHALL succeed. The job SHALL NOT run on other events.

#### Scenario: Fix or breaking PR

- **GIVEN** a pull request whose body contains `Customer impact: fix` (or `breaking`)
- **WHEN** the job runs
- **THEN** selection, stack provisioning and test execution SHALL run

#### Scenario: Other impact values

- **GIVEN** a pull request whose impact is `enhancement`, `none`, missing or unparseable
- **WHEN** the job runs
- **THEN** its remaining steps SHALL be skipped and the job SHALL succeed

### Requirement: Re-evaluation triggers

`provider.yml` SHALL trigger on `pull_request` types `opened`, `synchronize`, `reopened`, `edited`, `labeled` and `unlabeled`, and the other jobs of the workflow SHALL simply re-run on those events.

#### Scenario: Impact edited after a green run

- **GIVEN** a green pull request whose body is edited from `Customer impact: enhancement` to `fix`
- **WHEN** the `edited` event fires
- **THEN** the job SHALL run again and the gate SHALL reflect its result

### Requirement: Skip label override

If the pull request carries the label `skip-regression-proof` when the job runs, the job SHALL skip all remaining steps without starting a stack and SHALL succeed. This label is the only override: the job SHALL NOT honor any PR-body marker or other bypass. The label is applied by maintainers with triage rights and is visible on the PR.

#### Scenario: Label present

- **GIVEN** a `fix` pull request labeled `skip-regression-proof`
- **WHEN** the job runs
- **THEN** no stack SHALL be provisioned and the job SHALL succeed

#### Scenario: Label added after a failed run

- **GIVEN** a `fix` pull request whose job failed
- **WHEN** a maintainer adds `skip-regression-proof` and the `labeled` event fires
- **THEN** the job SHALL run again and succeed; removing the label SHALL re-run it without the override

### Requirement: Test-function selection

The job SHALL select the top-level `TestAcc*` functions that are added, or have a changed line in their declaration range, in the PR's `_test.go` files (base to head). Each changed line SHALL be attributed to its enclosing top-level declaration via `go/parser`, so changes to helpers or constants SHALL NOT select a function. The packages to run SHALL be the directories of the selected functions' files.

#### Scenario: New or changed function

- **GIVEN** a `fix` PR that adds `TestAccFoo_regression` and edits the body of `TestAccFoo`
- **WHEN** the job selects functions
- **THEN** both SHALL be selected, in the package directory of their file

#### Scenario: Neighboring helper changed

- **GIVEN** a diff hunk inside a helper declared after an unchanged `TestAccBar`
- **WHEN** the job selects functions
- **THEN** `TestAccBar` SHALL NOT be selected

### Requirement: No acceptance test changed

If no function is selected, the job SHALL fail, stating that the PR changes no acceptance test and naming the `skip-regression-proof` label as the remedy.

#### Scenario: No acceptance test changed

- **GIVEN** a `fix` PR that changes no `TestAcc*` function
- **WHEN** the job selects functions
- **THEN** the job SHALL fail with that message

### Requirement: Non-test revert boundary

The job SHALL record the head SHA and list changes with `git diff --name-status --no-renames -z <base>..<head>`. Test files (`*_test.go`, paths with a `testdata/` segment) SHALL stay at head content. Every other path is non-test, including `internal/acctest` helpers, `go.mod`, `go.sum` and generated code, and SHALL be reverted: `git checkout <base> -- <path>` for `M` and `D` entries, file removal for `A` entries.

#### Scenario: Modified, added and deleted production files

- **GIVEN** a PR that modifies `create.go`, adds `new_helper.go`, deletes `old.go`, and changes `acc_test.go` and a `testdata/` fixture
- **WHEN** the job prepares the reverted tree
- **THEN** `create.go` and `old.go` SHALL match base, `new_helper.go` SHALL be absent, and the test and fixture SHALL stay at head content

### Requirement: Head tree restoration

After the reverted phase the job SHALL restore the head tree with `git reset --hard <head>` and `git clean -fd`.

#### Scenario: Head tree restored

- **GIVEN** the reverted phase has finished
- **WHEN** the job restores the head tree
- **THEN** `git status --porcelain` SHALL be empty and the tree SHALL equal the head SHA

### Requirement: Reverted-phase failure classification

The job SHALL run the selected functions on the reverted tree with `go test -json` and classify from the event stream, not output text. A build failure is any `build-fail` event or package `fail` event carrying `FailedBuild`. A runtime failure is a `fail` event whose `Test` is a selected function or subtest. A package `fail` event with empty `Test` and no `FailedBuild` is an ordinary summary, not a build failure. Stack readiness SHALL be verified before the run.

#### Scenario: Runtime failure

- **GIVEN** a reverted tree that builds, and a `fail` event for `TestAccFoo_regression` followed by a package `fail` event with empty `Test`
- **WHEN** the job classifies the run
- **THEN** it SHALL report a runtime failure and no build failure

#### Scenario: Build failure

- **GIVEN** the reverted tree does not compile (for example the test uses a symbol added by the fix)
- **WHEN** the job classifies the run
- **THEN** it SHALL report a build failure, even if another package had a runtime failure

### Requirement: Reverted-phase proof criteria

The reverted phase is satisfied only with no build failure and at least one runtime failure; skipped tests and failures not attributed to a selected `Test` SHALL NOT count. Otherwise the job SHALL fail, stating which outcome occurred (build failure, or no runtime failure) and naming the `skip-regression-proof` label as the remedy.

#### Scenario: Build failure fails the job

- **GIVEN** a build failure on the reverted tree
- **WHEN** the phase is evaluated
- **THEN** the job SHALL fail with a build-failure message naming the label

#### Scenario: Skips and no failure

- **GIVEN** the selected tests only skip, or pass, on the reverted tree
- **WHEN** the phase is evaluated
- **THEN** the job SHALL fail with a no-runtime-failure message naming the label

### Requirement: Head verification phase

After a satisfied reverted phase the job SHALL restore the head tree and re-run the same functions on the same stack. It SHALL pass only when the run has no build failure or `fail` event and every selected function has a `pass` event; a skip or missing event SHALL NOT count.

#### Scenario: Head passes

- **GIVEN** a satisfied reverted phase
- **WHEN** every selected function has a `pass` event on the head tree
- **THEN** the job SHALL succeed

#### Scenario: Head skips or fails

- **GIVEN** a satisfied reverted phase
- **WHEN** a selected function fails, skips or has no event on the head tree
- **THEN** the job SHALL fail

### Requirement: Stack lifecycle and runner

The job SHALL start exactly one stack at `.env.template`'s `STACK_VERSION` with `make docker-fleet` on its own runner, without a `concurrency:` group, with `timeout-minutes: 60`. It SHALL reuse the existing `test` job's setup steps (Terraform pin, `make vendor`, fleet image pre-pull and force-synthetics flags, readiness wait, ES API key), SHALL NOT set `RERUN_FAILS`, and SHALL run `make docker-clean` in an always-run step.

#### Scenario: Teardown after failure

- **GIVEN** either phase failed
- **WHEN** the job finishes
- **THEN** `make docker-clean` SHALL still run
