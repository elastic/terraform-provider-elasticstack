## Context

`generated/kbapi` is produced by `make -C generated/kbapi all`: download Kibana's OpenAPI bundle
(`generated/kbapi/Makefile`), run it through `transform_schema.go`'s `transformers` slice, then run
`oapi-codegen -config oapi-config.yaml`. Several transforms in that slice exist only to patch around how
`oapi-codegen`'s default ("classic", internally called `v2`) `allOf`/`anyOf`/`oneOf` merging behaves.
`oapi-codegen` v2.9.0 — already the pinned version (`go.mod:92`) — ships an opt-in
`compatibility.schema-merging-behavior: v3` rewrite of that merging.

## Human direction (authoritative for this proposal)

> Correction: #5524 was only the v2.9.0 bump. This change is what opts in to
> `schema-merging-behavior: v3`.
>
> Opt in to v3, delete `transformRemoveAllOfObjectDefaults`, and KEEP `transformUnwrapSingleBranchAnyOf`
> and `transformUnwrapAllOfContainingUnion` (disabling either under v3 breaks the build or generation,
> and narrowing the second reshapes the Lens types and fails lensxy tests). Removing them is a
> non-goal, left as follow-up.
>
> Add `output-options.lenient-union-accessors: true`. v3 makes union `As*` accessors reject properties
> a variant doesn't declare, which would make provider reads of Kibana responses fail on unknown
> fields. Spec requirement: an unknown property in a response still decodes.
>
> v3 makes the security detection rule common-field conversion panic on slices of anonymous structs.
> Spec requirement: convert them element-wise, preserving nil vs empty and element values.
>
> The kbapi transform tests (`go:build ignore`, never run today) must run via `make test` (new
> `kbapi-transform-test` target) and as a separate CI unit-test-job step that runs even if
> `go test ./...` fails. Modify the `ci-build-lint-test` unit-test requirement, copying the current
> requirement in full with all existing scenarios.

This text is the final say on scope and design for this proposal and supersedes the implementation
research comment's `### Recommendation` (see Reconciliation below).

## Reconciliation with the research comment

The research comment reached `research-needs-human` (score 84/100, did not converge) specifically
because it could not independently verify several `v3` behavior claims from this sandbox and
recommended a human-run regeneration probe before any transform deletion. The human direction above
*is* that probe, run outside this workflow, and it resolves the research's blocking open questions
differently than the research's own `Approach A` assumed:

- The research's recommended spine investigated an `x-go-name` patch to let
  `transformUnwrapAllOfContainingUnion` be deleted. The human direction found disabling it breaks
  generation outright (duplicate typename) and keeps it, with narrowing also rejected because it
  reshapes Lens types and fails `lensxy` tests. This proposal keeps the transform exactly as today.
- The research flagged `transformUnwrapSingleBranchAnyOf` removal (its "Approach B") as a larger,
  separately-reviewed follow-up. The human direction confirms removal still breaks `go build ./...`
  (31 errors) and keeps it. Consistent with the research's own disposition; no conflict.
- The research's disposition matrix for `fixVisByValueConfig`, `transformRemoveAnyOfWhenOneOfPresent`,
  and `removeDuplicateOneOfRefs` is left untouched by this proposal — out of scope per human direction.

No part of the issue body or sanitised human comments contradicts the human direction; the human
direction is itself the clarifying comment on this issue, so there is no deviation to record beyond
this reconciliation.

## Probe results (this run)

Everything below was independently run or read from the checked-out `main` branch during this
workflow run, in a scratch directory outside the repository, to ground the requirements rather than
rely solely on the issue's or the research comment's prose.

### Current state on `main`

- `generated/kbapi/oapi-config.yaml` has no `compatibility` or `output-options` key today.
- `go.mod:92` pins `github.com/oapi-codegen/oapi-codegen/v2 v2.9.0`.
- `transform_schema.go:609-612` still registers `transformRemoveAllOfObjectDefaults`,
  `transformUnwrapSingleBranchAnyOf`, and `transformUnwrapAllOfContainingUnion` in the `transformers`
  slice.
- This confirms the human direction's correction: `v3` is not opted into on `main`; PR #5524 was the
  dependency bump only.

### Probe A — the kbapi transform test file actually runs today, without a build-tag flag

