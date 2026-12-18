## 1. Remove `removeDuplicateOneOfRefs`

- [ ] 1.1 Delete `removeDuplicateOneOfRefs` and `removeDuplicateOneOfRefsFromNode` from
      `generated/kbapi/transform_schema.go` and remove the registration in the `transformers` slice
- [ ] 1.2 Delete `TestRemoveDuplicateOneOfRefsFromNode` from `generated/kbapi/transform_schema_test.go`
- [ ] 1.3 Regenerate against the pinned `github_ref` and confirm `kibana.gen.go` is byte-identical to
      the version generated with the transform present (re-confirm design.md's recorded probe result)

## 2. Decide `transformRemoveAnyOfWhenOneOfPresent`

- [ ] 2.1 Regenerate with `transformRemoveAnyOfWhenOneOfPresent` disabled and capture the diff
- [ ] 2.2 Check whether any changed or removed type name in the diff is referenced under `internal/`
- [ ] 2.3 Run the kbapi transform unit tests and `go test ./... -skip '^TestAcc'` with the transform
      disabled
- [ ] 2.4 If 2.2 and 2.3 are both clean: delete `transformRemoveAnyOfWhenOneOfPresent`,
      `removeAnyOfWhenOneOfPresent`, and its registration from `transform_schema.go`, and delete
      `TestTransformRemoveAnyOfWhenOneOfPresent` from `transform_schema_test.go`
- [ ] 2.5 Otherwise: leave the transform registered and unchanged, and add a doc comment above its
      definition naming the specific type or test that blocked removal

## 3. Document `fixVisByValueConfig`

- [ ] 3.1 Add a line to `fixVisByValueConfig`'s existing doc comment recording that disabling it
      changes approximately 14.7k generated lines and breaks `go build ./...` with 11 errors

## 4. Validate

- [ ] 4.1 Run `make -C generated/kbapi transform generate` and `go build ./...` with the final set of
      changes from tasks 1-3 applied together
- [ ] 4.2 Run `make kbapi-transform-test` (or `make -C generated/kbapi test`) and confirm it passes
      with the deleted test(s) removed
