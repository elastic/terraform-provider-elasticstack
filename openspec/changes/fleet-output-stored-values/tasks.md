## 1. Fix

- [x] 1.1 Add `MinVersionOutputSecrets` (8.13.0), `MinVersionOutputSecretsSSLKeyAllTypes` (9.1.0) and `MinVersionOutputStoredValueRemovalClears` (9.5.7) and resolve them together in create and update
- [x] 1.2 Send Kafka `password`, `ssl.key` and remote Elasticsearch `service_token` under `secrets` on supported stacks and omit the plain fields; keep the remaining `ssl` object, empty when the key was its only field
- [x] 1.3 Send no `secrets` object without stored-value fields; fail an update that would remove one Fleet stores on Kibana older than 9.5.7
- [x] 1.4 Preserve the configured `ssl.key` on read when Fleet omits it, for every output type

## 2. Tests

- [x] 2.1 Unit tests: create and update bodies per output type with and without the gates, the empty `ssl` object, and the removal error (per stored field the plan does not set; not for plain, cleared or kept values)
- [x] 2.2 Unit tests: read keeps the configured `kafka.password`, `ssl.key` (with and without an `ssl` object in the response) and `service_token`; import keeps them null
- [x] 2.3 Acceptance test: Kafka output created and its password changed; the output's `secrets.password` reference resolves to the configured value after each apply
- [x] 2.4 Acceptance test: Kafka output created in the Fleet UI shape (password under `secrets`), verified to hold `secrets.password.id` (skipped when secret storage is off), imported, username and password changed by Terraform; the reference resolves and a follow-up plan is empty. The same regression test for Logstash and elasticsearch (9.1+) `ssl.key` and remote Elasticsearch `service_token`
- [x] 2.5 Acceptance checks on the existing Logstash (`ssl.key`, including the SDK-to-framework upgrade) and remote Elasticsearch (`service_token`) tests
- [x] 2.6 Acceptance test (8.13 to before 9.5.7): an imported Logstash output with a stored `ssl.key` fails to update with a configuration that does not set it

## 3. Validation

- [x] 3.1 Unit tests, `go vet` and `golangci-lint` on `internal/fleet/output`
- [x] 3.2 `openspec validate --strict`
- [ ] 3.3 Acceptance tests against a stack with a Fleet Server (CI)
