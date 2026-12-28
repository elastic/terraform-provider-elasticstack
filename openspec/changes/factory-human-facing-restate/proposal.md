## Why

Maintainers must read a full proposal PR body or research comment before they can tell whether the agent understood the problem. A four-line restate up front catches a wrong premise early.

## What Changes

- `change-factory` and `research-factory` open their human-facing output (PR body, research comment) with four lines: `Problem` / `Belongs in` (`provider`, `API contract`, `application`, `unproven`) / `Change` (what will differ and what won't) / `Proof` (the test that fails now and passes after). Total 80 words or fewer; supporting detail goes in one collapsed `<details>`.
- The restate states no readiness verdict; the quality-gate outcome and labels remain the source of truth.
- Prompt and workflow output only: no CI rule or hard check.
- Code review: no single review prompt exists (`openspec-verify-label.md` and `.libra/specialists/` are separate), so review-agent coverage lands with the #5645 reviewer, not here.

## Capabilities

### New Capabilities

- `ci-factory-human-facing-restate`: restate format shared by factory agents.

### Modified Capabilities

- `ci-research-factory-comment-format`: the comment opens with the restate, then the provenance heading inside an outer `<details>`.

## Impact

Prompt text in `.github/workflows/change-factory-issue.md` and `research-factory-issue.md`, plus lock files. No provider code.
