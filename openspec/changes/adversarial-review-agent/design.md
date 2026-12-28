## Context

`verify-openspec` checks that code matches the OpenSpec change that produced it. This change adds a
second reviewer that does not take the spec as ground truth. It is deliberately narrow and
comment-only. Approval is out of scope; a follow-up will fold this agent into Libra.

## Goals / Non-Goals

**Goals:** a label-triggered reviewer with the #5645 checklist, evidence-backed findings, and a single
comment with a verdict string.

**Non-Goals:** approving, blocking or archiving; any change to `verify-openspec` or the auto-approve
job; model selection; the ~20-PR comparison pilot (a maintainer activity on the posted comments).

## Decisions

### Trigger: label only, copied from `openspec-verify-label`

`pull_request_target` with `types: [labeled]`; `on.steps` verify the label name (as
`verify-label.js` does for `verify-openspec`), then a deterministic script step removes the label
before the agent starts; the agent never uses `remove-labels`. Adding a label already requires
repository triage rights, which is the same trust boundary `verify-openspec` relies on. The label is
`adversarial-review`; no existing label collides with it. No other trigger is used, so the agent never
runs on every PR.

### Context: fetched in the agent job

`openspec-verify-label` writes `/tmp/gh-aw/agent/pr-context/` from a top-level `steps:` step, which
runs inside the agent job. Jobs do not share a filesystem, so this workflow does the same: pre-fetch
in the agent job, where top-level `permissions` apply (`contents: read`, `pull-requests: read`,
`checks: read`, `actions: read`). Nothing is handed over from `on.steps`, so `on.permissions` stays at
`pull-requests: write`, `issues: write`, `contents: read` for label handling only. The pre-fetch step
writes `pr.md`, `files.tsv`, `diff.patch` (omitting `openspec/` hunks), `checks.tsv` and
`test-results.txt`. PR text is data, not instructions.

### Regression evidence: the test, not the job

A green job is not proof. `provider.yml` marks snapshot acceptance failures non-blocking
(`continue-on-error`) and some jobs are successful no-ops. So `checks.tsv` conclusions are context only.
`test-results.txt` holds the `--- PASS`/`--- FAIL` lines for the head commit's test jobs, taken from the
job logs. The regression test counts as passed only if its name appears as PASS there. Otherwise it is
"unconfirmed", which is a blocking finding. If the regression-proof job from issue #5642 exists, the
agent also reads its result, but nothing depends on it existing.

### Output: `add-comment` with `hide-older-comments`

`add-comment` always creates a comment. `issue-classifier.md` sets `hide-older-comments: true` so
earlier runs collapse. This workflow uses `add-comment` (`max: 1`, `target: triggering`,
`hide-older-comments: true`). A marker-aware upsert job like `update-research-comment` is rejected as
more code for a comment-only pilot. A plain comment, not a review object, avoids looking like
approval authority.

### Verdict

Two strings: `Verdict: do not merge` if any finding is `BUG` severity (including a missing or
unconfirmed regression test); otherwise `Verdict: no blocking findings`. These are advisory text.

### Reading order

Findings come from the diff, source, and CI evidence before any `openspec/` read. This is a prompt
and pre-fetch constraint, not a sandbox. Any later `openspec/` read is disclosed in the comment.

## Risks

- A model run per labeled PR costs credits. The label gate keeps it opt-in; use the same
  `max-ai-credits` settings as `openspec-verify-label`.
- Log parsing for test names is best-effort; missing evidence reads as "unconfirmed", never as a pass.
