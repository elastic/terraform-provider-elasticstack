## Context

Issue #5642 (title: "Add CI job proving regression tests fail without the fix") has no linked
implementation-research comment; the issue body and the triggering comment from `@tehbooom` are the
sole authoritative source, per the project's change-factory contract. The human direction in that
comment is explicit and takes final say over any inference this document makes:

> Research first, then propose. Determine how the acceptance job provisions its stack and whether a
> second one can run in parallel. Determine how scripts/targeted-testacc behaves when the PR's
> non-test changes are reverted (it diffs HEAD^1..HEAD). Propose the job: it triggers on Customer
> impact: fix or breaking, runs only the added or changed tests against the reverted code and
> requires a runtime failure, then requires a pass on the PR head. If the stack question blocks it,
> say so in the proposal instead of guessing.

Both research questions were answered by reading the current repository state (see "Research" in
`proposal.md` for the detailed findings); neither blocks the proposed job, so this design proceeds
with the job as directed rather than stopping short.

Relevant existing code read during research:

- `.github/workflows/provider.yml` — the `classify`, `build`, `load-matrix`, and matrix `test` jobs,
  and the `gate` job's required-job aggregation.
- `.github/scripts/targeted-testacc-compute.sh` — the existing caller of `scripts/targeted-testacc`,
  including its `--base=HEAD^1` convention and shard-plan JSON contract.
- `scripts/targeted-testacc/{main,classifier,gitdiff,selector}.go` — package-level (not
  function-level) selection; baseline resolution precedence (`--base` flag > `TARGETED_TESTACC_BASE`
  env > `git merge-base origin/main HEAD` > `HEAD~1`); the two-dot vs. three-dot diff form chosen by
  whether the baseline was supplied explicitly.
- `scripts/changelog/internal/section/{customer_impact,parse}.go` and
  `scripts/changelog/internal/prcheck/validate.go` — the existing `Customer impact: <value>` line
  parser (`customerImpactRE`) and its `fix`/`enhancement`/`breaking`/`none` enum, already consumed by
  the `pr-changelog-check.yml` workflow via `go run ./scripts/changelog validate-pr-section`.
- `Makefile` (`testacc`, `targeted-testacc` targets) and `docker-compose.yml` — stack provisioning
  mechanics (`make docker-fleet`, fixed `127.0.0.1` port bindings, `.env.template` default
  `STACK_VERSION=9.6.0`).

## Goals / Non-Goals

**Goals:**

- For every PR whose changelog section declares `Customer impact: fix` or `Customer impact:
  breaking`, prove that at least one new or changed acceptance test function actually fails at
  runtime when the PR's production-code change is reverted, and passes on the PR's actual head.
- Reuse `scripts/targeted-testacc` for package-level selection rather than re-deriving the
  import/entity graph it already walks.
- Keep the job's stack cost bounded: one Elastic Stack version, not the full acceptance matrix.
- Make the job's pass/fail signal unambiguous: a build failure during the reverted run is reported as
  a distinct, job-failing outcome from "no runtime failure observed," so a fix author isn't left
  guessing why the job didn't accept their revert.

**Non-Goals:**

- Detecting `Customer impact: none` PRs that silently change behavior (explicitly deferred to review
  tooling by the issue itself).
- Running the proof across every supported stack version.
- Changing `scripts/targeted-testacc`'s existing contract, output shape, or its existing caller
  (`targeted-testacc-compute.sh` / the `load-matrix` job).
- Handling PRs whose fix spans multiple commits with intermediate green states — the job only ever
  compares the PR's base commit against its head/merge commit, the same two points
  `targeted-testacc-compute.sh` already uses.

## Decisions

### 1. Trigger condition and where the impact value comes from

