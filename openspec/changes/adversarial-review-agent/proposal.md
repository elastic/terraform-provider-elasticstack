# Proposal

## Why

`verify-openspec` and other spec-driven reviewers check code against the OpenSpec change that
produced it. When one agent writes both code and spec, the two can agree and both be wrong. Issue
#5645 asks for an independent reviewer that audits changed code directly rather than starting from
the spec.

## What Changes

- Add a label-triggered GitHub Agentic Workflow, `adversarial-review`, independent of
  `verify-openspec`. It runs only when an authorized maintainer adds the `adversarial-review` label,
  using `pull_request_target` `[labeled]` with deterministic `verify_label` and
  `remove_trigger_label` steps (gating label removal on both `label_verified` and
  `check_membership.is_team_member`). It does not run on `pull_request` `opened` or `synchronize`.
- Run a focused, empirically grounded **Terraform Provider specialist** prompt auditing four failure
  modes: (1) plan/state drift and lifecycle, (2) schema modeling and immutability, (3) Stack
  version, Serverless, and write safety, and (4) provider test fidelity beyond `regression-proof`
  CI. The agent reads the canonical repo docs (`dev-docs/high-level/coding-standards.md` and, when
  tests change, `dev-docs/high-level/testing.md`—the same single source of truth referenced by
  `AGENTS.md`), compares with the closest existing resource, and self-refutes candidate findings
  before posting. Pre-existing issues, CI status, waived rules (`//nolint`), `.golangci.yaml`
  checks, summaries, praise, and "please verify" comments are skipped.
- Pre-fetch PR context into `/tmp/gh-aw/agent/pr-context/` (omitting `openspec/` from `diff.patch`
  and `head/`) and write trusted posting instructions to `/tmp/gh-aw/agent/EMIT.md` outside
  `pr-context/`, using an `Edit`-based recipe for `/tmp/gh-aw/agent/comment.md` (no `cat` heredoc,
  no `sed`). The agent runs on a non-Anthropic model (`openai/gpt-6.1-sol`) with read-only tools and
  treats all of `pr-context/` as untrusted data.
- Post one comment with `BUG` and `CONCERN` (at most 3) findings and an authored-body verdict string
  (`Verdict: do not merge` or `Verdict: no blocking findings`).

**Approval is out of scope.** This workflow is a comment-only pilot before graduating the specialist
prompt into Libra: it submits no approving or blocking review, and does not archive or push.
`verify-openspec` and the existing auto-approve job are not modified.

## Capabilities

### New Capabilities

- `ci-aw-adversarial-review`: label-triggered, comment-only Terraform Provider specialist PR review.

### Modified Capabilities

None. `ci-aw-openspec-verification` is unchanged.

## Impact

- New `.github/workflows/adversarial-review.md` and compiled `.lock.yml`, plus a new
  `adversarial-review` label created by a maintainer.
- Pre-fetch and label scripts under `.github/scripts/workflows/adversarial-review/` and contract
  tests under `.github/scripts/workflows/lib/adversarial-review.test.mjs`.
- Updated canonical provider standards in `dev-docs/high-level/coding-standards.md` (with no
  vendored HashiCorp skills or duplicate static skills under `.agents/skills/`).
- Documentation in `dev-docs/high-level/code-review.md`.