`generated/kbapi/transform_schema.go` and `generated/kbapi/transform_schema_test.go` both carry
`//go:build ignore`. Running `go test -tags=ignore ...` to satisfy that constraint is unnecessary and,
in this sandbox, broke the Go toolchain's own bootstrap packages with import-cycle errors — a sandbox
quirk of setting that specific tag globally, not a property of the test file itself. Naming the two
files explicitly instead bypasses build-constraint filtering entirely (a documented `go build`/`go test`
special case for an explicit file list), with no `-tags` flag needed:

```
cd generated/kbapi && go test transform_schema.go transform_schema_test.go
```

This ran successfully against the current `main` checkout: exit 0, all 16 top-level test functions
pass (`TestRemoveDuplicateOneOfRefsFromNode`, `TestTransformRemoveAnyOfWhenOneOfPresent`,
`TestCreateRefCreatesComponentFromMapField`, `TestCreateRefCreatesComponentFromSliceElement`,
`TestCreateRefReusesExistingEquivalentSliceComponent`, `TestCreateRefPanicsWhenExistingComponentDiffers`,
`TestFixDashboardPanelItemRefsExtractsCurrentSpecShape`, `TestFixVisByValueConfigFlattensAndRenamesLeaves`,
`TestFixVisByValueConfigFollowsAliasSchemas`, `TestFixSloFloatFormats`,
`TestFixSloSettingsPreventInitialBackfillOptional`, `TestTransformUnwrapSingleBranchAnyOf`,
`TestTransformRemoveAllOfObjectDefaults`, `TestTransformCollapseStringEnumAnyOf`,
`TestTransformUnwrapAllOfContainingUnion`, `TestFixControlValuesSourceSchemas`). This is the exact
command the new `kbapi-transform-test` Makefile target and CI step should run. (The
`TestTransformRemoveAllOfObjectDefaults` fixture and the function it tests are deleted by this
proposal; see Tasks.)

### Probe B — oapi-codegen v2.9.0 accepts both new config keys; `lenient-union-accessors` is a no-op outside `v3` and outside `additionalProperties: false` variants

The real `generated/kbapi/oas.yaml` could not be downloaded in this sandbox:
`curl https://raw.githubusercontent.com/...` failed at the TLS layer (egress is allow-listed to a
narrower set of hosts than plain GitHub raw content; `proxy.golang.org`, used for Go module downloads,
is reachable). So the exact real-world failures the issue describes (31 `go build` errors, the
`KibanaHTTPAPIsClassicFieldDefinitionConfig0` duplicate-typename error) could not be reproduced
end-to-end against the real spec in this run — that remains the implementer's first task, in a normal
dev environment, before merging.

