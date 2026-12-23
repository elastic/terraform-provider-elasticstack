## 1. Remove `removeDuplicateOneOfRefs`

- [x] 1.1 Delete `removeDuplicateOneOfRefs` and `removeDuplicateOneOfRefsFromNode` from
      `generated/kbapi/transform_schema.go` and remove the registration in the `transformers` slice
- [x] 1.2 Delete `TestRemoveDuplicateOneOfRefsFromNode` from `generated/kbapi/transform_schema_test.go`
- [x] 1.3 Confirm `removeDuplicateOneOfRefs`, `removeDuplicateOneOfRefsFromNode` and
      `TestRemoveDuplicateOneOfRefsFromNode` no longer appear anywhere under `generated/kbapi/`
- [x] 1.4 Run `make -C generated/kbapi transform generate` and confirm
      `git diff --exit-code generated/kbapi/kibana.gen.go` reports no change

## 2. Document `transformRemoveAnyOfWhenOneOfPresent`

- [x] 2.1 Add a doc comment above `transformRemoveAnyOfWhenOneOfPresent` stating that disabling it
      reshapes `KibanaHTTPAPIsEsQueryCreateRuleBodyAlerting.Params.*`, which
      `internal/kibana/alertingrule/validate.go` references, and naming the `github_ref` probed
      (re-measured against the current `generated/kbapi/Makefile` value, `544dfcf1…`, not the SHA recorded in `design.md`)
- [x] 2.2 Leave the registration and function body unchanged

## 3. Document `fixVisByValueConfig`

- [x] 3.1 Extend `fixVisByValueConfig`'s existing doc comment with the probe result (about 11.9k
      generated lines changed, added plus removed per `git diff --numstat`; `go build ./...` fails
      with 35 errors under `-gcflags=-e`) and the `github_ref` it was
      measured against

## 4. Validate

- [x] 4.1 Run `make -C generated/kbapi transform generate` and `go build ./...` with tasks 1-3 applied
- [x] 4.2 Run `make kbapi-transform-test` and confirm it passes with the deleted test removed
- [x] 4.3 Run `openspec validate kbapi-remove-obsolete-transforms --type change`
