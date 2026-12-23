## Context

`kbapi-schema-merging-v3` opted `generated/kbapi/oapi-config.yaml` in to
`compatibility.schema-merging-behavior: v3` and deleted the one transform that change confirmed `v3`
makes unnecessary (`transformRemoveAllOfObjectDefaults`). It explicitly left the issue's step-3
re-evaluation list — `fixVisByValueConfig`, `transformRemoveAnyOfWhenOneOfPresent`, and
`removeDuplicateOneOfRefs` — as a follow-up, since each needed its own disable-and-regenerate probe
against the pinned `github_ref` rather than an assumption from the `v3` release notes.

This change is that follow-up, scoped to exactly those three transforms per human direction. It is
spec-only: the probes below are recorded as results; applying them to the code is left to the implementation
PR.

## Probe results

All three probes used the same method: comment out the transform's registration in the
`transformers` slice in `generated/kbapi/transform_schema.go`, run
`make -C generated/kbapi transform generate` against the pinned `github_ref`
(`cca2b0fef5ff788f5c69343020619c82683163a1`, set in `generated/kbapi/Makefile`), and inspect the
regenerated `kibana.gen.go` diff and build result. All three probes were re-run while reviewing this change and reproduce the recorded outcomes (the
`fixVisByValueConfig` line delta measured ~12.2k, not the ~14.7k first reported; the 11 build errors
reproduced). Probe results are time-bound to the pinned `github_ref`: re-run them after a spec bump.

| Transform | Diff size with transform disabled | Build result | Disposition |
|---|---|---|---|
| `removeDuplicateOneOfRefs` | 0 lines, byte-identical output | `go build ./...` passes | **Delete.** Dead code under `v3` with the pinned spec. |
| `transformRemoveAnyOfWhenOneOfPresent` | ~1.8k lines (1616 added, 136 removed), all within `KibanaHTTPAPIsEsQueryCreateRuleBody*` | `go build ./...` passes | **Keep, document.** See below. |
| `fixVisByValueConfig` | ~12.2k lines changed (3,690 added, 8,484 removed; re-measured while reviewing this change, the originally reported figure was ~14.7k) | `go build ./...` fails, 11 errors | **Keep, document.** |

`removeDuplicateOneOfRefs`'s guarding comment points at the upstream issue it worked around
(kibana#244264: duplicate `Security_Endpoint_Management_API_ResponseActionDetails` refs in a `oneOf`).
That issue is closed by kibana PR #259900 (merged 2026-03-30), and the pinned `github_ref` is 16,314
commits after that merge. A scan of the pinned `oas.yaml` finds no `oneOf` anywhere in
`components.schemas` with a repeated `$ref`, so the transform has nothing left to remove. The
byte-identical probe result is explained by the upstream fix, not by `v3` merging.

## Decision: keep `transformRemoveAnyOfWhenOneOfPresent`

A passing `go build ./...` only proves the regenerated code compiles, not that its shape is unchanged
for types the provider uses. Inspecting the probe diff:

- Every changed declaration is under `KibanaHTTPAPIsEsQueryCreateRuleBodyAlerting.Params`: the
  `EsQuery`, `EsqlQuery`, `Index`, `SearchConfiguration` and `TimeField` members are replaced by
  numbered `AnyOf0..4` and `OneOf0..1` types (for example `EsQuery0 = string` becomes
  `EsQueryAnyOf0 = []any`, `EsQueryAnyOf1 = bool`), and the parent type's union accessors change.
- `internal/kibana/alertingrule/validate.go` constructs its es-query params validator from
  `&kbapi.KibanaHTTPAPIsEsQueryCreateRuleBodyAlerting{}`, so the provider depends on the shape that
  the transform currently produces.

Removal would therefore alter a provider-referenced generated type, so the transform stays and its doc
comment records this blocker for the next re-evaluation. Revisit if the upstream spec stops emitting
`anyOf` alongside `oneOf` for these params.

## Non-goals

- `transformUnwrapSingleBranchAnyOf`: separate change, per issue #5566's own non-goals list.
- `transformUnwrapAllOfContainingUnion`: needs a duplicate-typename fix that preserves the Lens
  metric/group-by types first; tracked as a follow-up issue, not this change.
- Any Terraform-schema-visible change, and any change to `kbapi-schema-merging-v3`'s own scope
  (the `v3` opt-in, `transformRemoveAllOfObjectDefaults`, lenient union accessors, or the security
  detection rule slice-conversion fix).

## Re-probe at implementation time

Implemented against `github_ref` `544dfcf103869a13be24bcd4292821abcf4c024d` (the pin on `main` when the
change was applied, which differs from the `cca2b0f…` ref probed during planning). Results, same
method as above:

| Transform | Diff size with transform disabled | Build result |
|---|---|---|
| `removeDuplicateOneOfRefs` | 0 lines, byte-identical | passes |
| `transformRemoveAnyOfWhenOneOfPresent` | ~1.75k lines (1615 added, 135 removed) | passes |
| `fixVisByValueConfig` | ~11.9k lines (3572 added, 8366 removed) | fails, 35 errors with `-gcflags=-e` |

The earlier "11 errors" counted the 10 errors `go build` prints by default plus its
`too many errors` line; `-gcflags=-e` shows the full count. Dispositions are unchanged.
