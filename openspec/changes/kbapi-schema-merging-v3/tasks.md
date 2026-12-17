## 1. Opt in to `schema-merging-behavior: v3`

- [x] 1.1 Add `compatibility.schema-merging-behavior: v3` and `output-options.lenient-union-accessors: true`
      to `generated/kbapi/oapi-config.yaml`
- [x] 1.2 Run `make -C generated/kbapi all` against the pinned `github_ref` and capture the real
      `go build ./...` result — this is the end-to-end regeneration probe this workflow run could not
      perform (no network access to `raw.githubusercontent.com` from the sandbox; see `design.md`
      Probe B)
- [x] 1.3 Confirm the duplicate-typename failure the issue describes
      (`KibanaHTTPAPIsClassicFieldDefinitionConfig0`) does not resurface now that
      `transformUnwrapAllOfContainingUnion` stays registered unchanged

## 2. Delete `transformRemoveAllOfObjectDefaults`

- [x] 2.1 Remove `transformRemoveAllOfObjectDefaults` from `generated/kbapi/transform_schema.go`'s
      `transformers` slice and delete the function
- [x] 2.2 Delete `TestTransformRemoveAllOfObjectDefaults` from
      `generated/kbapi/transform_schema_test.go`
- [x] 2.3 Regenerate and confirm no new build failure is introduced by a multi-`default` `allOf` member
      that the transform previously stripped

## 3. Confirm the two kept transforms are still required and unchanged

- [x] 3.1 Regenerate with `transformUnwrapSingleBranchAnyOf` temporarily disabled and confirm
      `go build ./...` still fails (31 errors, per the issue) — a regression guard that the kept
      transform is not accidentally dead code under `v3`
- [x] 3.2 Regenerate with `transformUnwrapAllOfContainingUnion` temporarily disabled and confirm
      generation still fails with a duplicate-typename error
- [x] 3.3 Restore both transforms unchanged and confirm the `lensxy` unit tests and acceptance tests still pass unmodified

## 4. Verify lenient union decoding under `v3`

- [x] 4.1 Regenerate under `v3` with and without `output-options.lenient-union-accessors` and record how many strict `As*` accessors each produces, and how many the provider calls on Kibana response paths (a maintainer-run regeneration of the real spec at the pinned `github_ref` produced 918 and 72 respectively without the flag, and none with it; treat these as expected values to confirm, not as already verified in this change)
- [x] 4.2 For at least one such variant, add or extend a unit test that decodes a response JSON payload
      containing a property not declared by the matched variant, asserting the `As*` accessor succeeds
      instead of erroring
- [x] 4.3 Confirm the regenerated client with the flag contains no `doesn't allow the property` accessor checks

## 5. Fix the security-detection-rule common-field conversion panic

- [x] 5.1 Regenerate under `v3` and identify which `commonAPIRuleFields` field(s) in `internal/kibana/security_detection_rule/models_common_rule_fields.go` hit the case where the source is an inline anonymous slice and the target is a named slice type (`RequiredFields` is expected, per a maintainer-run regeneration; confirm it rather than assuming it)
- [x] 5.2 Change `buildCommonAPIRuleFields` (`internal/kibana/security_detection_rule/common_props.go`) so that when a common field's source and target are both slices, the whole-slice `ConvertibleTo` check fails and the element types are convertible, it converts element by element — preserving a nil source slice as nil, an empty-but-non-nil source slice as empty-but-non-nil, and every element's values; keep the existing panic when the element types are not convertible
- [x] 5.3 Add unit tests exercising this path directly (a slice of an inline anonymous struct converting to a named slice type), covering: nil source, empty source, a populated source with multiple elements, and a non-convertible element type still failing the conversion check
- [x] 5.4 Confirm `buildCommonRuleProps` (the write-path counterpart in the same file) does not need an
      analogous change — it requires exact pointer-type identity per rule type already and does not
      perform the value conversion `buildCommonAPIRuleFields` does
- [x] 5.5 Run the full `security_detection_rule` unit test suite and confirm no rule type's read path
      panics

## 6. Wire the kbapi transform tests into `make test` and CI

- [x] 6.1 Add a `kbapi-transform-test` target to the root `Makefile` that runs
      `cd generated/kbapi && go test transform_schema.go transform_schema_test.go` (verified in this
      run to work without any `-tags` flag — naming the files explicitly bypasses their
      `//go:build ignore` constraint; see `design.md` Probe A)
- [x] 6.2 Make the `test` target depend on `kbapi-transform-test` alongside `workflow-test` and
      `hook-test`
- [x] 6.3 Add a step to the `unit-test` job in `.github/workflows/provider.yml` that runs
      `make kbapi-transform-test`, positioned and conditioned (e.g. `if: ${{ !cancelled() }}`) so it still runs
      when the job's `go test ./... -skip '^TestAcc'` step fails
- [x] 6.4 Confirm the `unit-test` job's overall result reflects a failure in either step, so the
      existing `gate` job requirement (which gates on the `unit-test` job's result) is unaffected by
      this addition

## 7. Validation

- [x] 7.1 Run `make build` and confirm it succeeds against the regenerated `generated/kbapi/kibana.gen.go`
- [x] 7.2 Run the full `internal/kibana/security_detection_rule` unit test suite
- [x] 7.3 Run `make kbapi-transform-test` and confirm it passes
- [x] 7.4 Run the existing `security_detection_rule` acceptance tests against a live stack, confirming
      every rule type's read path still populates `related_integrations`/`required_fields` (or
      whichever field(s) task 5.1 identifies) with the same values as before this change
- [x] 7.5 Run the `lensxy` unit tests and acceptance tests and confirm no plan diff or shape change versus pre-change behavior
- [x] 7.6 Run the dashboard acceptance tests (panels, SLO, DiscoverSession) and confirm every read path still decodes, since these consume the union accessors affected by `lenient-union-accessors`
