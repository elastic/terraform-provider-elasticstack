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
| Drift / normalization | 17 | #3014, #2979, #4107 | none |
| Version-dependent provider behavior (not test-skip bugs) | 12 | #2003 | none |
| Unknown / inconsistent result after apply | 15 | #5564, #3411, #1758 | none |
| State-upgrade | 5 | #3914, #4167, #4173 | S4 |
| Nil-pointer / panic on API response | 5 | #1913, #3275, #3322 | S1 (partial) |
| Validator false positives | 3 | #3001, #4176 | none |
| Other one-offs (including #3722 auth headers, #3151 datafeed state, #4160 serverless gate) | 38 | - | none |

The slices cover three classes directly (empty/null, state-upgrade, and the response-nil subset of
panics). They do not cover drift (17), version-dependent behavior (12), unknown/inconsistent (15) or
validator false positives (3) at all. S2 fixes a latent test-infrastructure defect with no past
incident: no PR in the table is a `-SNAPSHOT` skip bug.

## What Changes

Four slices, each one implementation PR (details in `tasks.md`). Only S1 is gated, on PR #5653; S2-S4
are independent:

- **S1** `jsonresponseclosurelint`: bans an unguarded `&resp.JSON200.<Field>` inside a closure. Depends
  on PR #5653 (issue #5640, open) merging first; it fixes the 18 unguarded sites among the 22 current
  `&resp.JSON200.<Field>` matches (4 already have exiting guards).
- **S2** `-SNAPSHOT`-safe version comparison (`Core()`) in all six `internal/versionutils` skip entry
  points, with unit tests.
- **S3** a shared attribute-lifecycle (unset/empty/set/removed) acceptance helper, adopted in one
  resource.
- **S4** a state-upgrader conformance test over every registered upgrader.

The S1 lint ships as its own golangci-lint module plugin (following `acctestconfigdirlint`) so
`//nolint:<name>` works. Not changed: `analysis/acctestconfigdirlint`, resource behavior, and generated
code.

### Follow-up, not in this change

A lint flagging hand-rolled `go-version` comparisons in `_test.go` files is dropped: about 25 such
sites (scoped-client tests, entitycore, serverhost, agentdownloadsource, `ilm/expand_test.go`) compare
fakes or constants with no real skip gate, so it would add ~25 `nolint`s and migrate nothing.

A structure lint requiring an import step and a re-plan step in acceptance tests is deferred; it has
no spec or tasks here. Counts on main: about 1046 `resource.Test`, 465 `resource.ParallelTest` and 20
`resource.UnitTest` calls, and about 108 files with Test/ParallelTest but no `ImportState: true`. The
framework already runs an implicit post-apply plan check for every step, so any future rule must say
what an explicit re-plan adds beyond it. It must land warn-only first, with per-function counts,
before any enforcement.

## Capabilities

### New Capabilities

- `lint-json200-closure-safety`: S1.
- `attribute-lifecycle-test-helper`: S3.
- `state-upgrader-null-conformance-test`: S4.

### Modified Capabilities

- `acceptance-test-version-skip`: S2 (added requirement).

## Impact

- **Code**: new `analysis/<name>/` and `analysis/<name>plugin/` pair for S1, edits to
  `.custom-gcl.yml`, `.golangci.yaml` and root `go.mod`, `internal/versionutils`, `internal/acctest`,
  and one conformance test.
- **CI**: `make check-lint` gains one linter. No new jobs or stack provisioning.
- **Users**: none; test and CI infrastructure only.