The job runs only when `github.event_name == 'pull_request'` **and** the PR's parsed changelog
`Customer impact` value is `fix` or `breaking`. Rather than re-implementing the
`Customer impact:` line regex in the workflow YAML (brittle, and prone to drifting from
`scripts/changelog`'s canonical parser), `scripts/changelog` gains a thin new read-only subcommand
(e.g. `go run ./scripts/changelog pr-impact --pr-number=<n>`) that fetches the PR body the same way
`validate-pr-section` already does (`githubx`/`prcheck` plumbing), runs it through the existing
`section.Parse`, and writes `impact=<fix|enhancement|breaking|none|unknown>` to `$GITHUB_OUTPUT`. The
new `regression-proof` job's first step runs this subcommand and the job's remaining steps are gated
on `steps.impact.outputs.impact == 'fix' || steps.impact.outputs.impact == 'breaking'`.

Why a new subcommand instead of reusing `validate-pr-section`'s `result_json` output: that output
reports only `status`/`errors`/`no_changelog_skip` (`scripts/changelog/internal/prcheck/validate.go`),
not the raw parsed impact value — it deliberately doesn't need to, since its job is pass/fail
validation, not branching. Changing its output shape to add the impact value would be a
backward-incompatible change to an already-consumed contract (`pr-changelog-check.yml`); a new,
additive subcommand avoids that.

#### Scenario: PR with no Customer impact line

If the PR body has no parseable `Customer impact:` line (or the changelog section is altogether
missing — already a failing state for `pr-changelog-check.yml` separately), `pr-impact` reports
`impact=unknown` and `regression-proof` does not run. This job does not duplicate changelog-contract
enforcement; `pr-changelog-check.yml` already fails PRs with a missing/invalid changelog section
independent of this job.

### 2. Job placement and dependencies

`regression-proof` is a new top-level job in `provider.yml`, alongside `build`/`unit-test`/`test`:

```yaml
regression-proof:
  name: Regression Proof
  needs: [classify, build]
  if: >-
    needs.classify.outputs.provider_changes == 'true' &&
    github.event_name == 'pull_request'
  ...
```

It depends on `build` (not `load-matrix`) because it does its own package/test-function selection
independent of the matrix shard plan, and does not need the pinned-version matrix. It does not depend
on `load-matrix` or participate in its shard outputs.

### 3. Package and test-function selection: `scripts/targeted-testacc` plus a new diff-based narrower

`scripts/targeted-testacc` answers "which acceptance-test packages are affected," at package
granularity only (`scripts/targeted-testacc/classifier.go` maps changed *file paths* to packages; it
has no concept of individual test functions — confirmed by reading `main.go`/`classifier.go`/
`selector.go` in full, and by grepping for `-run`/`func Test` handling, which does not exist in that
tool). The issue's requirement — "runs only the added or changed tests" — needs function-level
granularity `targeted-testacc` does not provide, so this proposal adds a new, separate CLI:
`scripts/regression-proof`, that:

1. Resolves the PR base SHA the same way `targeted-testacc-compute.sh` does today (checked out with
   `fetch-depth: 2` so `HEAD^1` — the base tip on a PR's merge commit — is available; falls back the
   same way the existing compute script does if `HEAD^1` is unavailable).
2. Invokes `go run ./scripts/targeted-testacc/... --base=<base-sha> --total-shards=1` as a subprocess
   (shelling out, the same way `targeted-testacc-compute.sh` already does — not importing
   `scripts/targeted-testacc`'s internal types, since that tool is `package main` with no exported
   library surface, and introducing one solely for this consumer is unnecessary coupling) and parses
   its JSON shard plan for `selected_packages`.
3. Separately, runs `git diff --name-only --no-renames <base-sha>..HEAD -- '*_test.go'` to find
   changed/added test files, then for each one, walks `git diff -U0 <base-sha>..HEAD -- <file>` hunks
   and, for every added (`+`) line, finds the nearest preceding top-level `func TestAcc\w+\(` in the
   post-image file content to attribute the hunk to an enclosing test function. A test function
   counts as "added or changed" if any hunk in its byte range is non-empty, or if the function itself
   does not exist in the pre-image (base) content of the file. This reuses the same "which top-level
   func owns this line range" technique Go coverage/diff tooling commonly uses; it does not require a
   full AST diff.
4. Intersects step 3's function set with step 2's package set (a function from a package
   `targeted-testacc` didn't select would indicate an inconsistency between the two selectors, not
   something to silently include) and builds a `-run` regex anchoring each function name
   (`^(TestAccFoo|TestAccBar)$`).
5. If the resulting function set is empty, `regression-proof` fails immediately with a message naming
   the gap: a `fix`/`breaking` PR with no added or changed `TestAcc*` function cannot be proven. This
   is intentional per the issue's stated KPI ("100% of fix/breaking PRs merge with a test shown to
   fail before the change") — it is a job failure, not a skip.

### 4. "Non-test changes" boundary: what gets reverted

"Non-test" is defined as every changed file **except** `_test.go` files and files under any
`testdata/` directory (matching the existing repository convention described in
`coding-standards.md`: `testdata/<test_name>/...` fixtures are part of a test, not production code).
Concretely, the revert step runs:

```sh
git diff --name-only <base-sha>..HEAD \
  | grep -v -E '(^|/)testdata/' \
  | grep -v -E '_test\.go$' \
  | xargs -r git checkout <base-sha> --
```

against a working copy already checked out at the PR's merge/head commit. This keeps the new/changed
test's own fixtures (which encode the specific repro scenario) while restoring every production file
the PR touched to its pre-fix content. If reverting leaves the target package failing to even build
(as opposed to building and failing at runtime), see Decision 5 — that is reported as a distinct,
job-failing outcome, not treated as a successful proof.

### 5. Distinguishing a runtime failure from a build failure

The job runs `go test -json -run '<regex>' <packages...>` (under `TF_ACC=1`, against the
single-version stack from Decision 6) and streams the `test2json` event stream rather than grepping
text output. A build/compile failure surfaces as an `Action: "fail"` event with an empty `Test` field
(package-level failure, `Output` containing the compiler/linker diagnostic); an actual runtime test
failure surfaces as `Action: "fail"` events with a non-empty `Test` field matching one of the targeted
function names (optionally including subtests, `TestAccFoo/step_name`). The reverted-code phase
requires: zero package-level (`Test == ""`) failure events, and at least one `Test != ""` failure
event among the targeted functions. A package-level failure event fails the job with a message
distinguishing "the revert doesn't build" from "the revert built but no targeted test failed" — both
are failures, but for an implementer or fix author they point at different problems (the former
usually means the new test references a new production symbol that doesn't exist pre-fix and needs
restructuring; the latter means the test doesn't actually exercise the regression).

### 6. Stack provisioning: one pinned version, isolated job

`regression-proof` runs `make docker-fleet` once, using the repository's default
`STACK_VERSION` (`.env.template`'s `9.6.0`, kept in sync with local dev defaults rather than
hard-coded independently — the step reads `.env.template` the same way other jobs read
`.terraform-version`), not the full `.github/versions/acceptance-test-matrix.json` matrix. Running the
full matrix twice (once normally, once reverted) for every `fix`/`breaking` PR would roughly double
matrix-job cost for every such PR; a single representative version is sufficient to prove the test
*can* fail and *does* pass, which is the job's whole purpose — it is not re-certifying
cross-version compatibility (the existing matrix `test` job already does that on PR head).

As established in `proposal.md`'s research section, this stack is provisioned on its own runner,
independent of and safely parallel to the matrix `test` job's per-version stacks; no port or resource
contention exists between jobs on separate GitHub Actions runners.

### 7. Two-phase execution and teardown

Within the single `regression-proof` job:

1. Checkout PR merge commit, `fetch-depth: 2`.
2. Compute selection (Decision 3); fail fast if empty (Decision 3.5).
3. Start the stack (Decision 6).
4. Revert non-test files (Decision 4); run targeted functions; require build-success +
   runtime-failure (Decision 5). On any outcome other than "built, and at least one targeted function
   failed at runtime," fail the job here (do not proceed to phase 5) with the distinguishing message
   from Decision 5.
5. Restore the full PR-head tree (`git checkout HEAD -- .`, undoing step 4's revert without a second
   checkout of the whole repo); re-run the same targeted functions against the same already-running
   stack; require every targeted function to pass (no `Test != ""` failure events, and no
   package-level failure).
6. Tear down the stack (`make docker-clean`), in an `always()` step, mirroring the matrix `test`
   job's existing teardown convention.

### 8. Gate integration

The `gate` job's required-job aggregation (`openspec/specs/ci-build-lint-test/spec.md`, "Provider gate
job") is extended to include `regression-proof`'s result, but only for pull-request events where the
job was applicable (impact `fix`/`breaking`). Because GitHub Actions reports a job whose `if:`
evaluated false as `skipped`, and the existing `gate` logic already distinguishes "intentionally
skipped" from "unexpectedly skipped" for other conditional jobs (see the `ci-build-lint-test` gate
scenarios for the OpenSpec-only-change case), `regression-proof` is treated the same way: skipped is
acceptable when `provider_changes=false` or the event isn't `pull_request` or the impact wasn't
`fix`/`breaking`; skipped is a gate failure if `provider_changes=true` and the event is a qualifying
PR. Implementing this precisely is a `gate.js` change, left to `tasks.md`.

## Risks / Trade-offs

- **Diff-to-function attribution is heuristic, not a full Go AST diff.** A function rename, or a
  change confined to a function's doc comment, could be mis-attributed. Accepted: the targeted-testacc
  selector this proposal composes with has the same class of heuristic risk (path-based, not
  semantic) and the repository already accepts that trade-off for package-level selection.
- **Single-stack-version proof doesn't catch a fix that only reproduces on a specific stack version.**
  Accepted per Decision 6's cost rationale; the matrix `test` job already covers cross-version
  correctness on PR head.
- **A flaky acceptance test could make the "runtime failure" phase pass for the wrong reason** (i.e.
  fail even with the fix reverted applied *incorrectly*, or fail intermittently regardless of the
  revert). This proposal does not add retry/flake-detection beyond what `make targeted-testacc`
  already does (`RERUN_FAILS`) — reusing rerun logic here would undermine the "requires a runtime
  failure" signal (a flaky-retry success could mask a real non-failure). The job intentionally does
  **not** set `RERUN_FAILS` for its own `go test` invocation.
- **Extra CI minutes and a second Elastic Stack boot for every `fix`/`breaking` PR.** Accepted as the
  direct cost of the issue's stated goal; bounded by running a single stack version (Decision 6).

## Open questions

- Should `regression-proof` support PRs that touch multiple packages with multiple new/changed test
  functions in the same PR, by running all of them in one combined job pass (current design), or
  should a PR with new tests spanning many packages instead fan out per-package the way the matrix
  `test` job shards do? Current design keeps it a single job pass for simplicity; revisit if real
  `fix`/`breaking` PRs commonly touch many packages at once.
- Exact `gate.js` condition wiring for "skip is OK only when not a qualifying PR" (Decision 8) is
  deferred to implementation; the existing gate already has this precedent (OpenSpec-only-change
  case) to follow.
