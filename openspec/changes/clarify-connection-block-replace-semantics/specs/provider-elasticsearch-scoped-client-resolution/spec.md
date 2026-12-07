## ADDED Requirements

### Requirement: A configured `elasticsearch_connection` replaces provider-level Elasticsearch settings

When an entity's `elasticsearch_connection` block is configured, the factory SHALL build the
resulting typed Elasticsearch-scoped client exclusively from that block's fields (plus any
applicable environment-variable overrides). The factory SHALL NOT merge any field from the
provider-level `elasticsearch` block into a configured `elasticsearch_connection`.

#### Scenario: Partial connection block does not inherit provider endpoints

- **GIVEN** a provider-level `elasticsearch` block with `endpoints`, `username`, and `password` set
- **WHEN** an entity configures `elasticsearch_connection` with only `headers` and no `endpoints`
- **THEN** the factory SHALL NOT use the provider-level `endpoints`, `username`, or `password` when
  resolving that entity's scoped Elasticsearch client

#### Scenario: Complete connection block is fully self-contained

- **GIVEN** a provider-level `elasticsearch` block configured with different credentials than a
  resource's `elasticsearch_connection` block
- **WHEN** an entity configures `elasticsearch_connection` with its own `endpoints` and its own
  auth fields
- **THEN** the factory SHALL resolve that entity's scoped Elasticsearch client using only the
  resource-level connection's fields, not the provider-level block's fields

### Requirement: Provider documentation states the `elasticsearch_connection` replace rule

The provider documentation section describing `elasticsearch_connection` SHALL state that a
resource-level `elasticsearch_connection` block replaces, rather than merges with, the
provider-level `elasticsearch` block for that resource, and SHALL state that environment variables
(for example `ELASTICSEARCH_ENDPOINTS`) remain the only configuration that still applies as a
fallback when the block is configured.

#### Scenario: Documentation states the replace rule

- **WHEN** a practitioner reads the provider documentation section describing
  `elasticsearch_connection`
- **THEN** that documentation SHALL state that the block replaces, rather than merges with, the
  provider-level `elasticsearch` block for that resource
- **AND** SHALL state that only environment variables still apply as a fallback when the block is
  configured

### Requirement: Connection-block-present "not configured" diagnostic states the replace rule

When `GetElasticsearchClient` fails endpoint validation for an entity whose
`elasticsearch_connection` block is configured, the diagnostic message SHALL differ from the
message used when no `elasticsearch_connection` block is configured at all, and SHALL state that
the connection block replaces provider-level settings and must include its own endpoints.

#### Scenario: Incomplete connection block produces a replace-aware diagnostic

- **GIVEN** an entity configures `elasticsearch_connection` with no `endpoints`
- **WHEN** the factory resolves that entity's scoped Elasticsearch client
- **THEN** the factory SHALL return an error diagnostic stating that the connection block replaces
  provider-level settings and must include its own endpoints

#### Scenario: Provider-default missing-endpoint diagnostic is unaffected

- **GIVEN** an entity configures no `elasticsearch_connection` block
- **AND** the provider-level `elasticsearch` block has no usable endpoint
- **WHEN** the factory resolves that entity's scoped Elasticsearch client
- **THEN** the factory SHALL return the existing provider-default "client not configured"
  diagnostic text, unchanged by this change
