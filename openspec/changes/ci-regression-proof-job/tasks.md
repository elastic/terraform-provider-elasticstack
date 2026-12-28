## 1. `scripts/changelog`: expose the parsed impact

- [ ] 1.1 Add the `pr-impact` subcommand: fetch the live PR body like `validate-pr-section` (existing
      `pullRequestFetcher`), run `section.Parse`, write `impact=<fix|enhancement|breaking|none|unknown>`
      to `$GITHUB_OUTPUT` (`unknown` when parsing fails or no section exists).
- [ ] 1.2 Unit-test it for each impact value plus the missing/unparseable case.

## 2. `scripts/regression-proof`: standalone CLI (design Decisions 3-5)

- [ ] 2.1 Scaffold `package main` (like `scripts/targeted-testacc`) with `select`, `revert`,
      `restore` and `classify` subcommands; `--base` is passed explicitly.
- [ ] 2.2 `select`: diff the PR's `_test.go` files, map changed lines to top-level declarations with
      `go/parser`, emit selected `TestAcc*` functions, their package directories and a `-run` regex;
      exit non-zero when empty. Tests: new function, changed body, helper hunk after an unchanged
      `TestAcc` (not selected), empty result.
- [ ] 2.3 `revert`/`restore`: implement the `--name-status --no-renames -z` revert and the
      `reset --hard`/`clean -fd` restore from the spec. Tests on a temp git repo: modified, added,
      deleted and renamed non-test files, a file with a space or newline in its name, testdata and
      `_test.go` kept at head, and the restored tree equal to head.
- [ ] 2.4 `classify`: consume `go test -json`; implement the spec's build-failure, runtime-failure,
      skip and `pass`-event rules for both phases with the four distinct messages from the design
      (the first three naming the `skip-regression-proof` label). Tests: runtime failure with a package
      summary, build failure (`build-fail`, `FailedBuild`), runtime failure in one package beside a
      build failure in another, skip-only, missing events.

## 3. `provider.yml`

- [ ] 3.1 Add `edited`, `labeled` and `unlabeled` to the `pull_request` types.
- [ ] 3.2 Add the `regression-proof` job per design Decision 2 (needs, `if`, `timeout-minutes: 60`,
      `fetch-depth: 2`, setup steps copied from `test`): an applicability step (label check, then
      `pr-impact`) gating the rest; `make docker-fleet` at `.env.template`'s `STACK_VERSION`;
      readiness wait; `select`, `revert`, `go test -json` (`TF_ACC=1`, no `RERUN_FAILS`) and
      `classify`; `restore`, the head run and `classify`; docker compose logs on failure; an
      `always()` `make docker-clean`.

## 4. Provider Gate

- [ ] 4.1 Add `regression-proof` and the event name to `gate-provider.js` and `runners/gate.js`
      (`PROVIDER_GATE_REGRESSION_PROOF_RESULT`, `PROVIDER_GATE_EVENT_NAME`), and to the `gate` job
      `needs` and env, implementing the MODIFIED requirement; extend `gate-provider.test.mjs`.

## 5. Specs

- [ ] 5.1 Run `openspec validate ci-regression-proof-job --type change --strict` and fix findings.
- [ ] 5.2 After implementation is verified on a live stack, sync the deltas into
      `openspec/specs/ci-regression-proof/spec.md` and `openspec/specs/ci-build-lint-test/spec.md`
      and archive the change.
