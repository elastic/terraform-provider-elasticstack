## 1. Subcommands in existing CLIs

- [ ] 1.1 `scripts/changelog pr-impact`: fetch the live PR body like `validate-pr-section`, run
      `section.Parse`, write `impact=<fix|enhancement|breaking|none|unknown>` to `$GITHUB_OUTPUT`;
      unit-test each value plus missing/unparseable.
- [ ] 1.2 `scripts/version-matrix latest-ga`: read the pinned artifact, take `LatestGA`, write `version`
      and its `FlagsForVersion` values to `$GITHUB_OUTPUT`; unit-test it.

## 2. `scripts/regression-proof` (design Decisions 5, 7, 8)

- [ ] 2.1 Scaffold `package main` with `select`, `revert`, `restore` and `classify`; `--base` is explicit.
- [ ] 2.2 `select`: `go/parser` declaration ranges, changed-line attribution, `-run` regex, package
      directories; non-zero on empty. Tests: new function, changed body, helper hunk after an unchanged
      `TestAcc`, empty result.
- [ ] 2.3 `revert`/`restore` per spec. Tests on a temp git repo: modified, added, deleted and renamed
      files, names with a space or newline, `testdata`/`_test.go` kept at head, restored tree equals head.
- [ ] 2.4 `classify` for both phases with the four messages (first three name the label). Tests:
      runtime failure with package summary, build failure, runtime beside build failure in another
      package, skip-only, missing events.

## 3. `.github/workflows/regression-proof.yml` (design Decisions 1-4, 6, 9)

- [ ] 3.1 Triggers, per-PR concurrency with unique group for no-op events, `permissions:
      pull-requests: read`, `ubuntu-latest`, `timeout-minutes: 60`, `fetch-depth: 2`.
- [ ] 3.2 Steps: no-op filter and `merge_group` success; live label read; build binaries from a base
      checkout; `pr-impact`; `latest-ga`; setup copied from the `test` job (Terraform pin, `make
      vendor`, `make docker-fleet`, readiness, API key); `select`, `revert`, `go test -json`
      (`TF_ACC=1`), `classify`; `restore`, head run, `classify`; compose logs on failure; `always()`
      `make docker-clean`.

## 4. Specs and rollout

- [ ] 4.1 Run `openspec validate ci-regression-proof-job --type change --strict` and fix findings.
- [ ] 4.2 Human: add the `regression-proof` check to branch protection and merge-queue required checks
      after the workflow has reported once.
- [ ] 4.3 After verification on a live stack, sync the delta into
      `openspec/specs/ci-regression-proof/spec.md` and archive the change.
