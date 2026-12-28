## Context

`verify-openspec` (`.github/workflows/openspec-verify-label.md`, capability
`ci-aw-openspec-verification`) is this repository's only automated PR reviewer with approval and
archive authority. It verifies a pull request against the one active OpenSpec change it touches,
using `.agents/skills/openspec-verify-change/SKILL.md`. That is a useful check, but it is a
spec-conformance check: it asks "does the code match what the proposal/design/tasks said to build,"
not "is the code correct." If the same pipeline run (or a closely related model) produced both the
implementation and the OpenSpec artifacts it is checked against, a systematic misunderstanding can
show up identically in both, and `verify-openspec` has no way to catch that because agreement with
the spec is exactly what it is designed to confirm.

This change adds a second, independent reviewer that does not take the spec as ground truth. It
assumes the code is wrong until the diff, the source, and CI evidence show otherwise, and it is
deliberately narrow: five fixed checks, not open-ended code review.

## Human direction (authoritative for this proposal)

The triggering issue comment is the final say on scope for this change:

> Add a new reviewer next to verify-openspec. It assumes the code is wrong and checks: regression
> test, idiomatic Go, idiomatic Terraform provider, idiomatic to this repo, provider or application
> bug. Every finding needs file, line and concrete failure. Do not read openspec/ until findings are
> written. Comment-only for now: it reports "would approve" or "would not".

Everything in Goals / Decisions below implements that sentence. Where the longer issue body (the
original feature request) adds color that does not contradict the human direction — the ~20-PR
comparison pilot, "ideally a different model from the author," checking whether branch rules allow a
bot approval — it is carried forward as supporting context and captured under Open questions /
Non-Goals rather than treated as a new requirement, since the human direction does not mention any
of it as mandatory for v1.

## Goals / Non-Goals

**Goals:**

- Stand up a second, independent PR reviewer next to `verify-openspec`, triggered the same way
  (a maintainer-applied label), that does not read `openspec/` before drafting its findings.
- Check exactly five things, each finding anchored to a file and a line with a concrete failure
  description: regression-test presence plus CI confirmation, idiomatic Go, idiomatic Terraform
  provider behavior, idiomatic-to-this-repo (citing the closest existing resource/file), and
  provider-bug-vs-application-bug-vs-unproven classification.
- Post exactly one sticky PR comment per run stating "would approve" or "would not approve" plus the
  findings. Never submit a `submit-pull-request-review`, never archive, never push.
- Keep the new workflow and `verify-openspec` fully independent: neither reads, sets, nor removes
  the other's label; both can run on the same PR without interacting.

**Non-Goals (deferred past v1, per the human direction's "comment-only for now"):**

- Granting this reviewer actual GitHub approval authority or wiring it into branch protection
  required-reviews. The issue's own proof criterion (compare ~20 PR verdicts against maintainer
  judgment first) implies approval is a later change, not this one.
- Checking whether branch rules even allow a bot approval — relevant only once approval is in scope.
- Guaranteeing a different underlying model from whichever agent authored the PR. "Ideally" in the
  issue body is explicitly a preference, not a requirement; the human direction does not repeat it as
  a check the agent performs. This proposal records the model choice as an implementation-time config
  decision (see Open questions), not a spec requirement, so a same-model run is a degraded-but-valid
  fallback rather than a blocking condition.
- Any dashboard, KPI tracking, or false-approve-rate measurement infrastructure for the ~20-PR pilot.
  That comparison is a maintainer activity against the posted comments already produced by Goal 3; it
  needs no new system.

## Decisions

### Trigger: a dedicated label, modeled on `verify-openspec`'s activation shape

Use a maintainer-applied pull request label (working name: `adversarial-review`) via
`pull_request_target` with `types: [labeled]`, a deterministic pre-activation label-verification step,
and deterministic trigger-label removal after activation — the same shape
`ci-aw-openspec-verification` REQ-002/REQ-015 already use for `verify-openspec`. Reusing a proven
activation pattern keeps review surface area small for a "next to verify-openspec" addition, and
having a separate label means a maintainer chooses per PR whether to request this review, independent
of whether they also request `verify-openspec`.

Alternative considered: trigger on every PR update (`pull_request: [opened, synchronize]`).
Rejected for v1 — the issue's rollout plan is an opt-in comparison against maintainer judgment on a
bounded set of PRs (~20), not blanket coverage, and blanket coverage would also contend with
`verify-openspec`'s own CI-cost guardrails (`max-ai-credits`, `max-daily-ai-credits`) for no stated
benefit yet.

### Regression-test check: CI-confirmed, not self-reported

The repository has no CI job literally named "regression test"; the relevant signal is whichever of
the existing test jobs (`Unit Test`, `Matrix Acceptance Test` in `.github/workflows/provider.yml`)
actually exercises the regression the PR claims to fix. The agent SHALL NOT treat this check as
satisfied merely because the PR author says a test was added. It satisfies the check only when both
of the following hold, and reports a CRITICAL finding (blocking "would approve") otherwise:

1. The diff contains a new or modified test that asserts the behavior described by the PR/issue as
   the regression (identified by the agent reading the diff — file and line of the test).
2. The deterministic pre-fetched CI check-run data (see "Pre-fetched CI data" below) shows the test
   job(s) covering that test concluded successfully on the PR's head commit.

