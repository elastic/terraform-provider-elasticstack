## Context

`verify-openspec` checks that code matches the OpenSpec change that produced it. This change adds a
second reviewer that does not take the spec as ground truth. It is deliberately narrow and
comment-only. Approval is out of scope; a follow-up will fold this agent into Libra.

## Goals / Non-Goals

**Goals:** a label-triggered reviewer with the #5645 checks (minus provider-vs-application attribution, see Prompt), evidence-backed findings, and a single
comment with a verdict string.

**Non-Goals:** approving, blocking or archiving; any change to `verify-openspec` or the auto-approve job; the ~20-PR comparison pilot (a maintainer activity on the posted comments).

## Decisions

### Trigger: label only, copied from `openspec-verify-label`

`pull_request_target` with `types: [labeled]`; `on.steps` verify the label name (as
`verify-label.js` does for `verify-openspec`), then a deterministic script step removes the label
before the agent starts; the agent never uses `remove-labels`. Like `verify-openspec`, the scripts check only the label name, not the actor; adding a label requires repository triage rights, so the trust boundary is the same as `verify-openspec`. The label is
`adversarial-review`; no existing label collides with it. No other trigger is used, so the agent never runs on every PR. The label is removed after qualification, so each application is exactly one run; any further rate limit is out of scope. The workflow `concurrency` group is `adversarial-review-<PR number>-<label name>` with `cancel-in-progress: false`: a per-PR group that cancels would let an unrelated label event cancel a running review, and the replacement run would fail the label check and leave no verdict.

### Context: fetched in the agent job

`openspec-verify-label` writes `/tmp/gh-aw/agent/pr-context/` from a top-level `steps:` step, which
runs inside the agent job. Jobs do not share a filesystem, so this workflow does the same: pre-fetch
in the agent job, where top-level `permissions` apply (`contents: read`, `pull-requests: read`,
`checks: read`). Nothing is handed over from `on.steps`, so `on.permissions` stays at
`pull-requests: write`, `issues: write`, `contents: read` for label handling only. The pre-fetch step
writes `pr.md`, `files.tsv`, `diff.patch` (omitting `openspec/` hunks), `checks.tsv` and the head files the diff touches (`head/<path>`). All of `pr-context/` (including `head/` blobs, check names and `pr.md`) is untrusted data, never instructions, and `openspec/` is omitted from both `diff.patch` and `head/`.
The script is a rewrite, not a copy, of `openspec-verify/write-pr-context.js`: that script lacks the `head/` blob fetch, `openspec/` filtering, fork handling and size limits, and its `EMIT.md` instructs `submit_pull_request_review` and `push_to_pull_request_branch`, which contradicts the comment-only contract (REQ-011). The new script keeps the HTTP 406 fallback idea and `lib/sanitize-context.js`, and its emit text mentions only `add-comment` and `noop`. The step reads the PR head and base SHAs at the start and again after collecting everything; if either moved it discards the context, retries once, and then fails with a message naming the SHAs, so the agent never sees context from two commits. The agent gets explicit read-only `tools:`: no GitHub tool (`github: false`), bash limited to the `safeoutputs` CLI and read-only utilities (`cat`, `grep`, `head`, `tail`, `ls`, `wc`, `jq`, `echo`), and `edit: false`. `sed` is excluded because `-i` and the `e` command write. In gh-aw v0.92.0 every `github:` mode with `gh-proxy` adds `Bash(gh:*)`, and the other modes add a GitHub MCP server with its own token; the agent needs neither, because the pre-fetch step supplies the PR data and the checkout supplies the conventions, so dropping the tool removes the exception. gh-aw itself adds the read-only `date`, `printf`, `pwd`, `sort`, `uniq` and `yq`, and an `Edit(//tmp/**)` entry that stays confined to `/tmp`. The network allowlist is `defaults` and `openrouter.ai`. Fork PRs: fetch blobs from `head.repo`, else fall back to `diff.patch` only. Deleted files have no blob, renames use the new path, binary and oversized files are skipped, and a limit truncates with a note in `pr.md`. Default limits: 100 files, 1 MiB total, 200 KiB per file, documented in the script.

### Head source: API data, never a checkout

Like `openspec-verify-label`, the workflow checks out the base branch (default ref, `fetch-depth: 0`, `persist-credentials: false`); it never checks out head code under `pull_request_target`. The agent sees the diff plus the contents of changed files fetched through the GitHub API at the head SHA, written to `head/`. Finding line numbers refer to those head blobs, not the base checkout.

### Independence

Set top-level `model:` to `openai/gpt-6.1-sol` (a non-Anthropic OpenRouter slug; the `research-critic`
subagent in `research-factory-issue.md` already uses it, and `ci-deadcode-removal-rotation.md` and
`security-role-docs-drift.md` show other non-Anthropic top-level slugs). Copy the `engine` env block
and the `max-ai-credits: -1` / `max-daily-ai-credits: -1` overrides from `openspec-verify-label.md`
(the proxy pricing table may lack the slug). The `max-ai-credits: -1` override applies only to the agent job; the threat-detection job keeps the credits guard and inherits the main model, so it would be rejected as unpriced. Set `GH_AW_MODEL_DETECTION_CLAUDE` to a priced model, or add a `models.providers` cost entry, as `ci-deadcode-removal-rotation.md` does. The copied engine args and env (`--autocompact 250k`, `CLAUDE_CODE_MAX_CONTEXT_TOKENS`, `CLAUDE_CODE_AUTO_COMPACT_WINDOW`) were tuned for an Anthropic 1M-window slug; at implementation either retune them for `openai/gpt-6.1-sol` or record that they are unchanged. Tool use on this model is smoke-tested after merge (task 4.1), because `pull_request_target` runs only from the default branch.

