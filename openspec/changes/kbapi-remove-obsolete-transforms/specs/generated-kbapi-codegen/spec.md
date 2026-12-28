## ADDED Requirements

### Requirement: `removeDuplicateOneOfRefs` is removed

`generated/kbapi/transform_schema.go` SHALL NOT define or register a `removeDuplicateOneOfRefs`
transform (or its node-level helper, `removeDuplicateOneOfRefsFromNode`), and
`generated/kbapi/transform_schema_test.go` SHALL NOT contain `TestRemoveDuplicateOneOfRefsFromNode`.

#### Scenario: Transform absent from the registered list

- **WHEN** `generated/kbapi/transform_schema.go`'s `transformers` slice is inspected
- **THEN** it SHALL NOT contain `removeDuplicateOneOfRefs`

#### Scenario: Symbols absent from the package

- **WHEN** `generated/kbapi/` is searched for `removeDuplicateOneOfRefs`,
  `removeDuplicateOneOfRefsFromNode` and `TestRemoveDuplicateOneOfRefsFromNode`
- **THEN** none SHALL be found

#### Scenario: Removal leaves the generated client unchanged

- **GIVEN** the pinned Kibana spec (`generated/kbapi/Makefile`'s `github_ref`)
- **WHEN** `make -C generated/kbapi transform generate` runs with `removeDuplicateOneOfRefs` absent
- **THEN** the regenerated `generated/kbapi/kibana.gen.go` SHALL be byte-identical to the committed
  version (`git diff --exit-code generated/kbapi/kibana.gen.go` reports no change)

### Requirement: `transformRemoveAnyOfWhenOneOfPresent` is registered and documented

`generated/kbapi/transform_schema.go` SHALL register `transformRemoveAnyOfWhenOneOfPresent` in the
`transformers` slice. Disabling it regenerates the es-query rule params types
(`KibanaHTTPAPIsEsQueryCreateRuleBodyAlerting.Params.*`) with a different shape, and
`internal/kibana/alertingrule/validate.go` builds its es-query params validator from
`kbapi.KibanaHTTPAPIsEsQueryCreateRuleBodyAlerting`. The definition's doc comment SHALL state this
reason.

#### Scenario: Transform still registered

- **WHEN** `generated/kbapi/transform_schema.go`'s `transformers` slice is inspected
- **THEN** it SHALL contain `transformRemoveAnyOfWhenOneOfPresent`

#### Scenario: Doc comment records the blocker

- **WHEN** the doc comment directly above `transformRemoveAnyOfWhenOneOfPresent`'s definition is read
- **THEN** it SHALL name `KibanaHTTPAPIsEsQueryCreateRuleBodyAlerting` (the provider-referenced type
  whose generated shape changes) and `internal/kibana/alertingrule/validate.go`
- **AND** it SHALL record the `github_ref` the probe was measured against

### Requirement: `fixVisByValueConfig` is registered and documented

`generated/kbapi/transform_schema.go` SHALL register `fixVisByValueConfig` in the `transformers` slice.
Its doc comment SHALL record that disabling it changes a large part of the generated client
(approximately 11.9k lines, added plus removed per `git diff --numstat`) and breaks `go build ./...`
(35 errors under `-gcflags=-e`), and the `github_ref` those figures were measured against.

#### Scenario: Transform registered

- **WHEN** `generated/kbapi/transform_schema.go`'s `transformers` slice is inspected
- **THEN** it SHALL contain `fixVisByValueConfig`

#### Scenario: Doc comment records the probe result

- **WHEN** the doc comment directly above `fixVisByValueConfig`'s definition is read
- **THEN** it SHALL state that disabling the transform breaks `go build ./...`
- **AND** it SHALL state the approximate generated-line delta, error count, and `github_ref`

### Requirement: Transform tests and build pass

`make kbapi-transform-test` and `go build ./...` SHALL pass with the registered transforms above.

#### Scenario: Transform tests and build pass

- **WHEN** `make kbapi-transform-test` and `go build ./...` run
- **THEN** both SHALL succeed
