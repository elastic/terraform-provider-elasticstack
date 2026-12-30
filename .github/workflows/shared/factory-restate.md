---
# Factory human-facing restate
# Prose-only include: the restate format shared by the factory agents whose output a
# maintainer reads first (change-factory PR body, research-factory comment).
# Requirement: openspec/changes/factory-human-facing-restate (after archive: openspec/specs/ci-factory-human-facing-restate).
#
# Usage:
#   imports:
#     - shared/factory-restate.md
---

## Human-facing restate

Your human-facing output (named in the section that references this restate) MUST open with a
four-line restate, so a maintainer can tell in seconds whether you understood the problem. Write
exactly these four lines, each starting with its bold label, in this order:

```
**Problem:** <what is wrong or missing, in one sentence>
**Belongs in:** <exactly one of: provider, API contract, application, unproven>
**Change:** <what will differ, and what will not>
**Proof:** <the test that fails now and passes after>
```

Rules:

- The four lines total 80 words or fewer, including the bold labels.
- `Belongs in` names where the fault lies: `provider` (this repository's code), `API contract`
  (the Elastic API itself), `application` (the caller's own configuration or usage), or `unproven`
  (not yet established; say so rather than guess).
- Do not assert readiness, approval, or a quality-gate result in the restate. The quality gate and
  labels stay the source of truth.
- Plain text and inline code only: no HTML comments, no headings, no links, no nested lists.
- Put everything else after the restate, inside one collapsed `<details>` element with a
  `<summary>`, followed by a blank line (see the section that references this restate for the exact
  placement).

Example, for format and length only (43 words including labels; do not reuse its content):

```
**Problem:** `elasticstack_kibana_slo` plan shows a permanent diff when `description` is an empty string.
**Belongs in:** provider
**Change:** Treat empty and null `description` as equal on read; other attributes unchanged.
**Proof:** A new unit test applies an empty `description` and fails now, passing after.
```
