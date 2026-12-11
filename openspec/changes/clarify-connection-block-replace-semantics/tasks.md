## 1. Document replace semantics in the provider guide

- [x] 1.1 In `templates/index.md.tmpl`, next to the existing bullet about `elasticsearch_connection`
      supporting many clusters, add that a resource-level `elasticsearch_connection` or
      `kibana_connection` block replaces, rather than merges with, the provider-level block for
      that resource; the block must be complete (its own endpoints plus credentials); environment
      variables override configured values when set, including the connection block's (e.g.
      `ELASTICSEARCH_ENDPOINTS`, `ELASTICSEARCH_USERNAME`, `KIBANA_ENDPOINT`), with the
      `TF_ELASTICSTACK_PREFER_CONFIGURED_KIBANA_ENDPOINT` exception for `KIBANA_ENDPOINT`
- [x] 1.2 Add a new Terraform example file under `examples/provider/` showing a `locals` block
      with shared endpoints/credentials consumed by two or more resources'
      `elasticsearch_connection` blocks, with one resource adding a per-resource
      `headers = { "es-security-runas-user" = ... }` entry on top of the shared values; `terraform
      fmt` the file to match existing examples
- [x] 1.3 Render the new example into `templates/index.md.tmpl` with `{{tffile ...}}`, next to the
      documentation added in 1.1
- [x] 1.4 Run `make docs-generate` and commit the resulting `docs/index.md` changes so generated
      docs match the template

## 2. Differentiate the "client not configured" diagnostics

- [x] 2.1 In `internal/clients/elasticsearch_scoped_client.go`, add a connection-block-present
      variant of `elasticsearchClientNotConfiguredError` that states the block replaces
      provider-level settings and must include its own endpoints; its remediation lists only
      `elasticsearch_connection.endpoints` and `ELASTICSEARCH_ENDPOINTS` (not provider-level
      `elasticsearch.endpoints`, which cannot repair a configured block); leave the existing
      provider-default message unchanged
- [x] 2.2 In `internal/clients/provider_client_factory.go`, add a connection-block-present variant
      of `kibanaFleetClientNotConfiguredError` with the equivalent wording for `kibana_connection`,
      listing only `kibana_connection.endpoints`, `KIBANA_ENDPOINT` and `FLEET_ENDPOINT` (not
      provider-level `kibana.endpoints` or `fleet.endpoint`); leave the existing provider-default
      message unchanged
- [x] 2.3 Thread a "connection block configured" signal into
      `validateElasticsearchScopedClientEndpoints` and `validateKibanaScopedClientEndpoints` (for
      example, a boolean parameter set at each of the two call sites in `GetElasticsearchClient`
      and `GetKibanaClient`) so each validator selects the correct message without changing its
      existing pass/fail logic
- [x] 2.4 Update `TestGetElasticsearchClient_EntityLocalMissingEndpoint` and
      `TestGetKibanaClient_EntityLocalMissingEndpoint` in
      `internal/clients/provider_client_factory_test.go` to assert on the new
      connection-block-present message text
- [x] 2.6 Add or extend unit tests in `internal/clients/config/` that pin the existing environment
      precedence over a configured connection block: `ELASTICSEARCH_ENDPOINTS` and
      `ELASTICSEARCH_USERNAME` override a configured `elasticsearch_connection`; `KIBANA_ENDPOINT`
      overrides a configured `kibana_connection` URL unless
      `TF_ELASTICSTACK_PREFER_CONFIGURED_KIBANA_ENDPOINT=true`. Do not change the precedence itself
- [x] 2.5 Confirm `TestGetElasticsearchClient_ProviderDefaultMissingEndpoint` and
      `TestGetKibanaClient_ProviderDefaultMissingEndpoint` continue to assert on the unchanged
      provider-default message text

## 3. Validate

- [x] 3.1 Run `make build`
- [x] 3.2 Run the unit tests in `internal/clients/...` (`go test ./internal/clients/...`)
- [x] 3.3 Run `OPENSPEC_TELEMETRY=0 ./node_modules/.bin/openspec validate
      clarify-connection-block-replace-semantics --type change` and resolve any reported issues
