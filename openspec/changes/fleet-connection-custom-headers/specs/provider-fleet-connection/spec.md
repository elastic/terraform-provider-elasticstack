## Purpose

The `provider-fleet-connection` capability governs the provider's top-level `fleet {}` connection block and the
custom HTTP headers sent on outgoing Fleet API requests: how `fleet.headers` is configured and validated, and
how it combines with headers inherited from the Kibana connection.

## ADDED Requirements

### Requirement: Fleet connection block exposes a `headers` attribute

The `fleet {}` provider connection block SHALL expose an optional, sensitive map-of-string attribute named
`headers`. This attribute SHALL be available only on the provider-level `fleet {}` block; no entity-local
`fleet_connection` block exists. The provider SHALL trim leading and trailing whitespace from configured
header names and values before use; reserved-name and case-collision checks compare trimmed, lower-cased names.

#### Scenario: Provider-level fleet block accepts headers

- **WHEN** a practitioner configures `provider "elasticstack" { fleet { headers = { "X-Custom" = "value" }
  } }`
- **THEN** Terraform SHALL accept the configuration without a schema validation error

#### Scenario: Header names and values are trimmed

- **WHEN** a practitioner configures `fleet { headers = { " X-Custom " = " value " } }`
- **THEN** the effective Fleet client SHALL send the header `X-Custom: value`

#### Scenario: Omitted headers adds nothing

- **WHEN** a practitioner configures a `fleet {}` block without `headers`, or no `fleet {}` block at all
- **THEN** the effective Fleet headers SHALL be exactly the headers inherited from the Kibana connection (if
  inheritance applies), and a configuration without `fleet.headers` and without `kibana.headers` SHALL send
  no custom headers on Fleet requests, exactly as before this change

### Requirement: Invalid Fleet header sets are rejected before any Fleet request is sent, using the same reserved-name list as Kibana

The provider SHALL reject a `fleet.headers` key equal to `kbn-xsrf`, `authorization`, `host`,
`content-length`, `transfer-encoding`, or `trailer`, compared case-insensitively, using the same
reserved-name list and the same shared validation logic already enforced for the Kibana connection's
`headers` attribute. The provider SHALL also reject two configured `fleet.headers` keys that differ only by
case. Each rejection SHALL produce a diagnostic identifying the offending key (or both conflicting keys)
before the Fleet connection sends its first request.

#### Scenario: Custom Authorization header is rejected on the Fleet block

- **WHEN** a practitioner configures `fleet { headers = { "Authorization" = "custom" } }`
- **THEN** the provider SHALL report a diagnostic error identifying `Authorization` as a reserved header name
  before the Fleet connection sends its first request

#### Scenario: Custom kbn-xsrf header is rejected on the Fleet block regardless of case

- **WHEN** a practitioner configures `fleet { headers = { "KBN-XSRF" = "false" } }`
- **THEN** the provider SHALL report a diagnostic error identifying the key as a reserved header name before
  the Fleet connection sends its first request

#### Scenario: Transport-controlled framing header is rejected on the Fleet block

- **WHEN** a practitioner configures `fleet { headers }` with `Host`, `Content-Length`,
  `Transfer-Encoding`, or `Trailer`
- **THEN** the provider SHALL report a diagnostic error identifying the offending key as a reserved header
  name before the Fleet connection sends its first request

#### Scenario: Fleet header names that differ only by case are rejected

- **WHEN** a practitioner configures `fleet { headers = { "X-Proxy-Token" = "first", "x-proxy-token" =
  "second" } }`
- **THEN** the provider SHALL report a diagnostic error identifying both conflicting keys before the Fleet
  connection sends its first request

#### Scenario: Non-reserved Fleet headers are unaffected by the rejection rule

- **WHEN** a practitioner configures `fleet.headers` containing only uniquely named, non-reserved keys (for
  example `cf-access-client-id`)
- **THEN** the provider SHALL NOT report an invalid-header-set diagnostic for that configuration

### Requirement: Fleet inherits Kibana headers unless Fleet headers are configured

