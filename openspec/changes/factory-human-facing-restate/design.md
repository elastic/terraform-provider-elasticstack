## Context

`change-factory` opens exactly one pull request per issue whose body is the full OpenSpec proposal story (what changed, why, the `Related to #N` linkage phrase). `research-factory` maintains exactly one sticky comment per issue containing problem framing, two or more considered approaches, a recommendation, open questions, a quality-gate report, references, and a machine-readable JSON metadata block — already deliberately hidden inside one `<details>` element (see `ci-research-factory-comment-format`).

Both outputs are useful once a maintainer commits to reading them, but neither currently answers, in the time it takes to glance at a GitHub notification, "did the agent understand the ask, and does its proposed placement make sense?" The issue asks for a short restate shown first, with everything else collapsed.

This is a prompt-engineering change: the two files that already define agent behavior in prose (`.github/workflows/change-factory-issue.md` and `.github/workflows/research-factory-issue.md`) gain an explicit formatting contract for their one piece of durable human-facing output. No GitHub Actions step, helper script, or safe-output schema needs to change — `create-pull-request` and `update_research_comment` both accept arbitrary markdown bodies today.

## Goals / Non-Goals

**Goals:**
- Give maintainers a fixed, four-line, ≤80-word restate at the very top of both the change-factory PR body and the research-factory sticky comment.
- Keep the restate's wording free-form within its four labelled lines; only the line labels, order, and the `Belongs in` enum are fixed.
- Collapse everything else behind one `<details>` element per output, immediately following the restate, so the restate is the only thing visible without interaction.
- Preserve every existing machine-checkable contract that depends on literal text being present in the body/comment: the `Related to #<issue-number>` phrase (duplicate-PR + no-auto-close detection) and the research comment's single pipeline-metadata `<details>` with its JSON fence. Both checks are plain-text/structural scans of the full body, not rendering-dependent, so moving the surrounding prose inside an outer `<details>` does not break them.

**Non-Goals:**
- No deterministic (CI, lint, or workflow-script) validation of the restate's presence, line order, or word count. The human direction for this change was explicit: "Prompt change only: no CI check." Compliance is self-enforced by the agent reading its own prompt.
- No "wait for a maintainer reply before coding on medium- or high-risk work" gating logic, and no "trivial changes skip it" exception. The issue body describes this as part of the restate's purpose, but the triggering human direction scoped the change down to the restate format alone and did not describe how risk tiers would be determined, where the wait would be implemented (there is no existing mid-run pause point in either workflow — both already run to completion in one job), or what "reply" means operationally (a new comment? a label?). Implementing a guess here risks shipping the wrong mechanism. See Open Questions.
- No change to the code-review agent/skill. The human direction named only `change-factory` and `research-factory`.
- No change to `safe-outputs` configuration, trigger qualification, duplicate-PR detection, or any other deterministic step in either workflow.

## Decisions

### Decision 1: Define the restate as its own shared capability

`ci-factory-human-facing-restate` is a new capability describing the format in the abstract: four labelled lines in a fixed order, a combined 80-word budget, the fixed `Belongs in` enum, and the "rest goes in one trailing `<details>`" placement rule. `ci-change-factory-issue-intake` and `ci-research-factory-comment-format` each add one requirement that says, in effect, "this output conforms to `ci-factory-human-facing-restate`, applied at this specific point in this specific output."

**Why:** The two consuming workflows need the identical four-line contract; defining it once avoids the two specs drifting on wording, enum values, or the word budget. This mirrors how `ci-factory-comment-sanitisation` and `ci-factory-pipeline-phase-labels` already define shared, cross-workflow contracts referenced by multiple issue-intake capabilities in this repository.

Alternative considered: duplicate the restate requirement text inside each consuming capability. Rejected — two copies of an 80-word-budget rule and a four-value enum will diverge the first time either prompt is edited independently.

### Decision 2: Restate placement — before everything, including the marker-adjacent heading

For `change-factory`, the restate is simply the first content of the PR body; nothing comes before it today, so there's no ordering conflict.

For `research-factory`, the workflow (not the agent) prepends the `<!-- gha-research-factory -->` marker to whatever body the agent emits (`ci-research-factory-comment-format`, "Comment is authored by github-actions[bot] and identified by a marker"). The marker is an HTML comment and renders invisibly either way. The restate therefore becomes the first *visible* content: marker (invisible) → restate (visible, unwrapped) → `<details>` (collapsed) containing the `## Implementation research` heading onward.

