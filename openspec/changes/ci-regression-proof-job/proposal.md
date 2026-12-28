## Why

Nothing today proves a `fix` or `breaking` PR's new or changed test would actually have caught the
bug it fixes. A reviewer can only guess whether the accompanying acceptance test exercises the
regression or would have passed just as well without the fix. This lets fixes merge with tests that
look relevant but never actually fail without the change, and gives no signal for the KPI "share of
fixes needing a follow-up fix."

## What Changes

- Add a `regression-proof` job to `.github/workflows/provider.yml` (Provider CI), gated on the PR's
  changelog `Customer impact: fix` or `Customer impact: breaking` value (parsed the same way
  `scripts/changelog`'s PR-changelog check already parses it).
- The job reuses `scripts/targeted-testacc` (invoked with an explicit `--base` pointing at the PR's
  base commit) to get the set of acceptance-test packages affected by the PR, then narrows that
  further to only the `TestAcc*` top-level test functions that are new or whose body changed in the
  PR's `_test.go` diff — via a new small helper, `scripts/regression-proof`, proposed by this change.
- It provisions a single-version Elastic Stack (the repository's default pinned version, matching
  local `make docker-fleet` dev defaults), on its own GitHub Actions runner — independent of, and able
  to run concurrently with, the existing matrix `test` job's stacks (confirmed below; this was the
  issue's first open question).
- It checks out the PR's merge commit, reverts only the PR's **non-test** file changes (restores them
  to the base commit's content; test files — `_test.go` and their `testdata/` fixtures — are left at
  PR-head content), and runs exactly the narrowed test-function set against that hybrid tree. It
  requires a **runtime** test failure (distinguished from a build/compile failure via `go test -json`
  event shape, not output-string matching) — a build failure does **not** satisfy the job.
- It then restores the full PR-head tree and re-runs the same narrowed test-function set, requiring a
  pass.
- A `fix`/`breaking` PR with no new or changed `TestAcc*` function also fails the job (it cannot prove
  what was never written), closing the gap the KPI in the issue targets.
- The job gates the existing `Provider Gate` the same way `build`/`unit-test`/`test` already do.

## Out of Scope

- Any change to how `Customer impact: none` PRs that actually change behavior are flagged — the issue
  calls this out explicitly as something "the review agent should flag," not this CI job.
- Running `regression-proof` across the full stack-version matrix; it runs once, against a single
  pinned stack version (see design rationale).
- Any change to `scripts/targeted-testacc`'s existing package-selection behavior, its shard-planning
  CLI contract, or the `provider.yml` `load-matrix` job that already consumes it.
- A reusable diff-to-function-name extraction library shared with other tooling; `scripts/regression-proof`
  is a standalone CLI, following the existing `scripts/targeted-testacc` and `scripts/auto-approve`
  pattern of independent `cmd`-style packages under `scripts/`.

## Capabilities

### New Capabilities

- `ci-regression-proof`: the new `regression-proof` job's trigger condition, selection logic,
  revert/verify execution, stack provisioning, teardown, and Provider Gate integration.

### Modified Capabilities

_None — this does not change `ci-build-lint-test`'s existing requirements for `classify`, `build`,
`lint`, `golangci-lint`, `load-matrix`, the matrix `test` job, or `unit-test`. The `gate` job's
required-job aggregation gains a new input (`regression-proof`'s result) but that extension is
specified under the new `ci-regression-proof` capability's "Provider Gate integration" requirement,
not as an edit to `ci-build-lint-test`'s existing gate requirement text._

## Research: the issue's two blocking questions

**How does the acceptance job provision its stack, and can a second one run in parallel?**
Confirmed not blocking. The existing matrix `test` job in `provider.yml` provisions its Elastic Stack
via `make docker-fleet` (Docker Compose), binding Elasticsearch/Kibana to fixed local ports
(`127.0.0.1:9200` / `127.0.0.1:5601` by default). Each GitHub Actions job — including every entry of
the existing `test` matrix and any new job added to the same workflow — runs on its own
GitHub-hosted runner VM; `provider.yml` has no `concurrency:` group forcing jobs onto the same runner
or serializing them. A new `regression-proof` job provisioning its own single-version stack therefore
cannot collide on ports or resources with the matrix `test` job's stacks; it runs on an independent
runner in parallel, the same way `build`, `lint`, `golangci-lint`, and every matrix `test` shard
already do today.

**How does `scripts/targeted-testacc` behave once the PR's non-test changes are reverted (it diffs
`HEAD^1..HEAD`)?** The selector (`scripts/targeted-testacc/gitdiff.go`) resolves its diff baseline
from an explicit `--base` flag (or `TARGETED_TESTACC_BASE`) using the two-dot `base..HEAD` form, not
`HEAD^1..HEAD` — the `HEAD^1..HEAD` framing in the issue describes `provider.yml`'s current *caller*
(`targeted-testacc-compute.sh`), which happens to pass `--base=HEAD^1` because on a PR's merge commit
`HEAD^1` is the base tip. This job instead resolves and passes the PR's actual base SHA explicitly, so
it is unaffected by reverting non-test files. More importantly, `scripts/targeted-testacc`'s classifier
(`scripts/targeted-testacc/classifier.go`) maps **changed file paths** to packages — it does not
inspect file contents to distinguish test from non-test code (only path-based "force-all" prefixes
like `provider/` or `internal/clients/` trigger a full-suite run, regardless of test-vs-production).
Run against the real PR diff (base vs. PR head, before any revert), it already returns the correct
affected-package set whether or not a later step reverts non-test files — reverting happens as a
separate, later step against a working tree, not by feeding `targeted-testacc` a diff of the reverted
state. No change to `targeted-testacc` itself is needed.

## Impact

- New workflow job in `.github/workflows/provider.yml`: `regression-proof`.
- New standalone CLI package: `scripts/regression-proof/` (test-function diff extraction, revert
  application, and the two-phase `go test -json` run/verify).
- `Provider Gate` (`gate` job) extends its required-job list to include `regression-proof` (only when
  applicable; see design for the exact gating condition).
- No change to Terraform provider source, generated clients, or existing acceptance tests.
