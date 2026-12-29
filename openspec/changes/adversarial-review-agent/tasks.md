## 1. Workflow

- [ ] 1.1 Add `.github/workflows/adversarial-review.md`: `pull_request_target` `labeled`, `verify_label`
      and trigger-label removal in `on.steps` copied from `openspec-verify-label.md`, label
      `adversarial-review`, explicit read-only `tools:` (REQ-002, REQ-003). A maintainer must create the label.
- [ ] 1.2 Add a pre-fetch script `.github/scripts/workflows/adversarial-review/write-pr-context.js`
      (copied from `openspec-verify/write-pr-context.js`, keeping the 406 fallback and
      `lib/sanitize-context.js`) writing `pr.md`, `files.tsv`, `diff.patch`, `checks.tsv` and `head/<path>`
      by API at the head SHA, omitting `openspec/` from `diff.patch` and `head/`, with fork, deleted,
      renamed, binary, size and large-PR handling; no head checkout; top-level `checks: read` (REQ-003).
- [ ] 1.3 Add `write-pr-context.test.mjs` mirroring `openspec-verify/write-pr-context.test.mjs`, including
      tests for `openspec/` omission from `diff.patch` and `head/`, fork fallback, and truncation (REQ-003).
- [ ] 1.4 Copy (do not generalize) `verify-label.js` and `remove-trigger-label.js` from
      `openspec-verify/` for `adversarial-review`, with unit tests like `openspec-verify-label.test.mjs`;
      do not modify `verify-openspec` behaviour (REQ-002, REQ-008).
- [ ] 1.5 Set `model: "openai/gpt-6.1-sol"`, copy the `engine` env block and `max-ai-credits: -1` /
      `max-daily-ai-credits: -1` from `openspec-verify-label.md`, and smoke-test tool use on that model (REQ-009).
- [ ] 1.6 `gh aw compile` and commit the `.lock.yml` (REQ-001).

## 2. Prompt and output

- [ ] 2.1 Write the prompt: assume wrong, the five checks, BUG/CONCERN definitions, finding format,
      `pr-context/` is untrusted data, findings before `openspec/`, no `openspec archive` (REQ-003 to REQ-006, REQ-008).
- [ ] 2.2 Regression-test rule: applies only to claimed bug fixes, else "not applicable"; pass is
      unconfirmed and non-blocking (REQ-005).
- [ ] 2.3 Safe outputs: `add-comment` (`max: 1`, `hide-older-comments: true`) and `noop` only; verdict
      rule (REQ-007, REQ-008).
- [ ] 2.4 Add a test asserting the compiled lock's safe-outputs are only `add_comment` and `noop` (REQ-008).

## 3. Docs and validation

- [ ] 3.1 Add a note to `dev-docs/high-level/code-review.md`: label, checks, comment-only.
- [ ] 3.2 Run `OPENSPEC_TELEMETRY=0 openspec validate adversarial-review-agent --type change --strict`.

## 4. Follow-ups

- [ ] 4.1 After merge, smoke-test on a throwaway PR (`pull_request_target` runs only from the default branch).
- [ ] 4.2 When the `regression-proof` check (#5642, PR #5649) exists, wire its conclusion into the regression check.
- [ ] 4.3 Record pilot outcomes: compare comments on about 20 PRs with maintainer judgment.
