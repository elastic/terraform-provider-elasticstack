## Why

The `Unit Test` job in `Provider CI` (`.github/workflows/provider.yml`, `unit-test` job) intermittently
fails with:

```
cannot run Terraform provider tests: error calling terraform version command: fork/exec /tmp/plugintest-terraform2661897595/terraform: text file busy
```

**Root cause:** the `unit-test` job is the only job in `provider.yml` that installs no Terraform CLI
before running `go test`. `terraform-plugin-testing` does a `PATH` lookup for `terraform` and, when it
finds none, downloads the latest release into a fresh `os.MkdirTemp("", "plugintest-terraform")`
directory and execs it. Because the job runs `go test ./... -count=1 -parallel=4 -timeout=10m -skip
'^TestAcc'` with several packages exercising `resource.UnitTest`, each test process independently takes
this download-then-exec path. Executing a freshly written binary while a concurrent fork may still hold
its write descriptor open is the likely source of `ETXTBSY` ("text file busy"); the exact trigger is
inferred, not proven (see `design.md`). The `lint` job (`provider.yml:94-106`) and the
acceptance matrix's `test` job (`provider.yml:204-212`) already install a pinned Terraform via
`hashicorp/setup-terraform` before running anything, which puts a binary on `PATH` and means
`terraform-plugin-testing`'s `PATH` lookup always succeeds — those jobs never enter the download
branch and never hit this failure. `unit-test` is the only job missing that step.

This causes unrelated unit-test failures on `main` and on PRs, requiring manual re-runs, and blocks
the `gate` job because `unit-test` is a required dependency.

## What Changes

- Add a "Read pinned Terraform version" step and a `hashicorp/setup-terraform` step to the `unit-test`
  job in `.github/workflows/provider.yml`, identical in form to the two steps already used by the
  `lint` job: read the Terraform CLI version from the repository root `.terraform-version` file, then
  install that pinned version with `terraform_wrapper: false`.
- These two new steps run before the existing "Unit tests" step, so a pinned `terraform` binary is
  already present on `PATH` by the time `go test` starts any package.
- Extend the code comment immediately above the "Unit tests" step to note that Terraform is
  pre-installed on `PATH` specifically to avoid each test process downloading its own copy.
- The existing `go test ./... -count=1 -parallel=4 -timeout=10m -skip '^TestAcc'` command, its flags,
  and the job's `if: needs.classify.outputs.provider_changes == 'true'` condition are unchanged.
- No `TF_ACC_TERRAFORM_PATH` or `TF_ACC_TERRAFORM_VERSION` environment variable is set. `PATH`
  discovery is sufficient — it is the same mechanism the `lint` and acceptance jobs already rely on —
  and matches this issue's explicit human direction to implement "approach 1, simplified" without a
  second, conditional mitigation.

## Out of Scope

- `TF_ACC_TERRAFORM_PATH` / `TF_ACC_TERRAFORM_VERSION` env vars for the unit-test job. Per human
  direction, `PATH` discovery alone is the fix; these overrides are not needed and are not added.
- Reduced test parallelism (`-p 1`) or any other serialization of `go test`.
- A CI-level retry (e.g. `go tool gotestsum --rerun-fails`) for this or any other unit-test failure
  mode.
- Any change to the acceptance matrix `test` job or the `lint` job; both already install a pinned
  Terraform. Adding the fail-if-empty guard to them is left to a separate hardening change.
- Any Go, schema, or documentation change. This is a workflow-only fix.

## Capabilities

### Modified Capabilities

- `ci-build-lint-test`: the "Unit tests run independently of acceptance targeting" requirement is
  extended so the unit-test job SHALL provision a pinned Terraform CLI on `PATH` before running
  `go test`, using the same `.terraform-version`-pinned `hashicorp/setup-terraform` pattern already
  required of the `lint` job.

## Impact

- `.github/workflows/provider.yml`: the `unit-test` job gains a "Read pinned Terraform version" step
  and a `hashicorp/setup-terraform` step before its "Unit tests" step; that step's leading comment is
  extended by one sentence. No other job, step, or job dependency changes.
