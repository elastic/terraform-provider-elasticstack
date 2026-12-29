# Testing

The provider has unit tests and acceptance tests.

## Unit tests

- Run: `make test`
- For general contributor notes, see [`contributing.md`](./contributing.md).

## Acceptance tests

Acceptance tests require a running Elastic Stack and `TF_ACC=1`.

General workflow (all acceptance coverage, not only the examples harness):

- Prefer targeted runs: `go test -v [-run 'filter'] <package>`
- When instructed, run the full suite with `make testacc`
- The Elastic stack may already be running; check before starting a new environment (`curl -u $ELASTICSEARCH_USERNAME:$ELASTICSEARCH_PASSWORD $ELASTICSEARCH_ENDPOINTS`)
- To start local stack services if needed (set `STACK_VERSION` when a specific version is required; the default in `.env.template` is bumped automatically to the latest GA by the version-matrix workflow): `make docker-fleet`

### Worktree stack isolation and ports

When worktrunk creates a worktree, it brings up an **isolated Elastic Stack** (Elasticsearch + Kibana + Fleet) in Docker that is unique to that worktree. This avoids conflicts with the stack on `main` or in other branches.

Port numbers are deterministically randomised per branch to prevent collisions:

- **Elasticsearch**: `10000 + (branch | hash_port) % 5000`
- **Kibana**: `15000 + ((branch ~ '-kb') | hash_port) % 5000`

On `main` (or any checkout without worktrunk) ports fall back to the standard defaults (`9200` and `5601`) via the Makefile.

### Environment variables (`.env`)

In a worktrunk-created worktree, `.config/wt.toml` auto-generates `.env` with all common acceptance variables already set to the worktree's isolated ports:

- `ELASTICSEARCH_PORT`
- `KIBANA_PORT`
- `ELASTICSEARCH_ENDPOINTS`
- `ELASTICSEARCH_URL`
- `ELASTICSEARCH_USERNAME`
- `KIBANA_ENDPOINT`
- `KIBANA_USERNAME`

After exporting `.env` you can run acceptance tests directly:

```bash
source .env
TF_ACC=1 go test -v -run TestAccResourceName ./path/to/package
```

### Provider-defined actions require Terraform 1.14+

Acceptance tests for provider-defined actions (e.g. `elasticstack_elasticsearch_connector_sync_job_create`, `elasticstack_elasticsearch_snapshot_create`) require Terraform Core ≥1.14, which introduced provider-defined actions. The default Terraform used by `terraform-plugin-testing` is older and will SKIP these tests silently.

Run action acceptance tests with an explicit Terraform version override:

```bash
TF_ACC=1 TF_ACC_TERRAFORM_VERSION=1.15.5 go test -v -run '^TestAccActionConnector' ./internal/elasticsearch/connector/sync_job_create/...
```

Or set `TF_ACC_TERRAFORM_PATH=/path/to/terraform` if you've installed Terraform 1.14+ system-wide.

On `main` a `.env` may or may not already exist—if it does, you can `source` it like in a worktree. Otherwise, manually export the default variables before running tests:

```bash
# On main without .env
export ELASTICSEARCH_ENDPOINTS=http://localhost:9200
export ELASTICSEARCH_USERNAME=elastic
export ELASTICSEARCH_PASSWORD=password
export KIBANA_ENDPOINT=http://localhost:5601
TF_ACC=1 go test -v -run TestAccResourceName ./path/to/package
```

### Examples PlanOnly harness (`TestAccExamples_planOnly`)

`*.tf` files under `examples/resources/` and `examples/data-sources/` (except harness skip-lists) are planned in isolation by `TestAccExamples_planOnly` in `internal/acctest/`. For contributor expectations—self-contained modules, acceptance environment—see the **Example snippets** section in [`development-workflow.md`](./development-workflow.md).

```bash
source .env  # worktree only
TF_ACC=1 go test ./internal/acctest -run '^TestAccExamples_planOnly$' -count=1
```

### Regression proof for fixes

The `regression-proof` workflow (see [`contributing.md`](./contributing.md#regression-proof-for-fixes)) runs for PRs with `Customer impact: fix` or `breaking` and is built from `scripts/regression-proof`:

- `select` maps the changed lines of the PR's `_test.go` files (`git diff -U0` between base and head) to top-level `Test*` functions with `go/parser`; helper, constant and package-level `var` hunks never select a neighbouring test. `TestMain` is ignored, `TestAcc*` functions are acceptance tests and the rest are unit tests. At most 6 unit and 3 acceptance packages are accepted. A renamed or moved test file counts as all-new lines, so it selects every function in it and can trip that cap; the remedy is the `skip-regression-proof` label.
- `revert` restores every changed path except `_test.go` files and `testdata/` paths to base (so `internal/acctest`, `go.mod`, `go.sum` and generated code are reverted); `restore --head <sha>` resets to head with `git reset --hard` and `git clean -fd`. Both are destructive and refuse to run unless `GITHUB_ACTIONS=true` (the runner sets it) or `--force` is passed; use `--force` only in a disposable checkout.
- `classify` reads `go test -json` events keyed by package plus test name. The reverted phase needs a runtime failure and no build failure and no inconclusive result (killed process, timeout, wrapper expiry); the head phase needs a `pass` for every selected function.
- Unit functions run first without a stack (`-timeout 5m`), then acceptance functions (`TF_ACC=1`, `-p 1`, `-timeout 15m`) against one stack at the latest non-SNAPSHOT version in `.github/versions/acceptance-test-matrix.json` (`scripts/version-matrix latest-ga`); each phase runs under `timeout -k 30s 20m`.

To try the selection locally against a branch: `go run ./scripts/regression-proof select --base "$(git merge-base origin/main HEAD)" --head HEAD`.

### Acceptance test coverage expectations

See "Testing" in [`coding-standards.md`](./coding-standards.md).

