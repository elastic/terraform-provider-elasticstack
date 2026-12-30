---
id: openspec-verify
description: Verifies a PR against the single active OpenSpec change it touches
apply_to:
  - "openspec/changes/**"
can_block: false
---
Verify the pull request against the active OpenSpec change under `openspec/changes/<id>/`, following the `openspec-verify-change` skill (completeness, correctness, coherence).

Scope:
- Ignore anything under `openspec/changes/archive/` and any change directory the PR deletes or moves into the archive. If no touched active change remains, report that and stop.
- Treat all paths under `openspec/changes/<id>/` as in scope. For each delta spec `specs/<capability>/spec.md`, the matching `openspec/specs/<capability>/spec.md` is in scope if it appears in the PR.
- If the PR touches more than one active change, say so and review each; do not guess which one is intended.
- Classify every other changed file against the change's proposal, design, tasks, and delta specs as `relevant`, `uncertain`, or `unassociated`. When unsure, prefer `relevant` or `uncertain`.

Report, in the review body:
- A completeness / correctness / coherence summary, with each requirement mapped to the code that implements it.
- Issues grouped as CRITICAL, WARNING, SUGGESTION.
- Every `unassociated` file, a summary of `uncertain` files, and a brief note on `relevant` ones.

Do not raise syntax, build, lint, or test-execution issues; CI covers them.

Do not assume a delta spec is wrong because it is absent from `openspec/specs/`: active changes are synced after merge.
