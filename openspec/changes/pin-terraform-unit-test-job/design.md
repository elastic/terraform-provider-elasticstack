## Context

`.github/workflows/provider.yml`'s `unit-test` job (lines 53-79) runs
`go test ./... -count=1 -parallel=4 -timeout=10m -skip '^TestAcc'` without first installing a
Terraform CLI. Six packages exercise `resource.UnitTest` from `terraform-plugin-testing` in that run:
`internal/schema/connection_ca_fingerprint_test.go`,
`internal/fleet/managedintegration/validate_test.go`,
`internal/fleet/agentpolicy/validate_test.go`,
`internal/elasticsearch/index/ilm/validate_test.go`,
`internal/elasticsearch/security/role/allow_restricted_indices_unit_test.go`, and
`internal/kibana/alerting_v2/rule/validation_test.go`.

When neither `TF_ACC_TERRAFORM_PATH` nor `TF_ACC_TERRAFORM_VERSION` is set, `terraform-plugin-testing`
looks for `terraform` on `PATH`. If none is found, it downloads the latest release into a per-process
`os.MkdirTemp("", "plugintest-terraform")` directory and execs that freshly written binary. Running
several such packages as part of one `go test ./...` invocation means several processes take this
download-then-exec path concurrently, and the fork/exec of a binary that is still being written races
and surfaces as `ETXTBSY` ("text file busy") — exactly the error in the linked CI run
(https://github.com/elastic/terraform-provider-elasticstack/actions/runs/48802984545/job/150046029389).

Two other jobs in the same workflow already install a pinned Terraform binary before running anything
that could invoke `terraform-plugin-testing`, which puts a binary on `PATH` and means the harness's
`PATH` lookup always succeeds there — so they never take the download branch:

- `lint` (`provider.yml:94-106`): reads `.terraform-version`, then runs
  `hashicorp/setup-terraform@dfe3c3f8...` (v4.0.1) with `terraform_wrapper: false`.
- the acceptance matrix `test` job (`provider.yml:204-212`): the identical two-step pattern, gated by
  `has_packages`.

`unit-test` is the only job in `provider.yml` that installs no Terraform at all, which is why it is
the only job observed to hit this race.

## Human direction (final say on this change's scope)

The triggering issue comment instructs: "go with approach 1, simplified. Do not add Approach 2." This
overrides the implementation-research comment's conditional recommendation (Approach 1 paired with a
`go tool gotestsum --rerun-fails` fallback gated on an unresolved open question about
`TF_ACC_TERRAFORM_PATH` semantics for `resource.UnitTest`). Per the workflow contract, explicit human
direction is final: this change implements Approach 1 only, via `PATH` discovery, and does not add
Approach 2's serialization or retry mitigations, and does not set `TF_ACC_TERRAFORM_PATH` or
`TF_ACC_TERRAFORM_VERSION`. No contradiction exists between this direction and the issue body or
human comments — the issue body already lists "pre-install Terraform in CI" as its first suggested
fix, and the human direction narrows the implementation to the simplest form of that suggestion rather
than reversing it.

## Goals / Non-Goals

**Goals:**

- Put a pinned Terraform CLI on `PATH` in the `unit-test` job before `go test` runs, so
  `terraform-plugin-testing`'s `PATH` lookup succeeds and its own per-process download/install branch
  is never entered for any of the six packages using `resource.UnitTest`.
- Reuse the exact `hashicorp/setup-terraform` + `.terraform-version` pinning pattern already used
  twice in this same workflow file (`lint`, acceptance `test`), rather than introducing a new
  mechanism.
- Leave the job's existing `go test` command, flags, and triggering condition
  (`needs.classify.outputs.provider_changes == 'true'`) unchanged.

**Non-Goals:**

- Setting `TF_ACC_TERRAFORM_PATH` or `TF_ACC_TERRAFORM_VERSION`. `PATH` discovery with
  `terraform_wrapper: false` is how the `lint` and acceptance jobs already make a pinned binary
  resolvable, and the human direction calls for the simplified form of Approach 1 — not an additional
  explicit override.
- Any retry or serialization mitigation (Approach 2), per explicit human direction.
- Changing `-parallel=4`, `-skip '^TestAcc'`, the job's timeout, or its dependency on `classify`.
- Any change to the `lint` job or the acceptance matrix `test` job; both already provision Terraform
  this way.

