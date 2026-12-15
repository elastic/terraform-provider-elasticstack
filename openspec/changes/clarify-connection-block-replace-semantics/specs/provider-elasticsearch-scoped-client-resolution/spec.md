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

- **GIVEN** no `ELASTICSEARCH_*` environment variable is set
- **AND** a provider-level `elasticsearch` block configured with different credentials than a
  resource's `elasticsearch_connection` block
- **WHEN** an entity configures `elasticsearch_connection` with its own `endpoints` and its own
  auth fields
- **THEN** the factory SHALL resolve that entity's scoped Elasticsearch client using only the
  resource-level connection's fields, not the provider-level block's fields

### Requirement: Environment variables override a configured `elasticsearch_connection`

Environment variables SHALL continue to take precedence over the corresponding fields of a
configured `elasticsearch_connection` when set, except that `ELASTICSEARCH_BEARER_TOKEN`,
`ELASTICSEARCH_ES_CLIENT_AUTHENTICATION` and `ELASTICSEARCH_CA_FINGERPRINT` SHALL replace the
configured value only when non-empty. This documents existing behavior and SHALL NOT be changed by
this change.

#### Scenario: `ELASTICSEARCH_ENDPOINTS` overrides configured endpoints

- **GIVEN** `ELASTICSEARCH_ENDPOINTS` is set to a non-empty value
- **WHEN** an entity configures `elasticsearch_connection` with its own `endpoints`
- **THEN** the factory SHALL resolve the scoped Elasticsearch client using the endpoints from
  `ELASTICSEARCH_ENDPOINTS`, not the endpoints configured on the block

#### Scenario: Environment credentials override configured credentials

- **GIVEN** `ELASTICSEARCH_USERNAME` is set
- **WHEN** an entity configures `elasticsearch_connection` with a different `username`
- **THEN** the factory SHALL resolve the scoped Elasticsearch client using the username from the
  environment

#### Scenario: Empty `ELASTICSEARCH_BEARER_TOKEN` does not clear a configured bearer token

- **GIVEN** `ELASTICSEARCH_BEARER_TOKEN` is set to an empty string
- **WHEN** an entity configures `elasticsearch_connection` with a `bearer_token`
- **THEN** the factory SHALL resolve the scoped Elasticsearch client using the configured bearer
  token

#### Scenario: Environment endpoint satisfies an otherwise-missing endpoint

- **GIVEN** `ELASTICSEARCH_ENDPOINTS` is set to a non-empty value
- **WHEN** an entity configures `elasticsearch_connection` with no `endpoints`
- **THEN** the factory SHALL resolve the scoped Elasticsearch client successfully using the
  environment endpoints

### Requirement: Provider documentation states the `elasticsearch_connection` replace rule

The provider documentation section describing `elasticsearch_connection` SHALL state that a
resource-level `elasticsearch_connection` block replaces, rather than merges with, the
provider-level `elasticsearch` block for that resource, and SHALL state that environment variables
(for example `ELASTICSEARCH_ENDPOINTS` and `ELASTICSEARCH_USERNAME`) override the corresponding
fields of a configured `elasticsearch_connection` when set, rather than acting only as a fallback.

#### Scenario: Documentation states the replace rule

- **WHEN** a practitioner reads the provider documentation section describing
  `elasticsearch_connection`
- **THEN** that documentation SHALL state that the block replaces, rather than merges with, the
  provider-level `elasticsearch` block for that resource
- **AND** SHALL state that environment variables override the block's fields when set, so a
  connection block is only self-contained when the corresponding variables are unset

### Requirement: Connection-block-present "not configured" diagnostic states the replace rule

When `GetElasticsearchClient` fails endpoint validation for an entity whose
`elasticsearch_connection` block is configured, the diagnostic message SHALL differ from the
message used when no `elasticsearch_connection` block is configured at all, and SHALL state that
the connection block replaces provider-level settings and must include its own endpoints.

#### Scenario: Incomplete connection block produces a replace-aware diagnostic

- **GIVEN** an entity configures `elasticsearch_connection` with no `endpoints`
- **AND** `ELASTICSEARCH_ENDPOINTS` is unset or contains no usable endpoint
- **WHEN** the factory resolves that entity's scoped Elasticsearch client
- **THEN** the factory SHALL return an error diagnostic stating that the connection block replaces
  provider-level settings and must include its own endpoints

#### Scenario: Replace-aware diagnostic lists only remediation that can work

- **GIVEN** an entity configures `elasticsearch_connection` with no usable endpoint
- **WHEN** the factory returns the replace-aware diagnostic
- **THEN** the remediation SHALL list only `elasticsearch_connection.endpoints` and
  `ELASTICSEARCH_ENDPOINTS`
- **AND** SHALL NOT recommend provider-level `elasticsearch.endpoints`

#### Scenario: Provider-default missing-endpoint diagnostic is unaffected

- **GIVEN** an entity configures no `elasticsearch_connection` block
- **AND** the provider-level `elasticsearch` block has no usable endpoint
- **AND** `ELASTICSEARCH_ENDPOINTS` is unset or contains no usable endpoint
- **WHEN** the factory resolves that entity's scoped Elasticsearch client
- **THEN** the factory SHALL return the existing provider-default "client not configured"
  diagnostic text, unchanged by this change
