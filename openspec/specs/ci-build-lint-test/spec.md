# `build-lint-test` — Workflow Requirements

Workflow implementation: `.github/workflows/provider.yml`

## Purpose

Define the main CI workflow: build, lint (including OpenSpec validation), matrix acceptance tests against Elastic Stack versions, diagnostics, teardown, and optional PR auto-approve.

## Schema

```yaml
on:
  push:
    branches: [main, "renovate/**"]
  pull_request:
    types: [opened, synchronize, reopened]
  workflow_dispatch: {}

permissions:
  contents: read
```

## Requirements

### Requirement: Workflow identity and triggers (REQ-001–REQ-006)

The workflow name SHALL be `Provider CI`. The workflow SHALL run on `push` to branch `main` and to branches matching `renovate/**`. The workflow SHALL run on `pull_request` events of type `opened`, `synchronize`, and `reopened`. The workflow SHALL support manual execution via `workflow_dispatch`. The workflow SHALL also run on `merge_group` events so that merge-queue runs execute the authoritative full acceptance suite.

#### Scenario: Push to main

- GIVEN a `push` to `main`
- WHEN the change-classification job reports `provider_changes=true`
- THEN build, lint, and test jobs MAY run per other requirements

#### Scenario: Push to a Renovate branch

- GIVEN a `push` to a branch matching `renovate/**`
- WHEN the workflow is dispatched
- THEN the workflow SHALL run so commit check runs exist for branch automerge

#### Scenario: Merge queue event triggers workflow

- GIVEN a `merge_group` event from the pull request merge queue
- WHEN the workflow is triggered
- THEN the workflow SHALL run and execute the full acceptance test suite for the merged result

### Requirement: Build and lint jobs (REQ-007–REQ-008, REQ-031)

The `build` job SHALL run on `ubuntu-latest`, set up Go from `go.mod`, set up Node.js (24.x), run `make vendor`, run `make workflow-test`, run `make hook-test`, and run `make build-ci`. The `lint` job SHALL run on `ubuntu-latest`, set up Go from `go.mod`, read the Terraform CLI version from the repository root `.terraform-version` file, set up Terraform without wrapper mode using that pinned version, install Node.js (24.x), run `npm ci`, run `openspec validate --specs` with telemetry disabled, and run `make check-lint`.

#### Scenario: Build job runs workflow and hook tests

- GIVEN the build job runs after Go and Node setup complete
- WHEN the pre-build verification steps execute
- THEN `make workflow-test` SHALL run before `make build-ci`
- AND `make hook-test` SHALL run before `make build-ci`

#### Scenario: Lint validates OpenSpec

- GIVEN the lint job runs after dependencies are installed
- WHEN OpenSpec specs are present under `openspec/specs/`
- THEN `openspec validate --specs` SHALL run successfully before Go/terraform lint checks

### Requirement: Acceptance test job structure (REQ-009–REQ-014)

The matrix acceptance test job SHALL depend on successful completion of the `build` job and the change-classification job. The acceptance test job SHALL run with a non-fail-fast matrix covering configured stack versions and included version-specific overrides. The configured stack versions SHALL NOT include Elastic Stack versions below `8.0.0`. The acceptance test job SHALL configure required environment variables for Elastic credentials and experimental provider behavior. The acceptance test job SHALL execute only when the change-classification job reports `provider_changes=true`.

For each matrix entry, the job SHALL free disk space, set up Go and Terraform, and run `make vendor`. It SHALL then run a `compute-packages` step to determine whether this shard has acceptance test packages to run. Fleet image pull, stack startup via Docker Compose, Elasticsearch and Kibana readiness waits, API key creation, and forced synthetics installation SHALL run only when `compute-packages` outputs `has_packages=true`; forced synthetics installation SHALL additionally remain limited to configured version subsets. Fleet Server host, agent policy, and package policy setup SHALL be provided by the Docker Compose stack start (`make docker-fleet`) and by the acceptance test PreCheck's default agent download source bootstrap, without any additional per-version-gated Fleet setup step. For PR events with packages, acceptance tests SHALL run via `make targeted-testacc`; for all other events (push, workflow_dispatch, merge_group), acceptance tests SHALL run via `make testacc`. Snapshot versions are allowed to fail (`continue-on-error`) while non-snapshot versions remain blocking.

The stack-start step SHALL have a step-level timeout so that a hung container image pull fails fast instead of consuming the full job timeout.

