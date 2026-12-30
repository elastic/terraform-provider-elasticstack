## MODIFIED Requirements

### Requirement: Unit tests run independently of acceptance targeting

The workflow SHALL include a dedicated unit-test job (`go test ./... -skip '^TestAcc'`) that runs on every event where the change-classification job reports `provider_changes=true`. The `-skip '^TestAcc'` filter SHALL exclude acceptance tests, which run in the acceptance matrix with a live stack; several `*ExplicitConnection` acceptance tests assert endpoint environment variables before the framework's `TF_ACC` gate and therefore cannot run in a stackless unit-test job. The unit-test job SHALL NOT be gated on the centrally prepared acceptance-package plan, because targeted selection only covers packages containing acceptance tests (`func TestAcc`), so unit-test-only packages would otherwise never run on PRs.

Before running tests, the unit-test job SHALL read the Terraform CLI version from the repository root `.terraform-version` file and set up Terraform without wrapper mode using that pinned version, the same as the `lint` job, so that `terraform-plugin-testing` discovers the pinned binary on `PATH` instead of downloading a Terraform release per test process. The step that reads the version SHALL fail if `.terraform-version` is missing or empty, so that `hashicorp/setup-terraform` cannot fall back to installing the latest Terraform release.

The unit-test job SHALL also run `make kbapi-transform-test` (the `generated/kbapi` schema-transform test suite, exercised via `go test` against `generated/kbapi/transform_schema.go` and `generated/kbapi/transform_schema_test.go` directly rather than through `go test ./...`) as a step separate from the `go test ./... -skip '^TestAcc'` step. The root `make test` target SHALL also run the `generated/kbapi` schema-transform test suite, through a `kbapi-transform-test` target, so local test runs do not silently skip it. That CI step SHALL run and its result SHALL be observable regardless of whether the `go test ./... -skip '^TestAcc'` step in the same job succeeded or failed.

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

#### Scenario: kbapi transform tests run as their own step

- **GIVEN** the unit-test job runs for an event where it is required
- **WHEN** the job's steps are evaluated
- **THEN** a step running `make kbapi-transform-test` SHALL exist, distinct from the
  `go test ./... -skip '^TestAcc'` step

#### Scenario: make test runs the kbapi transform tests

- **GIVEN** a checkout of the repository
- **WHEN** `make test` is run
- **THEN** the `kbapi-transform-test` target SHALL run as part of it
- **AND** a failing transform test SHALL fail `make test`

#### Scenario: kbapi transform test step still runs after a go test failure

- **GIVEN** the unit-test job's `go test ./... -skip '^TestAcc'` step fails
- **WHEN** the job continues to its remaining steps
- **THEN** the `make kbapi-transform-test` step SHALL still execute
- **AND** the unit-test job's overall result SHALL reflect a failure from either step, not only from
  whichever step ran first

#### Scenario: kbapi transform test failure gates the PR

- **GIVEN** `go test ./... -skip '^TestAcc'` succeeds but `make kbapi-transform-test` fails
- **WHEN** the `gate` job evaluates the workflow state
- **THEN** the `gate` job SHALL fail, the same as if `go test ./... -skip '^TestAcc'` had failed instead
