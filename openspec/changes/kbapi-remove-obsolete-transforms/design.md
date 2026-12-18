## Context

`kbapi-schema-merging-v3` opted `generated/kbapi/oapi-config.yaml` in to
`compatibility.schema-merging-behavior: v3` and deleted the one transform that change confirmed `v3`
makes unnecessary (`transformRemoveAllOfObjectDefaults`). It explicitly left the issue's step-3
re-evaluation list — `fixVisByValueConfig`, `transformRemoveAnyOfWhenOneOfPresent`, and
`removeDuplicateOneOfRefs` — as a follow-up, since each needed its own disable-and-regenerate probe
against the pinned `github_ref` rather than an assumption from the `v3` release notes.

This change is that follow-up, scoped to exactly those three transforms per human direction. It is
spec-only: the probes below were run outside this workflow and are recorded here as given; this
change does not itself run `make -C generated/kbapi all`, `go build ./...`, or `go test`.

## Probe results (recorded as given by human direction)

All three probes used the same method: comment out the transform's registration in the
`transformers` slice (`generated/kbapi/transform_schema.go:590-620`), run
`make -C generated/kbapi transform generate` against the pinned `github_ref`
(`generated/kbapi/Makefile:5`), and inspect the regenerated `kibana.gen.go` diff and build result.

| Transform | Diff size with transform disabled | Build result | Disposition |
|---|---|---|---|
| `removeDuplicateOneOfRefs` | 0 lines — byte-identical output | `go build ./...` passes (no change) | **Delete.** Dead code under `v3` with the current pinned spec. |
| `transformRemoveAnyOfWhenOneOfPresent` | ~1.8k lines changed | `go build ./...` passes | **Conditional.** Build passing is necessary but not sufficient — the diff must also be checked for (a) whether any changed type is one the provider actually references under `internal/`, and (b) whether the full non-acceptance test suite still passes unmodified. Neither check has been run yet; see Open questions. |
| `fixVisByValueConfig` | ~14.7k lines changed | `go build ./...` fails, 11 errors | **Keep, document.** Confirmed still required; no probe re-run needed unless the pinned spec or `v3` behavior changes again. |

`removeDuplicateOneOfRefs`'s guarding comment already points at the upstream issue it worked around
(kibana#244264, `transform_schema.go:1507`). That upstream duplicate-`$ref` pattern is apparently no
longer present in the pinned spec, or `v3`'s merging already collapses it before this transform would
have run — either way the probe's byte-identical result is the operative fact, independent of which
explanation is correct.

## Decision: conditional removal for `transformRemoveAnyOfWhenOneOfPresent`

Unlike the other two transforms, this one can't be resolved by the probe alone: a passing
`go build ./...` only proves the regenerated code compiles, not that its *shape* is unchanged for every
type the provider reads or writes. A 1.8k-line diff is large enough that it plausibly touches a type
outside the small set of panels/endpoints exercised by `go build`'s type-checking alone (interface
satisfaction can still hold against a differently-shaped concrete struct).

The requirement (see `specs/generated-kbapi-codegen/spec.md`) therefore makes removal conditional on
an implementer-run check: grep the diff's changed/removed type names against `internal/` references,
and run the kbapi transform unit tests plus `go test ./... -skip '^TestAcc'`. If both are clean, delete
the transform and its test, mirroring `removeDuplicateOneOfRefs`. If not, keep the transform exactly as
it is today and add a doc comment naming the specific type or test that blocked removal, so the next
re-evaluation starts from a known blocker instead of repeating the full probe.

## Open questions

- Does the `transformRemoveAnyOfWhenOneOfPresent` diff touch any type the provider references under
  `internal/`? Not yet checked — this is the implementer task that decides between the two branches of
  the conditional requirement above.
- Do the kbapi transform unit tests and `go test ./... -skip '^TestAcc'` still pass unmodified with
  `transformRemoveAnyOfWhenOneOfPresent` disabled? Not yet run.
- If `transformRemoveAnyOfWhenOneOfPresent` is kept, which specific node(s) in the pinned spec produce
  the failing type or test? The doc comment requirement needs a concrete answer, not a generic
  "breaks something" note.

## Non-goals

- `transformUnwrapSingleBranchAnyOf` — separate change, per issue #5566's own non-goals list.
- `transformUnwrapAllOfContainingUnion` — needs a duplicate-typename fix that preserves the Lens
  metric/group-by types first; tracked as a follow-up issue, not this change.
- Any Terraform-schema-visible change, and any change to `kbapi-schema-merging-v3`'s own scope
  (the `v3` opt-in itself, `transformRemoveAllOfObjectDefaults`, lenient union accessors, or the
  security detection rule slice-conversion fix).