#### Scenario: Provider change on PR — targeted tests run on relevant shards

- **GIVEN** a PR matrix entry for a version and shard
- **AND** the targeted tool selects packages for this shard
- **WHEN** the test job executes
- **THEN** `compute-packages` sets `has_packages=true`
- **AND** the stack SHALL be provisioned and readiness waits SHALL pass
- **AND** `make targeted-testacc` SHALL run with the selected package list

#### Scenario: Provider change on PR — empty shard skips stack

- **GIVEN** a PR matrix entry where the tool selects no packages for this shard
- **WHEN** the test job executes
- **THEN** `compute-packages` sets `has_packages=false`
- **AND** fleet pull, stack start, and the test step SHALL all be skipped
- **AND** the job exits 0

#### Scenario: Push to main always runs full suite

- **GIVEN** a push event to the `main` branch
- **WHEN** a matrix test job executes
- **THEN** `compute-packages` sets `has_packages=true` unconditionally
- **AND** `make testacc ACCTEST_TOTAL_SHARDS=2 ACCTEST_SHARD_INDEX=<shard>` runs

#### Scenario: merge_group runs full suite

- **GIVEN** a `merge_group` event (merge queue)
- **WHEN** a matrix test job executes
- **THEN** `compute-packages` sets `has_packages=true` unconditionally
- **AND** `make testacc ACCTEST_TOTAL_SHARDS=2 ACCTEST_SHARD_INDEX=<shard>` runs

#### Scenario: OpenSpec-only change skips matrix acceptance

- **GIVEN** a workflow run whose changed files are all under `openspec/`
- **WHEN** the acceptance test job evaluates its execution conditions
- **THEN** the matrix acceptance `test` job SHALL be skipped

#### Scenario: Compose step timeout prevents hung pull

- **GIVEN** Docker Compose is starting the stack for a matrix entry
- **AND** a container image pull or stack startup hangs
- **WHEN** the configured step timeout is reached
- **THEN** the step SHALL fail and the job SHALL exit early

#### Scenario: Matrix excludes 7.x stack versions

- **WHEN** the acceptance matrix is evaluated
- **THEN** every configured stack version SHALL be 8.0.0 or higher, except snapshot labels that represent later unreleased stack versions

#### Scenario: Provider change runs stack and tests

- **GIVEN** a matrix version and runner
- **AND** the change-classification job reports `provider_changes=true`
- **WHEN** the test job executes
- **THEN** the stack SHALL be provisioned, readiness waits SHALL pass, and `make testacc` SHALL run with the documented policy for snapshots

#### Scenario: Fleet bootstrap runs uniformly for every matrix entry

- **GIVEN** any configured matrix version, including one that is not part of any explicit per-version allowlist
- **WHEN** the test job starts the stack via `make docker-fleet`
- **THEN** a default Fleet Server host, a `fleet-server` agent policy, and a `fleet_server` package policy SHALL exist before `make testacc` runs
- **AND** `make testacc`'s `acctest.PreCheck` SHALL ensure a default agent download source exists
- **AND** no separate per-version-gated Fleet setup step SHALL be required for this coverage

#### Scenario: Matrix version list is loaded from the pinned artifact

- **GIVEN** the checked-out commit's `.github/versions/acceptance-test-matrix.json`
- **WHEN** the acceptance test job's matrix is evaluated
- **THEN** `strategy.matrix.version` SHALL equal exactly the JSON array in that file for that commit, independent of what a version-matrix computation would currently produce

### Requirement: Test step routes between targeted and full suite

For a pull request with packages, the acceptance test step SHALL pass its prepared package list to the shell via an environment variable named `TARGETED_PKGS` and expand `"$TARGETED_PKGS"` in the run script, never by interpolating the list directly into shell text. It SHALL run `make targeted-testacc TARGETED_PKGS="$TARGETED_PKGS"` without further sharding. For push, workflow-dispatch, and merge-group events, the step SHALL run `make testacc ACCTEST_TOTAL_SHARDS=2 ACCTEST_SHARD_INDEX=${{ matrix.shard }}`.

#### Scenario: PR test step uses targeted packages

- **GIVEN** a pull-request test job has a prepared nonempty package list
- **WHEN** its acceptance-test step runs
- **THEN** it invokes `make targeted-testacc TARGETED_PKGS="$TARGETED_PKGS"`
- **AND** it does not invoke the selector or apply further sharding

