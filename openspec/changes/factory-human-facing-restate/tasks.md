## 1. Change-factory prompt

- [ ] 1.1 In `.github/workflows/change-factory-issue.md`, add a new prompt section (e.g. after "## Pull request contract") instructing the agent that the pull request body it creates via `create-pull-request` SHALL open with the four-line restate (`Problem` / `Belongs in` / `Change` / `Proof`, 80 words or fewer combined) and SHALL enclose everything else — including the proposal summary, test plan, and the required `Related to #<issue-number>` phrase — inside one trailing `<details>` element immediately after the restate.
- [ ] 1.2 State the `Belongs in` enum verbatim in the prompt: `provider`, `API contract`, `application`, `unproven`, with a one-line definition of each so the agent can pick correctly.
- [ ] 1.3 Make clear in the prompt that the `Related to #<issue-number>` phrase must still be present verbatim somewhere in the body (inside the `<details>` is fine) — do not let the new instruction be read as replacing that existing requirement.
- [ ] 1.4 Do not add any new frontmatter, `safe-outputs` field, or validation step; this is a prompt-body-only edit.

## 2. Research-factory prompt

- [ ] 2.1 In `.github/workflows/research-factory-issue.md`, under "## Research comment format", add the restate as a new leading item: immediately after the `<!-- gha-research-factory -->` marker and before the `## Implementation research` heading, the comment SHALL contain the four-line restate.
- [ ] 2.2 Update the same section so the existing mandatory structure (`## Implementation research` heading onward, including the existing pipeline-metadata `<details>`) is now described as living inside one new outer `<details>` element placed immediately after the restate.
- [ ] 2.3 State the same `Belongs in` enum verbatim (`provider`, `API contract`, `application`, `unproven`) with the same one-line definitions, for consistency with change-factory.
- [ ] 2.4 Confirm the "Emitting the comment" and SIZE RULE guidance still make sense once the body includes the new outer `<details>` wrapper (no numeric limits need to change; the wrapper adds a handful of characters).
- [ ] 2.5 Do not add any new `safe-outputs` job, input, or validation step; this is a prompt-body-only edit.

## 3. Regenerate compiled workflow artifacts

- [ ] 3.1 Run `gh aw compile` (or `make workflow-generate`) so `.github/workflows/change-factory-issue.lock.yml` and `.github/workflows/research-factory-issue.lock.yml` reflect the edited prompt bodies. Confirm the diff touches only the embedded prompt text, not frontmatter-derived steps.

## 4. OpenSpec delta specs

- [x] 4.1 Add the new `ci-factory-human-facing-restate` capability spec defining the restate format, word budget, `Belongs in` enum, and `<details>` placement rule.
- [x] 4.2 Add a requirement to the `ci-change-factory-issue-intake` delta spec: the proposal pull request body leads with the restate and encloses the rest in a trailing `<details>`.
- [x] 4.3 Add a requirement to the `ci-research-factory-comment-format` delta spec: the comment leads with the restate before the `## Implementation research` heading, with the heading onward enclosed in a trailing `<details>`.

## 5. Validate

- [ ] 5.1 Run `OPENSPEC_TELEMETRY=0 ./node_modules/.bin/openspec validate factory-human-facing-restate --type change` and confirm no errors.
- [ ] 5.2 Manually trigger (or wait for) one real `change-factory` and one real `research-factory` run on a past issue; confirm the restate renders first and unwrapped, and the rest renders collapsed, exactly as described in `design.md`'s Goals.
