## 1. Remove `removeDuplicateOneOfRefs`

- [ ] 1.1 Delete `removeDuplicateOneOfRefs` and `removeDuplicateOneOfRefsFromNode` from
      `generated/kbapi/transform_schema.go` and remove the registration in the `transformers` slice
- [ ] 1.2 Delete `TestRemoveDuplicateOneOfRefsFromNode` from `generated/kbapi/transform_schema_test.go`
- [ ] 1.3 Confirm `removeDuplicateOneOfRefs`, `removeDuplicateOneOfRefsFromNode` and
      `TestRemoveDuplicateOneOfRefsFromNode` no longer appear anywhere under `generated/kbapi/`
- [ ] 1.4 Run `make -C generated/kbapi transform generate` and confirm
      `git diff --exit-code generated/kbapi/kibana.gen.go` reports no change

## 2. Document `transformRemoveAnyOfWhenOneOfPresent`

- [ ] 2.1 Add a doc comment above `transformRemoveAnyOfWhenOneOfPresent` stating that disabling it
      reshapes `KibanaHTTPAPIsEsQueryCreateRuleBodyAlerting.Params.*`, which
      `internal/kibana/alertingrule/validate.go` references, and naming the `github_ref` probed
      (the SHA is recorded in `design.md`; use the current `generated/kbapi/Makefile` value)
- [ ] 2.2 Leave the registration and function body unchanged

## 3. Document `fixVisByValueConfig`

- [ ] 3.1 Extend `fixVisByValueConfig`'s existing doc comment with the probe result (about 12.2k
      generated lines changed, added plus removed per `git diff --numstat`; `go build ./...` fails
      with 11 errors) and the `github_ref` it was
      measured against

## 4. Validate

- [ ] 4.1 Run `make -C generated/kbapi transform generate` and `go build ./...` with tasks 1-3 applied
- [ ] 4.2 Run `make kbapi-transform-test` and confirm it passes with the deleted test removed
- [ ] 4.3 Run `openspec validate kbapi-remove-obsolete-transforms --type change`