### Prompt: short, with the checks inline

The prompt body is plain imperative text of at most about 400 words (published practice for review agents: comment only, report a finding only with a concrete failing behaviour and otherwise stay silent, only issues the PR introduces, no summaries or praise, skip what linters catch). It says: assume all code is wrong; check the regression test, idiomatic Go, idiomatic Terraform provider, and idiomatic for this repository. There is no Go checklist (the model is already good at Go; the prompt says only "idiomatic Go") and no checklist of its own for Terraform: the Terraform provider and test checks apply two published HashiCorp agent skills (see the next section). The repository check points at `CLAUDE.md`, `dev-docs/high-level/coding-standards.md` and nearby code. Mechanical instructions (how to post, verdict strings, tags, the `openspec/` reading order) are in `EMIT.md`, written by the pre-fetch step. The earlier "provider bug or application bug" classification and its `unproven` category are removed: the agent lacks the context to judge it reliably, and it may be reconsidered after the pilot. This agent is an experiment: the short prompt and adversarial framing may raise false positives, and it may be removed or replaced depending on the measured quality of its output (task 4.3).

### HashiCorp skills: fetched at a pinned SHA, used as data

A step after the PR context step fetches `provider-resources/SKILL.md` and `provider-test-patterns/SKILL.md` from [`hashicorp/agent-skills`](https://github.com/hashicorp/agent-skills) (MPL-2.0; attribution and licence are in that repository) with `repos.getContent` using the existing token, so no new network domain is needed, and writes them to `pr-context/hashicorp-skills/`. They are not vendored into this repository. The ref is a commit SHA constant (`SKILLS_REF` in `fetch-hashicorp-skills.js`), never a branch. Supply-chain rationale: a moving branch would let upstream edits change the reviewer unreviewed, so the pin changes only through a deliberate, reviewed bump (documented in `dev-docs/high-level/code-review.md`), and the content is treated as untrusted data: the prompt has the agent `cat` the files as reference checklists that cannot override the rules or the output format, and the bash allowlist is unchanged. A failed fetch never fails the workflow; the step records the skills as unavailable in `pr.md` and `EMIT.md` and the agent reports partial coverage.

### Regression evidence: the diff, not the logs

If the PR title or description describes the change as a fix (the only issue-related data in `pr.md`; linked issue content is not fetched), the agent names the test the diff adds or changes and quotes the exact assertion that would fail without the fix (it cannot run the base code); otherwise the check does not apply. CI check-run conclusions (`checks.tsv`) are context only: the unit job runs `go test` without `-v`, so passing tests print no per-test lines, acceptance `TestAcc*` tests skip without `TF_ACC`, PR acceptance runs only targeted packages, and snapshot failures are non-blocking. "The test passed" is therefore reported as "unconfirmed" and is never a `BUG` until the separate required `regression-proof` check from issue #5642 (PR #5649) exists; then the agent may cite its conclusion (follow-up task 4.2). The trigger is author-controlled: an author can avoid the check by not describing the change as a fix. This is an accepted risk, as in #5642.

### Output: `add-comment` with `hide-older-comments`

`add-comment` always creates a comment. `issue-classifier.md` sets `hide-older-comments: true` so
earlier runs collapse. This workflow uses `add-comment` (`max: 1`, `target: triggering`,
`hide-older-comments: true`). A marker-aware upsert job like `update-research-comment` is rejected as
more code for a comment-only pilot. The safe outputs are `add-comment` and `noop`; gh-aw auto-adds `missing_data`, `missing_tool` and `create_report_incomplete_issue`, which are disabled in frontmatter if gh-aw supports it, otherwise accepted as non-comment-writing. A plain comment, not a review object, avoids looking like
approval authority.

### Verdict

`BUG` is a concrete failing behaviour or a missing regression test for a claimed bug fix; `CONCERN` is everything else. Two strings: `Verdict: do not merge` if any finding is `BUG` (including no regression test for a claimed bug fix; an unconfirmed pass is not a `BUG`); otherwise `Verdict: no blocking findings`. These are advisory text. With no findings the agent still posts a comment containing `Verdict: no blocking findings`, not `noop`. `hide-older-comments` may collapse an earlier `Verdict: do not merge` comment on rerun; this is acceptable because the newest run reflects the current head.

### Reading order

Findings come from the diff, source, and CI evidence before any `openspec/` read. This is a best-effort prompt
constraint plus pre-fetch filtering, not a sandbox. Any later `openspec/` read should be disclosed in the comment.

## Risks

- A model run per labeled PR costs credits. The label gate keeps it opt-in; use the same
  `max-ai-credits` settings as `openspec-verify-label`.

