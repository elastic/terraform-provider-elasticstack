## Why

Once every Fleet Server supports it, Fleet keeps an output's Kafka `password`, `ssl.key` and remote Elasticsearch `service_token` in its secret store. The output then carries `secrets.<field> = {id}` instead of the plain value, and every agent policy that uses the output lists that id in `secret_references`. Outputs reach this state when they are created or edited in the Fleet UI, which always sends these fields under `secrets`.

`elasticstack_fleet_output` only ever sends the plain fields and never names `secrets`. On update, Kibana (verified in the 8.13 to 9.5 sources) computes the stored values to delete from the request's `secrets` paths: the old stored value is deleted, but `updateData.secrets` stays `undefined`, so the saved-object partial update keeps the old reference. The output and its agent policies keep pointing at a deleted value; Fleet Server cannot resolve it and agents lose the credential. For a Kafka output with `username` set, every agent fails with `failed to reload output: password must be set when username is configured accessing 'kafka'` and stops shipping data. This happened on a real deployment when a Terraform change to the username and password of a UI-created Kafka output cut off all agents on the output until the output was re-saved in the Fleet UI. The same applies to `ssl.key` (seen on a Logstash output) and to `service_token`.

Upstream issue #5340 (Kibana API gap: `elasticstack_fleet_output` never uses `secrets`) tracks the missing request field; this change fixes the data-loss consequence for the existing attributes.

## What Changes

- On create and update, send `kafka.password` as `secrets.password`, `ssl.key` as `secrets.ssl.key` and `service_token` as `secrets.service_token` (literal values), and omit the plain field, whenever the connected stack accepts them there:
  - Kibana 8.13.0 and later: Kafka `password` and `ssl.key`, Logstash `ssl.key`, remote Elasticsearch `service_token`.
  - Kibana 9.1.0 and later: also `ssl.key` on `elasticsearch` and `remote_elasticsearch` outputs (earlier versions reject `secrets.ssl.key` on these types).
  - Older stacks keep receiving the plain fields, as today.
- Removing a stored value (for example switching a Kafka output away from `user_pass`) still leaves a dangling reference on Kibana before 9.5.7 / 9.6.0: no request can clear it there (the saved-object update merges `secrets`, and the schema rejects `null`). Kibana fixed this in elastic/kibana#299235. On older stacks the provider reads the output first and fails the update, before changing anything, when Fleet holds a stored value that the configuration does not set.
- On read, keep the configured `ssl.key` when Fleet omits it from the response (as already done for `kafka.password` and `service_token`), including when the response has no `ssl` object at all because the key was its only field.
- No schema change. When Fleet's secret storage is disabled (a Fleet Server older than 8.12), Kibana copies `secrets.<field>` back into the plain field, so the same request shape works in both modes.

Behaviour change to note in the changelog: an output whose value Fleet currently keeps in plain text moves into Fleet's secret store on its next create or update once all Fleet Servers support secret storage. Every update re-stores the configured value under a new id, as the Fleet UI does.

## Capabilities

### Modified Capabilities

- `fleet-output`: stored-value fields are written through `secrets` on supported stacks; the read path preserves the configured `ssl.key` for every output type.

## Impact

- `internal/fleet/output/stored_values.go` (new): version support resolution, `secrets` payload, JSON transfer into the generated request bodies.
- `internal/fleet/output/models_kafka.go`, `models_logstash.go`, `models_elasticsearch.go`, `models_remote_elasticsearch.go`, `models.go`: request builders take the support flags; the common read path preserves `ssl.key`.
- `internal/fleet/output/create.go`, `update.go`: resolve the support flags from the server version; before 9.5.7, `update.go` reads the output and refuses to remove a stored value.
- `internal/fleet/output/resource.go`: `MinVersionOutputSecrets` (8.13.0), `MinVersionOutputSecretsSSLKeyAllTypes` (9.1.0) and `MinVersionOutputStoredValueRemovalClears` (9.5.7).
- Tests: unit tests for the request bodies and the read preservation; acceptance tests that verify through the Fleet and Elasticsearch APIs that the output's stored-value reference resolves to the configured value, including an output created in the Fleet UI shape and then imported and updated.
- No `generated/kbapi` change: the request structs already carry `Secrets`.
