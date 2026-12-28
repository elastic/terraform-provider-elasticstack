## Why

The `change-factory` and `research-factory` agents produce long human-facing output — a full OpenSpec proposal pull request body, and a multi-section implementation-research sticky comment. A maintainer currently has to read through the whole thing before they can tell whether the agent understood the problem, where it thinks the change belongs, and what would prove it's done. That delays catching a wrong-premise run until after the agent has already spent its full budget authoring detail.

## What Changes

- Add a shared, prompt-only requirement — the "restate" — that both the `change-factory` and `research-factory` prompts must follow: their primary human-facing output opens with four short lines (Problem / Belongs in / Change / Proof), 80 words or fewer combined, before anything else. Everything else the agent would otherwise show inline moves inside a single collapsed `<details>` element placed right after the restate.
- `change-factory`'s proposal pull request body leads with the restate; the proposal summary, test plan, and the required `Related to #<issue-number>` phrase move inside the trailing `<details>`.
- `research-factory`'s implementation-research sticky comment leads with the restate (after the existing `<!-- gha-research-factory -->` marker, before the `## Implementation research` heading); the heading, provenance header, and all required subsections (including the pipeline-metadata `<details>`) move inside an outer trailing `<details>`.
- This is a prompt-text change only. No new CI step, lint, or deterministic validation enforces the restate's presence, wording, or word count — compliance relies entirely on the agent following its prompt instructions.

## Capabilities

### New Capabilities

- `ci-factory-human-facing-restate`: Defines the restate format (four fixed lines, word budget, `Belongs in` enum, collapsed-detail placement) as a shared contract that other factory-agent capabilities reference.

### Modified Capabilities

- `ci-change-factory-issue-intake`: proposal pull request bodies SHALL lead with the restate and enclose the remaining body content in a trailing `<details>` element.
- `ci-research-factory-comment-format`: the implementation-research comment SHALL lead with the restate, before the existing `## Implementation research` heading, with the heading onward enclosed in a trailing `<details>` element.

## Out of scope

- The issue's "wait for a maintainer reply before coding on medium or high-risk work" behavior, and the "trivial changes skip it" exception, are **not** implemented in this change. The triggering human direction narrowed scope explicitly to the restate format itself ("Prompt change only: no CI check"), without describing a risk-tiering or reply-gating mechanism. See `design.md` for the resulting open question.
- The code-review agent's output format is out of scope; the human direction named only the `change-factory` and `research-factory` prompts.
- No KPI measurement or baseline tooling (median word count, wrong-premise PR tracking) is added.

## Impact

- `.github/workflows/change-factory-issue.md` — prompt body gains restate + `<details>` instructions for the PR-body output.
- `.github/workflows/research-factory-issue.md` — prompt body gains restate + `<details>` instructions for the sticky-comment output, and the "Research comment format" section is updated to describe the new envelope.
- No changes to workflow frontmatter, `safe-outputs` configuration, helper scripts, or compiled `.lock.yml` logic beyond what `gh aw compile` regenerates from the edited prompt text.
- `openspec/specs/ci-change-factory-issue-intake/` and `openspec/specs/ci-research-factory-comment-format/` gain requirements once this change is archived; `openspec/specs/ci-factory-human-facing-restate/` is created.
