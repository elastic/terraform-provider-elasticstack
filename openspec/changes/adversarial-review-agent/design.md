## Context

`verify-openspec` checks that code matches the OpenSpec change that produced it. This change adds a
second reviewer that does not take the spec as ground truth. It is deliberately narrow and
comment-only. Approval is out of scope; a follow-up will fold this agent into Libra.

## Goals / Non-Goals

**Goals:** a label-triggered reviewer with the #5645 checklist, evidence-backed findings, and a single
comment with a verdict string.

**Non-Goals:** approving, blocking or archiving; any change to `verify-openspec` or the auto-approve job; the ~20-PR comparison pilot (a maintainer activity on the posted comments).

## Decisions

### Trigger: label only, copied from `openspec-verify-label`

`pull_request_target` with `types: [labeled]`; `on.steps` verify the label name (as
`verify-label.js` does for `verify-openspec`), then a deterministic script step removes the label
before the agent starts; the agent never uses `remove-labels`. Like `verify-openspec`, the scripts check only the label name, not the actor; adding a label requires repository triage rights, so the trust boundary is the same as `verify-openspec`. The label is
`adversarial-review`; no existing label collides with it. No other trigger is used, so the agent never runs on every PR. The label is removed after qualification, so each application is exactly one run; any further rate limit is out of scope.

### Context: fetched in the agent job

`openspec-verify-label` writes `/tmp/gh-aw/agent/pr-context/` from a top-level `steps:` step, which
runs inside the agent job. Jobs do not share a filesystem, so this workflow does the same: pre-fetch
in the agent job, where top-level `permissions` apply (`contents: read`, `pull-requests: read`,
`checks: read`). Nothing is handed over from `on.steps`, so `on.permissions` stays at
`pull-requests: write`, `issues: write`, `contents: read` for label handling only. The pre-fetch step
writes `pr.md`, `files.tsv`, `diff.patch` (omitting `openspec/` hunks), `checks.tsv` and the head files the diff touches (`head/<path>`). All of `pr-context/` (including `head/` blobs, check names and `pr.md`) is untrusted data, never instructions, and `openspec/` is omitted from both `diff.patch` and `head/`.
The step copies `openspec-verify/write-pr-context.js` (HTTP 406 fallback) and uses `lib/sanitize-context.js`. The agent gets explicit read-only `tools:` (read-only GitHub toolsets, no write-capable bash). Fork PRs: fetch blobs from `head.repo`, else fall back to `diff.patch` only. Deleted files have no blob, renames use the new path, binary and oversized files are skipped, and a file-count or size limit truncates with a note in `pr.md`.

### Head source: API data, never a checkout

Like `openspec-verify-label`, the workflow checks out the base branch (default ref, `fetch-depth: 0`, `persist-credentials: false`); it never checks out head code under `pull_request_target`. The agent sees the diff plus the contents of changed files fetched through the GitHub API at the head SHA, written to `head/`. Finding line numbers refer to those head blobs, not the base checkout.

### Independence

Set top-level `model:` to `openai/gpt-6.1-sol` (a non-Anthropic OpenRouter slug; the `research-critic`
subagent in `research-factory-issue.md` already uses it, and `ci-deadcode-removal-rotation.md` and
`security-role-docs-drift.md` show other non-Anthropic top-level slugs). Copy the `engine` env block
and the `max-ai-credits: -1` / `max-daily-ai-credits: -1` overrides from `openspec-verify-label.md`
(the proxy pricing table may lack the slug). Smoke-test tool use on this model before relying on it.

### Regression evidence: the diff, not the logs

If the PR claims a bug fix (title, description or linked issue), the agent states whether the diff adds or changes a test that exercises the changed code path (test name refers to, or body calls, the changed function or resource); otherwise the check is "not applicable". CI check-run conclusions (`checks.tsv`) are context only: the unit job runs `go test` without `-v`, so passing tests print no per-test lines, acceptance `TestAcc*` tests skip without `TF_ACC`, PR acceptance runs only targeted packages, and snapshot failures are non-blocking. "The test passed" is therefore reported as "unconfirmed" and is non-blocking (a `CONCERN`, never a `BUG`) until the separate required `regression-proof` check from issue #5642 (PR #5649) exists; then the agent may cite its conclusion (follow-up task 4.2).

### Output: `add-comment` with `hide-older-comments`

`add-comment` always creates a comment. `issue-classifier.md` sets `hide-older-comments: true` so
earlier runs collapse. This workflow uses `add-comment` (`max: 1`, `target: triggering`,
`hide-older-comments: true`). A marker-aware upsert job like `update-research-comment` is rejected as
more code for a comment-only pilot. A plain comment, not a review object, avoids looking like
approval authority.

### Verdict

`BUG` is a concrete failing behaviour or a missing regression test for a claimed bug fix; `CONCERN` is everything else, including `unproven`. Two strings: `Verdict: do not merge` if any finding is `BUG` (including no regression test for a claimed bug fix; an unconfirmed pass is not a `BUG`); otherwise `Verdict: no blocking findings`. These are advisory text.

### Reading order

Findings come from the diff, source, and CI evidence before any `openspec/` read. This is a best-effort prompt
constraint plus pre-fetch filtering, not a sandbox. Any later `openspec/` read should be disclosed in the comment.

## Risks

- A model run per labeled PR costs credits. The label gate keeps it opt-in; use the same
  `max-ai-credits` settings as `openspec-verify-label`.

