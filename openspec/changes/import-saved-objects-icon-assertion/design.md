## Context

`TestAccResourceImportSavedObjects` (`internal/kibana/import_saved_objects/acc_test.go:57-136`) runs
four `resource.Test` steps: `create`, `update`, `missing_ref`, and `compatibility_mode`. The
`missing_ref` step (lines 95-117) imports a fixture where one saved object succeeds and one fails
because it references a missing index-pattern, verifying that a partially-successful import surfaces
as a structured result (`success = false`, one `errors[0]` entry) rather than a provider crash. One
of that step's 16 checks, at line 109, hardcodes `errors.0.meta.icon == "visualizeApp"` for the
fixture's legacy "histogram" visualization object. On Kibana 9.6.0 the same import returns
`errors.0.meta.icon == "chartMix"` for the same object, so the check fails on the `9.6.0` acceptance
shard (`.github/workflows/provider.yml`, job `Matrix Acceptance Test (9.6.0, 1)`, linked from #5473).

`errors[].meta.icon` is Kibana-runtime presentation data, not a value the provider computes or
validates: the provider's schema stores it as a plain computed string with no validators
(`schema.go:104-109,120-125`), copied through verbatim in `create.go:136-137`. Elastic's API
reference for the Saved Objects Import API documents only the top-level response fields (`errors`,
`success`, `successCount`, `successResults`, `error`, `message`, `statusCode`) with no field-level
documentation for the nested `errors[].meta` object. No source establishes any compatibility
guarantee for `meta.icon` one way or the other — it is simply unspecified, and `kibana#297408`
(replacing each saved object type's `AppIcon` with an EUI glyph) is the documented cause of the
9.6.0 value change.

## Human direction (final say on this change's scope)

The issue's human direction instructs implementing Approach A from the implementation-research
comment (drop the brittle icon assertion) and additionally resolves that comment's non-blocking open
question "delete the check outright, or keep it as `resource.TestCheckResourceAttrSet`" in favor of
outright deletion. Per the workflow contract, this human direction is the final say on this design
decision. No contradiction with the issue body or human comment history exists — the human
direction selects among options the research comment itself already presented as open, rather than
reversing the research comment's recommendation.

## Goals / Non-Goals

**Goals:**

- Stop `TestAccResourceImportSavedObjects` from asserting an exact value for
  `errors.0.meta.icon`, since that value is Kibana-internal presentation metadata with no
  documented or provider-enforced contract.
- Preserve the `missing_ref` step's actual purpose — proving a partial import surfaces as a
  structured, non-error result — via its remaining checks.
- Keep the fix mechanical and minimal: a single line deleted, no new version gate, no new helper.

**Non-Goals:**

- Any change to `internal/kibana/import_saved_objects/schema.go`, `create.go`, or `generated/kbapi`.
  `meta.icon` stays a computed string passed through from Kibana unmodified.
- A version-gated expected icon value (see Decision 1).
- Replacing the deleted check with `resource.TestCheckResourceAttrSet` (see Decision 2).
- Any change to `success_results.0.meta.icon == ""` (line 114) or any other check in this test file.

## Decisions

### 1. Delete the assertion outright, not a version gate (Approach B from the research comment)

The research comment's Approach B proposed a `missingReferencesErrorIcon(t)` helper, analogous to
the existing `missingReferencesErrorTitle(t)` (lines 45-55), gating the expected icon on a `9.6.0`
version boundary. Human direction rejects this: a version gate pins a *known* value for a field with
no documented contract, and will break again the next time Kibana changes an icon registry entry for
this or another legacy visualization type. The research comment also flags a correctness hazard in
implementing Approach B naively — `versionutils.CheckIfVersionIsUnsupported` compares the
Elasticsearch server's reported version via `hashicorp/go-version`'s `LessThan`, whose semver
pre-release ordering sorts `9.6.0-SNAPSHOT`-style strings below `9.6.0`, so a plain `9.6.0` minimum
boundary risks misclassifying the matrix's `9.6.0-SNAPSHOT` shard without first observing what that
shard actually reports. Approach A avoids this hazard entirely by introducing no version-dependent
behavior.

### 2. Delete the check outright, not `resource.TestCheckResourceAttrSet`

The research comment left open whether to delete the check or keep it as
`resource.TestCheckResourceAttrSet` (confirming `meta.icon` is populated without pinning its value).
Human direction resolves this in favor of outright deletion. Rationale: `errors.0.meta.title` (line
110) already confirms the `meta` object populates and types correctly for this object; an
`AttrSet` check on `meta.icon` specifically would add no coverage beyond what `meta.title` already
provides, for a field the provider doesn't otherwise use.

### 3. `success_results.0.meta.icon == ""` is out of scope

Line 114 asserts the `config` object type's icon is an empty string in the same step. `config` was
not touched by `kibana#297408`, so this value is expected to remain stable and is left unchanged,
per explicit human direction.

## Risks / Trade-offs

- **Slightly reduced assertion coverage on the `errors[0].meta` object shape.** Accepted: `meta.title`
  (line 110) already confirms `meta` populates with the correct type and value, and `meta.icon` is
  not exercised by any provider logic.
- **A future Kibana change to another field with no documented contract could recur.** Not
  specific to this change; the existing pattern (`missingReferencesErrorTitle`) already shows the
  team's willingness to version-gate when provider-visible behavior (`errors.0.title`) changed
  across Kibana versions. This deletion reflects that `meta.icon` is different in kind: it is
  presentation-only metadata the provider does not use, unlike `errors.0.title`.

## Open questions

Copied verbatim from the issue's implementation-research comment (the icon-check-style question is
resolved by human direction; the remaining two are non-blocking and unrelated to this change's
scope):

- Is the exact Kibana version boundary where the icon changed from `visualizeApp` to `chartMix`
  known to maintainers (e.g., from internal testing across 9.x minors), in case Approach B is
  preferred instead? Not verifiable from the OAS, generated client, or Elastic docs. (Moot for this
  change: Approach A was selected and needs no version boundary.)
- Does the sibling check `success_results.0.meta.icon == ""` (`acc_test.go:114`) need similar
  treatment, or is an empty string stable across versions for the successfully-imported `config`
  object? Not covered by this issue, flagged for awareness only — out of scope per human direction
  (see Decision 3).
- Does the `9.6.0-SNAPSHOT` entry currently on `main` already return `chartMix`, or still
  `visualizeApp`? Not verifiable without running the acceptance test against that build; moot for
  this change since Approach A introduces no version-dependent expected value.