#### Scenario: Non-PR test step is identical to pre-change behaviour

- **GIVEN** the workflow runs for a non-pull-request event
- **WHEN** an acceptance-test step runs
- **THEN** it invokes `make testacc ACCTEST_TOTAL_SHARDS=2 ACCTEST_SHARD_INDEX=${{ matrix.shard }}`

### Requirement: Unit tests run independently of acceptance targeting

The workflow SHALL include a dedicated unit-test job (`go test ./... -skip '^TestAcc'`) that runs on every event where the change-classification job reports `provider_changes=true`. The `-skip '^TestAcc'` filter SHALL exclude acceptance tests, which run in the acceptance matrix with a live stack; several `*ExplicitConnection` acceptance tests assert endpoint environment variables before the framework's `TF_ACC` gate and therefore cannot run in a stackless unit-test job. The unit-test job SHALL NOT be gated on the centrally prepared acceptance-package plan, because targeted selection only covers packages containing acceptance tests (`func TestAcc`), so unit-test-only packages would otherwise never run on PRs.

Before running tests, the unit-test job SHALL read the Terraform CLI version from the repository root `.terraform-version` file and set up Terraform without wrapper mode using that pinned version, the same as the `lint` job, so that `terraform-plugin-testing` discovers the pinned binary on `PATH` instead of downloading a Terraform release per test process. The step that reads the version SHALL fail if `.terraform-version` is missing or empty, so that `hashicorp/setup-terraform` cannot fall back to installing the latest Terraform release.

#### Scenario: PR with docs-only acceptance shards still runs unit tests

- **GIVEN** a pull request produces a zero-package acceptance plan and change classification passes
- **WHEN** the unit-test job runs
- **THEN** the unit-test job still runs `go test ./... -skip '^TestAcc'`
- **AND** its result gates the PR

#### Scenario: Unit-test job not gated on has_packages

- **GIVEN** change classification reports provider changes
- **WHEN** the unit-test job executes
- **THEN** its condition does not depend on the prepared acceptance-package plan

#### Scenario: Unit-test job provisions pinned Terraform before go test runs

- **GIVEN** the unit-test job is about to run its "Unit tests" step
- **WHEN** the job's steps are evaluated
- **THEN** a step reading the pinned Terraform version from `.terraform-version` and a
  `hashicorp/setup-terraform` step with `terraform_wrapper: false` SHALL run before `go test`
- **AND** the pinned Terraform binary SHALL be discoverable on `PATH` when `go test` starts

#### Scenario: Empty pinned Terraform version fails the unit-test job

- **GIVEN** `.terraform-version` is missing, empty or contains only whitespace
- **WHEN** the unit-test job runs its step that reads the pinned Terraform version
- **THEN** the step SHALL fail with an error
- **AND** `hashicorp/setup-terraform` SHALL NOT run

### Requirement: Pre-pull fallback fleet image with retry

Before starting the stack via Docker Compose, the workflow SHALL pre-pull the fleet image for matrix entries that use a Docker Hub fallback image. The pre-pull step SHALL use a timeout per attempt and SHALL retry up to three times with backoff. It SHALL be skipped for entries that use the default `docker.elastic.co` registry and for a no-op pull-request acceptance job.

#### Scenario: Docker Hub fleet image is pre-pulled successfully

- **GIVEN** a matrix entry has a Docker Hub fleet image and a nonempty package assignment
- **WHEN** the pre-pull step executes
- **THEN** the image is pulled with a per-attempt timeout
- **AND** failed attempts are retried up to three times

#### Scenario: Pre-pull is skipped for a no-op job

- **GIVEN** a pull-request matrix job has an empty package assignment
- **WHEN** the job step list is evaluated
- **THEN** the pre-pull step is skipped
- **AND** the stack-start and acceptance-test steps are skipped

#### Scenario: Pre-pull is skipped for docker.elastic.co images

- **GIVEN** a populated matrix entry uses the default Elastic registry
- **WHEN** its steps are evaluated
- **THEN** the pre-pull step is skipped
- **AND** stack startup proceeds normally

#### Scenario: Pre-pull is skipped when the shard has no packages

- **GIVEN** a pull-request job has an empty package assignment
- **WHEN** its steps are evaluated
- **THEN** pre-pull, stack startup, and acceptance testing are skipped

