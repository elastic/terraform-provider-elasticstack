## 1. Workflow

- [x] 1.1 Add `.github/workflows/adversarial-review.md`: `pull_request_target` `labeled`, `verify_label`
      and trigger-label removal in `on.steps` (gating `remove_trigger_label` on both
      `steps.verify_label.outputs.label_verified == 'true'` and
      `steps.check_membership.outputs.is_team_member == 'true'`), label `adversarial-review`,
      explicit read-only `tools:` (`github: false`, bash limited to the `safeoutputs` CLI and
      read-only utilities without `sed`, `edit: false`), a `concurrency` group that includes the
      label name without cancel-in-progress, and `network.allowed: [defaults, openrouter.ai]`
      (REQ-002, REQ-004). Creating the `adversarial-review` label is a maintainer step after merge
      (listed in `dev-docs/high-level/code-review.md` and task 4.1); this task does not create it.
- [x] 1.2 Write a new pre-fetch script `.github/scripts/workflows/adversarial-review/write-pr-context.js`.
      It writes `pr.md`, `files.tsv`, `diff.patch`, `checks.tsv`, and `head/<path>` by API at the
      head SHA into `/tmp/gh-aw/agent/pr-context/`, omitting `openspec/` from `diff.patch` and
      `head/`, with fork, deleted, renamed, binary, size, and large-PR handling (defaults 100 files,
      1 MiB total, 200 KiB per file, documented in the script); no head checkout; top-level
      `checks: read`. Write trusted posting instructions to `/tmp/gh-aw/agent/EMIT.md` outside
      `pr-context/` using an `Edit`-based recipe for `/tmp/gh-aw/agent/comment.md` (no `cat <<'BODY'`
      heredoc, no `sed`), `Reviewed commit:` metadata, and only `add_comment` / `noop` instructions
      (REQ-003, REQ-005, REQ-011).
- [x] 1.3 Add `write-pr-context.test.mjs` with tests for `openspec/` omission from `diff.patch` and
      `head/`, fork fallback, deleted/renamed/binary files, truncation at default limits, separated
      `EMIT.md` outside `pr-context/`, and emit-instructions contract (REQ-003, REQ-005, REQ-011).
- [x] 1.4 Add copies (do not generalize or modify the originals) under
      `.github/scripts/workflows/adversarial-review/`: `verify-label.js` (with copied
      `lib/verify-label.js` whose `TRIGGER_LABEL` is `adversarial-review`) and
      `remove-trigger-label.js`, with unit tests. `verify-openspec` behaviour stays unchanged
      (REQ-002, REQ-011).
- [x] 1.5 Set `model: "openai/gpt-6.1-sol"`, copy the `engine` env block and `max-ai-credits: -1` /
      `max-daily-ai-credits: -1` from `openspec-verify-label.md`. Set `GH_AW_MODEL_DETECTION_CLAUDE`
      to a priced model with a `models.providers` cost entry (pattern in
      `ci-deadcode-removal-rotation.md`). Record the engine args/env decision in a frontmatter
      comment (REQ-012).
- [x] 1.6 `gh aw compile adversarial-review` and commit the `.lock.yml` (REQ-001).
- [x] 1.7 Remove the vendored HashiCorp skills (`provider-resources`, `provider-test-patterns`) and
      consolidate provider and testing invariants into `dev-docs/high-level/coding-standards.md`
      (alongside `dev-docs/high-level/testing.md`) as the single source of truth (REQ-013).

## 2. Prompt and output

- [x] 2.1 Write the Terraform Provider specialist prompt referencing `/tmp/gh-aw/agent/EMIT.md`,
      explaining base checkout vs `head/`, covering the 4 specialist failure-mode areas, reading
      `dev-docs/high-level/coding-standards.md` (and `testing.md`), requiring self-refutation,
      skipping pre-existing/CI/`//nolint`/`.golangci.yaml`/noise, and ending the authored body with
      the verdict string (REQ-004, REQ-006, REQ-008, REQ-009, REQ-010, REQ-011).
- [x] 2.2 Align `BUG` and `CONCERN` (max 3) severity definitions in both the prompt and `EMIT.md`,
      with no provider-vs-application classification and no redundant fix-PR regression-test check
      (REQ-006, REQ-007, REQ-008).
- [x] 2.3 Safe outputs: `add-comment` (`max: 1`, `hide-older-comments: true`) and `noop` only, with
      auto-added outputs (`missing-data`, `missing-tool`, `report-incomplete`) disabled; verdict
      rule including the zero-findings comment (REQ-010, REQ-011).
- [x] 2.4 Add lock contract tests in `.github/scripts/workflows/lib/adversarial-review.test.mjs`
      asserting trigger, `check_membership` gate, concurrency, read-only tools/permissions/network,
      safe-outputs allowlist, `verify-openspec` untouched, model/detection pricing, canonical
      standards docs (and absence of static provider skills), specialist prompt contract, and
      `EMIT.md` `Edit`-based recipe (REQ-002..REQ-013).
- [x] 2.5 Make the pre-fetch step re-read the head and base SHAs after collecting and retry once,
      then fail with no partial context, with a unit test simulating a push between API calls
      (REQ-003).

## 3. Docs and validation

- [x] 3.1 Update `dev-docs/high-level/code-review.md` with the Terraform Provider specialist focus,
      canonical standards docs, comment-only pilot toward Libra, and removal of the vendored
      HashiCorp skill update section.
- [x] 3.2 Run `make check-openspec` / `OPENSPEC_TELEMETRY=0 openspec validate adversarial-review-agent --type change --strict`.

## 4. Follow-ups

- [x] 4.1 Document the post-merge smoke test in `dev-docs/high-level/code-review.md` (create the
      label, label a throwaway PR, confirm one comment with a verdict, label removal, and that
      `openai/gpt-6.1-sol` completes tool use; `pull_request_target` runs only from the default
      branch). Running it happens after merge (REQ-012).
- [x] 4.2 Document in `dev-docs/high-level/code-review.md` that pilot outcomes are recorded by
      comparing comments on about 20 PRs with maintainer judgment before graduating the specialist
      prompt into Libra; the comparison itself is a maintainer activity after merge.
