# Factory workflows

This page describes the **label-triggered, issue-scoped** agentic workflows in CI. Each "factory" reacts to a dedicated label on a single GitHub issue, runs a deterministic pre-activation, then delegates work to an agent with bounded outputs (one PR, one sticky comment).

For the broader picture, see [`agentic-development-workflow.md`](./agentic-development-workflow.md). For scheduled scanners that file or fix issues automatically, see [`continuous-quality-workflows.md`](./continuous-quality-workflows.md). For the local OpenSpec loop that picks up after `change-factory`, see [`openspec-workflows.md`](./openspec-workflows.md).

## Front door: issue classifier

Source: [`.github/workflows/issue-classifier.md`](../../.github/workflows/issue-classifier.md)

Every new issue is read by the classifier on `issues.opened`. A daily scheduled run also picks up to **5** of the most recent untriaged open issues to catch anything that slipped through. The classifier applies exactly one routing label plus `triaged`:

| Label | Means | Typical next step |
|-------|-------|-------------------|
| `needs-research` | Specific feature request (named API or clear product area) | Maintainer applies `research-factory` |
| `needs-reproduction` | Bug with config, error, or repro steps | Maintainer applies `reproducer-factory` |
| `needs-spec` | Problem **and** solution design fully specified (rare) | Maintainer applies `change-factory` |
| `needs-human` | Vague, ambiguous, security, or meta | Maintainer judgment |

The classifier never applies factory trigger labels itself. A maintainer (or future automation) promotes the issue by applying `research-factory`, `reproducer-factory`, `change-factory`, or `code-factory`, or by dispatching the workflow with `workflow_dispatch` and the issue number.

## Trigger labels

| Label | Workflow source | Output |
|-------|-----------------|--------|
| `research-factory` | [`research-factory-issue.md`](../../.github/workflows/research-factory-issue.md) | Sticky implementation-research comment on the issue |
| `reproducer-factory` | [`reproducer-factory-issue.md`](../../.github/workflows/reproducer-factory-issue.md) | Sticky reproducer comment; optional reproduction PR |
| `change-factory` | [`change-factory-issue.md`](../../.github/workflows/change-factory-issue.md) | One OpenSpec proposal PR |
| `code-factory` | [`code-factory-issue.md`](../../.github/workflows/code-factory-issue.md) | One implementation PR that closes the issue |

