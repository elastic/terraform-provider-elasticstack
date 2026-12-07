# Spec Delta

## ADDED Requirements

### Requirement: Strict-create family on the Kibana envelope

`KibanaResourceOptions[T]` SHALL accept a strict-create family (A, B, C or D; the zero value means unset), exposed by the envelope through the `WithStrictCreateFamily` interface. When strict create is enabled and an envelope resource with an unset family is created or planned for creation, the envelope SHALL return an error diagnostic and SHALL NOT invoke the create callback.

#### Scenario: Family reported by the envelope

- **GIVEN** a resource built with `NewKibanaResource` and family B
- **WHEN** the registry test asks the resource for its family
- **THEN** the resource reports family B

#### Scenario: Unset family fails closed

- **GIVEN** strict create is enabled
- **AND** a Kibana envelope resource whose options leave the family unset
- **WHEN** the resource is created
- **THEN** the envelope returns an error diagnostic
- **AND** the create callback is not invoked

### Requirement: Create-time existence check in the Kibana envelope

When strict create is enabled and the family is A or B, the envelope's `Create` SHALL, after resolving the scoped client and before invoking the create callback, invoke the read callback with the planned resource id, space id and model when the resource id is non-empty and the model does not opt into adoption. A found object SHALL produce the "already exists" error; a read error SHALL fail closed. In both cases the create callback SHALL NOT be invoked. `Update` SHALL NOT run this check.

#### Scenario: Object found in the planned space

- **GIVEN** strict create is enabled and the family is B
- **AND** the read callback reports the object `latency` found in space `ops`
- **WHEN** `Create` runs
- **THEN** the envelope returns the "already exists" error naming `latency` and space `ops`
- **AND** the create callback is not invoked

#### Scenario: Empty optional id

- **GIVEN** strict create is enabled and the family is B
- **AND** the planned resource id is empty because the server generates it
- **WHEN** `Create` runs
- **THEN** the read callback is not invoked before the create callback

#### Scenario: Read error fails closed

- **GIVEN** strict create is enabled and the family is A
- **AND** the read callback returns an error diagnostic
- **WHEN** `Create` runs
- **THEN** the envelope returns an error diagnostic including the read's diagnostics
- **AND** the create callback is not invoked

#### Scenario: Strict create disabled

- **GIVEN** strict create is disabled
- **WHEN** `Create` runs
- **THEN** the read callback is not invoked before the create callback

### Requirement: Plan-time existence check in the Kibana envelope

The envelope SHALL implement `ModifyPlan`. With strict create enabled, a family of A or B, no prior state, and a non-null plan, it SHALL read the object unless a skip condition applies (next requirement). Found SHALL produce the "already exists" error; a read error SHALL fail closed. Otherwise the plan is unchanged, apart from the unset-family error.

#### Scenario: Out-of-state object at plan time

- **GIVEN** strict create is enabled and the family is B
- **AND** there is no prior state and the resource id and space are known
- **AND** the read callback reports the object found
- **WHEN** `ModifyPlan` runs
- **THEN** it returns the "already exists" error

#### Scenario: Adoption opt-in

- **GIVEN** strict create is enabled
- **AND** the planned model opts into adoption (the data view's `override = true`)
- **WHEN** `ModifyPlan` and `Create` run for an existing object
- **THEN** neither runs the existence check

#### Scenario: Unknown adoption opt-in at plan time

- **GIVEN** strict create is enabled and the family is B
- **AND** the data view's `override` value is unknown in the plan
- **WHEN** `ModifyPlan` runs
- **THEN** the read callback is not invoked
- **AND** the create-time check decides at apply

#### Scenario: Unknown space or connection

- **GIVEN** strict create is enabled and the family is B
- **AND** the space id or the `kibana_connection` block is unknown in the plan
- **WHEN** `ModifyPlan` runs
- **THEN** the read callback is not invoked and no diagnostic is returned

### Requirement: Plan-time check skip conditions

The envelope's plan-time check SHALL NOT read the object when the resource id is unknown or empty, the space id or the `kibana_connection` block is unknown, the model opts into adoption or its opt-in value is unknown, or a recorded identity matches the planned one (see the replacement requirement). The create-time check still applies at apply.

#### Scenario: Skip leaves the plan unchanged

- **GIVEN** strict create is enabled and the family is A
- **AND** one skip condition holds
- **WHEN** `ModifyPlan` runs
- **THEN** the read callback is not invoked and no diagnostic is returned

### Requirement: Same-identity replacement recognised in the Kibana envelope

With strict create enabled, when `ModifyPlan` runs with a prior state, the envelope SHALL record the managed object's resource id and space id in the resource's private state. When `ModifyPlan` later runs with no prior state and the recorded identity equals the planned one, it SHALL skip the existence check. When they differ, it SHALL check. `Create` SHALL remove the recorded identity and SHALL NOT use it to skip the create-time check.

#### Scenario: Create half of a same-identity replacement

- **GIVEN** strict create is enabled and the family is B
- **AND** `ModifyPlan` ran with a prior state for `latency` in space `ops` in the same plan
- **WHEN** `ModifyPlan` runs with no prior state for `latency` in space `ops`
- **THEN** the read callback is not invoked and no diagnostic is returned

#### Scenario: Replacement into another space

- **GIVEN** strict create is enabled and the family is B
- **AND** the recorded identity is `latency` in space `ops`
- **WHEN** `ModifyPlan` runs with no prior state for `latency` in space `dev`
- **THEN** the read callback is invoked for `latency` in space `dev`

### Requirement: Wrappers with their own `ModifyPlan` call the Kibana envelope's

A resource that embeds the Kibana envelope and implements its own `ModifyPlan` SHALL call the envelope's `ModifyPlan` first and SHALL return when it produced an error. This applies to `alerting_rule`, `alerting_v2_rule`, `space`, `install_prebuilt_rules`, `fleet_custom_integration` and `fleet_agent_download_source`.

#### Scenario: Wrapper plan fails on an out-of-state object

- **GIVEN** strict create is enabled
- **AND** a Kibana space `ops` exists but not in state
- **WHEN** the `kibana_space` resource plans the creation of `ops`
- **THEN** the plan fails with the "already exists" error
