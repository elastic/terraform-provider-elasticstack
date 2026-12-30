## Why

`generated/kbapi/transform_schema.go` registers several pre-generation OpenAPI schema transforms that
exist only to work around `oapi-codegen`'s `allOf`/`anyOf`/`oneOf` merging. `kbapi-schema-merging-v3`
opted the generator in to `compatibility.schema-merging-behavior: v3` and removed the one transform
`v3` is confirmed to make unnecessary (`transformRemoveAllOfObjectDefaults`), while explicitly leaving
three other legacy transforms (`removeDuplicateOneOfRefs`, `transformRemoveAnyOfWhenOneOfPresent`, and
`fixVisByValueConfig`) as a follow-up re-evaluation (issue #5566, step 3).

Each has been probed individually against the pinned `github_ref` (disable the transform, regenerate,
diff the output, run `go build ./...`):

- `removeDuplicateOneOfRefs`: disabling it produces a **byte-identical** generated client. The
  transform is dead weight under `v3` and should be deleted.
- `transformRemoveAnyOfWhenOneOfPresent`: disabling it changes about 1.8k generated lines and
  `go build ./...` still passes, but every change is in `KibanaHTTPAPIsEsQueryCreateRuleBody*`, and
  `internal/kibana/alertingrule/validate.go` builds its es-query params validator from
  `kbapi.KibanaHTTPAPIsEsQueryCreateRuleBodyAlerting`. It is still required and stays, documented.
- `fixVisByValueConfig`: disabling it changes about 12.2k generated lines (3,690 added, 8,484 removed) and breaks the build with 11
  errors. It is still required and stays; its doc comment should record the probe result so a future
  re-evaluation doesn't start from zero.

This proposal is spec-only: it records the probe results and defines the requirements an implementer
follows. It does not change `generated/kbapi/transform_schema.go`, `generated/kbapi/kibana.gen.go`, or
any other provider code.


> **Implementation note:** probes were re-run against the `github_ref` on `main` at implementation time (`544dfcf1…`); figures there (~1.75k, ~11.9k lines, 35 build errors) supersede those below. See the "Re-probe at implementation time" section of `design.md`. The code changes described as out of scope for the proposal PR are applied by the implementation PR.

## What Changes

- Delete `removeDuplicateOneOfRefs` (and its helper `removeDuplicateOneOfRefsFromNode`) from
  `generated/kbapi/transform_schema.go` and its registration in the `transformers` slice. Delete
  `TestRemoveDuplicateOneOfRefsFromNode` from `generated/kbapi/transform_schema_test.go`.
- Keep `transformRemoveAnyOfWhenOneOfPresent` registered and unchanged; add a doc comment naming the
  blocker (`KibanaHTTPAPIsEsQueryCreateRuleBodyAlerting`, referenced from
  `internal/kibana/alertingrule/validate.go`) and the probed `github_ref`.
- Extend `fixVisByValueConfig`'s existing doc comment with the probe result and probed `github_ref`.
- Non-goals (unchanged from `kbapi-schema-merging-v3` and issue #5566): `transformUnwrapSingleBranchAnyOf`
  is out of scope (tracked separately). `transformUnwrapAllOfContainingUnion` is out of scope pending a
  duplicate-typename fix that preserves the Lens types (follow-up issue).

## Capabilities

### New Capabilities

- `generated-kbapi-codegen`: Adds requirements for the disposition of `removeDuplicateOneOfRefs`,
  `transformRemoveAnyOfWhenOneOfPresent`, and `fixVisByValueConfig` under `schema-merging-behavior: v3`.
  The base capability spec does not exist under `openspec/specs/` yet: it is introduced by the sibling
  `kbapi-schema-merging-v3` change, which is merged but not yet archived. This change's delta is written
  as `ADDED Requirements` for that reason; archive the sibling first, then re-check that this delta
  still validates (switching to `MODIFIED` only if a requirement name collides).

## Impact

- **Changed code** (implementation, not part of this proposal): `generated/kbapi/transform_schema.go`
  (`removeDuplicateOneOfRefs` deleted; doc comments added or extended on
  `transformRemoveAnyOfWhenOneOfPresent` and `fixVisByValueConfig`), and
  `generated/kbapi/transform_schema_test.go` (`TestRemoveDuplicateOneOfRefsFromNode` deleted).
  `generated/kbapi/kibana.gen.go` is expected to be unchanged.
- **New tests**: none.
- **Docs**: none.
- **Out of scope**: `transformUnwrapSingleBranchAnyOf`, `transformUnwrapAllOfContainingUnion`, and any
  Terraform-schema-visible change.
- **Backward compatibility**: purely internal codegen pipeline; the only removal is confirmed
  byte-identical, so no wire-format or Go-type change reaches the provider.
