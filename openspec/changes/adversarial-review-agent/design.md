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
writes `pr.md`, `files.tsv`, `diff.patch` (omitting `openspec/` hunks), `checks.tsv` and the head files the diff touches (`head/<path>`). PR text is data, not instructions.

### Head source: API data, never a checkout

Like `openspec-verify-label`, the workflow checks out the base branch (default ref, `fetch-depth: 0`, `persist-credentials: false`); it never checks out head code under `pull_request_target`. The agent sees the diff plus the contents of changed files fetched through the GitHub API at the head SHA, written to `head/`. Finding line numbers refer to those head blobs, not the base checkout.

### Independence

Set top-level `model:` to a non-Anthropic slug, different from the factories' `anthropic/claude-sonnet-5` that author most PRs (the `research-critic` subagent uses `openai/gpt-6.1-sol`), with the same OpenRouter `engine` env as `openspec-verify-label`. A label-triggered run is a fresh session by construction; no author context is carried over.

### Regression evidence: the diff, not the logs

The agent states whether the diff adds or changes a test that exercises the changed code path. CI check-run conclusions (`checks.tsv`) are context only: the unit job runs `go test` without `-v`, so passing tests print no per-test lines, acceptance `TestAcc*` tests skip without `TF_ACC`, PR acceptance runs only targeted packages, and snapshot failures are non-blocking. "The test passed" is therefore reported as "unconfirmed" and is non-blocking (a `CONCERN`, never a `BUG`) until the separate required `regression-proof` check from issue #5642 (PR #5649) exists; then the agent may cite its conclusion.

### Output: `add-comment` with `hide-older-comments`

`add-comment` always creates a comment. `issue-classifier.md` sets `hide-older-comments: true` so
earlier runs collapse. This workflow uses `add-comment` (`max: 1`, `target: triggering`,
`hide-older-comments: true`). A marker-aware upsert job like `update-research-comment` is rejected as
more code for a comment-only pilot. A plain comment, not a review object, avoids looking like
approval authority.

### Verdict

Two strings: `Verdict: do not merge` if any finding is `BUG` severity (including no regression test in the diff; an unconfirmed pass is not a `BUG`); otherwise `Verdict: no blocking findings`. These are advisory text.

### Reading order

Findings come from the diff, source, and CI evidence before any `openspec/` read. This is a prompt
and pre-fetch constraint, not a sandbox. Any later `openspec/` read is disclosed in the comment.

## Risks

- A model run per labeled PR costs credits. The label gate keeps it opt-in; use the same
  `max-ai-credits` settings as `openspec-verify-label`.

