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

When strict create is enabled and the family is A or B, the envelope's `Create` SHALL, before invoking the create callback, look the object up by its create-safe identity and planned space, unless that identity is empty or the model opts into adoption. A found object SHALL produce the "already exists" error and a lookup error SHALL fail closed; in both cases the create callback SHALL NOT be invoked. A not-found result without error means the object is absent. `Update` SHALL NOT run this check.

#### Scenario: Object found in the planned space

- **GIVEN** strict create is enabled and the family is B
- **AND** the read callback reports the object `latency` found in space `ops`
- **WHEN** `Create` runs
- **THEN** the envelope returns the "already exists" error naming `latency` and space `ops`
- **AND** the create callback is not invoked

#### Scenario: Empty optional id

- **GIVEN** strict create is enabled and the family is B
- **AND** the create-safe identity is empty because the optional id is not set and the server generates it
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

### Requirement: Create-safe identity in the Kibana envelope

When a resource defines a create-safe identity (an identity taken from its configured attributes), the envelope SHALL use it, instead of the resource id it uses for Read, Update and Delete, for the plan-time check, the create-time check and the recorded identity of a managed object. It SHALL NOT change the plan, the requests or the state.

#### Scenario: Computed id unknown, configured id known at plan time

- **GIVEN** strict create is enabled and the family is B
- **AND** the resource's own id is computed and unknown in the plan
- **AND** its create-safe identity gives the configured id `logs`
- **WHEN** `ModifyPlan` runs with no prior state
- **THEN** the object is looked up as `logs` in the planned space

#### Scenario: Configured id used at create time

- **GIVEN** strict create is enabled and the family is B
- **AND** the resource's own id is unknown in the plan and its create-safe identity gives `logs`
- **AND** the lookup reports `logs` found
- **WHEN** `Create` runs
- **THEN** the envelope returns the "already exists" error naming `logs`
- **AND** the create callback is not invoked

### Requirement: Existence override in the Kibana envelope

When a resource defines an existence override, the envelope SHALL use it instead of the read callback for the plan-time and create-time checks. When strict create is disabled, the existence override SHALL NOT be invoked.

#### Scenario: Existence override replaces the read callback

- **GIVEN** strict create is enabled and the family is B
- **AND** the resource defines an existence override
- **WHEN** `ModifyPlan` or `Create` checks the object
- **THEN** the existence override is invoked and the read callback is not

### Requirement: Import id taken from the found object in the Kibana envelope

When the object is found, the lookup (read callback or existence override) SHALL return what the import id is built from, taken from the found object, such as its server-generated id. The "already exists" error SHALL give the import id of the found object, without another lookup.

#### Scenario: Import id of the found object

- **GIVEN** strict create is enabled and the family is B
- **AND** the create-safe identity is the configured id `allowlist` in space `ops`
- **AND** the existence override finds an object `allowlist` whose server-generated id is `9f2c41d0`
- **WHEN** `ModifyPlan` or `Create` returns the "already exists" error
- **THEN** the error gives the import id built from `9f2c41d0` in space `ops`, not from `allowlist`
- **AND** the existence override is invoked once for that check

### Requirement: Plan-time existence check in the Kibana envelope

The envelope SHALL implement `ModifyPlan`. With strict create enabled, a family of A or B, no prior state, and a non-null plan, it SHALL read the object unless a skip condition applies (next requirement). Found SHALL produce the "already exists" error; a read error SHALL fail closed. Otherwise the plan is unchanged, apart from the unset-family error.

#### Scenario: Out-of-state object at plan time

- **GIVEN** strict create is enabled and the family is B
- **AND** there is no prior state and the create-safe identity and space are known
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

The envelope's plan-time check SHALL NOT read the object when the create-safe identity is unknown or empty, the space id or the `kibana_connection` block is unknown, the model opts into adoption or its opt-in value is unknown, or a recorded identity matches the planned one (see the replacement requirement). The create-time check still applies at apply.

#### Scenario: Skip leaves the plan unchanged

- **GIVEN** strict create is enabled and the family is A
- **AND** one skip condition holds
- **WHEN** `ModifyPlan` runs
- **THEN** the read callback is not invoked and no diagnostic is returned

### Requirement: Same-identity replacement recognised in the Kibana envelope

With strict create enabled, when `ModifyPlan` runs with a prior state, the envelope SHALL record the managed object's create-safe identity and space id in the resource's private state. When `ModifyPlan` later runs with no prior state and the recorded identity equals the planned one, it SHALL skip the existence check. When they differ, it SHALL check. `Create` SHALL remove the recorded identity and SHALL NOT use it to skip the create-time check.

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

A resource that embeds the Kibana envelope and implements its own `ModifyPlan` SHALL call the envelope's `ModifyPlan` first and SHALL return when it produced an error. This applies to `alerting_rule`, `alerting_v2_rule`, `space`, `install_prebuilt_rules`, `fleet_custom_integration` and `fleet_agent_download_source`. For a wrapper of family C or D (`install_prebuilt_rules`, `fleet_custom_integration`), that call SHALL make no lookup and leave the plan unchanged.

#### Scenario: Wrapper plan fails on an out-of-state object

- **GIVEN** strict create is enabled
- **AND** a Kibana space `ops` exists but not in state
- **WHEN** the `kibana_space` resource plans the creation of `ops`
- **THEN** the plan fails with the "already exists" error

#### Scenario: Exempt wrapper plans unchanged

- **GIVEN** strict create is enabled
- **AND** the `install_prebuilt_rules` resource (family D) is planned for creation
- **WHEN** its `ModifyPlan` runs
- **THEN** no existence lookup is made
- **AND** the plan is the same as with strict create disabled