A passing CI run alone (without a corresponding new/changed test in the diff) does not satisfy the
check, and a new test alone (without a green relevant CI job on the head commit) does not either —
the issue's phrase "approves only if the regression-test job passed" is read as "the job that proves
the regression test ran and passed," not as a generic "CI is green" gate that would also pass on PRs
with no new test at all.

Alternative considered: hardcode a single required check-run name (e.g. `test`).
Rejected — not every PR runs the acceptance-test matrix (e.g. Go-only unit-level fixes), and a fixed
name would either over-block unit-only PRs or under-check matrix PRs. The agent instead maps the
claimed regression to whichever relevant job(s) actually cover it, using the same `checks.tsv`
pre-fetch pattern `openspec-verify-label` already relies on.

### Reading order: findings before `openspec/`

The deterministic pre-fetch step for this workflow SHALL NOT place any `openspec/` file content in
the agent's initial context (unlike `verify-openspec`, which needs `openspec/changes/<id>/` to do its
job). The agent prompt enforces a two-phase procedure:

1. **Phase 1 (required first)**: review the PR diff, the changed Go source/tests, and the pre-fetched
   CI check data; draft all five findings categories and the draft verdict using only that material.
2. **Phase 2 (optional, after Phase 1 is written)**: the agent MAY read `openspec/` paths touched by
   the PR afterward — for example to confirm a capability name it cites in the "idiomatic to this
   repo" finding — but MUST NOT revise a Phase 1 finding's substance based solely on what the spec
   claims. If Phase 2 reading changes a finding, the agent must say why in the posted comment (e.g.
   "confirmed via the existing spec, not assumed").

This is a prompt-level and pre-fetch-level procedural constraint (there is no sandboxing mechanism
that can forcibly prevent a later file read); the spec requirement captures what the deterministic
pre-fetch step must and must not stage, and what the posted comment must self-attest, so the
constraint is at least checkable from the workflow's artifacts rather than purely aspirational.

Alternative considered: have the pre-activation step fail the run entirely if the PR touches
`openspec/`. Rejected — this reviewer should still be usable on PRs that happen to include OpenSpec
changes (e.g. a `code-factory` PR that both implements and updates a delta spec); only the *reading
order*, not the PR's eligibility, is constrained.

### Output shape: one sticky comment, no review object

Use a safe-outputs comment (create-or-update a single marker-identified comment, the same
sticky-comment idiom other workflows in this repository already use — see
`dev-docs/high-level/continuous-quality-workflows.md`'s marker-based PR feedback pattern for
`pr-auto-fix-failed-ci`) rather than `submit-pull-request-review`. A `COMMENT`-type PR review would
still show up as a formal review entry in GitHub's review list, which risks being misread as partial
approval authority before the pilot has validated the agent's verdicts; a plain issue comment keeps
the distinction between "opinion posted" and "review submitted" unambiguous while this is
comment-only.

### Independence from `verify-openspec`

This workflow SHALL NOT read, add, or remove the `verify-openspec` label, SHALL NOT gate its own
activation on `verify-openspec`'s state, and SHALL NOT call `openspec archive` or
`push-to-pull-request-branch`. The two workflows are independent maintainer-facing signals; a future
change may decide how they combine once this one has approval authority, but that decision is
explicitly out of scope here.

## Open questions

- **Exact label and workflow file names.** This design uses `adversarial-review` and
  `adversarial-review.md` as working names; the implementer should confirm these do not collide with
  an existing label or workflow id before building.
- **Model selection.** The issue's "ideally a different model from the author" is a preference, not a
  requirement (see Non-Goals). The implementer should pick a default model for this workflow's
  frontmatter and record the choice in the workflow source; it is not a spec-level requirement this
  change enforces at runtime.
- **Branch-protection compatibility for a future approval authority.** Out of scope for v1
  (comment-only), but the issue flags it ("Check whether branch rules allow a bot approval") as a
  prerequisite for any follow-up change that adds `submit-pull-request-review`/`APPROVE` to this
  workflow.
- **The ~20-PR comparison pilot.** Deliberately left as a maintainer activity against this workflow's
  posted comments, not a feature to build. A follow-up change can formalize tracking if the pilot
  shows it is needed.

## Risks / Trade-offs

- A second always-on reviewer adds CI cost and model-call volume on every labeled PR → mitigate with
  the same per-run/daily AI-credit guardrails `openspec-verify-label` already uses, and keep the
  trigger an explicit per-PR label rather than blanket `pull_request` activation during the pilot.
- The "do not read `openspec/` until findings are written" ordering is enforceable only at the
  prompt/pre-fetch level, not by sandboxing → document the two-phase procedure precisely in the
  workflow prompt and require the posted comment to state when Phase 2 reading occurred, so a
  departure is visible rather than silent.
- Mapping "the regression-test job" to the right CI check per PR (no single fixed job name) adds
  judgment the agent must exercise → the regression-test finding requires both a cited diff
  file/line for the test and a cited CI check-run conclusion, so a wrong mapping is independently
  checkable by a maintainer reading the comment.
- Two independent reviewers can disagree with no reconciliation step → acceptable and intended for
  v1: disagreement between `verify-openspec` and this reviewer is itself useful signal for the
  maintainer during the comparison pilot, not a defect to resolve automatically.
