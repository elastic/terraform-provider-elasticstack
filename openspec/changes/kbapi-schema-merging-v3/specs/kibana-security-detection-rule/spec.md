## ADDED Requirements

### Requirement: Common rule field conversion tolerates divergent per-rule-type slice shapes

When `buildCommonAPIRuleFields` copies a common slice-of-struct field from a rule type's generated API
response struct, it SHALL convert the slice element by element instead of panicking when the source
and destination element struct types are not directly convertible as whole slices.

#### Scenario: Nil slice stays nil

- **GIVEN** a rule type's response struct has a `nil` value for a common slice field
- **WHEN** `buildCommonAPIRuleFields` builds the common fields for that rule
- **THEN** the corresponding field on the result SHALL be `nil`, not an empty slice

#### Scenario: Empty slice stays empty, not nil

- **GIVEN** a rule type's response struct has a non-`nil`, zero-length value for a common slice field
- **WHEN** `buildCommonAPIRuleFields` builds the common fields for that rule
- **THEN** the corresponding field on the result SHALL be non-`nil` and zero-length

#### Scenario: Divergent element struct shapes convert without panicking

- **GIVEN** two rule types whose generated response structs use different (but field-convertible)
  anonymous struct types for the same common slice field
- **WHEN** `buildCommonAPIRuleFields` builds the common fields for either rule type
- **THEN** it SHALL NOT panic
- **AND** every element's field values SHALL be present and correct on the resulting slice
