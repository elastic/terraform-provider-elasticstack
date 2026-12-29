# Code review

This page is for **maintainers** who use automation alongside normal pull request review.

## What the `verify-openspec` workflow does

When you add the pull request label **`verify-openspec`**, a bot can:

- Check that the PR lines up with **one** in-progress OpenSpec change (the work tracked under `openspec/changes/…`).
- Post a **pull request review** summarizing what it found.
- If it **approves** the review, **archive** that OpenSpec change and **push** the result to the PR branch so the branch matches what you would get after a normal archive—without you running the steps locally.

Nothing runs until someone applies that label. The workflow is only meant for PRs where you explicitly want this verify-and-maybe-archive pass.

## Where the details live

- **Behavior and requirements** (what must be true, when the bot skips work, what “approve” implies):  
  [`openspec/specs/ci-aw-openspec-verification/spec.md`](../../openspec/specs/ci-aw-openspec-verification/spec.md)

- **How it is implemented** (instructions for the automation, triggers, compilation):  
  - Source: [`.github/workflows/openspec-verify-label.md`](../../.github/workflows/openspec-verify-label.md)  
  - Generated Actions workflow (do not edit by hand): [`.github/workflows/openspec-verify-label.lock.yml`](../../.github/workflows/openspec-verify-label.lock.yml)

Repository admins may need to adjust **GitHub Actions** settings so workflows can open or update pull requests and push to PR branches; exact needs depend on your org. If pushes from the bot do not trigger your usual CI, see [Triggering CI](https://github.github.io/gh-aw/reference/triggering-ci/) in the GitHub Agentic Workflows docs.

For how OpenSpec changes and specs fit into everyday contribution work, see [`openspec-requirements.md`](./openspec-requirements.md). For the prepare → implement → verify loop that `verify-openspec` sits inside, see [`openspec-workflows.md`](./openspec-workflows.md).

## What the `adversarial-review` workflow does

When you add the pull request label **`adversarial-review`**, a second bot reviews the PR on the assumption that the code is wrong. It does not take the OpenSpec change as ground truth, runs on a non-Anthropic model, and **only comments**: it cannot approve, block, push or archive, and `verify-openspec` is unaffected.

- **Experiment**: this agent is an experiment. Its prompt is deliberately short and its adversarial framing may raise false positives; it may be removed or replaced depending on the measured quality of its output (pilot, below).
- **Checks**: a regression test whose exact failing assertion is named (only when the PR describes itself as a fix; a passing test is reported as unconfirmed, never as a blocker, until a `regression-proof` check exists), idiomatic Go, idiomatic Terraform provider (applying HashiCorp's published agent skills, below), and idiomatic for this repository (citing the rule or file). A finding needs a concrete failing behaviour, otherwise the agent stays silent. Style and anything a linter catches are skipped.
- **HashiCorp skills**: `provider-resources` and `provider-test-patterns` from [`hashicorp/agent-skills`](https://github.com/hashicorp/agent-skills) (MPL-2.0) are vendored unmodified under `.agents/skills/`, available to all contributors and agents, and the reviewer reads them as its Terraform checklist. Nothing is fetched at run time.
- **Repo precedence**: where a skill disagrees with `CLAUDE.md` or `coding-standards.md` (test layout, `testdata` with `ConfigDirectory`, `acc_test.go`, final state from a read), the repository wins. The reviewer prompt says so and findings cite the repo rule; each skill's `UPSTREAM.md` has a "Repo precedence" section, and `provider-test-patterns/UPSTREAM.md` lists a known upstream issue (a misplaced `ExpectEmptyPlan()` example). Other agents that discover these skills should apply the same precedence.
- **Output**: one comment listing findings (`BUG` or `CONCERN`, each with file, line and a concrete failure) that ends with `Verdict: do not merge` (any `BUG`) or `Verdict: no blocking findings`. A rerun collapses the earlier comment.
- **Trigger**: only the label. The label is removed when the run starts, so each application is one run. Other labels on the PR neither cancel nor start a review. A maintainer must create the `adversarial-review` label once.
- **Reading order**: the agent is asked to write its findings before reading anything under `openspec/`, which is left out of the context it is given. This is a prompt constraint, not a sandbox, and any later `openspec/` read is disclosed in the comment.

Source: [`.github/workflows/adversarial-review.md`](../../.github/workflows/adversarial-review.md); generated workflow (do not edit by hand): [`.github/workflows/adversarial-review.lock.yml`](../../.github/workflows/adversarial-review.lock.yml). Requirements: [`openspec/changes/adversarial-review-agent/`](../../openspec/changes/adversarial-review-agent/) until archived.

### Updating the vendored HashiCorp skills

The copies in `.agents/skills/provider-resources/` and `.agents/skills/provider-test-patterns/` are byte-identical to upstream at the commit recorded in each `UPSTREAM.md`. To update: pick a newer commit of `hashicorp/agent-skills`, diff `plugins/terraform/skills/<skill>/` between the recorded and new commit (for example with `gh api "repos/hashicorp/agent-skills/compare/<old>...<new>"`) and review it as you would any change to reviewer instructions, copy `SKILL.md` and `references/` unmodified from the new commit, update the pinned commit in `UPSTREAM.md`, and open a pull request. Do not edit the upstream files in place.

### Before and after merging `adversarial-review`

`pull_request_target` workflows run only from the default branch, so the workflow cannot be exercised from its own pull request. After it merges:

1. A maintainer creates the `adversarial-review` label (the workflow does not create it).
2. Add the label to a throwaway PR and confirm one comment is posted ending in a verdict string, the label is removed, and the model (`openai/gpt-6.1-sol` through OpenRouter) completed tool use. If it does not, retune or drop the copied `--autocompact` / `CLAUDE_CODE_*` settings noted in the workflow frontmatter, or change the model.
3. Once the required `regression-proof` check exists (issue #5642, PR #5649), wire its conclusion into the regression-test check in the prompt; until then a passing test is reported as unconfirmed.
4. Pilot: compare the comments on about 20 PRs with maintainer judgment. This is a maintainer activity and is not automated.
