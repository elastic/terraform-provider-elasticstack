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
      unchanged test, `testdata`-only change, `TestMain`, unit vs `TestAcc`.
- [ ] 2.3 `revert`/`restore`. Tests on a temp git repo: modified, added, deleted, renamed files, odd
      names, `testdata`/`_test.go` kept at head, restored tree equals head.
- [ ] 2.4 `classify` for both phases with the four messages. Tests with fixtures captured from scratch
      modules: runtime failure with package summary, build failure (also beside a runtime failure),
      skip-only, missing events, spawned-goroutine panic, subtest panic, `t.Parallel()` siblings in
      flight, `panic: test timed out`.

## 3. `.github/workflows/regression-proof.yml` (design Decisions 1-4, 6, 8, 9)

- [ ] 3.1 Triggers, event-dependent job `name:` and concurrency group, `permissions: pull-requests:
      read`, `ubuntu-latest`, `timeout-minutes: 60`, `fetch-depth: 2`.
- [ ] 3.2 Steps: `merge_group` success; live label read; build `pr-impact` from base; `pr-impact`;
      build other tools; `select`; if any `TestAcc*`: `latest-ga` and `test`-job setup; `revert`; unit
      then acceptance `go test -json` with explicit `-timeout`; `classify`; `restore`, head run,
      `classify`; compose logs on failure; `always()` restore then `make docker-clean`.
- [ ] 3.3 Implementing PR: apply `skip-regression-proof` (the tools are not on base yet).
- [ ] 3.4 On a throwaway PR, confirm the `name:` expression yields `regression-proof (no-op)` for an
      unrelated label and that a later green `regression-proof` run replaces an earlier red one.

## 4. Specs and rollout

- [ ] 4.1 Human: add `regression-proof` (not the no-op name) to branch protection and merge-queue
      required checks after the workflow has reported once.
- [ ] 4.2 After live verification, sync the delta into `openspec/specs/` and archive the change.
