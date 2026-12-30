## MODIFIED Requirements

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
