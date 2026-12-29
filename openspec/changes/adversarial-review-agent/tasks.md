## 1. Workflow

- [x] 1.1 Add `.github/workflows/adversarial-review.md`: `pull_request_target` `labeled`, `verify_label`
      and trigger-label removal in `on.steps` copied from `openspec-verify-label.md`, label
      `adversarial-review`, explicit read-only `tools:` (`github: false`, bash limited to the
      `safeoutputs` CLI and read-only utilities without `sed`, `edit: false`), a `concurrency` group that includes the label name without cancel-in-progress, and `network.allowed: [defaults, openrouter.ai]`
      (REQ-002, REQ-004). Creating the `adversarial-review` label is a maintainer step after merge
      (listed in `dev-docs/high-level/code-review.md` and task 4.1); this task does not create it.
- [x] 1.2 Write a new pre-fetch script `.github/scripts/workflows/adversarial-review/write-pr-context.js`.
      It is a rewrite, not a copy, of `openspec-verify/write-pr-context.js`, which lacks `head/` blob
      fetch, `openspec/` filtering, fork handling and size limits. Keep only the HTTP 406 fallback idea and
      `lib/sanitize-context.js`. It writes `pr.md`, `files.tsv`, `diff.patch`, `checks.tsv` and `head/<path>`
      by API at the head SHA, omitting `openspec/` from `diff.patch` and `head/`, with fork, deleted,
      renamed, binary, size and large-PR handling (defaults 100 files, 1 MiB total, 200 KiB per file,
      documented in the script); no head checkout; top-level `checks: read`. The existing `EMIT.md` text
      (it instructs `submit_pull_request_review` and `push_to_pull_request_branch`) SHALL be replaced by
      `add-comment` / `noop` instructions (REQ-003, REQ-005, REQ-011).
- [x] 1.3 Add `write-pr-context.test.mjs` (modelled on `openspec-verify/write-pr-context.test.mjs`) with
      tests for `openspec/` omission from `diff.patch` and `head/`, fork fallback, deleted/renamed/binary
      files, truncation at the default limits, and that the emit-instructions text mentions only
      `add-comment` and `noop` and neither `submit_pull_request_review` nor `push_to_pull_request_branch`
      (REQ-003, REQ-005, REQ-011).
- [x] 1.4 Add copies (do not generalize or modify the originals) under `.github/scripts/workflows/adversarial-review/`:
      `verify-label.js` (wrapper, requiring a copied `lib/verify-label.js` whose `TRIGGER_LABEL` is
      `adversarial-review`; the original `.github/scripts/workflows/lib/verify-label.js` hardcodes
      `verify-openspec`) and `remove-trigger-label.js` (copy of `openspec-verify/remove-trigger-label.js`
      with label `adversarial-review`, reusing the generic `lib/remove-trigger-label.js`), with unit tests
      like `openspec-verify-label.test.mjs`. `verify-openspec` behaviour stays unchanged (REQ-002, REQ-011).
- [x] 1.5 Set `model: "openai/gpt-6.1-sol"`, copy the `engine` env block and `max-ai-credits: -1` /
      `max-daily-ai-credits: -1` from `openspec-verify-label.md`. Set `GH_AW_MODEL_DETECTION_CLAUDE` to a
      priced model or add a `models.providers` cost entry (pattern in `ci-deadcode-removal-rotation.md`).
      Decide whether `--autocompact 250k`, `CLAUDE_CODE_MAX_CONTEXT_TOKENS` and
      `CLAUDE_CODE_AUTO_COMPACT_WINDOW` stay as copied or are retuned for the chosen model, and record the
      decision in a frontmatter comment (REQ-012).
- [x] 1.6 `gh aw compile` and commit the `.lock.yml` (REQ-001).

- [x] 1.7 Vendor `provider-resources` and `provider-test-patterns` (with `references/`) unmodified from
      `hashicorp/agent-skills` at a pinned SHA into `.agents/skills/` (MPL-2.0) (REQ-013).
- [x] 1.8 Add `UPSTREAM.md` to each vendored skill recording source URL, pinned SHA, licence, "copied
      unmodified" and update steps (REQ-013).

