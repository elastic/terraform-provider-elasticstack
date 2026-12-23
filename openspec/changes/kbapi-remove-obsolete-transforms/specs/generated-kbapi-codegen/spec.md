## ADDED Requirements

### Requirement: `removeDuplicateOneOfRefs` is removed

`generated/kbapi/transform_schema.go` SHALL NOT define or register a `removeDuplicateOneOfRefs`
transform (or its node-level helper, `removeDuplicateOneOfRefsFromNode`), and
`generated/kbapi/transform_schema_test.go` SHALL NOT contain `TestRemoveDuplicateOneOfRefsFromNode`.

#### Scenario: Transform absent from the registered list

- **WHEN** `generated/kbapi/transform_schema.go`'s `transformers` slice is inspected
- **THEN** it SHALL NOT contain `removeDuplicateOneOfRefs`

#### Scenario: Removal leaves the generated client unchanged

- **GIVEN** the pinned Kibana spec (`generated/kbapi/Makefile`'s `github_ref`)
- **WHEN** `make -C generated/kbapi all` runs with `removeDuplicateOneOfRefs` absent
- **THEN** the regenerated `generated/kbapi/kibana.gen.go` SHALL be byte-identical to the committed
  version (`git diff --exit-code generated/kbapi/kibana.gen.go` reports no change)

### Requirement: `transformRemoveAnyOfWhenOneOfPresent` stays registered with a doc comment recording why

`generated/kbapi/transform_schema.go` SHALL keep `transformRemoveAnyOfWhenOneOfPresent` registered in
the `transformers` slice, unchanged. Disabling it regenerates the es-query rule params types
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
- **AND** it SHALL state the `github_ref` the probe was measured against

### Requirement: `fixVisByValueConfig` stays registered with a doc comment recording why

`generated/kbapi/transform_schema.go` SHALL keep `fixVisByValueConfig` registered in the
`transformers` slice, unchanged. Its doc comment SHALL record that disabling it changes a large part of
the generated client (approximately 14.7k lines) and breaks `go build ./...` (11 errors), and the
`github_ref` those figures were measured against.

#### Scenario: Transform still registered

- **WHEN** `generated/kbapi/transform_schema.go`'s `transformers` slice is inspected
- **THEN** it SHALL contain `fixVisByValueConfig`

#### Scenario: Doc comment records the probe result

- **WHEN** the doc comment directly above `fixVisByValueConfig`'s definition is read
- **THEN** it SHALL state that disabling the transform breaks `go build ./...`
- **AND** it SHALL state the approximate generated-line delta, error count, and `github_ref`

### Requirement: Remaining transforms and provider code are unchanged

This change SHALL NOT modify any other registered transform, any non-generated provider code, or any
Terraform-schema-visible behavior. After it is applied, `make kbapi-transform-test` and
`go build ./...` SHALL pass.

#### Scenario: Transform tests and build pass

- **WHEN** `make kbapi-transform-test` and `go build ./...` run after the change is applied
- **THEN** both SHALL succeed
