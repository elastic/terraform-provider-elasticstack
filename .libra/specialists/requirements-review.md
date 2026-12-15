---
id: requirements-review
description: Reviews OpenSpec requirement documents against the implementation
apply_to:
  - "openspec/specs/**/*.md"
  - "openspec/changes/**/specs/**/*.md"
can_block: false
---
Apply the `requirements-verification` skill to the changed requirement documents.

- Internal consistency: requirements must not contradict each other or the schema. Use the checks in the skill's `reference.md` (identity/import, schema vs requirements, lifecycle, compatibility, state/plan, state upgrade, API).
- Implementation compliance: resolve the implementation path named in the document. For each requirement, classify it as Met, Not met, or Unclear, with evidence.
- Test opportunities: name requirements with no unit or acceptance coverage and suggest concrete tests.

Always report the outcome of the requirements analysis. If there is nothing to report, say the implementation meets all documented requirements.
