## Context

`verify-openspec` checks that code matches the OpenSpec change that produced it. This change adds a
second reviewer that audits pull requests specifically for Terraform Plugin Framework and Elastic
provider failure modes without taking the OpenSpec change as ground truth. It runs as a
comment-only GitHub Actions (`gh-aw`) pilot before graduating the specialist prompt into Libra.

## Goals / Non-Goals

**Goals:** a label-triggered, read-only Terraform Provider specialist reviewer with empirically
grounded checks, self-refutation, canonical repository standards docs (`coding-standards.md` and
`testing.md`), separated trusted emit instructions, and a single comment ending in a verdict
string.

**Non-Goals:** approving, blocking, or archiving; any change to `verify-openspec` or the
auto-approve job; duplicating the `regression-proof` CI check; the ~20-PR comparison pilot (a
maintainer activity on the posted comments).

## Decisions

### Trigger: label only, copied from `openspec-verify-label`

`pull_request_target` with `types: [labeled]`; `on.steps` verify the label name (as
`verify-label.js` does for `verify-openspec`), then a deterministic script step removes the label
before the agent starts; the agent never uses `remove-labels`. `remove_trigger_label` is gated on
both `steps.verify_label.outputs.label_verified == 'true'` and
`steps.check_membership.outputs.is_team_member == 'true'` (which gh-aw injects earlier in
`pre_activation`), so an unauthorized actor cannot strip the label without activating the run. The
label is `adversarial-review`; no existing label collides with it. No other trigger is used, so the
agent never runs on every PR. The workflow `concurrency` group is
`adversarial-review-<PR number>-<label name>` with `cancel-in-progress: false`: a per-PR group that
cancels would let an unrelated label event cancel a running review, and the replacement run would
fail the label check and leave no verdict.

### Context and trusted `EMIT.md` separation

`openspec-verify-label` writes `/tmp/gh-aw/agent/pr-context/` from a top-level `steps:` step, which
runs inside the agent job. Jobs do not share a filesystem, so this workflow does the same: pre-fetch
in the agent job, where top-level `permissions` apply (`contents: read`, `pull-requests: read`,
`checks: read`). Nothing is handed over from `on.steps`, so `on.permissions` stays at
`pull-requests: write`, `issues: write`, `contents: read` for label handling only.

The pre-fetch step writes untrusted PR data (`pr.md`, `files.tsv`, `diff.patch` omitting `openspec/`
hunks, `checks.tsv`, and `head/<path>`) under `/tmp/gh-aw/agent/pr-context/`, and writes the trusted
posting instructions to `/tmp/gh-aw/agent/EMIT.md` **outside** `pr-context/` so trusted instructions
are not mixed into the untrusted PR data directory. All of `pr-context/` (including `head/` blobs,
check names, and `pr.md`) is untrusted data, never instructions, and `openspec/` is omitted from
both `diff.patch` and `head/`.