### Requirement: Snapshot failure PR notice (REQ-015)

On snapshot acceptance failure in `pull_request` events, the workflow SHALL create or update a PR warning comment through `actions/github-script`.

#### Scenario: Snapshot test failure on PR

- GIVEN a snapshot matrix entry fails during a pull request build
- WHEN the failure handling step runs
- THEN a bot comment SHALL be created or updated on the PR with a defined marker

### Requirement: Failure diagnostics and teardown (REQ-016–REQ-017)

The workflow SHALL emit Docker Compose logs when a job that starts a stack fails or its acceptance tests fail. The workflow SHALL tear down a stack that it started via `make docker-clean`, regardless of prior step outcomes. A no-op pull-request job that never checks out the repository or starts a stack SHALL skip diagnostics and teardown.

#### Scenario: Always tear down

- **GIVEN** a test job has started a Docker Compose stack
- **WHEN** the job finishes after any prior step outcome
- **THEN** `make docker-clean` runs in an `always()` step

#### Scenario: Teardown is a no-op when stack was not started

- **GIVEN** a pull-request job has an empty package assignment
- **WHEN** the job finishes
- **THEN** Docker Compose diagnostics and teardown are skipped

### Requirement: Auto-approve job (REQ-018–REQ-021)

The `auto-approve` job SHALL depend on the `gate` job and SHALL only run on `pull_request` events. `auto-approve` SHALL require the `gate` job to succeed before it runs, unconditionally — there is no event-type carve-out. The `auto-approve` job SHALL execute `go run ./scripts/auto-approve`; approval policy and gate behavior are defined in [`openspec/specs/ci-pr-auto-approve/spec.md`](../ci-pr-auto-approve/spec.md). The `auto-approve` job SHALL request `contents: read` and `pull-requests: write` permissions.

#### Scenario: Auto-approve after satisfied validation

- **GIVEN** a pull request workflow and a successful `gate` job result
- **WHEN** auto-approve runs
- **THEN** it SHALL invoke `go run ./scripts/auto-approve` with the specified permissions

#### Scenario: Auto-approve does not run when the gate fails

- **GIVEN** a pull request workflow and a `gate` job result other than `success`
- **WHEN** the workflow evaluates whether to run `auto-approve`
- **THEN** the `auto-approve` job SHALL NOT run

### Requirement: Supply chain for actions (REQ-022)

Third-party actions in the workflow SHALL be pinned by commit SHA.

#### Scenario: Action references

- GIVEN a third-party action is used in the workflow
- WHEN the workflow YAML is inspected
- THEN the action reference SHALL use a commit SHA

### Requirement: Job permissions (REQ-028–REQ-029)

The change-classification job SHALL request the minimum permissions required to inspect pull requests (`contents: read`, `pull-requests: read`). The acceptance test job SHALL request `contents: read`, `issues: write`, and `pull-requests: write` permissions.

#### Scenario: Change-classification permissions

- GIVEN the change-classification job definition
- WHEN permissions are evaluated
- THEN they SHALL match the minimum set for listing PRs

### Requirement: Change classification gate (REQ-032–REQ-033)

The workflow SHALL evaluate whether the `build`, `lint`, `golangci-lint`, `unit-test`, and matrix acceptance `test` jobs are required for the current change set via a dedicated change-classification job (`classify`) that runs unconditionally on every trigger. For `pull_request` events, the classifier SHALL set `provider_changes=false` only when every changed file is non-impacting: exactly `CHANGELOG.md`, or any path under `openspec/`, or any path under `.agents/`, or any path under `.github/` other than `.github/workflows/provider.yml` itself. Any change set containing at least one path outside that non-impacting set, or an empty changed-file list, SHALL set `provider_changes=true`. For non-`pull_request` events (including `push`, `workflow_dispatch`, and `merge_group`), the classifier SHALL skip file inspection entirely and unconditionally set `provider_changes=true`.

When the change-classification job runs, it SHALL expose its result as a workflow output that downstream jobs can consume when deciding whether those jobs are required.

#### Scenario: OpenSpec-only change set

- **GIVEN** a `pull_request` workflow run whose changed files are all under `openspec/`
- **WHEN** the change-classification job evaluates the diff
- **THEN** it SHALL report `provider_changes=false`

#### Scenario: Provider-impacting change set

- **GIVEN** a `pull_request` workflow run whose changed files include at least one path outside the non-impacting set
- **WHEN** the change-classification job evaluates the diff
- **THEN** it SHALL report `provider_changes=true`

