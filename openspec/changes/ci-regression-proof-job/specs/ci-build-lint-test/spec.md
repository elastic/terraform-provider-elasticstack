## MODIFIED Requirements

### Requirement: Provider gate job (REQ-034–REQ-036)

The workflow SHALL publish a `gate` job ("Provider Gate") that always reports a final required-check result for the workflow run, evaluating the change-classification result together with the `build`, `lint`, `golangci-lint`, matrix acceptance `test`, `unit-test`, and `regression-proof` job results and the triggering event name.

The `gate` job SHALL succeed when either of the following is true:

- The change-classification job reports `provider_changes=false` and `build`, `lint`, `golangci-lint`, the matrix acceptance `test` job, the `unit-test` job, and `regression-proof` are all intentionally skipped
- `build`, `lint`, `golangci-lint`, the matrix acceptance `test` job, and the `unit-test` job all complete successfully (regardless of the classify result), and `regression-proof` completes successfully, or is skipped on a non-`pull_request` event such as `merge_group`

The `gate` job SHALL fail when any of the following is true:

- Any of `build`, `lint`, `golangci-lint`, the matrix acceptance `test` job, the `unit-test` job, or `regression-proof` reports `failure` or `cancelled`
- The change-classification job reports `provider_changes=true` and at least one of `build`, `lint`, `golangci-lint`, the matrix acceptance `test` job, or the `unit-test` job reports an unexpected `skipped` result, or `regression-proof` reports `skipped` on a `pull_request` event
- Any other job-result combination, including an unrecognised classify result (not `true`/`false`) or an unrecognised job result value (not one of `success`, `skipped`, `failure`, `cancelled`)

On `pull_request` events `regression-proof` always runs when `provider_changes=true` and decides applicability itself, so the gate needs only the job result, never the impact value.

The `gate` job SHALL provide a stable required-check target that can be used by GitHub branch protection or rulesets instead of the per-version matrix acceptance checks or the individual `build`/`lint`/`golangci-lint`/`unit-test` checks.

#### Scenario: OpenSpec-only pull request

- **GIVEN** a pull request whose changed files are all under `openspec/`
- **WHEN** the workflow reaches the `gate` job
- **THEN** `build`, `lint`, `golangci-lint`, the matrix acceptance `test` job, the `unit-test` job, and `regression-proof` SHALL be treated as intentionally skipped
- **AND** the `gate` job SHALL succeed

#### Scenario: Provider change with failing acceptance coverage

- **GIVEN** a workflow run with `provider_changes=true`
- **AND** the matrix acceptance `test` job does not complete successfully
- **WHEN** the `gate` job evaluates the workflow state
- **THEN** the `gate` job SHALL fail

#### Scenario: Provider change with an unexpected skip

- **GIVEN** a workflow run with `provider_changes=true`
- **AND** at least one of `build`, `lint`, `golangci-lint`, the matrix acceptance `test` job, or the `unit-test` job reports `skipped`
- **WHEN** the `gate` job evaluates the workflow state
- **THEN** the `gate` job SHALL fail

#### Scenario: Unit-test job failure gates the PR

- **GIVEN** a workflow run with `provider_changes=true`
- **AND** the `unit-test` job reports `failure` while `build`, `lint`, `golangci-lint`, and the matrix acceptance `test` job report `success`
- **WHEN** the `gate` job evaluates the workflow state
- **THEN** the `gate` job SHALL fail
- **AND** auto-approval SHALL NOT fire

#### Scenario: Unproven fix fails the gate

- **GIVEN** a `pull_request` run with `provider_changes=true` and all other required jobs successful
- **AND** `regression-proof` reports `failure`
- **WHEN** the `gate` job evaluates the workflow state
- **THEN** the `gate` job SHALL fail

#### Scenario: Skipped regression-proof outside pull requests

- **GIVEN** a `merge_group` run with all other required jobs successful and `regression-proof` `skipped`
- **WHEN** the `gate` job evaluates the workflow state
- **THEN** the `gate` job SHALL succeed
- **AND** the same `skipped` result on a `pull_request` run with `provider_changes=true` SHALL fail the gate
