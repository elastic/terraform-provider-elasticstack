## 1. Workflow

- [ ] 1.1 Add `.github/workflows/adversarial-review.md`: `pull_request_target` `labeled`, `verify_label`
      and trigger-label removal in `on.steps` copied from `openspec-verify-label.md`, label
      `adversarial-review` (REQ-002). A maintainer must create the `adversarial-review` label.
- [ ] 1.2 Add the agent-job pre-fetch step writing `pr.md`, `files.tsv`, `diff.patch` (no `openspec/`
      hunks), `checks.tsv`, and head file contents fetched by API at the head SHA into `head/`; no head checkout; top-level permissions include `checks: read` (REQ-003, REQ-005).
- [ ] 1.4 Generalize (or copy) `verify-label.js`, `lib/verify-label.js` and `remove-trigger-label.js` for `adversarial-review`, keeping `verify-openspec` behaviour, with unit tests like `openspec-verify-label.test.mjs` (REQ-002).
- [ ] 1.5 Set top-level `model:` to a non-Anthropic slug (REQ-009).
- [ ] 1.6 `gh aw compile` and commit the `.lock.yml` (REQ-001).

## 2. Prompt and output

- [ ] 2.1 Write the prompt: assume wrong, the five checks, finding format, findings before `openspec/`
      (REQ-004, REQ-006).
- [ ] 2.2 Regression-test rule: test in the diff; pass is unconfirmed and non-blocking (REQ-005).
- [ ] 2.3 Safe outputs: `add-comment` (`max: 1`, `hide-older-comments: true`) and `noop` only; verdict
      rule (REQ-007, REQ-008).

## 3. Docs and validation

- [ ] 3.1 Add a note to `dev-docs/high-level/code-review.md`: label, checks, comment-only.
- [ ] 3.2 Run `OPENSPEC_TELEMETRY=0 openspec validate adversarial-review-agent --type change`.
