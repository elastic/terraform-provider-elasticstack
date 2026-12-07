## Why

Issue #5419: a practitioner added an `elasticsearch_connection` block to a single
`elasticstack_elasticsearch_security_api_key` resource containing only `headers = {
"es-security-runas-user" = ... }`, expecting it to layer on top of the provider-level
`elasticsearch { ... }` block. Instead the resource failed with "Elasticsearch client not
configured", because a resource-level connection block does not merge with the provider block —
it fully replaces it. `internal/clients/provider_client_factory.go:135`
(`GetElasticsearchClient`) builds the scoped client from a synthetic
`config.ProviderConfiguration{Elasticsearch: esConns}` containing only the resource block;
`internal/clients/config/base.go:43` (`newBaseConfigFromFramework`) and
`internal/clients/config/elasticsearch.go:41` (`newElasticsearchConfigFromFramework`) then derive
every credential and endpoint field from that synthetic configuration alone. The provider-level
`defaultClient` contributes nothing but a version string. The same design exists for
`kibana_connection` via `internal/clients/config/framework.go:34`
(`NewFromFrameworkKibanaResource`), which builds its own empty `baseConfig` and a synthetic
`ProviderConfiguration{Kibana: kibanaConns}` from scratch. Environment variables are the one input
that crosses the boundary, and they **override** configured values (including a resource-level
connection block's) rather than filling gaps (e.g. `ELASTICSEARCH_ENDPOINTS`), re-applied
independently by
`withEnvironmentOverrides()` in `internal/clients/config/elasticsearch.go:140` and
`internal/clients/config/base.go:61` regardless of which connection block supplied the rest of the
configuration.

This behavior is correct and intentional — it is what lets a single Terraform configuration safely
target a different, isolated Elasticsearch or Kibana cluster per resource, without leaking the
provider's credentials across a cluster boundary. The problem is that none of this is documented,
and the error a practitioner sees when they only set one field (like `headers`) gives no hint that
the block needs to be complete. Per explicit maintainer direction on the issue, this change does
**not** add merge/inheritance behavior (an earlier automated research pass on this issue had
recommended a scoped merge; the maintainer directed that it be documentation-only — see
`design.md` for the deviation). It documents the existing replace semantics, shows how to avoid
repeating fields with `locals`, and makes the "client not configured" diagnostics explain what is
missing when a connection block is present.

## What Changes

- `templates/index.md.tmpl`: next to the existing bullet about `elasticsearch_connection`
  supporting many clusters, add that a resource-level `elasticsearch_connection` or
  `kibana_connection` block **replaces**, rather than merges with, the provider-level block for
  that resource. The block must be complete (its own endpoints plus credentials); nothing is
  inherited from the provider block; environment variables (e.g. `ELASTICSEARCH_ENDPOINTS`,
  `ELASTICSEARCH_USERNAME`) **override** the corresponding connection-block fields when set, with
  `KIBANA_ENDPOINT` yielding to a configured URL only when
  `TF_ELASTICSTACK_PREFER_CONFIGURED_KIBANA_ENDPOINT` is true.
- Add a new Terraform example under `examples/provider/` (rendered into the template with
  `{{tffile ...}}`, matching the existing `provider.tf` / `provider-apikey.tf` pattern) that shares
  connection fields across resources with a `locals` block, including one resource that adds a
  per-resource header (e.g. `es-security-runas-user`) while repeating the shared endpoints and
  credentials from the same `locals` value.
- Extend the "Elasticsearch client not configured" diagnostic
  (`internal/clients/elasticsearch_scoped_client.go:33`,
  surfaced by `internal/clients/provider_client_factory.go:165`
  `validateElasticsearchScopedClientEndpoints`) and the Kibana/Fleet equivalent
  (`internal/clients/provider_client_factory.go:29` `kibanaFleetClientNotConfiguredError`,
  surfaced by `internal/clients/provider_client_factory.go:188`
  `validateKibanaScopedClientEndpoints`) so that, specifically when the entity has a connection
  block configured (as opposed to falling back to provider defaults), the message states that the
  block replaces provider settings and must include its own endpoints. The provider-default-path
  message is unchanged.
- Update the unit tests in `internal/clients/provider_client_factory_test.go` that assert on the
  current message text for the connection-block-present path
  (`TestGetElasticsearchClient_EntityLocalMissingEndpoint`,
  `TestGetKibanaClient_EntityLocalMissingEndpoint`) to assert on the new, differentiated message.
- Regenerate `docs/index.md` with `make docs-generate` so generated docs match the template (an
  implementer step for the follow-up implementation change; not performed by this proposal-only
  change).
- Add delta spec scenarios to `provider-elasticsearch-scoped-client-resolution` and
  `provider-kibana-connection` stating the replace semantics and the differentiated diagnostic
  explicitly, without altering any existing requirement.

## Capabilities

### New Capabilities

- None. This change extends two existing capabilities.

### Modified Capabilities

- `provider-elasticsearch-scoped-client-resolution`: adds requirements stating that a configured
  `elasticsearch_connection` replaces rather than merges with provider-level Elasticsearch
  settings, and that the Elasticsearch "not configured" diagnostic differentiates the
  connection-block-present case from the provider-default-missing case.
- `provider-kibana-connection`: adds requirements stating the equivalent replace semantics for
  `kibana_connection`, and the differentiated "not configured" diagnostic for the Kibana/Fleet
  scoped-client path.

## Impact

- **Changed code** (follow-up implementation change, not this proposal): `templates/index.md.tmpl`;
  a new file under `examples/provider/`; `internal/clients/elasticsearch_scoped_client.go`
  (`elasticsearchClientNotConfiguredError` and its connection-block-present variant);
  `internal/clients/provider_client_factory.go` (`kibanaFleetClientNotConfiguredError` and its
  connection-block-present variant, plus the call sites in `validateElasticsearchScopedClientEndpoints`
  and `validateKibanaScopedClientEndpoints` that must know whether a connection block was present).
- **Changed tests** (follow-up implementation change): `internal/clients/provider_client_factory_test.go`.
- **Changed docs** (follow-up implementation change): `docs/index.md`, regenerated via
  `make docs-generate`.
- **Out of scope**: any merge or inheritance behavior between provider-level and resource-level
  connection blocks; a new `inherit_from_provider` attribute; a dedicated run-as attribute; issue
  #5404 (a separate, unverified-relationship bug reported by the same user).
