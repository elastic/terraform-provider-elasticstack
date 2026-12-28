# Proposal

## Why

`verify-openspec` and the other reviewers in this repository's pipeline (Libra specialists, Copilot)
mostly check code against the OpenSpec change that produced it. When the same agent (or a closely
related one) wrote both the implementation and the spec it is checked against, the two can agree
with each other while both are wrong — a shared blind spot, not independent confirmation.
`verify-openspec` also gates both PR approval and change archiving, so that blind spot currently has
no second opinion before merge.

## What Changes

- Add a new label-gated GitHub Agentic Workflow, independent of `verify-openspec`, whose agent
  assumes the code under review is wrong and has to find evidence otherwise, rather than checking
  the code against the OpenSpec change that produced it.
- The agent checks exactly five things for the pull request's net diff, each finding requiring a
  file, a line, and a concrete failure (not a style preference):
  1. Whether a regression test exists for the change and whether the repository's CI test job(s)
     relevant to that test passed on the pull request's head commit.
  2. Idiomatic Go.
  3. Idiomatic Terraform provider behavior (Terraform Plugin Framework conventions).
  4. Idiomatic to this repository specifically, citing the closest existing resource, data source,
     or package the new/changed code should resemble.
  5. Whether a failure is a provider bug, an application (caller/config) bug, or "unproven" when the
     evidence does not establish either.
- The agent drafts every finding before it opens anything under `openspec/` — it reviews the diff,
  the Go source, and CI results first, and only consults `openspec/` afterward (if at all), so its
  findings are not anchored to whatever the change's own proposal or spec claims is true.
- **v1 is comment-only**: the agent posts a single sticky pull request comment stating "would
  approve" or "would not approve" plus its findings. It does **not** submit a `submit-pull-request-review`
  safe output, does **not** approve, and does **not** archive or push anything. This lets maintainers
  compare the agent's verdicts against their own judgment on real pull requests before any approval
  authority is considered.
- The new workflow does not modify, remove, or gate on the `verify-openspec` label; the two are
  independent signals a maintainer can read side by side.

## Capabilities

### New Capabilities

- `ci-aw-adversarial-review`: a label-gated GitHub Agentic Workflow that posts an adversarial,
  comment-only "would approve" / "would not approve" verdict on a pull request, built from five
  fixed checks (regression test + CI evidence, idiomatic Go, idiomatic Terraform provider behavior,
  idiomatic to this repository, provider-vs-application-bug classification), each finding anchored to
  a file and line, drafted before the agent reads anything under `openspec/`.

### Modified Capabilities

<!-- None. `ci-aw-openspec-verification` (verify-openspec) is unchanged: this change adds a
     parallel, independent reviewer and does not alter verify-openspec's trigger, verification,
     approval, or archive behavior. -->

## Impact

- New workflow source and compiled artifacts under `.github/workflows/` (e.g.
  `adversarial-review.md` / `.lock.yml`), following the same authored-markdown-plus-`gh aw
  compile`-lockfile pattern as `openspec-verify-label.md`.
- A new pull-request label (e.g. `adversarial-review`) that maintainers apply manually to opt a PR
  into this review during the comment-only pilot.
- Deterministic pre-activation logic to resolve the pull request's CI check-run conclusions (so the
  agent does not have to call the checks API itself) and to classify whether regression-test evidence
  is present, mirroring the pre-fetch pattern already used by `openspec-verify-label`.
- A single sticky pull request comment per run (created or updated via a marker, not a stacking
  comment thread) carrying the verdict and findings.
- Maintainer-facing documentation (follow-up to `dev-docs/high-level/code-review.md`) describing the
  new label, what the agent checks, and that v1 never approves or archives.
- No change to `verify-openspec`, `openspec archive`, branch protection rules, or any Terraform
  provider source, generated client, or documentation outside `openspec/changes/adversarial-review-agent/`
  in this proposal-only pull request.
