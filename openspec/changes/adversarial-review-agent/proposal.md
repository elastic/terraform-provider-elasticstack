# Proposal

## Why

`verify-openspec` and the other reviewers (Libra, Copilot) mostly check code against the OpenSpec
change that produced it. When one agent wrote both code and spec, the two can agree and both be wrong.
Issue #5645 asks for a bare-bones reviewer that assumes the code is wrong and does not start from the spec.

## What Changes

- Add a label-triggered GitHub Agentic Workflow, `adversarial-review`, independent of `verify-openspec`.
  It runs only when a maintainer adds the `adversarial-review` label, using the same trigger,
  label-verification and label-removal pattern as `openspec-verify-label`. It does not run on
  `pull_request` `opened` or `synchronize`.
- The agent assumes the code is wrong and checks: a regression test when the PR describes itself as a fix (the exact assertion that would fail without the fix; a pass is reported as unconfirmed until #5642 / PR #5649 lands),
  idiomatic Go, idiomatic Terraform provider, and idiomatic for this repository (citing the rule or file). It reports a finding only with a concrete failing behaviour, and otherwise stays silent. Anything a linter catches is skipped. The prompt is deliberately short (about 150 words); this is an experiment that may be removed or replaced depending on the measured quality of its output (task 4.3 pilot).
- The agent is prompted to write its findings before it reads anything under `openspec/`, which is also omitted from the pre-fetched context (best effort, not a sandbox). It runs on a non-Anthropic model with read-only tools and treats all PR content as untrusted data.
- It posts one comment with its findings and a verdict string.

**Approval is out of scope.** The agent cannot approve: it is comment-only, submits no approving or
blocking review, and does not archive or push. `verify-openspec` and the existing auto-approve job are
not modified. A follow-up will fold this agent into Libra.

## Capabilities

### New Capabilities

- `ci-aw-adversarial-review`: label-triggered, comment-only adversarial PR review.

### Modified Capabilities

None. `ci-aw-openspec-verification` is unchanged.

## Impact

- New `.github/workflows/adversarial-review.md` and compiled `.lock.yml`, plus a new `adversarial-review`
  label created by a maintainer.
- Pre-fetch of PR diff and CI evidence follows the `openspec-verify-label` agent-job step pattern.
- Short note in `dev-docs/high-level/code-review.md`.
- This pull request changes only `openspec/changes/adversarial-review-agent/`.
