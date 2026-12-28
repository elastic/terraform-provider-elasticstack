## ADDED Requirements

### Requirement: Trigger condition

The `regression-proof` job SHALL run only when the triggering event is `pull_request` and the
change-classification job (`classify`) reports `provider_changes=true`. The job SHALL determine the
PR's changelog `Customer impact` value using the same parsing logic `scripts/changelog` already uses
to validate the PR changelog section (`Customer impact: <value>` line), via a dedicated read-only
subcommand. The job's substantive steps (selection, stack provisioning, revert, and test execution)
SHALL run only when that value is `fix` or `breaking`; for any other value (`enhancement`, `none`,
missing, or unparseable), those steps SHALL be skipped and the job SHALL report success.

#### Scenario: Fix-impact PR

- **GIVEN** a pull request whose changelog section contains `Customer impact: fix`
- **WHEN** the `regression-proof` job runs
- **THEN** its selection, stack provisioning, and test-execution steps SHALL run

#### Scenario: Breaking-impact PR

- **GIVEN** a pull request whose changelog section contains `Customer impact: breaking`
- **WHEN** the `regression-proof` job runs
- **THEN** its selection, stack provisioning, and test-execution steps SHALL run

#### Scenario: Enhancement-impact PR is skipped

- **GIVEN** a pull request whose changelog section contains `Customer impact: enhancement`
- **WHEN** the `regression-proof` job runs
- **THEN** its substantive steps SHALL be skipped
- **AND** the job SHALL report success

#### Scenario: Missing or unparseable impact is skipped

- **GIVEN** a pull request whose body has no parseable `Customer impact:` line
- **WHEN** the `regression-proof` job runs
- **THEN** its substantive steps SHALL be skipped
- **AND** the job SHALL report success
- **AND** this job SHALL NOT duplicate the separate changelog-contract enforcement already performed
  by the PR changelog check workflow

#### Scenario: Non-pull-request event never runs the job

- **GIVEN** a `push`, `workflow_dispatch`, or `merge_group` event
- **WHEN** `provider.yml` evaluates whether to run `regression-proof`
- **THEN** the job SHALL NOT run

### Requirement: Affected-package and test-function selection

The job SHALL invoke `scripts/targeted-testacc` with an explicit `--base` flag set to the pull
request's base commit SHA to obtain the set of acceptance-test packages affected by the PR, reusing
its existing package-level selection logic without modification. The job SHALL separately compute,
from the PR's `_test.go` diff (base commit to PR head/merge commit), the set of top-level `TestAcc*`
function names that are newly added or whose body changed. The job SHALL run only the intersection of
functions from that set whose enclosing package is also in `scripts/targeted-testacc`'s selected
package set.

If the computed test-function set is empty, the job SHALL fail, reporting that a `fix`/`breaking` PR
must add or change at least one acceptance test function.

#### Scenario: New test function added for the fix

- **GIVEN** a `fix`-impact PR that adds a new `TestAccResourceFoo_regressionCase` function in
  `internal/elasticsearch/foo/acc_test.go`
- **WHEN** the job computes its selection
- **THEN** `TestAccResourceFoo_regressionCase` SHALL be included in the targeted function set
- **AND** the package containing it SHALL be included via `scripts/targeted-testacc`'s existing
  selection

#### Scenario: Existing test function's body changed

- **GIVEN** a `fix`-impact PR that modifies the body of an existing `TestAccResourceFoo` function
  (not just an unrelated line elsewhere in the file) to add a new step reproducing the bug
- **WHEN** the job computes its selection
- **THEN** `TestAccResourceFoo` SHALL be included in the targeted function set

#### Scenario: No test changes fails the job

- **GIVEN** a `fix`-impact PR whose diff contains no added or changed `TestAcc*` function
- **WHEN** the job computes its selection
- **THEN** the computed function set SHALL be empty
- **AND** the job SHALL fail with a message stating that the PR has no added or changed acceptance
  test to prove

#### Scenario: Selected function outside the targeted-testacc package set is excluded

- **GIVEN** a diff-detected added/changed `TestAcc*` function whose package was not selected by
  `scripts/targeted-testacc`
- **WHEN** the job computes the intersection
- **THEN** that function SHALL NOT be included in the targeted function set

### Requirement: Non-test-file revert boundary

The job SHALL revert only the PR's non-test file changes to their base-commit content before the
first test-execution phase. A changed file SHALL be treated as a test file, and therefore left at its
PR-head content, when its path ends in `_test.go` or contains a `testdata/` path segment. Every other
changed file SHALL be restored to its base-commit content.

#### Scenario: Production file reverted

- **GIVEN** a PR changes `internal/elasticsearch/foo/create.go` (the fix) and
  `internal/elasticsearch/foo/acc_test.go` (the new test)
- **WHEN** the job prepares the reverted tree
- **THEN** `create.go` SHALL be restored to its base-commit content
- **AND** `acc_test.go` SHALL remain at its PR-head content

#### Scenario: New test fixture is kept, not reverted

- **GIVEN** a PR adds a new fixture under
  `internal/elasticsearch/foo/testdata/TestAccResourceFoo_regressionCase/create/main.tf`
