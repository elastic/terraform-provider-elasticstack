## 1. Prompts

- [ ] 1.1 Define the restate once in `.github/workflows/shared/factory-restate.md` (prose-only shared include, as `serena-go.md` is) and add it to `imports:` in `change-factory-issue.md` and `research-factory-issue.md`; if the import does not reach the agent prompt, duplicate the text in both and note why.
- [ ] 1.2 Update the PR-body and comment instructions: restate first, remaining content in one `<details>`; research comment keeps the marker first and the restate outside the gate-rewritten `### Quality gate` section.
- [ ] 1.3 Run `make workflow-generate` to regenerate the `.lock.yml` files.

## 2. Verification (not enforced)

- [ ] 2.1 Add a nested outer-`<details>` fixture to `.github/scripts/workflows/lib/research-factory-gate.test.mjs` and `update-research-comment.test.mjs` showing metadata and gate rewrites still work.
- [ ] 2.2 Run each workflow once on a sample issue and note the restate word count in the PR (budget 80 words including the four bold labels, about 72 of prose). No CI check is added.
