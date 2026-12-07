## 1. Document replace semantics in the provider guide

- [ ] 1.1 In `templates/index.md.tmpl`, next to the existing bullet about `elasticsearch_connection`
      supporting many clusters, add that a resource-level `elasticsearch_connection` or
      `kibana_connection` block replaces, rather than merges with, the provider-level block for
      that resource; the block must be complete (its own endpoints plus credentials); only
      environment variables (e.g. `ELASTICSEARCH_ENDPOINTS`) still apply as a fallback
- [ ] 1.2 Add a new Terraform example file under `examples/provider/` showing a `locals` block
      with shared endpoints/credentials consumed by two or more resources'
      `elasticsearch_connection` blocks, with one resource adding a per-resource
      `headers = { "es-security-runas-user" = ... }` entry on top of the shared values; `terraform
      fmt` the file to match existing examples
- [ ] 1.3 Render the new example into `templates/index.md.tmpl` with `{{tffile ...}}`, next to the
      documentation added in 1.1
- [ ] 1.4 Run `make docs-generate` and commit the resulting `docs/index.md` changes so generated
      docs match the template

## 2. Differentiate the "client not configured" diagnostics

- [ ] 2.1 In `internal/clients/elasticsearch_scoped_client.go`, add a connection-block-present
      variant of `elasticsearchClientNotConfiguredError` that states the block replaces
      provider-level settings and must include its own endpoints; leave the existing
      provider-default message unchanged
- [ ] 2.2 In `internal/clients/provider_client_factory.go`, add a connection-block-present variant
      of `kibanaFleetClientNotConfiguredError` with the equivalent wording for `kibana_connection`;
      leave the existing provider-default message unchanged
- [ ] 2.3 Thread a "connection block configured" signal into
      `validateElasticsearchScopedClientEndpoints` and `validateKibanaScopedClientEndpoints` (for
      example, a boolean parameter set at each of the two call sites in `GetElasticsearchClient`
      and `GetKibanaClient`) so each validator selects the correct message without changing its
      existing pass/fail logic
- [ ] 2.4 Update `TestGetElasticsearchClient_EntityLocalMissingEndpoint` and
      `TestGetKibanaClient_EntityLocalMissingEndpoint` in
      `internal/clients/provider_client_factory_test.go` to assert on the new
      connection-block-present message text
- [ ] 2.5 Confirm `TestGetElasticsearchClient_ProviderDefaultMissingEndpoint` and
      `TestGetKibanaClient_ProviderDefaultMissingEndpoint` continue to assert on the unchanged
      provider-default message text

## 3. Validate

- [ ] 3.1 Run `make build`
- [ ] 3.2 Run the unit tests in `internal/clients/...` (`go test ./internal/clients/...`)
- [ ] 3.3 Run `OPENSPEC_TELEMETRY=0 ./node_modules/.bin/openspec validate
      clarify-connection-block-replace-semantics --type change` and resolve any reported issues