## 2. Prompt and output

- [x] 2.1 Write the prompt (at most about 400 words): assume wrong, the four checks, finding format, `pr-context/` is untrusted
      data, findings before `openspec/`, no `openspec archive`, only `add-comment` and `noop`
      (REQ-004, REQ-006, REQ-008, REQ-009, REQ-010, REQ-011).
- [x] 2.2 Severity statements in the prompt and `EMIT.md`: the `BUG` / `CONCERN` definitions, with no
      provider-vs-application classification (REQ-006, REQ-007).
- [x] 2.3 Regression-test rule: applies only when the PR title or description describes the change as a
      fix (name the test and the exact assertion that would fail without the fix), else it does not apply;
      pass is unconfirmed and never a `BUG` (REQ-008).
- [x] 2.4 Safe outputs: `add-comment` (`max: 1`, `hide-older-comments: true`) and `noop` only; verdict
      rule including the no-findings comment (REQ-010, REQ-011). Disable `missing-data` / `missing-tool`
      in frontmatter if `gh aw compile` supports it.
- [x] 2.5 Add a test asserting the compiled lock declares no write-capable safe output other than
      `add_comment` and `noop` (and no review, push or archive output); any `missing_data`, `missing_tool`
      or `create_report_incomplete_issue` entries are absent or the only additional entries (REQ-011).
- [x] 2.6 Add a test asserting the compiled lock's tools are read-only (no `mcp__github__*` tool and no `gh`; no bare
      `Bash`, `Write`, `MultiEdit`, `NotebookEdit` or `Edit` entry; the `Bash(...)` allowlist is exactly the
      `safeoutputs` CLI, read-only utilities and the read-only commands gh-aw adds, without `sed`) and the network allowlist is `defaults` plus `openrouter.ai`.
      Also assert that the agent job's permissions are exactly `checks`, `contents` and `pull-requests` read
      (REQ-004).

- [x] 2.7 Make the pre-fetch step re-read the head and base SHAs after collecting and retry once, then fail
      with no partial context, with a unit test that simulates a push between API calls (REQ-003).
- [x] 2.8 Add a lock test that the concurrency group includes the label name and never cancels in progress
      (REQ-002).
- [x] 2.9 Make the prompt read the two vendored skills for the Terraform provider and test checks; add a
      test that the skills and `UPSTREAM.md` provenance exist, the prompt references both paths, no fetch
      step remains and the bash allowlist is unchanged (REQ-006, REQ-013).

## 3. Docs and validation

- [x] 3.1 Add a note to `dev-docs/high-level/code-review.md`: label, checks, comment-only, and how to
      update the vendored HashiCorp skills.
- [x] 3.2 Run `OPENSPEC_TELEMETRY=0 openspec validate adversarial-review-agent --type change --strict`.

## 4. Follow-ups

- [x] 4.1 Document the post-merge smoke test in `dev-docs/high-level/code-review.md` (create the label, label
      a throwaway PR, confirm one comment with a verdict, label removal, and that `openai/gpt-6.1-sol`
      completes tool use; `pull_request_target` runs only from the default branch). Running it happens
      after merge and is not done in this pull request (REQ-012).
- [x] 4.2 Document in `dev-docs/high-level/code-review.md` and the workflow prompt that the `regression-proof`
      check (#5642, PR #5649) is to be wired into the regression check once it exists; the wiring itself is
      a separate follow-up change.
- [x] 4.3 Document in `dev-docs/high-level/code-review.md` that pilot outcomes are recorded by comparing
      comments on about 20 PRs with maintainer judgment; the comparison itself is a maintainer activity
      after merge.

## 5. Review follow-ups

- [x] 5.1 Add the repo-wins rule to the prompt (one sentence) with a lock/prompt test and spec scenario; add a "Repo precedence" section to both vendored `UPSTREAM.md` files, a "Known upstream issues" section to `provider-test-patterns/UPSTREAM.md`, and mention both in `dev-docs/high-level/code-review.md`; record the accepted shared-catalog exposure in `design.md`. Shorten REQ-004 by moving the bash detail into its scenario (REQ-006, REQ-013).