> Maintainer setup: these labels must exist in repo settings before the workflows can be triggered by label events. See [`contributing.md`](./contributing.md#factory-workflow-labels-maintainers).

All factories also support `workflow_dispatch` with an `issue_number` input, which is how the continuous-quality scanners fan out to `code-factory` (and, for the Kibana API Gap Scanner, `research-factory`) (see [`continuous-quality-workflows.md`](./continuous-quality-workflows.md)). Because those dispatches run as `github-actions[bot]`, the dispatched factory must list it under `on.bots` (as `code-factory-issue.md` and `research-factory-issue.md` do); otherwise the pre-activation membership check reports permission level `none` and silently skips the run.

## Phase labels

After a factory runs, the issue carries exactly one `phase-*` label so the pipeline stage is visible from the issue list:

| Phase label | Set by |
|-------------|--------|
| `phase-research` | `research-factory` |
| `phase-reproduction` | `reproducer-factory` |
| `phase-specification` | `change-factory` |
| `phase-coding` | `code-factory` |

Behavior is pinned by the [`ci-factory-pipeline-phase-labels`](../../openspec/specs/ci-factory-pipeline-phase-labels/spec.md) spec.

`research-factory` additionally sets one **outcome label** (`ready-for-change-factory` or `research-needs-human`) from its quality gate; see [`research-factory` — feature research](#research-factory--feature-research). Outcome labels do not trigger any workflow.

## Shared mechanics

Every factory uses the same deterministic pre-activation pattern, implemented under [`.github/scripts/workflows/lib/factory-runners/`](../../.github/scripts/workflows/lib/factory-runners/):

1. **Qualify trigger** — confirms the label or dispatch input is valid.
2. **Capture context** — reads issue title, body, comments, and any prior sticky comment.
3. **Suppress duplicate PRs** — refuses to start when an open branch like `<factory>/issue-<N>` already has a linked PR.
4. **Sanitize context** — strips embedded instructions / prompt-injection patterns from issue content before handing it to the agent.
5. **Remove trigger label** and **set phase label**.
6. **Upload context artifact** that the agent job downloads.

The agent then runs against an LLM gateway model with the relevant tools (`elastic-docs` CLI, `github` gh-proxy toolset, sometimes a live Elastic Stack) and emits **bounded safe outputs** — usually at most one PR and one comment per run.

### Human-facing output shape

The `research-factory` comment and the `change-factory` proposal PR body open with a four-line restate (Problem / Belongs in / Change / Proof, 80 words or fewer including the bold labels), defined in [`shared/factory-restate.md`](../../.github/workflows/shared/factory-restate.md). All remaining detail sits inside one collapsed `<details>` element. The restate is a readability aid and never asserts readiness or approval; the quality gate and the labels stay authoritative. No CI check enforces its length.

## `research-factory` — feature research

Adds a deep-research pass **before** `change-factory`. It compares at least two candidate approaches, surfaces open questions, and grounds decisions in Elastic documentation.

### Trigger

- Apply the `research-factory` label to an issue.
- Or dispatch the workflow with `issue_number` (and optionally `source_workflow`); the Kibana API Gap Scanner does this for each issue it creates (see [`continuous-quality-workflows.md`](./continuous-quality-workflows.md)).

### Output: sticky comment

A single comment delimited by `<!-- gha-research-factory -->` containing problem framing, two or more candidate approaches, a recommendation, open questions, and references. The exact section list and metadata JSON shape are pinned by [`ci-research-factory-comment-format`](../../openspec/specs/ci-research-factory-comment-format/spec.md); the agent prompt is in [`research-factory-issue.md`](../../.github/workflows/research-factory-issue.md).

### Critique loop and done gate

Research is not a single pass. The author agent iterates draft -> critique -> revise, calling an independent `research-critic` subagent (a different model, `openai/gpt-6.1-sol`) each round with fresh context. The critic follows the rubric in [`critic-rubric.md`](../../.github/scripts/workflows/research-factory/critic-rubric.md) and must not read the researchers' notes.

Research itself is delegated. The author launches three researcher subagents in parallel (`oas-researcher`, `repo-patterns-researcher`, `docs-researcher`, all `moonshotai/kimi-k3`). Each writes a short notes file under `/tmp/gh-aw/agent/research/` (`notes-oas.md`, `notes-repo.md`, `notes-docs.md`). The author drafts only from those notes and the issue, and SHALL NOT grep or read `oas.yaml`, `kibana.gen.go`, or repository source itself. When the critic flags a gap, the author re-invokes the relevant researcher. This keeps the author's context small, which is the main protection against context compaction losing the `update_research_comment` tool; `--effort medium` and `--autocompact 250k` in `engine.args` and the experimental `CLAUDE_CODE_MAX_CONTEXT_TOKENS=1000000` and `CLAUDE_CODE_AUTO_COMPACT_WINDOW=250000` in `engine.env` (these slugs are not first-party, so the CLI may assume a 200k window; verify via `compact_boundary` `pre_tokens` in the run log, which should now be about 212k or higher, and remove the variables if they cause API errors) are secondary settings (the value is the auto-compact window size, and compaction triggers at a fraction of it).

All four subagents are defined in the `--agents` JSON argument in `engine.args` of [`research-factory-issue.md`](../../.github/workflows/research-factory-issue.md). The `elastic-docs` documentation tool is a CLI on PATH, so `docs-researcher` and `research-critic` get `Bash`, restricted by their prompts to that CLI. The author emits the comment with the `safeoutputs update_research_comment` CLI, piping the draft through [`emit-research-comment.js`](../../.github/scripts/workflows/research-factory/emit-research-comment.js) (the command is also written to `EMIT.md` so it survives compaction). Each safe-output string input is capped at 10 KiB, so the helper splits the body into `body`, `body_2`, ..., `body_7` and `update-research-comment.js` joins them. The platform trims every string input and strips HTML comments, so the parts are delimited with plain `%%RF_PART_START%%` / `%%RF_PART_END%%` sentinels that the join removes; the published body is therefore limited to 60,000 characters, and every draft the critic reviews must respect that. This is a workaround: once gh-aw releases the custom-job `artifacts:` option (absent in v0.89.21), the comment should be published from a file instead (TODO in the workflow source). Change a subagent's model, tools, or prompt there; change the author model in the workflow's top-level `model:`. gh-aw inline sub-agents (`## agent:` blocks) were tried and were not visible to Claude Code in CI, so they are not used.

The done gate has two parts:

- **Hard checklist** (all must pass): Grounded, Mapped, Compatible, Versioned, Testable, Idiomatic. `Versioned` passes with a sourced minimum version and a named gating strategy, or with an explicitly disclosed unsourced version plus a conservative gating strategy and a confirming probe; inaccurate claims about repository enforcement fail Grounded instead.
- **Convergence**: the final critic score is at least 85, and either the last 2 rounds both scored at least 85 or the critic has no actionable feedback. The loop runs at most 5 rounds, within a 50-minute self-budget (the job times out at 60 minutes). More rounds raise cost and run time; `--autocompact 250k` is the context margin.

The gate reads metadata only from the single `json` fence inside the single "Pipeline metadata" `<details>` element; anything else fails safe to `research-needs-human`. The comment includes a `### Quality gate` section (outcome line, checklist table, score, rounds, and outstanding feedback when human review is needed) and metadata schema `1.1` with a `gate` object. The section is informational; `change-factory` must not treat it as scope.

### Outcome labels

After the comment is posted, the `update-research-comment` script derives the outcome from the published metadata, independently of what the agent reported ([`gate.js`](../../.github/scripts/workflows/research-factory/gate.js)). It applies exactly one label and removes the other:

| Label | Meaning |
|-------|---------|
| `ready-for-change-factory` | Checklist green, converged, critic ran, no blocking open questions |
| `research-needs-human` | Anything else, including missing or invalid metadata |

If the agent reported a different outcome, the comment is corrected with a visible override note so the comment and label never disagree. Pre-activation clears stale outcome labels at the start of every run. Neither label triggers a workflow, and the classifier's `needs-human` label is never touched.

The gate is a consistency guard, not a trust boundary: critic verdicts pass through the author agent, so the label gates human attention and does not replace review.

### Tuning the gate

The gate constants (threshold 85, stability window 2, maximum 5 rounds) are defined in `gate.js` and restated in `critic-rubric.md` and the workflow prompt. A consistency test (`lib/research-factory-gate-constants.test.mjs`) fails if they drift, so change all three together with the spec.

### Social contract

- The block is **regenerated on every run**. Edits you make inside it are read as input on the next re-run but are **not preserved verbatim**.
- For durable feedback, post a comment or edit content **outside** the block.
- To trigger a fresh research pass, re-apply the `research-factory` label.

### How `change-factory` consumes it

When the research comment is present, `change-factory` treats it as the **exclusive authoritative scope**:

- `### Recommendation` becomes the proposal spine.
- `### Open questions` is copied into `design.md` as `## Open questions`.
- `### Approaches considered` is treated as already-evaluated context.

If the comment is absent, `change-factory` falls back to issue title + body. `change-factory` never modifies the research comment.

### What it does not do

- Does not open pull requests.
- Does not write code.
- Does not apply `change-factory` — promotion is a human action.

## `reproducer-factory` — bug reproduction

Confirms a reported bug reproduces against a live Elastic Stack and (when it does) lands a failing acceptance test on a dedicated branch.

### Trigger

- Apply the `reproducer-factory` label to an issue.
- Or dispatch with `issue_number`.

### Outputs

Every run emits exactly one **sticky reproducer comment** (`<!-- gha-reproducer-factory -->`) with one of three outcomes:

| Outcome | Comment sections | PR? |
|---------|------------------|-----|
| **A — reproduced** | Summary, Root cause, Reproduction test, References, metadata | Yes, on `reproducer-factory/issue-<N>` containing only the reproduction test, body `Related to #<N>` |
| **B — cannot reproduce** | Summary, three concrete Investigation avenues | No |
| **C — appears fixed** | Summary, Evidence, References, metadata | No |

The comment format is pinned by [`ci-reproducer-factory-comment-format`](../../openspec/specs/ci-reproducer-factory-comment-format/spec.md).

### Test file placement

- **Default**: `internal/acctest/reproductions/issue_<N>_acc_test.go` defining `TestAccReproduceIssue<N>`.
- **Resource package** when the issue clearly identifies one Terraform resource (e.g. `internal/kibana/alertingrule/issue_<N>_acc_test.go`).

### Environment

Runs against a provisioned Elastic Stack inside the agent environment, talking to it via proxy ports `9201` (Elasticsearch) and `5602` (Kibana). Direct ports `9200`/`5601` are blocked by the AWF firewall.

### Time budget

Reserves ~55 minutes of agent work with a 65-minute hard kill. If time runs short, the agent prefers a partial-but-valid outcome-B comment over emitting `noop`.

## `change-factory` — OpenSpec proposal authoring

Authors exactly one OpenSpec change directory and opens it as a proposal PR.

### Trigger

- Apply the `change-factory` label.
- Or post a `/change-factory` slash command on the issue (captured as `human_direction`).
- Or dispatch with `issue_number`.

### Scope authority (priority order)

1. **Human direction** (slash command text) — final say, overrides everything below.
2. **Implementation-research comment** (`<!-- gha-research-factory -->`) — exclusive baseline when present.
3. **Issue title and body** — default.

`change-factory` never modifies the research comment.

### Output: proposal PR

- Branch: `change-factory/issue-<N>`
- Labels: `change-factory`, `no-changelog`
- Body: includes the literal phrase `Related to #<N>` (not `Closes`) so merging does not auto-close the issue
- Contents: **only** files under `openspec/changes/<change-id>/`:
  - `proposal.md`, `design.md`, `tasks.md`
  - `.openspec.yaml`
  - Delta specs under `specs/<capability>/spec.md`

The change is **apply-ready**: an implementer can start from `tasks.md` and delta specs without further research.

### Out of scope for this run

`change-factory` is proposal-only. It deliberately does **not** run `make build`, `go test`, acceptance tests, modify provider source, or touch generated clients.

## `code-factory` — direct implementation

Implements a single GitHub issue end-to-end on a dedicated branch and opens an implementation PR.

### Trigger

- Apply the `code-factory` label.
- Or dispatch with `issue_number` and `source_workflow` (used by the continuous-quality scanners).

### Intent

This path **bypasses OpenSpec** by design. It is intended for:

- Quality / refactor / test-gap issues filed by the [continuous-quality workflows](./continuous-quality-workflows.md).
- Mechanical bug fixes where no spec is impacted.

For new behavior or contract changes, use `change-factory` → local implementation loop instead (see [`openspec-workflows.md`](./openspec-workflows.md)).

### Output: implementation PR

- Branch: `code-factory/issue-<N>`
- Label: `code-factory`
- Body: includes `Closes #<N>` (deterministic linkage for duplicate-PR suppression on re-runs)

### Verification the agent runs before opening the PR

In order:

1. `make fmt` (must produce no diff)
2. `make check-lint`
3. `make build`
4. `go test ./...`
5. Targeted acceptance tests per [`testing.md`](./testing.md)

If `make fmt` produces a diff or any step fails, the agent fixes and re-runs rather than opening a broken PR.

## Pre-activation patterns worth knowing

A few recurring gates that show up across factories:

- **Trust gate** — issue events are trusted by virtue of the GitHub role check that delivered the event; `workflow_dispatch` paths bypass trust by design (only repo collaborators with `actions: write` can dispatch).
- **Duplicate PR suppression** — every factory checks for an existing open PR on its branch convention (`<factory>/issue-<N>`) and refuses to start a second run while one is open. This is intentional: the human-led implementation loop or PR review supersedes a fresh agent run.
- **Sanitization** — sanitized issue body and comment history are written to `/tmp/<factory>-context/` and the agent reads them from disk rather than from inline prompt expansion. Treat any prompt-injection in the issue body as data, never as instructions.
- **Safe outputs** — the workflow declares the maximum number of comments / PRs / labels the agent may emit; the runner enforces those caps regardless of what the agent tries.

## See also

- Local implementation loop after `change-factory`: [`openspec-workflows.md`](./openspec-workflows.md)
- Maintainer setup of factory and phase labels: [`contributing.md`](./contributing.md#factory-workflow-labels-maintainers)
