## 1. Add Terraform provisioning steps to the `unit-test` job

- [x] 1.1 In `.github/workflows/provider.yml`, in the `unit-test` job, after the existing "Get
      dependencies" step (`run: make vendor`) and before the "Unit tests" step, add a "Read pinned
      Terraform version" step like the one in the `lint` job, plus a guard that fails the step when
      `.terraform-version` is empty (otherwise `setup-terraform` would silently install the latest
      release, which HCSEC-2026-64 asks us to avoid):
      ```yaml
      - name: Read pinned Terraform version
        id: terraform-version
        run: |
          version="$(tr -d '[:space:]' < .terraform-version)"
          [ -n "$version" ] || { echo "::error::.terraform-version is missing or empty"; exit 1; }
          echo "version=$version" >> "$GITHUB_OUTPUT"
      ```
- [x] 1.2 Immediately after that step, add a `hashicorp/setup-terraform` step identical to the one in
      the `lint` job, pinned to the same action SHA:
      ```yaml
      - uses: hashicorp/setup-terraform@dfe3c3f87815947d99a8997f908cb6525fc44e9e # v4.0.1
        with:
          terraform_version: ${{ steps.terraform-version.outputs.version }}
          terraform_wrapper: false
      ```
- [x] 1.3 Do not set `TF_ACC_TERRAFORM_PATH` or `TF_ACC_TERRAFORM_VERSION` anywhere in the
      `unit-test` job. Do not add `-p 1`, change `-parallel=4`, or introduce
      `go tool gotestsum --rerun-fails`.
- [x] 1.4 Leave the "Unit tests" step's `run: go test ./... -count=1 -parallel=4 -timeout=10m -skip
      '^TestAcc'` command unchanged, and leave the job's `needs: classify` /
      `if: needs.classify.outputs.provider_changes == 'true'` condition unchanged.

## 2. Update the step comment

- [x] 2.1 Extend the existing multi-line comment directly above the "Unit tests" step with one
      additional sentence stating that Terraform is now pre-installed on `PATH` by the two new steps
      so that `terraform-plugin-testing` does not download and exec its own copy per test process.
      Do not remove or rewrite the existing sentences about targeted-selection gating or the
      `-skip '^TestAcc'` rationale.

## 3. Validation

- [x] 3.1 Run `OPENSPEC_TELEMETRY=0 ./node_modules/.bin/openspec validate pin-terraform-unit-test-job --type change`
      and resolve any reported issues.
- [x] 3.2 At implementation time (not in this proposal), open the resulting pull request's `Unit Test`
      job log and confirm both new steps ("Read pinned Terraform version" and the
      `hashicorp/setup-terraform` step) appear and succeed before the "Unit tests" step runs.
- [x] 3.3 At implementation time, re-run the `Unit Test` job a handful of times (e.g. via
      `workflow_dispatch` or repeated pushes) and confirm no `fork/exec ... text file busy` failure
      recurs. This is a smoke check on a probabilistic flake, not proof, and not
      something `openspec validate` can confirm.
      Evidence: the `Unit Test` job passed on 4 consecutive attempts of Provider CI run 49557112504
      (PR #5610), with the new steps running before "Unit tests" each time (3.2: step 5 `Read pinned
      Terraform version`, step 6 `setup-terraform`, step 7 `Unit tests`).
