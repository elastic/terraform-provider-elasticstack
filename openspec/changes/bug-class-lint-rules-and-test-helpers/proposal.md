## Why

Issue #5641: the same classes of bug keep shipping and are caught late, by reviewers rather than CI.
The empty-string JSON state-upgrade bug was fixed four separate times (templates #3914, ILM #4167,
API keys #4173, alerting #4166) before anyone noticed it was one class.

## Re-clustering of merged `fix` PRs since 2025-01-01

Source: `gh pr list --state merged --search 'fix in:title merged:>=2025-01-01'` (326 results). Method:
title keywords plus manual review, so counts are approximate. Dropped: 40 proposal-only PRs (titles
starting "Propose"/"openspec"/"feat(openspec)", plus openspec-flavoured twins of an implementation PR;
each fix is counted once via its implementation PR), 115 dependency/CI/docs/chore PRs, and about 46
non-bug or duplicate entries. 125 substantive fixes remain (the first draft counted 183).

| Class | Count | Examples | Slice |
|---|---|---|---|
| Empty / null / omitted / removed attribute | 30 | #2759, #5495, #3832 | S3 |
| Drift / normalization | 16 | #3014, #2979, #4538 | none |
| Version-dependent provider behavior (not test-skip bugs) | 14 | #2003, #4107, #4160 | S2 (partial, see below) |
| Unknown / inconsistent result after apply | 14 | #5564, #2160, #1758 | none |
| State-upgrade | 5 | #3914, #4167, #4173 | S4 |
| Nil-pointer / panic on API response | 5 | #1913, #3275, #3322 | S1 (partial) |
| Validator false positives | 4 | #3001, #3411, #4176 | none |
| Other one-offs (including #3722 auth headers, #3151 datafeed state) | 37 | - | none |

The slices cover three classes directly (empty/null, state-upgrade, and the response-nil subset of
panics). They do not cover drift (16), unknown/inconsistent (14) or validator false positives (4)
at all. S2 is justified by a latent test-infrastructure defect, not by merged fixes: no PR in the
table is demonstrably a `-SNAPSHOT` skip bug (the 14 version-class PRs changed provider behavior).

## What Changes

Four slices, each one implementation PR, landed in this order (details in `tasks.md`):

- **S1** `jsonresponseclosurelint`: bans an unguarded `&resp.JSON200.<Field>` inside a closure. Depends
  on PR #5653 (issue #5640, open) merging first, which fixes the 22 existing sites.
- **S2** `-SNAPSHOT`-safe version comparison in all `internal/versionutils` skip helpers, plus a lint
  limited to `_test.go` files that flags hand-rolled `go-version` comparisons.
- **S3** a shared attribute-lifecycle (unset/empty/set/removed) acceptance helper, adopted in one
  resource.
- **S4** a state-upgrader conformance test over every registered upgrader.

Each lint ships as its own golangci-lint module plugin (one plugin per analyzer, following
`acctestconfigdirlint`) so `//nolint:<name>` works. Not changed: `analysis/acctestconfigdirlint`,
resource behavior, and generated code.

### Follow-up, not in this change

A structure lint requiring an import step and a re-plan step in acceptance tests is deferred; it has
no spec or tasks here. Counts on main: about 1046 `resource.Test`, 465 `resource.ParallelTest` and 20
`resource.UnitTest` calls, and about 108 files with Test/ParallelTest but no `ImportState: true`. The
framework already runs an implicit post-apply plan check for every step, so any future rule must say
what an explicit re-plan adds beyond it. It must land warn-only first, with per-function counts,
before any enforcement.

## Capabilities

### New Capabilities

- `lint-json200-closure-safety`: S1.
- `version-skip-test-helper`: S2.
- `attribute-lifecycle-test-helper`: S3.
- `state-upgrader-null-conformance-test`: S4.

### Modified Capabilities

- None.

## Impact

- **Code**: new `analysis/<name>/` and `analysis/<name>plugin/` pairs for S1 and S2, edits to
  `.custom-gcl.yml`, `.golangci.yaml` and root `go.mod`, `internal/versionutils`, `internal/acctest`,
  and one conformance test.
- **CI**: `make check-lint` gains two linters. No new jobs or stack provisioning.
- **Users**: none; test and CI infrastructure only.