**Why:** Putting the restate before the heading means a maintainer sees it immediately on the issue timeline without expanding anything, satisfying "shown first." Putting it after the heading but before the provenance header was considered and rejected — it would read oddly ("## Implementation research" followed immediately by an unrelated four-line block) and provides no benefit over leading with it.

### Decision 3: One wrapping `<details>`, not one per section

Human direction says "all detail inside `<details>`" (singular, by implication — the PR body and the comment each already read as one document). Rather than wrapping each existing subsection individually, both prompts wrap the *entire remaining body* in exactly one trailing `<details>` element, placed immediately after the restate.

For `research-factory`, this means the existing pipeline-metadata `<details>` (JSON fence) ends up nested inside the new outer `<details>`. Nested `<details>` elements render correctly on GitHub; the inner one stays independently collapsed by default when the outer one is expanded.

**Why:** Matches the literal human direction ("all detail inside `<details>`") with the smallest prompt edit: wrap, don't restructure. Per-section wrapping was considered and rejected as unnecessary churn — the existing internal structure (headings, tables, quality gate) still fully applies once a maintainer opens the one outer `<details>`; granular collapsing of individual subsections wasn't requested and would make the research comment harder to read once expanded.

### Decision 4: Word budget is a combined count across all four lines

"80 words or fewer" is one budget for the whole restate block, not 80 words per line. The restate capability's requirement states the counting rule (whitespace-delimited tokens across all four lines) so both prompts apply it identically, and notes there is no tool enforcing it — the agent must self-check before emitting the output.

**Why:** The issue text reads as a single combined limit ("four lines, 80 words or fewer total"). A per-line budget would be unworkably tight for the `Change` line on a non-trivial proposal.

### Decision 5: `Belongs in` enum is exactly four fixed values

`provider`, `API contract`, `application`, `unproven` — taken verbatim from the human direction. `unproven` covers both "scope is still ambiguous" and "research hasn't confirmed where this lives yet," rather than adding a fifth value for each.

**Why:** Human direction gave the enum verbatim; no judgment call needed beyond defining what each value means for an agent picking between them (captured in the new capability's requirement).

## Risks / Trade-offs

| Risk | Mitigation |
|---|---|
| Agent ignores or miscounts the 80-word budget (no CI enforcement) | Accepted per explicit human direction ("no CI check"). The restate requirement states the counting rule precisely enough for a careful agent to self-check; a future change can add deterministic enforcement if drift becomes a problem. |
| Wrapping the research comment's entire body in a new outer `<details>` could visually bury the existing `### Quality gate` outcome line, which maintainers currently scan for without expanding anything | Accepted — that's the point of the restate: the gate outcome and risk framing are now summarized in the restate's `Change`/`Proof` lines, and the full quality-gate table remains one click away. |
| `Related to #<issue-number>` literal-phrase detection and the pipeline-metadata JSON-fence detection both depend on the phrase/fence existing somewhere in the raw body/comment text | No change needed: both existing checks (`ci-change-factory-issue-intake`'s duplicate-PR detection, `ci-research-factory-comment-format`'s metadata parsing) scan the full raw text, not just visible-by-default text, so nesting inside `<details>` does not affect them. Confirmed by re-reading both specs' requirements, which reference "the body" / "the comment" without any visibility qualifier. |

## Open Questions

1. **"Wait for a maintainer reply before coding on medium or high-risk work"** — the issue body describes this behavior, but the human direction that governs this change did not include it, and neither workflow has an existing pause-and-resume point (each runs to completion in a single job triggered once). Implementing it would need: a risk-tiering rule, a new mid-run checkpoint (or a split into two workflow runs gated on a reply), and a definition of what counts as "a reply." Deferred to a follow-up issue/change if still wanted.
2. **"Trivial changes skip it" exception** — same deferral as above; no risk-tiering mechanism exists yet to decide what counts as trivial.
3. **Exact wording maintainers want for the `<details>` `<summary>`** — this change picks a plain, descriptive summary (e.g., "Full proposal" / "Full research") for each output; not specified by the issue or human direction. An implementer is free to adjust wording as long as the summary accurately previews the collapsed content.
