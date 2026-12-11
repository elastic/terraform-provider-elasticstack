# Spec Delta

## ADDED Requirements

### Requirement: Strict-create family on the Elasticsearch envelope

`ElasticsearchResourceOptions[T]` SHALL accept a strict-create family (A, B, C or D; the zero value means unset). The envelope SHALL expose it through the `WithStrictCreateFamily` interface. When strict create is enabled and an envelope resource with an unset family is created or planned for creation, the envelope SHALL return an error diagnostic and SHALL NOT invoke the create callback.

#### Scenario: Family reported by the envelope

- **GIVEN** a resource built with `NewElasticsearchResource` and family A
- **WHEN** the registry test asks the resource for its family
- **THEN** the resource reports family A

#### Scenario: Unset family fails closed

- **GIVEN** strict create is enabled
- **AND** an envelope resource whose options leave the family unset
- **WHEN** the resource is created
- **THEN** the envelope returns an error diagnostic
- **AND** the create callback is not invoked

### Requirement: Create-time existence check in the Elasticsearch envelope

When strict create is enabled and the family is A or B, the envelope's `Create` SHALL, before invoking the create callback, invoke the read callback with the write identity and the planned model. A found object SHALL produce the "already exists" error; read error diagnostics SHALL fail closed. In both cases it SHALL NOT invoke the create callback. A not-found result without error diagnostics means the object is absent. `Update` SHALL NOT run this check.

#### Scenario: Object found

- **GIVEN** strict create is enabled and the family is A
- **AND** the read callback reports the object found for the write identity
- **WHEN** `Create` runs
- **THEN** the envelope returns the "already exists" error
- **AND** the create callback is not invoked

#### Scenario: Object not found

- **GIVEN** strict create is enabled and the family is B
- **AND** the read callback reports the object not found
- **WHEN** `Create` runs
- **THEN** the create callback is invoked as without strict create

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

#### Scenario: Empty optional write identity

- **GIVEN** strict create is enabled and the family is A
- **AND** the model allows an empty write identity on create and the identity is empty
- **WHEN** `Create` runs
- **THEN** no existence check runs and the create callback is invoked

### Requirement: Plan-time existence check in the Elasticsearch envelope

The envelope SHALL implement `ModifyPlan`. With strict create enabled, a family of A or B, no prior state, and a non-null plan, it SHALL read the object unless a skip condition applies (next requirement). Found SHALL produce the "already exists" error; a read error SHALL fail closed. Otherwise the plan is unchanged, apart from the unset-family error.

#### Scenario: Out-of-state object at plan time

- **GIVEN** strict create is enabled and the family is A
- **AND** there is no prior state and the write identity is known
- **AND** the read callback reports the object found
- **WHEN** `ModifyPlan` runs
- **THEN** it returns the "already exists" error

#### Scenario: Unknown identity or connection

- **GIVEN** strict create is enabled and the family is A
- **AND** the write identity or the `elasticsearch_connection` block is unknown in the plan
- **WHEN** `ModifyPlan` runs
- **THEN** the read callback is not invoked and no diagnostic is returned

#### Scenario: Destroy plan

- **GIVEN** strict create is enabled
- **WHEN** `ModifyPlan` runs for a destroy (null plan)
- **THEN** the read callback is not invoked and no diagnostic is returned

### Requirement: Plan-time check skip conditions

The envelope's plan-time check SHALL NOT read the object when the write identity is unknown or empty, the `elasticsearch_connection` block is unknown, the model opts into adoption or its opt-in value is unknown, or a recorded identity matches the planned one (see the replacement requirement). The create-time check still applies at apply.

#### Scenario: Skip leaves the plan unchanged

- **GIVEN** strict create is enabled and the family is A
- **AND** one skip condition holds
- **WHEN** `ModifyPlan` runs
- **THEN** the read callback is not invoked and no diagnostic is returned

### Requirement: Same-identity replacement recognised in the Elasticsearch envelope

With strict create enabled, when `ModifyPlan` runs with a prior state, the envelope SHALL record the managed object's identity in the resource's private state. When `ModifyPlan` later runs with no prior state and the recorded identity equals the planned identity, it SHALL skip the existence check. When the identities differ, it SHALL check. `Create` SHALL remove the recorded identity from private state and SHALL NOT use it to skip the create-time check.

#### Scenario: Create half of a same-identity replacement

- **GIVEN** strict create is enabled and the family is A
- **AND** `ModifyPlan` ran with a prior state for identity `logs-a` in the same plan
- **WHEN** `ModifyPlan` runs with no prior state and planned identity `logs-a`
- **THEN** the read callback is not invoked and no diagnostic is returned

#### Scenario: Replacement to another identity

- **GIVEN** strict create is enabled and the family is A
- **AND** the recorded identity is `logs-a`
- **WHEN** `ModifyPlan` runs with no prior state and planned identity `logs-b`
- **THEN** the read callback is invoked for `logs-b`

#### Scenario: Recorded identity does not survive create

- **GIVEN** strict create is enabled
- **AND** the planned private state carries a recorded identity
- **WHEN** `Create` succeeds
- **THEN** the resulting private state no longer carries the recorded identity

### Requirement: Wrappers with their own `ModifyPlan` call the Elasticsearch envelope's

A resource that embeds the Elasticsearch envelope and implements its own `ModifyPlan` SHALL call the envelope's `ModifyPlan` first and SHALL return when it produced an error. This applies to `index`, `component_template`, `index_template`, `index_alias` and `connector`. `index`, which replaces the envelope's `Create`, SHALL run the same create-time check unless `use_existing` is true.

#### Scenario: Wrapper plan fails on an out-of-state object

- **GIVEN** strict create is enabled
- **AND** an index template `tpl` exists on the cluster but not in state
- **WHEN** the `elasticsearch_index_template` resource plans the creation of `tpl`
- **THEN** the plan fails with the "already exists" error

#### Scenario: Index with use_existing

- **GIVEN** strict create is enabled
- **AND** an index `logs-a` exists and the resource sets `use_existing = true`
- **WHEN** the `elasticsearch_index` resource plans and creates `logs-a`
- **THEN** neither check fails and the index is adopted

### Requirement: Exempt wrappers in the Elasticsearch envelope

For a wrapper of the Elasticsearch envelope whose family is C or D, the envelope's `ModifyPlan` SHALL make no existence lookup and SHALL leave the plan unchanged. The five wrappers named above are all checked (family A or B).

#### Scenario: Wrapper of an exempt family

- **GIVEN** strict create is enabled
- **AND** a resource of family D embeds the Elasticsearch envelope and implements its own `ModifyPlan`
- **WHEN** its `ModifyPlan` runs for a creation
- **THEN** the read callback is not invoked
- **AND** the plan is the same as with strict create disabled

### Requirement: Write callbacks learn about strict create

On `Create` with strict create enabled, `WriteRequest[T]` SHALL tell the create callback that strict create is on, so that a callback can use the API's create-only mode. On `Update`, and when strict create is disabled, it SHALL report it off.

#### Scenario: Strict create flag on create

- **GIVEN** strict create is enabled
- **WHEN** `Create` invokes the create callback
- **THEN** the write request reports strict create on

#### Scenario: Flag off on update

- **GIVEN** strict create is enabled
- **WHEN** `Update` invokes the update callback
- **THEN** the write request reports strict create off
