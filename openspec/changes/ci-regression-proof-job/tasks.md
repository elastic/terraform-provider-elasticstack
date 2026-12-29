## 1. Subcommands in existing CLIs

- [ ] 1.1 `scripts/changelog pr-impact`: fetch the live PR body like `validate-pr-section`, run
      `section.Parse`, write `impact=<fix|enhancement|breaking|none|unknown>` to `$GITHUB_OUTPUT`;
      unit-test each value plus missing/unparseable.
- [ ] 1.2 `scripts/version-matrix latest-ga`: write `LatestGA` and its `FlagsForVersion` values to
      `$GITHUB_OUTPUT`; unit-test it.

## 2. `scripts/regression-proof` (design Decisions 5, 7, 8)

- [ ] 2.1 Scaffold `package main` with `select`, `revert`, `restore`, `classify`; `--base` is explicit.
- [ ] 2.2 `select`: declaration ranges, changed-line attribution, unit and acceptance `-run` regexes,
      package directories; non-zero on empty. Tests: new function, changed body, helper hunk after an
      unchanged test, `testdata`-only change, `TestMain`, unit vs `TestAcc`, pure-deletion hunk (zero-length new range) inside a test, package-level
      `var`/table change selecting nothing, same function name in two packages.
- [ ] 2.3 `revert`/`restore`. Tests on a temp git repo: modified, added, deleted, renamed files, odd
      names, `testdata`/`_test.go` kept at head, restored tree equals head.
- [ ] 2.4 `classify` for both phases with the four messages. Tests with fixtures captured from scratch
      modules: runtime failure with package summary, build failure (also beside a runtime failure),
      skip-only, missing events, spawned-goroutine panic, subtest panic, `t.Parallel()` siblings in
      flight with `panic:` (not `test timed out`), a passing test that logged a recovered panic (not
      credited), the same test name in two packages (results keyed by package plus name),
      `panic: test timed out`, a real failure beside a killed package (inconclusive wins), wrapper
      timeout (exit 124/137) as inconclusive, and a killed process (OOM/SIGKILL: in-flight tests, package
      `fail`, no `panic:` line) classified as inconclusive, not proof.
- [ ] 2.5 `select` fixtures: renamed function, deleted function, subtest-only change, and the package cap
      (6 unit / 3 acceptance: 7 unit or 4 acceptance fails with the label remedy, 6 and 3 pass). `classify` fixture: head-phase skip.

## 3. `.github/workflows/regression-proof.yml` (design Decisions 1-4, 6, 8, 9)

- [ ] 3.1 Triggers, event-dependent job `name:` and concurrency group, `permissions: contents: read`
      and `pull-requests: read`, `ubuntu-latest`, `timeout-minutes: 60`, `fetch-depth: 2`; base is
      `HEAD^1`, head is the checked-out HEAD.
- [ ] 3.2 Steps: `merge_group` success; live label read; build `pr-impact` from base; `pr-impact`;
      build other tools into `$RUNNER_TEMP`; non-blocking warning (full runs only) when title/labels suggest a fix but impact
      is not `fix`; `select`; pinned Terraform CLI install (unconditional); if any `TestAcc*`:
      `latest-ga`, fail if flags demand a non-ubuntu runner, fleet pre-pull or synthetics, `test`-job
      stack setup and readiness check; `revert`; unit then acceptance (`-p 1`) `go test -json` with
      `-count=1` and explicit `-timeout`, each phase under `timeout -k 30s 20m`, selected-package cap enforced
      by `select`; applicability is `fix` or `breaking` (breaking+`bug` runs the proof);
      `classify`; `restore`, head run, `classify`; compose logs on failure; `always()` restore, verify
      compose/`.env` handling survives `git clean -fd`, then `make docker-clean`.
- [ ] 3.3 Create the `skip-regression-proof` label in the repository.
- [ ] 3.4 Run `actionlint` and the repository's existing workflow checks on the new workflow.
- [ ] 3.5 Implementing PR: apply `skip-regression-proof` (the tools are not on base yet).
- [ ] 3.6 GATING for 4.1: on a throwaway PR, confirm the `name:` expression yields `regression-proof
      (no-op)` for an unrelated label and that a later green `regression-proof` run replaces an earlier
      red one. If it does not, record the fallback (single aggregator job, or the status API) and
      implement it before 4.1.

## 4. Specs and rollout

- [ ] 4.0 Document the `skip-regression-proof` label and the `regression-proof` check in
      `dev-docs/high-level/contributing.md` and `dev-docs/high-level/testing.md`, including that anyone with
      triage/write can apply the label, the merge-conflict remedy, and scoping branch protection to branches
      with the workflow.
- [ ] 4.1 Human, only after 3.6 passes: add `regression-proof` (not the no-op name) to branch protection and merge-queue
      required checks after the workflow has reported once.
- [ ] 4.2 After live verification, sync the delta into `openspec/specs/` and archive the change.
