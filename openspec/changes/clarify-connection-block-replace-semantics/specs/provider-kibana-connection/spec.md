## ADDED Requirements

### Requirement: A configured `kibana_connection` replaces provider-level Kibana settings

When an entity's `kibana_connection` block is configured, the factory SHALL build the resulting
`*clients.KibanaScopedClient` (Kibana OpenAPI, SLO, and Fleet) exclusively from that block's fields
(plus any applicable environment-variable overrides). The factory SHALL NOT merge any field from
the provider-level `kibana` block into a configured `kibana_connection`.

#### Scenario: Partial connection block does not inherit provider endpoints

- **GIVEN** a provider-level `kibana` block with `endpoints`, `username`, and `password` set
- **WHEN** an entity configures `kibana_connection` with only `headers` and no `endpoints`
- **THEN** the factory SHALL NOT use the provider-level `endpoints`, `username`, or `password` when
  resolving that entity's scoped Kibana client

#### Scenario: Complete connection block is fully self-contained

- **GIVEN** no `KIBANA_*` or `FLEET_*` environment variable is set
- **AND** a provider-level `kibana` block configured with different credentials than a
  resource's `kibana_connection` block
- **WHEN** an entity configures `kibana_connection` with its own `endpoints` and its own auth
  fields
- **THEN** the factory SHALL resolve that entity's scoped Kibana client using only the
  resource-level connection's fields, not the provider-level block's fields

### Requirement: Environment variables override a configured `kibana_connection`

Environment variables SHALL continue to take precedence over the corresponding fields of a
configured `kibana_connection` when set, except that `KIBANA_ENDPOINT` SHALL NOT replace a
configured URL when `TF_ELASTICSTACK_PREFER_CONFIGURED_KIBANA_ENDPOINT` parses as true. This
documents existing behavior and SHALL NOT be changed by this change.

#### Scenario: `KIBANA_ENDPOINT` overrides a configured endpoint

- **GIVEN** `KIBANA_ENDPOINT` is set to a non-empty value
- **AND** `TF_ELASTICSTACK_PREFER_CONFIGURED_KIBANA_ENDPOINT` is unset or false
- **WHEN** an entity configures `kibana_connection` with its own `endpoints`
- **THEN** the factory SHALL resolve the scoped Kibana client using `KIBANA_ENDPOINT`, not the
  endpoint configured on the block

#### Scenario: Prefer-configured opt-in keeps the configured endpoint

- **GIVEN** `KIBANA_ENDPOINT` is set to a non-empty value
- **AND** `TF_ELASTICSTACK_PREFER_CONFIGURED_KIBANA_ENDPOINT` is true
- **WHEN** an entity configures `kibana_connection` with its own `endpoints`
- **THEN** the factory SHALL resolve the scoped Kibana client using the endpoint configured on the
  block

#### Scenario: Environment credentials override configured credentials

- **GIVEN** `KIBANA_USERNAME` is set
- **WHEN** an entity configures `kibana_connection` with a different `username`
- **THEN** the factory SHALL resolve the scoped Kibana client using the username from the
  environment

#### Scenario: Environment endpoints satisfy an otherwise-missing endpoint

- **GIVEN** `KIBANA_ENDPOINT` or `FLEET_ENDPOINT` is set to a non-empty value
- **WHEN** an entity configures `kibana_connection` with no `endpoints`
- **THEN** the factory SHALL resolve the scoped Kibana client successfully

### Requirement: Provider documentation states the `kibana_connection` replace rule

The provider documentation section describing `kibana_connection` SHALL state that a resource-level
`kibana_connection` block replaces, rather than merges with, the provider-level `kibana` block for
that resource, and SHALL state that environment variables (for example `KIBANA_ENDPOINT`) override
the corresponding fields of a configured `kibana_connection` when set.

#### Scenario: Documentation states the replace rule

- **WHEN** a practitioner reads the provider documentation section describing `kibana_connection`
- **THEN** that documentation SHALL state that the block replaces, rather than merges with, the
  provider-level `kibana` block for that resource
- **AND** SHALL state that environment variables override the block's fields when set (with the
  `TF_ELASTICSTACK_PREFER_CONFIGURED_KIBANA_ENDPOINT` exception for `KIBANA_ENDPOINT`), so a
  connection block is only self-contained when the corresponding variables are unset

### Requirement: Connection-block-present "not configured" diagnostic states the replace rule

When `GetKibanaClient` fails endpoint validation for an entity whose `kibana_connection` block is
configured, the diagnostic message SHALL differ from the message used when no `kibana_connection`
block is configured at all, and SHALL state that the connection block replaces provider-level
settings and must include its own endpoints.

#### Scenario: Incomplete connection block produces a replace-aware diagnostic

- **GIVEN** an entity configures `kibana_connection` with no `endpoints`
- **AND** neither `KIBANA_ENDPOINT` nor `FLEET_ENDPOINT` supplies a usable endpoint
- **WHEN** the factory resolves that entity's scoped Kibana client
- **THEN** the factory SHALL return an error diagnostic stating that the connection block replaces
  provider-level settings and must include its own endpoints

#### Scenario: Replace-aware diagnostic lists only remediation that can work

- **GIVEN** an entity configures `kibana_connection` with no usable endpoint
- **WHEN** the factory returns the replace-aware diagnostic
- **THEN** the remediation SHALL list only `kibana_connection.endpoints`, `KIBANA_ENDPOINT` and
  `FLEET_ENDPOINT`
- **AND** SHALL NOT recommend provider-level `kibana.endpoints` or `fleet.endpoint`

#### Scenario: Provider-default missing-endpoint diagnostic is unaffected

- **GIVEN** an entity configures no `kibana_connection` block
- **AND** the provider-level `kibana` and `fleet` blocks have no usable endpoint
- **AND** neither `KIBANA_ENDPOINT` nor `FLEET_ENDPOINT` supplies a usable endpoint
- **WHEN** the factory resolves that entity's scoped Kibana client
- **THEN** the factory SHALL return the existing provider-default "client not configured"
  diagnostic text, unchanged by this change
