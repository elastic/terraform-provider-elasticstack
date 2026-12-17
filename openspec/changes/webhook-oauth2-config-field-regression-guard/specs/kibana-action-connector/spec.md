## MODIFIED Requirements

### Requirement: Config JSON mapping (REQ-017–REQ-018)

When `config` is configured and known, the resource SHALL sanitize it (removing null-valued keys) before sending it to the Kibana API. When reading a connector from the API, if `config` is non-empty the resource SHALL re-populate `config` using a type-aware value that applies connector-type-specific contextual defaults, preserving semantic equivalence between plan and state.

For connector types with a registered config handler (`connectorConfigHandlers`), the read path remarshals the Kibana API response's `config` through that connector type's generated config struct to strip fields the schema doesn't model. Any field defined on that generated struct and present in the Kibana API response with a non-null value SHALL be preserved through this remarshal into the resulting `config` state value; the remarshal SHALL only drop fields that are absent from the generated struct or whose returned value is null, never non-null fields the struct defines.

#### Scenario: Config with null values

- GIVEN `config` contains null-valued keys
- WHEN the API payload is built
- THEN those null keys SHALL be stripped before sending to the Kibana API

#### Scenario: Webhook OAuth2 client credentials fields preserved in state

- GIVEN a `.webhook` connector's Kibana API response includes `config.authType = "webhook-oauth2-client-credentials"` together with non-empty string values for `config.accessTokenUrl`, `config.clientId`, and `config.scope`
- WHEN the response is mapped to the resource model via `ConnectorResponseToModel`
- THEN the resulting `config` value SHALL include `accessTokenUrl`, `clientId`, and `scope` with their returned values
- AND none of the three fields SHALL be dropped by the `.webhook` config handler's remarshal step
