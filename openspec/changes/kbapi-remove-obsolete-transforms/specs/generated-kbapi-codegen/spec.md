## ADDED Requirements

### Requirement: `removeDuplicateOneOfRefs` is removed

`generated/kbapi/transform_schema.go` SHALL NOT define or register a `removeDuplicateOneOfRefs`
transform (or its node-level helper, `removeDuplicateOneOfRefsFromNode`).

#### Scenario: Transform absent from the registered list

- **WHEN** `generated/kbapi/transform_schema.go`'s `transformers` slice is inspected
- **THEN** it SHALL NOT contain `removeDuplicateOneOfRefs`

#### Scenario: Removal is a no-op for the generated client

- **GIVEN** the pinned Kibana spec (`generated/kbapi/Makefile`'s `github_ref`)
- **WHEN** `make -C generated/kbapi all` runs with `removeDuplicateOneOfRefs` absent
- **THEN** the regenerated `generated/kbapi/kibana.gen.go` SHALL be byte-identical to the version
  generated with the transform present

### Requirement: `transformRemoveAnyOfWhenOneOfPresent` removal is conditional on a no-impact check

`generated/kbapi/transform_schema.go` SHALL delete `transformRemoveAnyOfWhenOneOfPresent` only if
regenerating with it disabled (a) changes no type that `internal/` code references and (b) leaves the
kbapi transform unit tests and `go test ./... -skip '^TestAcc'` passing unmodified. If either check
fails, the transform SHALL stay registered, unchanged, with a doc comment naming the specific type or
test that failed.

#### Scenario: Diff is provider-inert and tests pass — transform removed

- **GIVEN** the pinned Kibana spec
- **WHEN** `generated/kbapi/kibana.gen.go` is regenerated with `transformRemoveAnyOfWhenOneOfPresent`
  disabled
- **AND** none of the changed or removed type names in the diff are referenced under `internal/`
- **AND** the kbapi transform unit tests and `go test ./... -skip '^TestAcc'` pass unmodified
- **THEN** `transformRemoveAnyOfWhenOneOfPresent` and its registration SHALL be deleted from
  `generated/kbapi/transform_schema.go`

#### Scenario: Diff touches a referenced type or breaks a test — transform kept and documented

- **GIVEN** the pinned Kibana spec
- **WHEN** `generated/kbapi/kibana.gen.go` is regenerated with `transformRemoveAnyOfWhenOneOfPresent`
  disabled
- **AND** at least one changed or removed type in the diff is referenced under `internal/`, or the
  kbapi transform unit tests or `go test ./... -skip '^TestAcc'` fail
- **THEN** `transformRemoveAnyOfWhenOneOfPresent` SHALL remain registered in the `transformers` slice,
  unchanged
- **AND** a doc comment above its definition SHALL name the specific type or test whose breakage
  blocked removal

### Requirement: `fixVisByValueConfig` stays registered with a doc comment recording why

`generated/kbapi/transform_schema.go` SHALL keep `fixVisByValueConfig` registered in the
`transformers` slice, unchanged. Its doc comment SHALL record that disabling it changes approximately
14.7k generated lines and breaks `go build ./...` with 11 errors.

#### Scenario: Transform still registered

- **WHEN** `generated/kbapi/transform_schema.go`'s `transformers` slice is inspected
- **THEN** it SHALL contain `fixVisByValueConfig`

#### Scenario: Doc comment records the probe result

- **WHEN** the doc comment directly above `fixVisByValueConfig`'s definition is read
- **THEN** it SHALL state that disabling the transform changes approximately 14.7k generated lines and
  breaks `go build ./...` with 11 errors
