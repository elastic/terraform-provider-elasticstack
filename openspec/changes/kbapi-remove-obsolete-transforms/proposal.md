## Why

`generated/kbapi/transform_schema.go` registers several pre-generation OpenAPI schema transforms that
exist only to work around `oapi-codegen`'s `allOf`/`anyOf`/`oneOf` merging. `kbapi-schema-merging-v3`
opted the generator in to `compatibility.schema-merging-behavior: v3` and removed the one transform
`v3` is confirmed to make unnecessary (`transformRemoveAllOfObjectDefaults`), while explicitly leaving
three other legacy transforms — `removeDuplicateOneOfRefs`, `transformRemoveAnyOfWhenOneOfPresent`,
and `fixVisByValueConfig` — as a follow-up re-evaluation (issue #5566, step 3).

Per human direction, each of those three has already been probed individually (disable the transform,
regenerate against the pinned `github_ref`, diff the output, run `go build ./...`):

- `removeDuplicateOneOfRefs`: disabling it produces a **byte-identical** generated client. The
  transform is dead weight under `v3` and should be deleted.
- `transformRemoveAnyOfWhenOneOfPresent`: disabling it changes about 1.8k generated lines, and
  `go build ./...` still passes. Whether it can be deleted depends on whether any of those changed
  lines touch a type the provider actually references and whether the unit test suite still passes —
  neither has been checked yet. This proposal defines removal as conditional on that check, with a
  documented fallback.
- `fixVisByValueConfig`: disabling it changes about 14.7k generated lines and breaks the build with 11
  errors. It is still required and stays, but today it has no comment recording why disabling it fails,
  so a future contributor re-running this same probe has to redo the work from scratch.

This proposal is spec-only: it records the probe results and defines the requirements an implementer
follows to apply them. It does not change `generated/kbapi/transform_schema.go`,
`generated/kbapi/kibana.gen.go`, or any other provider code.

## What Changes

- Delete `removeDuplicateOneOfRefs` (and its node-level helper
  `removeDuplicateOneOfRefsFromNode`) from `generated/kbapi/transform_schema.go` and its registration
  in the `transformers` slice. Delete its test, `TestRemoveDuplicateOneOfRefsFromNode`, from
  `generated/kbapi/transform_schema_test.go`.
- Define a conditional removal rule for `transformRemoveAnyOfWhenOneOfPresent`: an implementer
  regenerates with the transform disabled and inspects the diff.
  - If the diff touches no type the provider references (anywhere under `internal/`) and the kbapi
    transform unit tests plus `go test ./... -skip '^TestAcc'` pass unmodified, the transform and its
    test (`TestTransformRemoveAnyOfWhenOneOfPresent`) are deleted, mirroring the
    `removeDuplicateOneOfRefs` treatment.
  - Otherwise, the transform stays registered, unchanged, and gets a doc comment naming the specific
    type(s) or test(s) whose breakage blocked removal — so the next re-evaluation doesn't repeat the
    probe from zero.
- Add a doc comment above `fixVisByValueConfig` recording that disabling it changes about 14.7k
  generated lines and breaks `go build ./...` with 11 errors, so it must stay registered.
- Non-goals (unchanged from `kbapi-schema-merging-v3` and issue #5566): `transformUnwrapSingleBranchAnyOf`
  is out of scope (tracked separately). `transformUnwrapAllOfContainingUnion` is out of scope pending a
  duplicate-typename fix that preserves the Lens types (follow-up issue).

## Capabilities

### Modified Capabilities

- `generated-kbapi-codegen`: Adds requirements for the disposition of `removeDuplicateOneOfRefs`,
  `transformRemoveAnyOfWhenOneOfPresent`, and `fixVisByValueConfig` under `schema-merging-behavior: v3`.
  (The base capability spec has not been archived yet — it is introduced by the sibling,
  not-yet-archived `kbapi-schema-merging-v3` change. This change's delta is written as `ADDED
  Requirements` for that reason; archiving both changes will fold them into one `generated-kbapi-codegen`
  spec.)

## Impact

- **Changed code** (implementation, not part of this proposal): `generated/kbapi/transform_schema.go`
  (`removeDuplicateOneOfRefs` deleted; `transformRemoveAnyOfWhenOneOfPresent` conditionally deleted or
  documented; doc comment added above `fixVisByValueConfig`), `generated/kbapi/transform_schema_test.go`
  (`TestRemoveDuplicateOneOfRefsFromNode` deleted; `TestTransformRemoveAnyOfWhenOneOfPresent`
  conditionally deleted), the regenerated `generated/kbapi/kibana.gen.go` byproduct.
- **New tests**: none — this change only removes dead test coverage for deleted transforms; it does
  not add new generated-type coverage.
- **Docs**: none.
- **Out of scope**: `transformUnwrapSingleBranchAnyOf`, `transformUnwrapAllOfContainingUnion`, and any
  Terraform-schema-visible change.
- **Backward compatibility**: purely internal codegen pipeline; `removeDuplicateOneOfRefs`'s removal is
  confirmed byte-identical output, and `transformRemoveAnyOfWhenOneOfPresent`'s removal is gated on an
  equivalent no-op-for-the-provider check, so no wire-format or Go-type change is expected to reach the
  provider in either case.
