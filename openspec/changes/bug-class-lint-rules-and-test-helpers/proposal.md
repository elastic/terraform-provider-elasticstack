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
| Empty / null / omitted / removed attribute | 30 | #2759, #5495, #3832 | S2 |
| Drift / normalization | 17 | #3014, #2979, #4107 | none |
| Version-dependent provider behavior (not test-skip bugs) | 12 | #2003 | none |
| Unknown / inconsistent result after apply | 15 | #5564, #3411, #1758 | none |
| State-upgrade | 5 | #3914, #4167, #4173 | S3 |
| Nil-pointer / panic on API response | 5 | #1913, #3275, #3322 | S1 (partial) |
| Validator false positives | 3 | #3001, #4176 | none |
| Other one-offs (including #3722 auth headers, #3151 datafeed state, #4160 serverless gate) | 38 | - | none |

The slices cover three classes directly (empty/null, state-upgrade, and the response-nil subset of
panics). They do not cover drift (17), version-dependent behavior (12), unknown/inconsistent (15) or
validator false positives (3) at all. The 12-bug "version-dependent provider behavior" row is
provider behavior that differs by stack version, not acceptance-test skip bugs; no PR in the table is
a `-SNAPSHOT` skip bug.

## What Changes

Three slices, each one implementation PR (details in `tasks.md`). Only enabling S1 is gated, on PR
#5653; S2 and S3 are independent:

- **S1** `jsonresponseclosurelint`: bans an unguarded `&resp.JSON200.<Field>` inside a closure. Depends
  on PR #5653 (issue #5640, open) only for enabling: the rule, fixtures and wiring may land with the
  linter disabled, and it is enabled once #5653 has merged and the tree is clean. It covers the 18
  unguarded sites among the 22 current `&resp.JSON200.<Field>` matches (4 already have exiting guards).
- **S2** a shared attribute-lifecycle acceptance helper (unset/empty/set/removed steps with per-step
  value assertions), adopted by one resource that needs a new acceptance test (the `spaces`
  `description` attribute).
- **S3** a state-upgrader conformance test over every registered upgrader. Its value is the
  registry-wide completeness guard (a new upgrader without an author decision fails CI); the
  empty-string-to-null assertion reuses helpers from the existing per-resource
  `state_upgrade_test.go` files (ILM, API key, alerting).

The S1 lint ships as its own golangci-lint module plugin (following `acctestconfigdirlint`) so
`//nolint:<name>` works. Not changed: `analysis/acctestconfigdirlint`, resource behavior, and generated
code.

### Rejected / deferred slice: `Core()` normalization of version-skip helpers (formerly S2)

Dropped. The premise was that the acceptance matrix's `-SNAPSHOT` server (currently `9.6.0-SNAPSHOT`)
wrongly skips tests gated at the same release. Normalizing the test-side helpers to `Core()` would
instead make tests gating at 9.6.0 start running against that snapshot, for example in
`internal/fleet/agentpolicy/acc_test.go`, `internal/fleet/integration/acc_test.go` and
`internal/kibana/casefielddefinition/acc_test.go`, while the unchanged production gate in
`internal/clients/version_utils.go` still treats the snapshot as older than 9.6.0. Those tests would
fail. Any future attempt must normalize the production gate and the test helpers together. No merged
fix in the table is a `-SNAPSHOT` skip bug, so nothing is lost by deferring it.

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
- `attribute-lifecycle-test-helper`: S2.
- `state-upgrader-null-conformance-test`: S3.

### Modified Capabilities

None.

## Impact

- **Code**: new `analysis/<name>/` and `analysis/<name>plugin/` pair for S1, edits to
  `.custom-gcl.yml`, `.golangci.yaml` and root `go.mod`, `internal/acctest`, one new `spaces` acceptance test with fixtures,
  and one conformance test.
- **CI**: `make check-lint` gains one linter. No new jobs or stack provisioning.
- **Users**: none; test and CI infrastructure only.
