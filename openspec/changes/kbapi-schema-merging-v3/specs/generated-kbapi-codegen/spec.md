## ADDED Requirements

### Requirement: Schema merging behavior is `v3`

`generated/kbapi/oapi-config.yaml` SHALL set `compatibility.schema-merging-behavior: v3`.

#### Scenario: Config opts in to v3

- **WHEN** `generated/kbapi/oapi-config.yaml` is read
- **THEN** `compatibility.schema-merging-behavior` SHALL equal `v3`

### Requirement: `transformRemoveAllOfObjectDefaults` is removed

`generated/kbapi/transform_schema.go` SHALL NOT define or register a
`transformRemoveAllOfObjectDefaults` transform.

#### Scenario: Transform absent from the registered list

- **WHEN** `generated/kbapi/transform_schema.go`'s `transformers` slice is inspected
- **THEN** it SHALL NOT contain `transformRemoveAllOfObjectDefaults`

### Requirement: `transformUnwrapSingleBranchAnyOf` stays registered

`generated/kbapi/transform_schema.go` SHALL keep `transformUnwrapSingleBranchAnyOf` registered in the
`transformers` slice, unchanged. Removing it causes `go build ./...` to fail.

#### Scenario: Drilldown single-branch anyOf still unwraps to an inline struct

- **GIVEN** the pinned Kibana spec's drilldown schema has a single-branch `anyOf` wrapping an `allOf`
- **WHEN** `make -C generated/kbapi all` runs
- **THEN** the generated drilldown item type SHALL be the inline struct `transformUnwrapSingleBranchAnyOf`
  produces, not a generated union type
- **AND** `go build ./...` SHALL succeed

### Requirement: `transformUnwrapAllOfContainingUnion` stays registered

`generated/kbapi/transform_schema.go` SHALL keep `transformUnwrapAllOfContainingUnion` registered in
the `transformers` slice, unchanged and unnarrowed. Removing or narrowing it causes a generation
failure or reshapes the Lens metric/group-by types and fails the `lensxy` unit tests.

#### Scenario: Duplicate-typename case still resolved

- **GIVEN** the pinned Kibana spec's classic field-definition schema is an `allOf` containing an
  `anyOf`/`oneOf` union
- **WHEN** `make -C generated/kbapi all` runs
- **THEN** generation SHALL NOT fail with a duplicate-typename error

#### Scenario: Lens metric and group-by shapes are unaffected

- **GIVEN** the pinned Kibana spec's Lens metric/group-by schemas rely on
  `transformUnwrapAllOfContainingUnion`
- **WHEN** the client is regenerated under `v3`
- **THEN** the Lens metric/group-by `*_Item` types and their `field`/`operation` properties SHALL be
  generated the same as before this change
- **AND** the `lensxy` unit and acceptance tests SHALL pass unmodified

### Requirement: Union decoding tolerates an unknown property

`generated/kbapi/oapi-config.yaml` SHALL set `output-options.lenient-union-accessors: true`. A
generated union type's `As*` accessor SHALL succeed when the decoded JSON contains a property that
neither the requested variant nor any other variant of that union declares, rather than returning an
error for it.

#### Scenario: Unknown property in a Kibana response still decodes

- **GIVEN** a generated union type whose matched variant schema declares `additionalProperties: false`
- **AND** a Kibana API response for that union contains a property not declared by that variant or any
  other variant in the union
- **WHEN** the provider decodes the response and calls the matched variant's `As*` accessor
- **THEN** the accessor SHALL return the decoded variant without error
