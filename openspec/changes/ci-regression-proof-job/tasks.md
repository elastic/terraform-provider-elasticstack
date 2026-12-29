## 1. Subcommands in existing CLIs

- [x] 1.1 `scripts/changelog pr-impact`: fetch the live PR body like `validate-pr-section`, run
      `section.Parse`, write `impact=<fix|enhancement|breaking|none|unknown>` to `$GITHUB_OUTPUT`;
      unit-test each value plus missing/unparseable.
- [x] 1.2 `scripts/version-matrix latest-ga`: write `LatestGA` and its `FlagsForVersion` values to
      `$GITHUB_OUTPUT`; unit-test it.

## 2. `scripts/regression-proof` (design Decisions 5, 7, 8)

- [x] 2.1 Scaffold `package main` with `select`, `revert`, `restore`, `classify`; `--base` is explicit.
- [x] 2.2 `select`: declaration ranges, changed-line attribution, unit and acceptance `-run` regexes,
      package directories; non-zero on empty. Tests: new function, changed body, helper hunk after an
      unchanged test, `testdata`-only change, `TestMain`, unit vs `TestAcc`, pure-deletion hunk (zero-length new range) inside a test, package-level
      `var`/table change selecting nothing, same function name in two packages.
- [x] 2.3 `revert`/`restore`. Tests on a temp git repo: modified, added, deleted, renamed files, odd
      names, `testdata`/`_test.go` kept at head, restored tree equals head.
- [x] 2.4 `classify` for both phases with the four messages. Tests with fixtures captured from scratch
      modules: runtime failure with package summary, build failure (also beside a runtime failure),
      skip-only, missing events, spawned-goroutine panic, subtest panic, `t.Parallel()` siblings in
      flight with `panic:` (not `test timed out`), a passing test that logged a recovered panic (not
      credited), the same test name in two packages (results keyed by package plus name),
      `panic: test timed out`, a real failure beside a killed package (inconclusive wins), wrapper
      timeout (exit 124/137) as inconclusive, and a killed process (OOM/SIGKILL: in-flight tests, package
      `fail`, no `panic:` line) classified as inconclusive, not proof.
- [x] 2.5 `select` fixtures: renamed function, deleted function, subtest-only change, and the package cap
      (6 unit / 3 acceptance: 7 unit or 4 acceptance fails with the label remedy, 6 and 3 pass). `classify` fixture: head-phase skip.

## 3. `.github/workflows/regression-proof.yml` (design Decisions 1-4, 6, 8, 9)

- [x] 3.1 Triggers, event-dependent job `name:` and concurrency group, `permissions: contents: read`
      and `pull-requests: read`, `ubuntu-latest`, `timeout-minutes: 60`, `fetch-depth: 2`; base is
      `HEAD^1`, head is the checked-out HEAD.
- [x] 3.2 Steps: `merge_group` success; live label read; build `pr-impact` from base; `pr-impact`;
      build other tools into `$RUNNER_TEMP`; non-blocking warning (full runs only) when title/labels suggest a fix but impact
      is not `fix`; `select`; pinned Terraform CLI install (unconditional); if any `TestAcc*`:
      `latest-ga`, fail if flags demand a non-ubuntu runner, fleet pre-pull or synthetics, `test`-job
      stack setup and readiness check; `revert`; unit then acceptance (`-p 1`) `go test -json` with
      `-count=1` and explicit `-timeout`, each phase under `timeout -k 30s 20m`, selected-package cap enforced
      by `select`; applicability is `fix` or `breaking` (breaking+`bug` runs the proof);
      `classify`; `restore`, head run, `classify`; compose logs on failure; `always()` restore, verify
      compose/`.env` handling survives `git clean -fd`, then `make docker-clean`.
- [ ] 3.3 Document in the implementing PR that a maintainer must create the `skip-regression-proof` label in
      the repository (this PR creates no labels or repository settings); verify the label exists after merge.
- [x] 3.4 Run `actionlint` on the new workflow (the repository's CI workflow checks run on the implementing PR).
- [ ] 3.5 Implementing PR: state in the PR description that `skip-regression-proof` must be applied by a
      maintainer once the label exists (the tools are not on base yet, so the check fails without it).
- [ ] 3.6 GATING for 4.1: record the throwaway-PR verification procedure and the fallback in the implementing
      PR (confirm the `name:` expression yields `regression-proof (no-op)` for an unrelated label and that a
      later green `regression-proof` run replaces an earlier red one; if it does not, implement the fallback,
      a single aggregator job or the status API, before 4.1). The verification itself needs the merged
      workflow and a human, so it runs after merge and before 4.1.

## 4. Specs and rollout

- [x] 4.0 Document the `skip-regression-proof` label and the `regression-proof` check in
      `dev-docs/high-level/contributing.md` and `dev-docs/high-level/testing.md`, including that anyone with
      triage/write can apply the label, the merge-conflict remedy, and scoping branch protection to branches
      with the workflow.
- [ ] 4.1 Document the maintainer step (in `contributing.md`, task 4.0, and the implementing PR): after 3.6 passes
      and the workflow has reported once, add `regression-proof` (not the no-op name) to branch protection and
      merge-queue required checks. A human performs the repository-settings change after merge.
- [ ] 4.2 Note in the implementing PR that, after live verification, the delta is synced into `openspec/specs/`
      and the change archived in a follow-up (not done in this PR).
