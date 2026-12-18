## Why

`generated/kbapi`'s pre-generation schema transforms (`generated/kbapi/transform_schema.go`) exist to
work around how `oapi-codegen`'s default ("`v2`"/"classic") `allOf`/`anyOf`/`oneOf` merging handles the
Kibana OpenAPI spec. `oapi-codegen` v2.9.0 (already the pinned version — `go.mod`) ships
`compatibility.schema-merging-behavior: v3`, a rewrite of that merging that is planned to become the
default in a later release.

Correcting the premise of issue #5566's original framing: PR #5524 only bumped the pinned
`oapi-codegen` dependency to v2.9.0 — it did not opt in to `v3`. Confirmed by reading
`generated/kbapi/oapi-config.yaml` on `main` today: there is no `compatibility.schema-merging-behavior`
key, and `transformRemoveAllOfObjectDefaults` is still registered in `transform_schema.go`'s
`transformers` slice. This proposal is the change that actually opts in to `v3`.

Per human direction, the scope here is deliberately narrow: opt in to `v3`, delete the one transform
`v3` is confirmed to make unnecessary, and fix the two behavior changes `v3` introduces that would
otherwise break the provider (lenient union decoding, and a reflection-based panic in the security
detection rule code). Removing the other two legacy transforms is an explicit non-goal, left as a
follow-up — each was already disabled individually and confirmed to break the build or the generated
Lens shape (see `design.md`).

## What Changes

- Add `compatibility.schema-merging-behavior: v3` to `generated/kbapi/oapi-config.yaml`.
- Delete `transformRemoveAllOfObjectDefaults` from `generated/kbapi/transform_schema.go` and its
  registration in the `transformers` slice — `v3` no longer fails when an `allOf` member carries a
  `default`, so the workaround is unnecessary once `v3` is enabled.
- Keep `transformUnwrapSingleBranchAnyOf` and `transformUnwrapAllOfContainingUnion` registered,
  unchanged. Disabling either under `v3` was tested and breaks the build (`go build ./...`, 31 errors)
  or breaks generation (duplicate typename). Narrowing `transformUnwrapAllOfContainingUnion` reshapes
  the Lens metric/group-by types and fails the `lensxy` unit tests. Removing these transforms
  is explicitly out of scope for this change.
- Add `output-options.lenient-union-accessors: true` to `generated/kbapi/oapi-config.yaml`. Under
  `v3`, a union variant that declares `additionalProperties: false` gets a generated `As*` accessor
  that rejects a property neither that variant nor anything else in the union declares. Without the
  lenient flag, decoding a Kibana response that includes a field the provider's pinned spec doesn't
  yet know about would start failing instead of being ignored, as it is today.
- Fix `buildCommonAPIRuleFields` (`internal/kibana/security_detection_rule/common_props.go`) so a
  common rule field that is a slice of struct values converts element-by-element instead of via a
  single whole-slice `reflect.Value.Convert`, preserving the nil-vs-empty-slice distinction and every
  element's values. Under `v3`, the generated rule response structs emit a shared composed field (for
  example `RequiredFields`, as observed in a maintainer-run regeneration; task 5.1 confirms it) as an inline anonymous `[]struct{...}`, while the shared common-fields
  struct uses a named slice type; the two slice types are not convertible as a whole even though their
  elements are, which hits this function's existing deliberate panic (`common_props.go:126-128`)
  instead of a compile error.
- Wire `generated/kbapi/transform_schema_test.go` (currently `//go:build ignore`, never run by any
  Makefile target or CI job) into `make test` via a new `kbapi-transform-test` target, and into CI as
  a separate unit-test-job step that still runs when `go test ./... -skip '^TestAcc'` fails.

## Capabilities

### New Capabilities

- `generated-kbapi-codegen`: Defines the `generated/kbapi` code-generation pipeline's schema-merging
  configuration — the `v3` opt-in, which legacy transforms are removed vs. deliberately kept, and the
  lenient-union-accessor decoding guarantee.

### Modified Capabilities

- `kibana-security-detection-rule`: Adds a requirement that reading any supported rule type never
  panics when a common field's generated slice-of-struct shape differs between rule types, and that
  the converted value preserves nil-vs-empty and every element's data.
- `ci-build-lint-test`: Extends the unit-test job requirement so the kbapi transform-schema test suite
  runs as part of `make test` and as a CI step that is not skipped by an earlier `go test ./...`
  failure in the same job.

## Impact

- **Changed code**: `generated/kbapi/oapi-config.yaml` (new `compatibility`/`output-options` keys),
  `generated/kbapi/transform_schema.go` (`transformRemoveAllOfObjectDefaults` deleted, plus its
  fixture in `generated/kbapi/transform_schema_test.go`), the regenerated `generated/kbapi/kibana.gen.go`
  byproduct, `internal/kibana/security_detection_rule/common_props.go`
  (`buildCommonAPIRuleFields`), the root `Makefile` (new `kbapi-transform-test` target wired into
  `test`, delegating to the new `test` target in `generated/kbapi/Makefile`),
  `.github/workflows/provider.yml` (new unit-test-job step).
- **New tests**: `generated/kbapi/lenient_union_test.go`, decoding a union payload with an unknown
  property through a generated `As*` accessor; a unit test for `buildCommonAPIRuleFields`'s element-wise slice conversion
  (anonymous element struct to named element type, nil-vs-empty, element values, and a
  non-convertible element type still panicking). The existing fixture for
  `transformRemoveAllOfObjectDefaults` is removed along with the transform.
  `kbapi-transform-test` itself is existing, currently-dead test coverage being turned on, not new
  coverage.
- **Docs**: none — this is an internal client/codegen and provider-internals change with no
  Terraform-schema-visible behavior change.
- **Out of scope**: removing `transformUnwrapSingleBranchAnyOf` or `transformUnwrapAllOfContainingUnion`
  (or narrowing the latter); re-evaluating `fixVisByValueConfig`, `transformRemoveAnyOfWhenOneOfPresent`,
  or `removeDuplicateOneOfRefs` against `v3`; the drilldown union consumer refactor described by prior
  research as "Approach B"; any Terraform-schema-visible change. All tracked as follow-ups.
- **Backward compatibility**: purely internal regeneration pipeline and reflection-based conversion
  code — no Terraform schema, state shape, or HCL-visible behavior change is intended. The risk this
  change exists to manage is a silent decode failure (unknown-property union rejection) or a runtime
  panic (slice conversion), not a wire-format or schema change.
