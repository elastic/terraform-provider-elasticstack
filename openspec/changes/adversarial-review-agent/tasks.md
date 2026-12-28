## 1. Workflow

- [ ] 1.1 Add `.github/workflows/adversarial-review.md`: `pull_request_target` `labeled`, `verify_label`
      and trigger-label removal in `on.steps` copied from `openspec-verify-label.md`, label
      `adversarial-review` (REQ-002). Create the label.
- [ ] 1.2 Add the agent-job pre-fetch step writing `pr.md`, `files.tsv`, `diff.patch` (no `openspec/`
      hunks), `checks.tsv`, `test-results.txt`; top-level permissions include `checks: read` and
      `actions: read` (REQ-003, REQ-005).
- [ ] 1.3 `gh aw compile` and commit the `.lock.yml` (REQ-001).

## 2. Prompt and output

- [ ] 2.1 Write the prompt: assume wrong, the five checks, finding format, findings before `openspec/`
      (REQ-004, REQ-006).
- [ ] 2.2 Regression-test rule: PASS line for the named test required (REQ-005).
- [ ] 2.3 Safe outputs: `add-comment` (`max: 1`, `hide-older-comments: true`) and `noop` only; verdict
      rule (REQ-007, REQ-008).

## 3. Docs and validation

- [ ] 3.1 Add a note to `dev-docs/high-level/code-review.md`: label, checks, comment-only.
- [ ] 3.2 Run `OPENSPEC_TELEMETRY=0 openspec validate adversarial-review-agent --type change`.