When `fleet.headers` is null or absent, the effective Fleet header set SHALL be the headers configured on the
Kibana connection, unless an explicit Fleet endpoint stops inheritance (see "An explicit Fleet endpoint stops
Kibana header inheritance"). When `fleet.headers` is configured with a known value, including an empty map,
the effective Fleet header set SHALL be exactly the validated `fleet.headers` entries and the Fleet client
SHALL NOT inherit any Kibana header. There is no merging of the two sets. A `fleet.headers` value that is
unknown at configure time SHALL result in no Kibana header being inherited and no Fleet header being sent,
matching how an unknown `kibana.headers` sends none. This rule SHALL apply to the provider-level Fleet client
and to a Fleet client built from a resource-level `kibana_connection` (which inherits that block's headers and
has no `fleet.headers`). The provider SHALL NOT compare the Fleet and Kibana endpoint values to decide
whether to inherit.

#### Scenario: Kibana headers reach Fleet when Fleet has none of its own

- **GIVEN** a provider-level `kibana { headers = { "cf-access-token" = "xyz" } }` block, no `fleet.headers`,
  and no explicit Fleet endpoint
- **WHEN** the provider sends a Fleet API request
- **THEN** the outgoing Fleet API request SHALL include `cf-access-token: xyz`

#### Scenario: Configured fleet.headers replace the inherited set

- **GIVEN** `kibana { headers = { "cf-access-token" = "xyz" } }`, `fleet { headers = { "x-fleet-only" = "1"
  } }`, and no explicit Fleet endpoint
- **WHEN** the provider sends a Fleet API request
- **THEN** the request SHALL include `x-fleet-only: 1` and SHALL NOT include `cf-access-token`

#### Scenario: An empty fleet.headers map sends no headers

- **GIVEN** `kibana { headers = { "cf-access-token" = "xyz" } }` and `fleet { headers = {} }`
- **WHEN** the provider sends a Fleet API request
- **THEN** the request SHALL NOT include `cf-access-token` and the Fleet client SHALL send no custom headers

#### Scenario: A null fleet.headers inherits

- **GIVEN** `kibana { headers = { "cf-access-token" = "xyz" } }` and `fleet { headers = null }`
- **WHEN** the provider sends a Fleet API request
- **THEN** the request SHALL include `cf-access-token: xyz`

#### Scenario: Unknown fleet.headers sends no headers

- **GIVEN** `kibana { headers = { "cf-access-token" = "xyz" } }` and a `fleet.headers` value that is unknown
  at configure time
- **WHEN** the provider builds the Fleet connection
- **THEN** the Fleet client SHALL NOT inherit `cf-access-token` and SHALL send no custom headers

#### Scenario: Scoped kibana_connection headers reach its Fleet client

- **GIVEN** a Fleet entity configured with `kibana_connection { headers = { "cf-access-token" = "xyz" } }` and
  no `FLEET_ENDPOINT` environment variable
- **WHEN** the entity sends a Fleet API request
- **THEN** the outgoing request SHALL include `cf-access-token: xyz`

#### Scenario: Provider-level fleet.headers do not apply to a scoped kibana_connection

- **GIVEN** a provider-level `fleet { headers = { "cf-access-client-id" = "abc" } }` block and a Fleet entity
  configured with a resource-level `kibana_connection` block
- **WHEN** the entity sends a Fleet API request
- **THEN** the outgoing request SHALL NOT include `cf-access-client-id`, because the resource-level
  `kibana_connection` supplies the scoped Fleet client's configuration and the provider-level `fleet {}` block
  does not contribute to it

#### Scenario: Fleet header configuration does not alter the Kibana client's headers

- **GIVEN** `kibana { headers = { "cf-access-token" = "kibana-value" } }` and
  `fleet { headers = { "cf-access-token" = "fleet-value" } }`
- **WHEN** the provider sends a Kibana API request
- **THEN** the request SHALL carry `cf-access-token: kibana-value`

### Requirement: An explicit Fleet endpoint stops Kibana header inheritance

When the Fleet connection has an explicitly configured endpoint, the Fleet client SHALL NOT inherit any
Kibana header, and its effective header set SHALL be only the validated `fleet.headers` entries (empty when
`fleet.headers` is null or absent). An endpoint is
explicitly configured when `fleet.endpoint` is a non-empty known value or the `FLEET_ENDPOINT` environment
variable is set to a non-empty value. This rule is based on whether an endpoint was configured, never on
comparing its value with the Kibana endpoint. It SHALL apply to the provider-level Fleet client and to a Fleet
client built from a resource-level `kibana_connection` (where only `FLEET_ENDPOINT` can apply). The rule
SHALL apply to headers only: inheritance of Kibana credentials, CA certificates, and the insecure flag is
unchanged. A `fleet.endpoint` that is unknown at configure time does not override the URL and is therefore
not an explicit endpoint.

#### Scenario: Explicit fleet.endpoint stops inheritance

- **GIVEN** `kibana { headers = { "cf-access-token" = "xyz" } }` and
  `fleet { endpoint = "https://fleet.example.com" }`
- **WHEN** the provider sends a Fleet API request
- **THEN** the request SHALL NOT include `cf-access-token`

#### Scenario: Explicit fleet.endpoint still allows Fleet's own headers

- **GIVEN** `kibana { headers = { "cf-access-token" = "xyz" } }` and
  `fleet { endpoint = "https://fleet.example.com" headers = { "x-fleet-only" = "1" } }`
- **WHEN** the provider sends a Fleet API request
- **THEN** the request SHALL include `x-fleet-only: 1` and SHALL NOT include `cf-access-token`

#### Scenario: FLEET_ENDPOINT stops inheritance but keeps configured fleet.headers

- **GIVEN** `kibana { headers = { "cf-access-token" = "xyz" } }`, `fleet { headers = { "x-fleet-only" =
  "1" } }`, and `FLEET_ENDPOINT` set to a non-empty value
- **WHEN** the provider sends a Fleet API request
- **THEN** the request SHALL include `x-fleet-only: 1` and SHALL NOT include `cf-access-token`

#### Scenario: FLEET_ENDPOINT stops inheritance with no fleet block

- **GIVEN** `kibana { headers = { "cf-access-token" = "xyz" } }`, no `fleet {}` block, and `FLEET_ENDPOINT`
  set to a non-empty value
- **WHEN** the provider sends a Fleet API request
- **THEN** the request SHALL NOT include `cf-access-token`

#### Scenario: Unknown or empty fleet.endpoint inherits

- **GIVEN** `kibana { headers = { "cf-access-token" = "xyz" } }` and `fleet { endpoint = "" }` (or an
  endpoint unknown at configure time), with `FLEET_ENDPOINT` unset
- **WHEN** the provider sends a Fleet API request
- **THEN** the request SHALL include `cf-access-token: xyz`, sent to the URL the Fleet client actually uses

#### Scenario: Explicit fleet.endpoint equal to the Kibana endpoint still stops inheritance

- **GIVEN** `kibana { endpoints = ["https://proxy.example.com"] headers = { "cf-access-token" = "xyz" } }` and
  `fleet { endpoint = "https://proxy.example.com" }`
- **WHEN** the provider sends a Fleet API request
- **THEN** the request SHALL NOT include `cf-access-token`, because the provider does not compare endpoints

#### Scenario: FLEET_ENDPOINT stops inheritance on the provider-level client

- **GIVEN** `kibana { headers = { "cf-access-token" = "xyz" } }`, no `fleet.endpoint`, and `FLEET_ENDPOINT` set
  to a non-empty value
- **WHEN** the provider sends a Fleet API request
- **THEN** the request SHALL NOT include `cf-access-token`

#### Scenario: FLEET_ENDPOINT stops inheritance on a scoped kibana_connection

- **GIVEN** a Fleet entity with `kibana_connection { headers = { "cf-access-token" = "xyz" } }` and
  `FLEET_ENDPOINT` set to a non-empty value
- **WHEN** the entity sends a Fleet API request
- **THEN** the request SHALL NOT include `cf-access-token`

#### Scenario: Explicit fleet.endpoint does not change credential inheritance

- **GIVEN** `kibana { api_key = "K" }` and `fleet { endpoint = "https://fleet.example.com" }` with no Fleet
  credentials
- **WHEN** the provider builds the Fleet connection
- **THEN** the Fleet connection SHALL still inherit API key `K`, as it does before this change

#### Scenario: Empty FLEET_ENDPOINT and absent endpoint inherit

- **GIVEN** `kibana { headers = { "cf-access-token" = "xyz" } }`, no `fleet.endpoint`, and `FLEET_ENDPOINT`
  unset or empty
- **WHEN** the provider sends a Fleet API request
- **THEN** the request SHALL include `cf-access-token: xyz`

### Requirement: Fleet headers do not flow into the Kibana connection

`fleet.headers` SHALL NOT appear on outgoing Kibana requests. The provider-level Kibana ↔ Fleet field
inheritance defined by `provider-kibana-connection` ("Provider-level Kibana ↔ Fleet field inheritance is
bidirectional") covers URL, credentials, CA certificates, and the insecure flag only, and SHALL NOT be
extended to `headers` in the Fleet-to-Kibana direction.

#### Scenario: Fleet headers do not reach Kibana requests

- **GIVEN** a provider-level `fleet { headers = { "cf-access-client-id" = "abc" } }` block and no
  `kibana.headers` configuration
- **WHEN** the provider sends a Kibana API request
- **THEN** the outgoing Kibana API request SHALL NOT include `cf-access-client-id`

#### Scenario: Kibana client falling back to the Fleet endpoint does not receive fleet.headers

- **GIVEN** a provider configuration with `fleet { endpoint = "https://proxy.example.com" headers = {
  "cf-access-client-id" = "abc" } }` and no `kibana {}` block, so the Kibana client inherits the Fleet
  endpoint
- **WHEN** the provider sends a Kibana API request
- **THEN** the outgoing Kibana API request SHALL target the Fleet endpoint and SHALL NOT include
  `cf-access-client-id`

### Requirement: Accepted Fleet headers are sent on every outgoing Fleet request

The Fleet client SHALL send every header in its effective header set on every outgoing Fleet API request,
alongside the provider's own `Authorization` header (and `kbn-xsrf` on non-GET/HEAD requests) for Fleet.
Because the shared client enables its cross-origin-redirect guard whenever headers are configured, a Fleet
request redirected to a different origin SHALL fail rather than forward the headers.

#### Scenario: Custom Fleet header reaches a Fleet request

- **GIVEN** a Fleet connection configured with `fleet { headers = { "cf-access-client-id" = "abc" } }`
- **WHEN** the provider sends a request to the Fleet API
- **THEN** the outgoing request SHALL include a `cf-access-client-id: abc` header

#### Scenario: Custom Fleet header reaches a request with no provider-configured Fleet auth

- **GIVEN** a Fleet connection configured with `fleet { headers = { "cf-access-client-id" = "abc" } }` and no
  Fleet-specific `username`, `password`, `api_key`, or `bearer_token`
- **WHEN** the provider sends a request to the Fleet API
- **THEN** the outgoing request SHALL include `cf-access-client-id: abc`

#### Scenario: Same-host scheme change on redirect is treated as cross-origin

- **GIVEN** an effective Fleet header set that is non-empty
- **WHEN** a Fleet API response redirects from `http://host` to `https://host`
- **THEN** the Fleet client SHALL return a cross-origin-redirect error, because scheme is part of the origin

#### Scenario: Cross-origin redirect on a Fleet request is not followed

- **GIVEN** an effective Fleet header set that is non-empty
- **WHEN** a Fleet API response redirects to a different origin
- **THEN** the Fleet client SHALL return a cross-origin-redirect error and SHALL NOT send any of those
  headers to the other origin

### Requirement: Accepted Fleet connection headers are not gated by a minimum Stack version

Accepted `fleet.headers` values SHALL NOT be gated by a minimum Kibana, Fleet, or Stack version. The behavior
only shapes outgoing HTTP requests before they reach a Fleet API operation.

#### Scenario: Accepted Fleet headers are honored on any supported Stack version

- **WHEN** a practitioner configures non-reserved `fleet.headers` against any Kibana/Fleet version within the
  provider's supported version range
- **THEN** the provider SHALL send the accepted configured headers without emitting a version-related
  diagnostic
