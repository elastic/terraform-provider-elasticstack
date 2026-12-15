## Context

A resource-level `elasticsearch_connection` or `kibana_connection` block lets a single Terraform
configuration talk to a different cluster per resource. Today, when either block is configured at
all, the provider treats it as the **sole source** of connection settings for that entity's scoped
client and does not merge it with the provider-level block:

- `internal/clients/provider_client_factory.go:109` (`GetElasticsearchClient`) wraps the
  resource-level block in a brand-new `config.ProviderConfiguration{Elasticsearch: esConns}`
  (line 135) and builds the scoped client from that alone.
- `internal/clients/config/base.go:43` (`newBaseConfigFromFramework`) derives `Username`,
  `Password`, `APIKey`, and `BearerToken` exclusively from `config.Elasticsearch[0]` of whatever
  `ProviderConfiguration` it is given — for the resource-scoped path, that is the synthetic
  config built above, not the provider's original configuration.
- `internal/clients/config/elasticsearch.go:41` (`newElasticsearchConfigFromFramework`) likewise
  reads `Endpoints`, `Headers`, TLS, and auth fields only from that same synthetic
  `ProviderConfiguration`.
- The same all-or-nothing design exists for `kibana_connection`:
  `internal/clients/config/framework.go:34` (`NewFromFrameworkKibanaResource`) builds its own
  empty `baseConfig{}` (not derived from the provider's base config at all) and a synthetic
  `ProviderConfiguration{Kibana: kibanaConns}`.
- Environment variables are the one input that crosses the provider/resource boundary, and they
  **override** configured values rather than filling gaps: `withEnvironmentOverride`
  (`internal/clients/config/base.go:90`) returns the environment value whenever the variable is set
  (even to an empty string), regardless of what the connection block or the provider block
  configured. They are re-applied independently to every resolved connection by
  `withEnvironmentOverrides()` (`internal/clients/config/elasticsearch.go:140`,
  `internal/clients/config/base.go:61`, `internal/clients/config/kibana_oapi.go`,
  `internal/clients/config/fleet.go`). HCL-configured provider-level settings are not inherited.
  The precise precedence is:
  - Elasticsearch: `ELASTICSEARCH_ENDPOINTS`, `ELASTICSEARCH_USERNAME`, `ELASTICSEARCH_PASSWORD`,
    `ELASTICSEARCH_API_KEY` and `ELASTICSEARCH_INSECURE` replace the corresponding field of a
    configured `elasticsearch_connection` when set (`ELASTICSEARCH_INSECURE` only when it parses as
    a boolean; the others even when set to an empty string).
    `ELASTICSEARCH_BEARER_TOKEN`, `ELASTICSEARCH_ES_CLIENT_AUTHENTICATION` and
    `ELASTICSEARCH_CA_FINGERPRINT` replace the configured value only when **non-empty**: an
    explicitly empty value leaves the configured bearer token, client-authentication secret or CA
    fingerprint in place (`internal/clients/config/elasticsearch.go:156-168`; the Elasticsearch
    client reads its bearer token from there, not from the base config).
  - Kibana: `KIBANA_USERNAME`, `KIBANA_PASSWORD`, `KIBANA_API_KEY`, `KIBANA_BEARER_TOKEN`,
    `KIBANA_CA_CERTS` and `KIBANA_INSECURE` replace the corresponding field of a configured
    `kibana_connection` when set. `KIBANA_ENDPOINT` replaces the configured URL **unless**
    `TF_ELASTICSTACK_PREFER_CONFIGURED_KIBANA_ENDPOINT` parses as true and a URL is configured
    (`withEnvironmentOverrideUnlessConfigured`, `internal/clients/config/base.go:98`).
  - Fleet (derived from `kibana_connection`): `FLEET_ENDPOINT`, `FLEET_CA_CERTS` and the `FLEET_*`
    credentials replace the corresponding derived values when set.
  - Consequence: a "complete" connection block is only self-contained when the corresponding
    environment variables are unset. A practitioner who exports `ELASTICSEARCH_ENDPOINTS` or
    `ELASTICSEARCH_USERNAME` and also configures per-resource clusters will have the environment
    value win for every resource. This is existing behavior and is documented, not changed, here.
- If the resource block omits `endpoints`, `validateElasticsearchScopedClientEndpoints`
  (`internal/clients/provider_client_factory.go:165`) raises the generic
  `elasticsearchClientNotConfiguredError` (`internal/clients/elasticsearch_scoped_client.go:33`) —
  exactly the "Elasticsearch client not configured" error reported in issue #5419. The same
  generic message is raised by `validateKibanaScopedClientEndpoints`
  (`internal/clients/provider_client_factory.go:188`) via `kibanaFleetClientNotConfiguredError`
  (`internal/clients/provider_client_factory.go:29`) for the Kibana/Fleet path. Both validators
  are reused for the provider-default fallback path and the connection-block-present path today,
  so the message text cannot currently tell a practitioner which situation they are in.
- Every `elasticsearch_connection` and `kibana_connection` attribute is schema-`Optional` with no
  `Computed` default (`internal/schema/connection_spec.go`), so nothing in the schema hints that a
  partially-filled block is incomplete; Terraform accepts it and the failure only surfaces at
  client-resolution time.

This confirms the problem framing from the issue and the research comment: the block replaces,
it does not merge. That part of the research is accurate and is restated as explicit spec
requirements by this change.

## Deviation from the research recommendation

An automated research pass on this issue (see the issue's "Implementation research" comment)
recommended **Approach A**: merge a resource-level connection block onto the provider-level
connection when the resource block leaves `endpoints` empty, with field-group auth/TLS clearing
and key-by-key header union. The maintainer's direction on this issue explicitly overrides that
recommendation:

> do NOT implement connection merging/inheritance. A resource-level `elasticsearch_connection` /
> `kibana_connection` block intentionally REPLACES the provider-level settings for that resource.

This change follows the maintainer's direction, not the research recommendation. No merge,
inheritance, or new `inherit_from_provider` attribute is implemented or specified here. Instead,
the existing replace behavior is documented precisely (so practitioners don't discover it via a
confusing "client not configured" error), a `locals`-based pattern is shown for avoiding repeated
fields without changing provider behavior, and the "not configured" diagnostics are made to state
the replace rule when they fire on a connection-block-present entity. The scoped-client-resolution
spec is updated only to state this replace rule explicitly; none of its existing requirements
change.

## Goals / Non-Goals

**Goals:**
- Document, next to the existing "many different clusters" bullet in `templates/index.md.tmpl`,
  that a resource-level connection block replaces rather than merges with the provider-level
  block, that the block must be complete, and that environment variables **override** configured
  values (including the connection block's) when set.
- Show a `locals`-based pattern for sharing connection fields across resources without repeating
  literal values, including a variant that adds one extra header per resource.
- Make the "client not configured" diagnostic actionable when it fires because a connection block
  is present but incomplete, by stating the replace rule in that specific message.
- State the replace semantics as explicit, testable spec requirements on the two capabilities that
  already own this behavior (`provider-elasticsearch-scoped-client-resolution`,
  `provider-kibana-connection`), without changing any existing requirement.

**Non-Goals:**
- Merging or inheriting any field between provider-level and resource-level connection blocks.
- Adding an `inherit_from_provider` attribute or any other new schema attribute.
- Adding a dedicated run-as attribute or any Elasticsearch-side RBAC behavior.
- Addressing issue #5404, whose relationship to this issue is unverified.
- Changing the provider-default (no connection block at all) "client not configured" message —
  only the connection-block-present message changes.

## Decisions

### 1. Document replace semantics next to the existing cluster-fan-out bullet

`templates/index.md.tmpl:27` already tells practitioners that `elasticsearch_connection` lets the
provider "configure many different clusters at the same time." Add a follow-up sentence
immediately after it (and an equivalent note for `kibana_connection`) stating plainly that the
block replaces the provider-level block for that resource, must be complete (its own endpoints and
credentials), and that environment variables override configured connection values (including a
resource-level block's) when set, with the `TF_ELASTICSTACK_PREFER_CONFIGURED_KIBANA_ENDPOINT`
exception for `KIBANA_ENDPOINT`. This keeps the
clarification where a practitioner is already reading about the block's purpose, rather than in a
separate section they may not reach.

Why:
- The confusion in issue #5419 happened precisely because the practitioner read the "many
  different clusters" bullet, assumed partial overrides were additive, and only discovered
  otherwise from an error at apply time.

### 2. Add a `locals`-sharing example instead of changing any default behavior

Add a new example file under `examples/provider/` showing a `locals` block holding shared
endpoints/credentials, consumed by two (or more) resources' `elasticsearch_connection` blocks, with
one resource adding a `headers = { "es-security-runas-user" = ... }` entry on top of the shared
values. Render it into `templates/index.md.tmpl` with `{{tffile ...}}`, matching the existing
`provider.tf` / `provider-apikey.tf` / `provider-bearer.tf` pattern.

Why:
- This directly addresses the reporter's use case (adding a run-as header without repeating every
  field) without changing provider behavior — `locals` is a Terraform-native solution to "repeat
  these values across resources," and needs no provider code change at all.
- Matches the existing documentation convention of one example file per concept, rendered via
  `{{tffile ...}}`.

Alternatives considered:
- Document the `locals` pattern as literal HCL inside the Markdown template instead of a separate
  `.tf` example file: rejected because every other example in `templates/index.md.tmpl` uses a real,
  `terraform fmt`-checked example file, and an inline literal would not benefit from that
  formatting check.

### 3. Differentiate the "client not configured" message only on the connection-block-present path

Both `validateElasticsearchScopedClientEndpoints` and `validateKibanaScopedClientEndpoints` are
called from two call sites in `GetElasticsearchClient` / `GetKibanaClient`: once for the
provider-default fallback (no connection block at all) and once for the connection-block-present
path. Thread a boolean (e.g. `connectionBlockConfigured`) into each validator — or call a
connection-block-specific variant from the connection-block call site — so only the
connection-block-present diagnostic text changes. The provider-default message
(`elasticsearchClientNotConfiguredError`, `kibanaFleetClientNotConfiguredError`) stays exactly as
it is today, since that path has nothing to do with a connection block replacing anything.

The new connection-block-present message states that the connection block replaces provider
settings and must therefore include its own endpoints. It does **not** retain the existing guidance
to set provider-level `elasticsearch.endpoints` (or `kibana.endpoints` / `fleet.endpoint`): those
settings cannot repair a configured connection block, so recommending them on this path would point
at a fix that cannot work. The remediation it lists is limited to what can actually satisfy the
validator on this path: the resource-level `elasticsearch_connection.endpoints`
(`kibana_connection.endpoints`), or the applicable environment variables (`ELASTICSEARCH_ENDPOINTS`;
`KIBANA_ENDPOINT` or `FLEET_ENDPOINT`). Because environment variables override configured values,
the message is only reached when no usable environment endpoint is set either.

Why:
- A practitioner who only sees "set elasticsearch.endpoints, elasticsearch_connection.endpoints, or
  ELASTICSEARCH_ENDPOINTS" (today's message) has already set `elasticsearch_connection` — just
  without `endpoints` — so the message's own suggestion to "set elasticsearch_connection.endpoints"
  is confusing without the added context that the block must be self-contained.
- Scoping the message change to the connection-block-present path avoids any wording change for
  the far more common provider-default-missing-endpoint path, keeping that diagnostic's existing
  test assertions valid.

Alternatives considered:
- A single merged message covering both cases: rejected because it would need to describe replace
  semantics even to practitioners who never configured a connection block at all, adding noise to
  the most common "I forgot to configure the provider" error.

### 4. Update the spec capabilities that already own this behavior, as additive scenarios only

Add new requirements to `provider-elasticsearch-scoped-client-resolution` and
`provider-kibana-connection` stating the replace semantics and the differentiated diagnostic
explicitly. Do not edit any existing requirement text in either spec — the "rebuilt from that
connection" language already present in both specs is accurate and is left unchanged; these are
new scenarios that make the already-true replace behavior explicit and testable, plus new
requirements for the diagnostic-message behavior that is being added.

Why:
- Matches the maintainer's explicit instruction to update
  `provider-elasticsearch-scoped-client-resolution` "only if needed... Do not change existing
  requirements."
- `provider-kibana-connection` already owns the Kibana scoped-client-resolution requirements
  (there is no separate `provider-kibana-scoped-client-resolution` capability), so the Kibana-side
  replace-semantics and diagnostic requirements belong there for symmetry with the Elasticsearch
  capability.

## Open questions

> Copied verbatim from the issue's automated research comment. Items 1 and 2 relate to merge
> semantics that this change does not implement, per the maintainer's direction above — they are
> retained here only because the instructions governing this proposal process require copying the
> research comment's open questions verbatim; they are not blocking for this documentation-only
> change. Items 3–5 remain relevant context for anyone revisiting merge/inheritance as a future,
> separate feature request.

- `headers` key-by-key union (resource keys win on collision) is recommended above, but this is a
  judgment call with no existing precedent in the codebase (unlike auth fields, which have a
  Kibana-only analog) — worth confirming with maintainers before implementation, since it changes
  behavior for anyone who sets conflicting header keys at both levels.
- The recommendation above resolves the auth-conflict question as "any resource-level auth field
  clears the full provider-level auth group, scoped to same-cluster merges only" — this still needs
  maintainer sign-off since it is new ES-side logic with no existing precedent to copy verbatim
  (only a Kibana-config analog, `internal/clients/config/auth.go:31-76`, which operates on a
  different struct type).
- Should this merge apply uniformly to `elasticsearch_connection` and `kibana_connection`, or only
  to `elasticsearch_connection` as reported? (There is no resource-scoped `fleet_connection` block
  to extend — confirmed absent from `internal/`.) The Kibana block has the identical all-or-nothing
  design and no `headers` field today (`internal/clients/config/provider.go:46-54`), so scope and
  urgency may differ.
- Is there a minimum Elasticsearch version requirement for the `es-security-runas-user` run-as
  header? UNVERIFIED — not stated on either consulted Elastic docs page, and run-as is a header the
  provider merely passes through (it adds no new ES API call), so the merge change itself needs no
  new version gate. Versioning strategy: do not add a version-requirement gate for the merge/headers
  behavior itself (it's provider-side plumbing); separately, the `run_as` privilege is explicitly
  tagged "Elastic Cloud Serverless: Unavailable" on the security-privileges reference (a
  deployment-flavor restriction, not a version floor), so any acceptance test or example using
  run-as should target a non-Serverless, stateful Elasticsearch test cluster — following the
  existing version-requirement pattern
  (`internal/elasticsearch/security/apikey/versions.go:25-30`, enforced via
  `entitycore.EnforceVersionRequirements`,
  `internal/entitycore/version_requirements.go:116-160`) only if a future need arises to gate the
  merge behavior itself on a minimum stack version.
- How does this interact with #5404 (referenced by the reporter)? Its content was not available to
  this research run — UNVERIFIED whether it shares a root cause with this issue or is a separate,
  unrelated bug.

## Risks / Trade-offs

- **Changing the diagnostic message text could break downstream tooling or documentation that
  matches on the old exact string** → The change is scoped to the connection-block-present path
  only; the provider-default message most commonly referenced in existing docs/support threads is
  unchanged. Existing unit tests that assert on the old connection-block-present string
  (`TestGetElasticsearchClient_EntityLocalMissingEndpoint`,
  `TestGetKibanaClient_EntityLocalMissingEndpoint`) are updated as part of the same change.
- **A practitioner may still expect merge behavior after reading the new documentation** → The
  `locals` example gives a concrete, working alternative so the documentation isn't purely "no, you
  can't do that."
- **Threading a "connection block configured" flag into the shared endpoint validators touches a
  code path used by every Elasticsearch- and Kibana-backed entity** → Keep the change additive
  (a boolean parameter or a thin wrapper function), and do not alter the validators' existing
  pass/fail logic — only the diagnostic text selected on the already-existing failure path changes.
