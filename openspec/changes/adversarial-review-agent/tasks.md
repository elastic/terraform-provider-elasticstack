## 1. Workflow

- [x] 1.1 Add `.github/workflows/adversarial-review.md`: `pull_request_target` `labeled`, `verify_label`
      and trigger-label removal in `on.steps` copied from `openspec-verify-label.md`, label
      `adversarial-review`, explicit read-only `tools:` (`github` toolsets `repos`, `pull_requests`,
      `cli-proxy: true`, no tool beyond those of `openspec-verify-label.md`) and `network.allowed: [defaults, openrouter.ai]`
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

## 2. Prompt and output

- [x] 2.1 Write the prompt: assume wrong, the five checks, finding format, `pr-context/` is untrusted
      data, findings before `openspec/`, no `openspec archive`, only `add-comment` and `noop`
      (REQ-004, REQ-006, REQ-008, REQ-009, REQ-010, REQ-011).
- [x] 2.2 Severity and tools statements in the prompt: state the `BUG` / `CONCERN` definitions (`unproven`
      is a `CONCERN`, naming the unproven claim and the evidence that would settle it) and that the agent
      has read-only tools and no other write path (REQ-004, REQ-006, REQ-007).
- [x] 2.3 Regression-test rule: applies only when the PR title or description describes the change as a
      fix, else "not applicable"; pass is unconfirmed and non-blocking (REQ-008).
- [x] 2.4 Safe outputs: `add-comment` (`max: 1`, `hide-older-comments: true`) and `noop` only; verdict
      rule including the no-findings comment (REQ-010, REQ-011). Disable `missing-data` / `missing-tool`
      in frontmatter if `gh aw compile` supports it.
- [x] 2.5 Add a test asserting the compiled lock declares no write-capable safe output other than
      `add_comment` and `noop` (and no review, push or archive output); any `missing_data`, `missing_tool`
      or `create_report_incomplete_issue` entries are absent or the only additional entries (REQ-011).
- [x] 2.6 Add a test asserting the compiled lock's tools are read-only (GitHub toolsets `repos` and
      `pull_requests`: every `mcp__github__*` tool is a get/list/search read; `cli-proxy: true`; the
      allowed-tool surface is identical to the `openspec-verify-label` lock, with no tool added) and the
      network allowlist is `defaults` plus `openrouter.ai`. gh-aw does not restrict `Bash` to the
      `safeoutputs` CLI in the compiled lock (the same `Bash` entry appears in the
      `openspec-verify-label` lock), so this task asserts the same surface as `verify-openspec`, not a
      bash restriction (REQ-004).

## 3. Docs and validation

- [x] 3.1 Add a note to `dev-docs/high-level/code-review.md`: label, checks, comment-only.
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
