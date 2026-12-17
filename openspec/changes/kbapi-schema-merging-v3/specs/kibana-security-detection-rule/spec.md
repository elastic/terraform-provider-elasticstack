## ADDED Requirements

### Requirement: Common rule field conversion tolerates slice types that are only element-convertible

When `buildCommonAPIRuleFields` copies a common slice-of-struct field from a rule type's generated API
response struct, it SHALL convert the slice element by element instead of panicking when the source
and destination slice types are not convertible as a whole (for example an inline anonymous
struct element type versus a named element type) but their element types are convertible.

#### Scenario: Nil slice stays nil

- **GIVEN** a rule type's response struct has a `nil` value for a common slice field
- **WHEN** `buildCommonAPIRuleFields` builds the common fields for that rule
- **THEN** the corresponding field on the result SHALL be `nil`, not an empty slice

#### Scenario: Empty slice stays empty, not nil

- **GIVEN** a rule type's response struct has a non-`nil`, zero-length value for a common slice field
- **WHEN** `buildCommonAPIRuleFields` builds the common fields for that rule
- **THEN** the corresponding field on the result SHALL be non-`nil` and zero-length

#### Scenario: Anonymous element struct converts to a named element type without panicking

- **GIVEN** a rule type's generated response struct declares a common slice field with an inline
  anonymous struct element type
- **AND** the shared common field uses a named slice type whose element type is convertible from it
- **WHEN** `buildCommonAPIRuleFields` builds the common fields for that rule
- **THEN** it SHALL NOT panic
- **AND** every element's field values SHALL be present and correct on the resulting slice

#### Scenario: Non-convertible element types still fail loudly

- **GIVEN** a common slice field whose source and destination element types are not convertible
- **WHEN** `buildCommonAPIRuleFields` builds the common fields
- **THEN** it SHALL panic with a type-mismatch message rather than silently dropping the field
