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

When you add the pull request label **`adversarial-review`**, a Terraform Provider specialist review agent audits the PR for Terraform Plugin Framework and Elastic provider failure modes. It does not take the OpenSpec change as ground truth, runs on a non-Anthropic model, and **only comments**: it cannot approve, block, push or archive, and `verify-openspec` is unaffected.

- **Pilot toward Libra**: this GitHub Actions (`gh-aw`) workflow is a comment-only pilot. Its prompt is designed to graduate into a Libra specialist once measured against maintainer judgment (pilot, below), or be removed/replaced if signal is too low.
- **Specialist focus**: the agent audits four empirically grounded Terraform provider areas—(1) plan/state drift and lifecycle, (2) schema modeling and immutability, (3) Stack version, Serverless, and write safety, and (4) provider test fidelity beyond `regression-proof` CI—and compares against `dev-docs/high-level/coding-standards.md` and the closest existing resource. Before posting, it tries to disprove each candidate finding and drops anything it cannot prove from the code. Pre-existing issues, CI status, explicitly waived rules (`//nolint`), anything enabled in `.golangci.yaml`, summaries, and praise are skipped.
- **Repo-native skills**: the reviewer reads `.agents/skills/elastic-provider-resources/SKILL.md` and, when tests change, `.agents/skills/elastic-provider-tests/SKILL.md` from the repository checkout. These repo-native skills replace the earlier vendored HashiCorp `provider-resources` and `provider-test-patterns` skills so guidance matches this repository's `entitycore`, `testdata`, and `coding-standards.md` conventions directly with no runtime fetch.
- **Output**: one comment listing findings (`BUG` with concrete failing input/config or lifecycle sequence, or `CONCERN` for explicit repo-rule violations / provider test-fidelity gaps with real cost, at most 3) that ends its authored body with `Verdict: do not merge` (any `BUG`) or `Verdict: no blocking findings`. A rerun collapses the earlier comment.
- **Trigger**: only the label. The label is removed when an authorized maintainer (`admin`/`maintainer`/`write`) activates the run, so each application is one run. Other labels on the PR neither cancel nor start a review. A maintainer must create the `adversarial-review` label once.
- **OpenSpec independence**: `openspec/` hunks and blobs are omitted from `diff.patch` and `head/` (paths remain in `files.tsv`), so the agent reviews the changed code directly rather than taking an OpenSpec change as ground truth.

Source: [`.github/workflows/adversarial-review.md`](../../.github/workflows/adversarial-review.md); generated workflow (do not edit by hand): [`.github/workflows/adversarial-review.lock.yml`](../../.github/workflows/adversarial-review.lock.yml). Requirements: [`openspec/changes/adversarial-review-agent/`](../../openspec/changes/adversarial-review-agent/) until archived.

### Before and after merging `adversarial-review`

`pull_request_target` workflows run only from the default branch, so the workflow cannot be exercised from its own pull request. After it merges:

1. A maintainer creates the `adversarial-review` label (the workflow does not create it).
2. Add the label to a throwaway PR and confirm one comment is posted ending in a verdict string, the label is removed, and the model (`openai/gpt-6.1-sol` through OpenRouter) completed tool use. If it does not, retune or drop the copied `--autocompact` / `CLAUDE_CODE_*` settings noted in the workflow frontmatter, or change the model.
3. Pilot: compare the comments on about 20 PRs with maintainer judgment before graduating the specialist prompt into Libra. This is a maintainer activity and is not automated.