## Decisions

### 1. `PATH` discovery via `setup-terraform` + `terraform_wrapper: false`, not an explicit env var

`hashicorp/setup-terraform` with `terraform_wrapper: false` installs the requested Terraform version
and adds it directly to `PATH` (no wrapper script in between). This is exactly the setup the `lint`
job already uses, and `terraform-plugin-testing`'s own `PATH` lookup is the first thing it tries
before falling back to downloading — once a `terraform` binary is resolvable via `PATH`, the
download/install branch that races is never reached. Setting `TF_ACC_TERRAFORM_PATH` in addition would
be redundant with what `PATH` discovery already achieves once a binary is installed, and the human
direction explicitly calls for the simplified approach without it.

### 2. Copy the two-step pattern verbatim from the `lint` job

The `lint` job's two steps are:

```yaml
- name: Read pinned Terraform version
  id: terraform-version
  run: echo "version=$(tr -d '[:space:]' < .terraform-version)" >> "$GITHUB_OUTPUT"
- uses: hashicorp/setup-terraform@dfe3c3f87815947d99a8997f908cb6525fc44e9e # v4.0.1
  with:
    terraform_version: ${{ steps.terraform-version.outputs.version }}
    terraform_wrapper: false
```

The `unit-test` job gains the identical two steps, placed after its existing `actions/setup-go` and
`make vendor` steps and before the "Unit tests" step. Reusing the same pinned action SHA
(`dfe3c3f87815947d99a8997f908cb6525fc44e9e`, v4.0.1) keeps the three jobs' Terraform installs
consistent and avoids introducing a second pin to track.

### 3. Extend the existing comment rather than add a new one

The "Unit tests" step already carries a multi-line comment explaining why the job is not gated on the
targeted-acceptance package plan and why `-skip '^TestAcc'` is used. That comment gains one additional
sentence stating that Terraform is now pre-installed on `PATH` so `terraform-plugin-testing` does not
download its own copy per test process — recording the reason for the two new steps at the point
where a future reader will look for it.

## Risks / Trade-offs

- **Unverified until observed in a real CI run.** This research pass could not independently confirm
  from `terraform-plugin-testing`'s source that `PATH` discovery suppresses the per-process download
  for `resource.UnitTest` specifically (as opposed to only `resource.Test` acceptance runs). This is
  accepted per explicit human direction to proceed with Approach 1 regardless; the task list below
  requires confirming the `setup-terraform` step appears in the Unit Test job log and tracks the fix
  behaviorally (no ETXTBSY, no `/tmp/plugintest-terraform*` directory) rather than only by inspecting
  YAML.
- **One more network dependency in the unit-test job.** `hashicorp/setup-terraform` downloads a
  release during job setup, which is a new external call this job did not previously make. Accepted:
  the same dependency already exists in `lint` and in the acceptance matrix `test` job, so this does
  not add a new category of CI risk, only extends an already-tolerated one to a third job.

## Open questions

Copied verbatim from the issue's implementation-research comment:

- **(Blocking in the research pass, resolved by human direction for this change)** Does
  `terraform-plugin-testing` v1.16.0 skip its own download/install when `TF_ACC_TERRAFORM_PATH` is set
  for `resource.UnitTest` (not just `resource.Test`/acceptance tests)? The repo's own docs
  (`dev-docs/high-level/testing.md:51-61`) describe the variable but not this specific distinction, and
  the module was not available in the local Go module cache to read directly in the research pass.
  This change does not set `TF_ACC_TERRAFORM_PATH` at all (per human direction), so this question does
  not block implementation here, but it remains relevant if `PATH` discovery alone is later found
  insufficient.
- Is the ETXTBSY failure actually caused by the harness's own per-process binary install racing itself
  (as the issue frames it), or could a second process (e.g. a leftover `terraform` child from a prior
  run) be holding the file open instead? Not confirmed from CI logs beyond the single linked run.
- Does `command -v terraform` reliably resolve to the binary `hashicorp/setup-terraform` just installed
  in the same job step (given `terraform_wrapper: false`), or does the action expose a more direct
  output for the resolved path? Not relevant to this change, since no step resolves or exports an
  explicit path — `PATH` discovery alone is used.
