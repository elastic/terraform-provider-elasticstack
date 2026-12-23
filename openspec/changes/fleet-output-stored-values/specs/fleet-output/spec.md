## ADDED Requirements

### Requirement: Stored-value fields are written through `secrets`

On create and update, when the connected stack accepts a field under the request's `secrets` object, the resource SHALL send `kafka.password` as `secrets.password`, `ssl.key` as `secrets.ssl.key` and `service_token` as `secrets.service_token` as literal strings, and SHALL omit the plain field. When `ssl.key` moves, the resource SHALL still send the remaining `ssl` object, empty if the key was its only field. On stacks that do not accept the field, the resource SHALL send the plain field.

#### Scenario: Kafka password on a supported stack

- **GIVEN** a Kafka output with `auth_type = "user_pass"`, `username` and `password` on Kibana 8.13.0 or later
- **WHEN** the output is created or updated
- **THEN** the request SHALL carry `secrets.password` with the configured password and no plain `password`

#### Scenario: Updating an output whose password Fleet stores

- **GIVEN** a Kafka output whose password Fleet keeps in its secret store (`secrets.password = {id}`), for example because it was created in the Fleet UI
- **WHEN** Terraform updates the output's username and password
- **THEN** the output's `secrets.password` SHALL reference a stored value that exists and holds the configured password

#### Scenario: Supported fields per stack version

- **GIVEN** a stack on Kibana 8.13.0 or later but older than 9.1.0
- **WHEN** an output is created or updated
- **THEN** Kafka `password` and `ssl.key`, Logstash `ssl.key` and remote Elasticsearch `service_token` SHALL be sent under `secrets`, while `ssl.key` of `elasticsearch` and `remote_elasticsearch` outputs SHALL stay plain

#### Scenario: Elasticsearch ssl.key from 9.1

- **GIVEN** an `elasticsearch` or `remote_elasticsearch` output with `ssl.key` on Kibana 9.1.0 or later, or on serverless
- **WHEN** the output is created or updated
- **THEN** the request SHALL carry `secrets.ssl.key` and no plain `ssl.key`

#### Scenario: Stack older than 8.13

- **GIVEN** a stack older than 8.13.0
- **WHEN** an output is created or updated
- **THEN** the request SHALL carry the plain fields and no `secrets` object

### Requirement: No `secrets` object without stored-value fields

When none of `kafka.password`, `ssl.key` and `service_token` is configured, create and update requests SHALL NOT carry a `secrets` object.

#### Scenario: Output without stored values

- **GIVEN** an output without `kafka.password`, `ssl.key` or `service_token`
- **WHEN** the output is created or updated
- **THEN** the request SHALL NOT carry a `secrets` object

### Requirement: Removing a stored value fails where Kibana cannot clear it

When the connected stack is older than Kibana 9.5.7, the resource SHALL read the output before an update. When Fleet holds a stored value for `kafka.password`, `ssl.key` or `service_token` that the configuration does not set, the resource SHALL return an error naming the fields and SHALL NOT send the update. Those versions delete a stored value the update removes but keep the output's reference to it, and no request can clear the reference.

#### Scenario: Password removed on Kibana 9.5.6

- **GIVEN** a Kafka output whose password Fleet keeps in its secret store, on Kibana 9.5.6
- **WHEN** the configuration no longer sets `password` and the output is updated
- **THEN** the update SHALL fail with an error naming `kafka.password`, and the output SHALL be unchanged

#### Scenario: Imported output with a stored value

- **GIVEN** an imported output whose `ssl.key` Fleet stores and which is therefore null in state, on a stack older than Kibana 9.5.7
- **WHEN** the configuration does not set `ssl.key` and the output is updated
- **THEN** the update SHALL fail with an error naming `ssl.key`

#### Scenario: Output type changed

- **GIVEN** a `remote_elasticsearch` output whose `service_token` Fleet stores, on a stack older than Kibana 9.5.7
- **WHEN** the configuration changes `type` to `elasticsearch`
- **THEN** the update SHALL fail with an error naming `service_token`, and the output SHALL be unchanged

#### Scenario: Plain value removed

- **GIVEN** an output whose value Fleet keeps in the plain field, on a stack older than Kibana 9.5.7
- **WHEN** the configuration no longer sets the value and the output is updated
- **THEN** the resource SHALL send the update

#### Scenario: Removal on Kibana 9.5.7 or later

- **GIVEN** an output with a stored value on Kibana 9.5.7 or later
- **WHEN** the configuration no longer sets the value and the output is updated
- **THEN** the resource SHALL send the update

## MODIFIED Requirements

### Requirement: Secret-preserving read behavior for remote output fields

For all output types, when Fleet read responses omit or redact a stored-value field (`kafka.password`, `ssl.key`, `service_token`), the provider SHALL preserve the previously configured value from plan or state to avoid unintended drift. For `ssl.key` this SHALL also apply when the response contains no `ssl` object because the key was its only configured field. On import, when there is no prior value, the attribute SHALL remain null.

#### Scenario: Secret redacted in API response

- **WHEN** a read response for a remote Elasticsearch output omits a configured secret authentication field
- **THEN** the provider SHALL retain the prior state value for that secret field

#### Scenario: Stored ssl.key omitted from the response

- **GIVEN** an output whose configuration sets `ssl.key` and Fleet keeps the key in its secret store
- **WHEN** read runs and the response carries `secrets.ssl.key = {id}` and no plain `ssl.key`
- **THEN** the provider SHALL retain the configured `ssl.key` in state, and SHALL keep the `ssl` object even when the response has no `ssl` object

### Requirement: State mapping — SSL null when no SSL in API response (REQ-019)

When the API response contains no SSL block (nil), the resource SHALL set `ssl` to null in state. When the API response contains an SSL block but all fields (`certificate`, `certificate_authorities`, `key`, `verification_mode`) resolve to empty/nil, the resource SHALL also set `ssl` to null, unless it keeps a configured `ssl.key` that Fleet stores.

#### Scenario: No SSL in API response

- GIVEN the output has no SSL configured in Fleet
- WHEN read runs
- THEN `ssl` SHALL be null in state

#### Scenario: SSL block with only verification_mode

- GIVEN the API returns an SSL block containing only `verification_mode = "none"` and no certificate fields
- WHEN read runs
- THEN `ssl` SHALL be non-null in state with `verification_mode = "none"`

#### Scenario: Only a stored ssl.key is configured

- GIVEN `ssl.key` is the only configured `ssl` field and Fleet keeps it in its secret store
- WHEN read runs and the response has no `ssl` object
- THEN `ssl` SHALL be non-null in state with the configured `key`