What *was* verified: `oapi-codegen` v2.9.0 itself is obtainable via `go tool
github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen` (resolved through the Go module proxy, no
direct GitHub access needed). Using a small hand-written OpenAPI document in a scratch directory
(mimicking the shapes at issue — a multi-`default` `allOf`, an `allOf` containing a `$ref` plus an
`anyOf` union, a single-branch `anyOf` on an array's items, and a plain `oneOf` union), three configs
were generated and diffed:

1. Default config (no `compatibility` key, i.e. today's `v2`).
2. `compatibility.schema-merging-behavior: v3` + `output-options.lenient-union-accessors: true`.
3. `compatibility.schema-merging-behavior: v3` + `output-options.lenient-union-accessors: false`.

All three generated successfully with exit 0 — **both new config keys are accepted by the pinned
v2.9.0 binary with no configuration error**, resolving the research comment's blocking open question
("Is v2.9.0's acceptance of `schema-merging-behavior: v3` verified?") for the config-key-acceptance
part of that question, independent of the issue's/research's own prose.

Configs 1 and 2 produced byte-identical generated Go code for this probe schema. Reading
`oapi-codegen`'s own source (`pkg/codegen/configuration.go`, `docs/configuration.md`) explains why:
`output-options.lenient-union-accessors` only has any effect under `schema-merging-behavior: v3`, and
only for a union variant schema that itself declares `additionalProperties: false` — for any other
variant, `v2`/`v3` already ignore properties the variant doesn't declare, both with and without the
flag. Adding `additionalProperties: false` to one probe variant and regenerating against configs 2 and
3 confirmed the actual mechanism: under `v3` without the lenient flag, that variant's generated
`AsVariantA()` method gets an extra pre-check that returns
`fmt.Errorf("VariantA doesn't allow the property %q", unknown)` for the first (sorted) property that
neither that variant nor any other declares; `lenient-union-accessors: true` removes that check
entirely, so `AsVariantA()` behaves like `v1`/`v2` and simply ignores the extra property.

This directly grounds the "unknown property in a response still decodes" requirement. It matters for
Kibana response union variants that declare `additionalProperties: false` in the spec. The numbers in
this paragraph are **not from this workflow run's sandbox probes**: they come from a maintainer-run
regeneration of the real spec outside this workflow (`github_ref` `cca2b0fef5ff788f5c69343020619c82683163a1` (the ref pinned in `generated/kbapi/Makefile`), `oapi-codegen` v2.9.0, on the
implementation branch for this change). That regeneration under `v3` without the flag produced 918 strict `As*` accessors that return
`... doesn't allow the property %q`, against none on `main`, and the provider calls 72 of them
outside tests on Kibana response paths (dashboard panels, Vis by-value panels, DiscoverSession tabs,
Fleet secrets). Generating the same spec with `output-options.lenient-union-accessors: true` produced
none. The flag is global (`output-options`, not per-schema) — it cannot be scoped to one type without a spec-level change
instead.

### Probe C — the security-detection-rule panic site, read (not reproduced end-to-end)

`internal/kibana/security_detection_rule/common_props.go`'s `buildCommonAPIRuleFields` (lines 94-134)
reflects over each rule type's generated API response struct and, per common field, checks
`source.Type().ConvertibleTo(field.Type)` before calling `source.Convert(field.Type)`; when not
convertible it panics deliberately (`fmt.Sprintf("...common API field %q type mismatch...")`,
lines 126-128) as a programmer-error signal, not a runtime condition.

Go converts a slice to another slice type only when the two slice types have identical underlying
types, which means identical *element types*. Two distinct defined element types, or a defined element
type versus an inline anonymous struct, are not identical even when the elements themselves are
convertible, so `[]A` to `[]B` is not a valid whole-slice conversion while `A` to `B` per element is
(struct field names, order and types must match; tags are ignored). Under `v3`, the generated
response structs for every supported rule type emit the shared composed field (for example
`RequiredFields`) as an inline `[]struct{...}`, while `commonAPIRuleFields` uses the named
`SecurityDetectionsAPIRequiredFieldArray`. The whole-slice `ConvertibleTo` is therefore false and
the function's existing panic fires — which the human direction confirms happens under `v3`. The
inline-`[]struct{...}` shape for `RequiredFields` is attributed to the same maintainer-run regeneration
(`github_ref` `cca2b0fef5ff788f5c69343020619c82683163a1` (the ref pinned in `generated/kbapi/Makefile`)); it was not reproduced in this sandbox, so task 5.1 still has the implementer
confirm it rather than assume it.

This proposal's fix is architectural: when the whole-slice conversion is not possible but both
sides are slices whose element types are convertible, allocate a destination slice sized to the
source and convert each element — preserving a `nil` source slice as `nil` destination, not a
zero-length slice, and an empty-but-non-nil source slice as empty-but-non-nil. Elements that are
not convertible (for example reordered struct fields) keep the existing loud panic rather than
being copied by name; that is a programmer error to surface, not a runtime condition to paper over.
This sandbox could not independently confirm *which* specific common field(s) hit this under real
`v3` regeneration (that requires the real spec, see Probe B's network limitation); this is listed as
an implementer task, not assumed.

## Decisions

- Modify `generated/kbapi/oapi-config.yaml` only — no change to `generated/kbapi/Makefile`'s pinned
  `github_ref` is needed or requested.
- Delete `transformRemoveAllOfObjectDefaults` and its `TestTransformRemoveAllOfObjectDefaults` fixture
  outright (not deprecate/no-op it) — the human direction is unconditional on this point, pending the
  implementer's end-to-end regeneration confirming no new multi-default conflict surfaces elsewhere.
- Do not change the behaviour of `transformUnwrapSingleBranchAnyOf`, `transformUnwrapAllOfContainingUnion`,
  `fixVisByValueConfig`, `transformRemoveAnyOfWhenOneOfPresent`, or `removeDuplicateOneOfRefs` in this
  change. Documentation comments recording why a kept transform stays are allowed.
- `output-options.lenient-union-accessors: true` is a single global config key, applied once, not a
  per-schema patch — there is no narrower way to apply it with today's `oapi-codegen` config surface.
- Fix `buildCommonAPIRuleFields` only; `buildCommonRuleProps` (the write-path counterpart in the same
  file) requires exact pointer-type identity already today and is parameterized per concrete rule-props
  type per call site, so it does not share this failure mode.
- Land the CI/Makefile wiring for `generated/kbapi/transform_schema_test.go` regardless of the rest of
  this change's risk profile — it is independently valuable (today it is dead test code) and has no
  dependency on the `v3` opt-in landing first.

## Open questions

Copied verbatim from the implementation-research comment on issue #5566, retained here because they
were not all resolved by the human direction above or by this run's probes:

- Is PR #5524 actually merged to `main` elsewhere, or still pending? This run's checkout shows neither
  the `v3` opt-in in `oapi-config.yaml` nor the removal of `transformRemoveAllOfObjectDefaults` in
  `transform_schema.go`. This materially affects scope and must be resolved before implementation
  starts. (blocking) — **Resolved by human direction**: #5524 was the v2.9.0 bump only; this proposal
  is the `v3` opt-in itself.
- Under `v3`, does the single-branch `anyOf` for drilldowns (`oas.yaml:183897-183930`) still require
  `transformUnwrapSingleBranchAnyOf`, or does `v3`'s merging already inline it? Not yet verified against
  actual `v3` generation output. — **Resolved by human direction**: yes, still required; disabling it
  breaks `go build ./...`.
- Does an `x-go-name` spec patch (or equivalent narrow transform) resolve the
  `KibanaHTTPAPIsClassicFieldDefinitionConfig0` duplicate-typename failure under `v3` *while preserving
  today's field set*, or does removing `transformUnwrapAllOfContainingUnion` unavoidably change what
  fields are present? Not yet verified by regenerating; this is the main scoping unknown for Approach
  A's second transform. — **Resolved by human direction**: the transform stays; this question is now
  moot for this proposal (tracked only if a future follow-up revisits removing it).
- Do `fixVisByValueConfig`, `transformRemoveAnyOfWhenOneOfPresent`, and `removeDuplicateOneOfRefs` still
  behave correctly (or become unnecessary) under `v3`? None confirmed yet by actual regeneration. —
  **Still open**, explicitly out of scope for this proposal per human direction.
- Is there a documented minimum Kibana/stack version tied to any of the affected endpoints (Dashboard
  panels, SLO alerting, Synthetics overview, Lens) that would constrain when a Go-type-shape change
  could ship? — **Still open**; not expected to apply here since this proposal keeps the
  drilldown/Lens-affecting transforms unchanged, but the implementer should confirm no shape change
  leaks through once `transformRemoveAllOfObjectDefaults` is actually deleted and the spec regenerated.
- Kibana's HTTP API versioning policy treats "removing a variant from a union" or "changing a response
  field's type" as a breaking change at the wire level; confirm the wire JSON for affected endpoints is
  unchanged after regeneration. — **Still open**; an implementer task (see `tasks.md`), since this
  proposal's probes could not regenerate against the real spec in this sandbox.
- No acceptance test currently exercises a genuine drilldown update. Should this gap be closed as part
  of this change, or tracked separately? — **Resolved by scope**: out of scope for this proposal;
  drilldown consumer code is untouched here since `transformUnwrapSingleBranchAnyOf` is kept as-is.

## Out of scope (follow-ups)

- Removing or narrowing `transformUnwrapSingleBranchAnyOf` or `transformUnwrapAllOfContainingUnion`
  (the drilldown-union consumer refactor the prior research called "Approach B").
- Re-evaluating `fixVisByValueConfig`, `transformRemoveAnyOfWhenOneOfPresent`, and
  `removeDuplicateOneOfRefs` against `v3`.
- Any other `v3` behavior change called out in the upstream release notes (e.g. a `oneOf` that only
  adds constraints no longer producing a union; an `allOf` that only annotates a single `$ref`
  collapsing to that `$ref`'s type) beyond the two fixes this proposal requires.
- Upgrading `oapi-codegen` past v2.9.0 or adopting `v3` as the tool's own implicit default ahead of
  upstream's own default bump.
