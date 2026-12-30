## 1. Prompts

- [x] 1.1 Define the restate once in `.github/workflows/shared/factory-restate.md` (prose-only shared include, as `serena-go.md` is) and add it to `imports:` in `change-factory-issue.md` and `research-factory-issue.md`; if the import does not reach the agent prompt, duplicate the text in both and note why.
- [x] 1.2 Update the PR-body and comment instructions: restate first, remaining content in one `<details>`; research comment keeps the marker first and the restate outside the gate-rewritten `### Quality gate` section.
- [x] 1.3 Run `make workflow-generate` to regenerate the `.lock.yml` files.

## 2. Verification (not enforced)

- [x] 2.1 Add a nested outer-`<details>` fixture to `.github/scripts/workflows/lib/research-factory-gate.test.mjs` and `update-research-comment.test.mjs` showing metadata and gate rewrites still work.
- [x] 2.2 Count the words of the worked example in the include with a script (43 words including the four bold labels; budget 80), and note in the PR that each workflow is run once on a real issue after merge to check the real output. No CI check is added.
