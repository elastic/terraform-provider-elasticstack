## MODIFIED Requirements

### Requirement: Kafka connection_type constraint (REQ-012)

The `kafka.connection_type` attribute SHALL only be accepted when `kafka.auth_type` equals `"none"`. The schema validator SHALL enforce this constraint. When the Fleet API response has an `auth_type` other than `"none"`, the resource SHALL set `kafka.connection_type` to null in state after create, update, read and import, whatever the response contains, because Fleet keeps a `connection_type` saved outside Terraform on updates that omit it.

#### Scenario: connection_type with non-none auth_type

- GIVEN `kafka.auth_type = "user_pass"` and `kafka.connection_type` is set
- WHEN the resource is configured
- THEN schema validation SHALL return an error

#### Scenario: connection_type saved outside Terraform with non-none auth_type

- GIVEN a Kafka output with `auth_type = "user_pass"` whose Fleet response contains `connection_type = "plaintext"`
- WHEN the resource reads the output
- THEN `kafka.connection_type` SHALL be null in state

#### Scenario: connection_type read for auth_type none

- GIVEN a Kafka output with `auth_type = "none"` whose Fleet response contains `connection_type = "encryption"`
- WHEN the resource reads the output
- THEN Terraform state SHALL contain `kafka.connection_type = "encryption"`