#### Scenario: Non-pull_request event always classifies as provider-impacting

- **GIVEN** a non-`pull_request` event triggering the workflow (including `push`, `workflow_dispatch`, or `merge_group`)
- **WHEN** the change-classification job runs
- **THEN** it SHALL report `provider_changes=true` without inspecting the changed-file list

#### Scenario: Pinned versions artifact is provider-impacting

- **GIVEN** a `pull_request` workflow run whose only changed file is `.github/versions/acceptance-test-matrix.json`
- **WHEN** the change-classification job evaluates the diff
- **THEN** it SHALL report `provider_changes=true`

### Requirement: Provider gate job (REQ-034–REQ-036)

The workflow SHALL publish a `gate` job ("Provider Gate") that always reports a final required-check result for the workflow run, evaluating the change-classification result together with the `build`, `lint`, `golangci-lint`, matrix acceptance `test`, and `unit-test` job results.

The `gate` job SHALL succeed when either of the following is true:

- The change-classification job reports `provider_changes=false` and `build`, `lint`, `golangci-lint`, the matrix acceptance `test` job, and the `unit-test` job are all intentionally skipped
- `build`, `lint`, `golangci-lint`, the matrix acceptance `test` job, and the `unit-test` job all complete successfully (regardless of the classify result)

The `gate` job SHALL fail when any of the following is true:

- Any of `build`, `lint`, `golangci-lint`, the matrix acceptance `test` job, or the `unit-test` job reports `failure` or `cancelled`
- The change-classification job reports `provider_changes=true` and at least one of `build`, `lint`, `golangci-lint`, the matrix acceptance `test` job, or the `unit-test` job reports an unexpected `skipped` result
- Any other job-result combination, including an unrecognised classify result (not `true`/`false`) or an unrecognised job result value (not one of `success`, `skipped`, `failure`, `cancelled`)

The `gate` job SHALL provide a stable required-check target that can be used by GitHub branch protection or rulesets instead of the per-version matrix acceptance checks or the individual `build`/`lint`/`golangci-lint`/`unit-test` checks.

#### Scenario: OpenSpec-only pull request

- **GIVEN** a pull request whose changed files are all under `openspec/`
- **WHEN** the workflow reaches the `gate` job
- **THEN** `build`, `lint`, `golangci-lint`, the matrix acceptance `test` job, and the `unit-test` job SHALL be treated as intentionally skipped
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

### Requirement: Snapshot-to-GA version promotion

The pinned versions artifact SHALL be rewritten when the Elastic Stack release tracked by the acceptance matrix's snapshot-labeled entry (`<version>-SNAPSHOT`) reaches general availability, replacing that entry with the released version string rather than adding a separate additional entry for the same stack line. This rewrite SHALL be performed by the version-matrix generator (`ci-version-matrix-generation` capability) as part of its normal desired-list computation, not by a human hand-editing the workflow YAML. Because per-version step conditions match by numeric major.minor range rather than by exact version string (see "Per-version environment rules match version ranges, not exact patches"), a promoted entry SHALL continue to receive the same step coverage it received while labeled as a snapshot without requiring any edit to those conditions. The promoted entry SHALL no longer match `endsWith(matrix.version, '-SNAPSHOT')` and SHALL therefore be treated as blocking (`continue-on-error: false`) like every other non-snapshot matrix entry, and SHALL NOT trigger the snapshot-failure PR warning comment.

#### Scenario: Snapshot entry is promoted to its GA release

- **GIVEN** the pinned versions artifact contains a snapshot-labeled entry `X.Y.0-SNAPSHOT` tracking an
  in-development stack line
- **AND** that stack line reaches general availability as `X.Y.0`
- **WHEN** the version-matrix generator next computes the desired list
- **THEN** the `X.Y.0-SNAPSHOT` entry SHALL be rewritten to `X.Y.0` in the pinned artifact
- **AND** no additional entry SHALL be added for the same `X.Y` stack line

#### Scenario: Promoted entry keeps per-version step coverage

- **GIVEN** a per-version-range step condition (for example, forced synthetics install) that matches a
  snapshot entry's minor via numeric major.minor bounds rather than `endsWith(matrix.version, '-SNAPSHOT')`