The script is a rewrite, not a copy, of `openspec-verify/write-pr-context.js`: that script lacks
`head/` blob fetch, `openspec/` filtering, fork handling, and size limits, and its `EMIT.md`
instructs `submit_pull_request_review` and `push_to_pull_request_branch`, which contradicts the
comment-only contract (REQ-011). The new script keeps the HTTP 406 fallback idea and
`lib/sanitize-context.js`, and its emit text mentions only `add_comment` and `noop`. To post,
`EMIT.md` instructs writing `/tmp/gh-aw/agent/comment.md` with the `Edit` tool (allowed under
`/tmp/**` by gh-aw's `Edit(//tmp/**)`) rather than a `cat <<'BODY'` heredoc or `sed`, then piping
through `jq -Rs '{body: .}' /tmp/gh-aw/agent/comment.md | safeoutputs add_comment .` and recording
`Reviewed commit: <sha>` in the comment.

The step reads the PR head and base SHAs at the start and again after collecting everything; if
either moved it discards the context, retries once, and then fails with a message naming the SHAs,
so the agent never sees context from two commits.

The agent gets explicit read-only `tools:`: no GitHub tool (`github: false`), bash limited to the
`safeoutputs` CLI and read-only utilities (`cat`, `grep`, `head`, `tail`, `ls`, `wc`, `jq`,
`echo`), and `edit: false`. `sed` is excluded because `-i` and the `e` command write. Every
`github:` mode with `gh-proxy` adds `Bash(gh:*)`, and the other modes add a GitHub MCP server with
its own token; the agent needs neither, because the pre-fetch step supplies the PR data and the
checkout supplies the conventions. gh-aw itself adds the read-only `date`, `printf`, `pwd`, `sort`,
`uniq`, and `yq`, and an `Edit(//tmp/**)` entry confined to `/tmp` (which the `EMIT.md` recipe uses
for `/tmp/gh-aw/agent/comment.md`). The network allowlist is `defaults` and `openrouter.ai`. Fork
PRs fetch blobs from `head.repo`, else fall back to `diff.patch` only. Deleted files have no blob,
renames use the new path, binary and oversized files are skipped, and a limit truncates with a note
in `pr.md`. Default limits: 100 files, 1 MiB total, 200 KiB per file, documented in the script.

### Head source: API data, never a checkout

Like `openspec-verify-label`, the workflow checks out the base branch (default ref, `fetch-depth: 0`,
`persist-credentials: false`); it never checks out head code under `pull_request_target`. The prompt explicitly explains that the repository checkout is the **base** branch without this PR:
the agent uses `head/` and `diff.patch` for changed files and the checkout only for unchanged
callers, nearby resources, and repo docs. Finding line numbers cite `head/` (or `diff.patch` hunk lines when
a file is deleted or absent from `head/`).

### Independence

Set top-level `model:` to `openai/gpt-6.1-sol` (a non-Anthropic OpenRouter slug; `research-critic`
in `research-factory-issue.md` uses the same slug). Copy the `engine` env block and
`max-ai-credits: -1` / `max-daily-ai-credits: -1` overrides from `openspec-verify-label.md`. Because
`max-ai-credits: -1` applies only to the agent job and the threat-detection job keeps the credits
guard, set `GH_AW_MODEL_DETECTION_CLAUDE` to `anthropic/claude-sonnet-5` with a `models.providers`
cost entry. Tool use on `openai/gpt-6.1-sol` is smoke-tested after merge (task 4.1), because
`pull_request_target` runs only from the default branch.

### Prompt: focused Terraform Provider specialist

Rather than a generic Go/Terraform checklist, the prompt focuses strictly on empirically grounded
Terraform Plugin Framework and Elastic provider failure modes across four areas:

1. **Plan/state drift and lifecycle** (`unset -> set -> changed -> removed`, empty blocks `{}`,
   out-of-band deletions, `""` vs `null`, state-preservation fallbacks, semantic equality,
   `typeutils.IsKnown`, post-mutation `read()`, post-write not-found errors,
   `entitycore.UpdateNotSupportedWriteCallback`, `space_ids` prior-state indexing).
2. **Schema modeling and immutability** (`ListAttribute` vs `SetAttribute`, custom types,
   `Sensitive: true`, `UseStateForUnknown`, `schemaVersion` bumps, over-constrained required fields,
   built-in schema validators, both directions of `RequiresReplace`).
3. **Stack version, Serverless, and write safety** (`EnforceMinVersion`, version-gated attributes
   and create/update fallback consistency, client-generated IDs on ambiguous `PUT` + failed read,
   400 error-string matching vs `GET`, `float64`/`NaN`/`Inf` JSON decoding, JSON `null` vs absent,
   `entitycore` misuse).
4. **Provider test fidelity beyond `regression-proof` CI** (unit-only mocks for real Stack
   consistency bugs, `versionutils.CheckIfVersionIsUnsupported`, import tests for state-preservation
   fallbacks, `ModifyPlan`/`entitycore` unit coverage, `ExpectResourceAction`/`ExpectEmptyPlan`,
   state/server assertions, allowlist-mirror tests, brittle `ExpectError` regexes).

The redundant fix-PR regression-test check from the initial draft is removed because the separate
`regression-proof` CI workflow covers it; this specialist instead targets provider test fidelity.
Before posting, the agent must try to disprove every candidate finding against callers, schema
validators, plan modifiers, and `entitycore` helpers, and drop anything unproven. It skips
pre-existing issues, CI status, explicitly waived rules (`//nolint`), anything enabled in
`.golangci.yaml`, summaries, praise, and "please verify" comments.

### Canonical repository standards (no vendored or duplicate static skills)

The earlier vendored `hashicorp/agent-skills` copies (`provider-resources`,
`provider-test-patterns`) diverged from this repository's `entitycore`, `testdata/`, and
`coding-standards.md` conventions and required `UPSTREAM.md` precedence workarounds. Rather than
duplicating provider and testing rules into separate static `.agents/skills/` files, the provider
invariants live directly in `dev-docs/high-level/coding-standards.md` (alongside
`dev-docs/high-level/testing.md`, already referenced by `AGENTS.md`). The reviewer reads those docs
from the default-branch checkout (trusted repository content) with no runtime fetch, no extra
network domain, and a single source of truth shared by humans, coding agents, and Libra.

### Output: `add-comment` with `hide-older-comments`

This workflow uses `add-comment` (`max: 1`, `target: triggering`, `hide-older-comments: true`) and
`noop` (`max: 1`, `report-as-issue: false`), with gh-aw's auto-added outputs (`missing-data`,
`missing-tool`, `report-incomplete`) disabled in frontmatter. A plain comment, not a review object,
avoids looking like approval authority.

### Verdict

`BUG` is a concrete failing input/config or lifecycle sequence (with what happens and what should
happen); `CONCERN` is a clear violation of an explicit repo rule or a provider test-fidelity gap
with real cost (at most 3). The authored body ends with `Verdict: do not merge` if any `BUG` exists,
otherwise `Verdict: no blocking findings`. Even with zero findings, the agent posts a comment
ending with `Verdict: no blocking findings` rather than calling `noop` (`noop` is only for missing
or unusable `pr-context`).

### OpenSpec independence

The pre-fetch step omits `openspec/` hunks from `diff.patch` and skips `head/openspec/` blobs
(listing changed paths only in `files.tsv`), so findings come from the diff, head files, and repo
code/docs rather than treating an OpenSpec change as ground truth.

## Risks

- A model run per labeled PR costs credits. The label gate keeps it opt-in; use the same
  `max-ai-credits` settings as `openspec-verify-label`.
- After piloting on ~20 PRs, the specialist prompt is intended to graduate into Libra (or be revised
  or removed based on signal).