- **WHEN** the job prepares the reverted tree
- **THEN** that fixture file SHALL remain at its PR-head content (it did not exist at the base
  commit, so "restoring" it removes it; it SHALL NOT be removed)

### Requirement: Build-failure vs. runtime-failure distinction

The job SHALL run the targeted test-function set against the reverted tree using `go test -json` and
SHALL classify the result from the emitted event stream, not by matching substrings in human-readable
output. A `test2json` failure event with an empty `Test` field SHALL be classified as a build/compile
failure. A `test2json` failure event with a non-empty `Test` field matching one of the targeted
function names (or one of its subtests) SHALL be classified as a runtime test failure. The reverted-code
phase SHALL pass this requirement only when zero build-failure events occur and at least one runtime
test-failure event occurs among the targeted functions; any other outcome (build failure, or
build success with zero runtime failures among the targeted functions) SHALL fail the job, and the
job's failure message SHALL state which of those two outcomes occurred.

#### Scenario: Revert causes a genuine runtime failure

- **GIVEN** the reverted tree builds successfully
- **AND** running the targeted function set produces a `test2json` failure event for
  `TestAccResourceFoo_regressionCase` with the function name as `Test`
- **WHEN** the job evaluates the reverted-code phase
- **THEN** the phase SHALL be treated as satisfied
- **AND** the job SHALL proceed to the PR-head phase

#### Scenario: Revert causes a build failure, not a runtime failure

- **GIVEN** reverting the PR's non-test changes leaves the targeted package unable to compile (for
  example, the new test references a symbol the fix introduced)
- **WHEN** the job runs the targeted function set against the reverted tree
- **THEN** a `test2json` failure event with an empty `Test` field SHALL occur
- **AND** the job SHALL fail
- **AND** the failure message SHALL identify this as a build failure, distinct from "no runtime
  failure observed"

#### Scenario: Revert builds but no targeted test fails

- **GIVEN** the reverted tree builds successfully
- **AND** none of the targeted functions produce a `test2json` failure event
- **WHEN** the job evaluates the reverted-code phase
- **THEN** the job SHALL fail
- **AND** the failure message SHALL identify this as "no runtime failure observed," distinct from a
  build failure

### Requirement: PR-head verification phase

After a satisfied reverted-code phase, the job SHALL restore the full PR-head tree and re-run the
same targeted function set against the same provisioned stack. The job SHALL pass this phase only
when every targeted function produces no `test2json` failure event (build or runtime) in this run.

#### Scenario: PR head passes

- **GIVEN** the reverted-code phase was satisfied
- **WHEN** the job restores the PR-head tree and re-runs the targeted function set
- **AND** every targeted function completes with a `test2json` pass event
- **THEN** the job SHALL report success

#### Scenario: PR head still fails

- **GIVEN** the reverted-code phase was satisfied
- **WHEN** the job restores the PR-head tree and re-runs the targeted function set
- **AND** at least one targeted function produces a `test2json` failure event
- **THEN** the job SHALL fail

### Requirement: Stack provisioning is single-version and runs on an independent runner

The job SHALL provision exactly one Elastic Stack version — the repository's default pinned
development version (`.env.template`'s `STACK_VERSION`) — via the existing `make docker-fleet`
target, and SHALL NOT provision or iterate over the full acceptance-test version matrix. The job
SHALL run as an independent GitHub Actions job on its own runner, with no `concurrency:` grouping
that would serialize it against the existing matrix `test` job or any of its shards.

#### Scenario: Single stack version provisioned

- **WHEN** the `regression-proof` job provisions its stack
- **THEN** it SHALL start exactly one Elastic Stack version
- **AND** that version SHALL equal `.env.template`'s `STACK_VERSION`

#### Scenario: Runs independently of the matrix test job

- **GIVEN** the matrix `test` job is running one or more stack instances for the same workflow run
- **WHEN** `regression-proof` provisions its own stack
- **THEN** it SHALL do so on its own runner without port or resource contention with the matrix
  `test` job's runners

### Requirement: Teardown

The job SHALL tear down its provisioned stack via `make docker-clean` in a step that runs regardless
of the outcome of prior steps, mirroring the existing matrix `test` job's teardown convention.

#### Scenario: Teardown runs after a failure

- **GIVEN** the reverted-code phase or the PR-head phase failed
- **WHEN** the job finishes
- **THEN** `make docker-clean` SHALL still run

### Requirement: Provider Gate integration

The `gate` job SHALL treat `regression-proof` as a required job whenever it was applicable (a
`pull_request` event with `provider_changes=true` and a `fix`/`breaking` impact value) and SHALL
treat its `skipped` result as acceptable only when it was not applicable.

#### Scenario: Gate fails on an unproven fix

- **GIVEN** a qualifying `fix`-impact pull request
- **AND** `regression-proof` reports `failure`
- **WHEN** the `gate` job evaluates the workflow state
- **THEN** the `gate` job SHALL fail

#### Scenario: Gate accepts an inapplicable skip

- **GIVEN** a pull request whose changelog impact is `enhancement`
- **AND** `regression-proof` reports `skipped`
- **WHEN** the `gate` job evaluates the workflow state
- **THEN** this SHALL NOT, by itself, cause the `gate` job to fail