- **WHEN** that snapshot entry is promoted to its GA version string
- **THEN** the promoted version string SHALL continue to satisfy that step's range condition without
  any change to the workflow YAML

#### Scenario: Promoted entry becomes blocking

- **GIVEN** a matrix entry that was promoted from a snapshot label to its GA version string
- **WHEN** the acceptance test step (`make testacc`) fails for that entry
- **THEN** `continue-on-error` SHALL NOT apply to that failure
- **AND** the snapshot-failure PR warning comment step SHALL NOT fire for that entry

### Requirement: Per-version environment rules match version ranges, not exact patches

Per-version environment rules in the acceptance test job — Docker-Hub-fallback fleet image selection, `ubuntu-22.04` runner selection, and forced synthetics install — SHALL match the integer major and minor components of each stack version, rather than a `strategy.matrix.include` list, an `if:` condition keyed to exact patch strings, or a GitHub Actions `startsWith(matrix.version, 'X.Y.')` prefix (which treats `8.10.x` as matching `8.1.`). These rules SHALL NOT be part of the pinned versions artifact. The job that loads the pinned list (or an equivalent helper) SHALL attach the derived flags so the `test` job does not re-derive them with string-prefix expressions.

The following numeric ranges SHALL apply:

- Docker Hub fleet image: major `8`, minor `0` through `1`
- `ubuntu-22.04` runner: major `8`, minor `0` through `4`
- Forced synthetics install: major `8`, minor `14` through `17`

#### Scenario: Range rule survives an automated patch bump

- **GIVEN** a per-version-range rule matches every patch of a given minor (for example, all `8.14.x` patches trigger forced synthetics install)
- **WHEN** the pinned versions artifact is updated to a newer patch of that same minor
- **THEN** the rule SHALL continue to match the new patch without any edit to the workflow YAML

#### Scenario: Two-digit minors do not match a one-digit minor range

- **GIVEN** the runner rule applies to major `8` minor `0` through `4`
- **WHEN** the matrix includes `8.10.4` (or any `8.1N.x` / `8.2N.x` two-digit minor)
- **THEN** that entry SHALL NOT receive `ubuntu-22.04` or the Docker Hub fleet image by virtue of string-prefix overlap with `8.1` or `8.2`

#### Scenario: No `include:` list is used for per-version overrides

- **WHEN** the acceptance test job's `strategy` block is inspected
- **THEN** it SHALL NOT contain a `matrix.include` list keyed to exact version strings for runner or fleet-image selection

### Requirement: Acceptance-matrix preparation gates expensive work

The workflow SHALL prepare the acceptance-test version matrix and targeted package plan before pull-request acceptance jobs fan out. For pull requests, preparation SHALL fetch the PR base commit and invoke the targeted selector once with `--base` and `--total-shards=2`. If fetching the base commit fails, preparation SHALL invoke the selector without `--base`, allowing the selector to use its conservative baseline fallback. If the selector fails, preparation SHALL fail rather than produce a plan that skips tests.

Preparation SHALL expose the pinned version matrix and version flags, numeric shard indices, package arrays indexed by shard, and whether the plan contains packages. Matrix jobs SHALL use that result to skip disk cleanup, dependency installation, stack setup, and acceptance execution when the plan has no packages.

For non-pull-request events, preparation SHALL expose the fixed shard indices `[0, 1]` and SHALL not use targeted selection to alter full-suite execution.

#### Scenario: Pull request planning succeeds

- **GIVEN** a pull request has provider changes
- **WHEN** a pull-request acceptance plan is prepared
- **THEN** the selector is invoked once before matrix jobs start
- **AND** every emitted shard has a corresponding prepared package array

#### Scenario: Base-commit fetch fails

- **GIVEN** a pull request requires targeted selection
- **WHEN** fetching the PR base commit fails
- **THEN** preparation invokes the selector without an explicit base
- **AND** the workflow does not silently skip the acceptance suite

#### Scenario: Selector failure fails preparation

- **GIVEN** a pull request requires targeted selection
- **WHEN** the targeted selector exits non-zero during preparation
- **THEN** acceptance-matrix preparation fails
- **AND** no successful no-op plan is emitted

#### Scenario: Non-pull-request preparation preserves full-suite shards

- **GIVEN** the event is a push, workflow-dispatch, or merge-group event
- **WHEN** preparation runs
- **THEN** it exposes exactly shard indices 0 and 1
- **AND** test jobs use the existing full-suite execution path
