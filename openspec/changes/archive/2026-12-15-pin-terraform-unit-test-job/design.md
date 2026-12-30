## Context

`.github/workflows/provider.yml`'s `unit-test` job (lines 53-79) runs
`go test ./... -count=1 -parallel=4 -timeout=10m -skip '^TestAcc'` without first installing a
Terraform CLI. Several packages exercise `resource.UnitTest` from `terraform-plugin-testing` in that
run, including:
`internal/schema/connection_ca_fingerprint_test.go`,
`internal/fleet/managedintegration/validate_test.go`,
`internal/fleet/agentpolicy/validate_test.go`,
`internal/elasticsearch/index/ilm/validate_test.go`,
`internal/elasticsearch/security/role/allow_restricted_indices_unit_test.go`, and
`internal/kibana/alerting_v2/rule/validation_test.go`.
This list is illustrative, not exhaustive; the fix does not depend on enumerating the packages.

When neither `TF_ACC_TERRAFORM_PATH` nor `TF_ACC_TERRAFORM_VERSION` is set, `terraform-plugin-testing`
looks for `terraform` on `PATH`. If none is found, it downloads the latest release into a per-process
`os.MkdirTemp("", "plugintest-terraform")` directory and execs that freshly written binary. Each
process uses its own temp directory, so two processes do not write the same file; the likely mechanism
is the known Go/Linux race where a `fork` (from another goroutine running `os/exec` during parallel
tests) inherits the still-open write descriptor of the just-downloaded binary, so the subsequent exec
fails with `ETXTBSY` ("text file busy") — consistent with the error in the linked CI run
(https://github.com/elastic/terraform-provider-elasticstack/actions/runs/48802984545/job/150046029389).
The exact trigger is inferred, not proven from CI logs. The fix below does not depend on it: with a
binary on `PATH` the download-then-exec path is never taken.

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
  is never entered for any package using `resource.UnitTest`.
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
  this way. Giving them the fail-if-empty guard is left to a separate hardening change.

## Decisions

### 1. `PATH` discovery via `setup-terraform` + `terraform_wrapper: false`, not an explicit env var

`hashicorp/setup-terraform` with `terraform_wrapper: false` installs the requested Terraform version
and adds it directly to `PATH` (no wrapper script in between). This is exactly the setup the `lint`
job already uses, and `terraform-plugin-testing`'s own `PATH` lookup is the first thing it tries
before falling back to downloading — once a `terraform` binary is resolvable via `PATH`, the
download/install branch is never reached. Setting `TF_ACC_TERRAFORM_PATH` in addition would
be redundant with what `PATH` discovery already achieves once a binary is installed, and the human
direction explicitly calls for the simplified approach without it.

### 2. Reuse the two-step pattern from the `lint` job, with a fail-if-empty guard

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

The `unit-test` job gains the same two steps (the read step additionally fails if `.terraform-version`
is empty, so `setup-terraform` can never fall back to the latest release per HCSEC-2026-64), placed after its existing `actions/setup-go` and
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

- **Mechanism verified in source; effect still to be observed in CI.** In `terraform-plugin-testing`
  v1.16.0 (`internal/plugintest/config.go`, `DiscoverConfig`), when neither `TF_ACC_TERRAFORM_PATH` nor
  `TF_ACC_TERRAFORM_VERSION` is set the harness tries a `PATH` lookup first and only falls back to the
  checkpoint download if none is found; this path is shared by `resource.UnitTest` and `resource.Test`.
  The remaining uncertainty is behavioral: the flake is probabilistic, so a few green runs are a smoke
  check, not proof. The task list requires confirming the `setup-terraform` step runs before `go test`
  and that no `/tmp/plugintest-terraform*` download occurs.
- **One more network dependency in the unit-test job.** `hashicorp/setup-terraform` downloads a
  release during job setup, which is a new external call this job did not previously make. Accepted:
  the same dependency already exists in `lint` and in the acceptance matrix `test` job, so this does
  not add a new category of CI risk, only extends an already-tolerated one to a third job.

## Open questions

- Resolved: whether the harness skips its own download when a binary is discoverable. It does (see
  Risks). `TF_ACC_TERRAFORM_PATH` is not set by this change and is not needed.
- The exact trigger of the `ETXTBSY` (in-process fork inheriting the write descriptor, per Context,
  versus another process holding the file open) is not confirmed beyond the single linked run. It does
  not affect this change, since the download path is removed entirely.
- Not applicable: whether `command -v terraform` resolves the `setup-terraform` binary, since no step
  resolves or exports an explicit path — `PATH` discovery alone is used.
