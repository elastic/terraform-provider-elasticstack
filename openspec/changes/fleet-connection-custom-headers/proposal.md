## Why

The `kibana { headers = {...} }` block (added in
[`kibana-connection-custom-headers`](../kibana-connection-custom-headers/)) lets the provider send custom
HTTP headers (e.g. `CF-Access-Client-Id`/`CF-Access-Client-Secret` for a Cloudflare Access-protected Kibana)
on outgoing Kibana API requests. Fleet resources (for example `elasticstack_fleet_integration`) do not
receive them today: `toFleetConfig()` in `internal/clients/config/kibana_oapi.go` clears `Headers` when
deriving the Fleet client configuration from the effective Kibana configuration. Every other Kibana field
(endpoint, credentials, CA certs, insecure) is inherited, so headers are the odd one out. A user who puts
Kibana and Fleet behind a header-authenticating reverse proxy gets working Kibana resources and a failing
Fleet resource (`Error: Failed to parse response ... API returned success status but response body was nil or
not JSON`, because the proxy serves its HTML login page)
([#5510](https://github.com/elastic/terraform-provider-elasticstack/issues/5510)). The Kibana design cleared
headers to avoid sending a Kibana-proxy header to a different Fleet host. This change keeps that protection by
a simpler rule: an explicitly configured Fleet endpoint means a separate connection, which inherits no Kibana
headers.

## What Changes

- **Fleet inherits Kibana headers by default.** `toFleetConfig()` stops clearing `Headers` and copies the map
  (a new map, defensively, so the Fleet and Kibana clients never share one). This covers the provider-level path
  and the resource-level `kibana_connection` path, which also builds its Fleet config through `toFleetConfig()`
  (`NewFromFrameworkKibanaResource`, `internal/clients/config/framework.go`).
- **An explicit Fleet endpoint stops inheritance.** If `fleet.endpoint` is a non-empty known value, or
  `FLEET_ENDPOINT` is set to a non-empty value (on either path), the Fleet client inherits no Kibana headers.
  This is presence-based, never a comparison of endpoint values (so an explicit endpoint equal to Kibana's
  also stops inheritance). It applies to headers only; credential, CA, and insecure inheritance are unchanged.
- **New `fleet { headers }` attribute that replaces the inherited set**: when `fleet.headers` is configured
  (including `{}`), it is exactly the Fleet header set and no Kibana header is inherited; there is no merging.
  Null or absent inherits. An unknown value sends no headers. Added to `GetFleetFWConnectionBlock()` (`internal/schema/connection.go`) with the
  same contract as `kibana { headers }`: `Optional`, `Sensitive`, `types.StringType` elements, no schema-level
  validators. Add `Headers types.Map` (`tfsdk:"headers"`) to `FleetConnection`
  (`internal/clients/config/provider.go`).
- Extract the reserved-name and case-insensitive-duplicate validation from `buildKibanaOapiConfigFromFramework`
  into a shared helper and reuse it for `fleet.headers`, with the same reserved list (`authorization`,
  `content-length`, `host`, `kbn-xsrf`, `trailer`, `transfer-encoding`). Inherited Kibana headers were already
  validated and are not re-validated.
- Decode, validate, and apply `fleet.headers` (replacing the inherited set) in `newFleetConfigFromFramework`
  (`internal/clients/config/fleet.go`).
- Trim leading/trailing whitespace from Fleet header names and values, matching Kibana and Elasticsearch.
- **No Fleet → Kibana inheritance of headers.** `fleet.headers` does not appear on Kibana requests, including
  when the Kibana client inherits the Fleet endpoint through the existing field fallback.
- A resource-level `kibana_connection` has no `fleet.headers` equivalent: its Fleet client gets that block's
  headers (unless `FLEET_ENDPOINT` is set), and the provider-level `fleet {}` block stays ignored on that path.
- No Fleet/Kibana/Stack minimum-version gate.

This reverses the earlier direction that Kibana headers must never be forwarded to Fleet (the issue's
"Approach B"), and reverses behavior shipped in 0.17.0; see design.

## Capabilities

### New Capabilities

- `provider-fleet-connection`: Fleet's `headers` attribute (schema, validation), the Kibana-to-Fleet header
  inheritance and replace rule, the explicit-endpoint exception, and the Fleet-to-Kibana exclusion.

### Modified Capabilities

- None formally, by the human direction to author a fresh spec. However this change **supersedes** the
  requirement "Fleet client excludes Kibana-only headers" in the still-unarchived change
  `kibana-connection-custom-headers` (it is not yet in the canonical `provider-kibana-connection` spec). That
  requirement and its scenario must be removed or reversed there before either change is archived; see tasks.

## Impact

- **Changed code**: `internal/schema/connection.go` (new attribute), `internal/clients/config/provider.go`
  (`FleetConnection.Headers`), `internal/clients/config/kibana_oapi.go` (`toFleetConfig()` copies headers;
  shared validator extracted), `internal/clients/config/fleet.go` (explicit-endpoint rule, decode, validate,
  replace), `internal/clients/config/framework.go` (explicit-endpoint rule via `FLEET_ENDPOINT` on the scoped
  path).
- **Changed tests** (each asserts the opposite of the new behavior; invert and rename):
  `TestFleetConfiguration_excludesKibanaHeaders` (`provider/acc_test.go`),
  `TestNewFromFramework_kibanaHeadersDoNotReachFleetRequest` and
  `Test_newFleetConfigFromFramework_excludesProviderKibanaHeaders` (`internal/clients/config/fleet_test.go`),
  and `TestGetKibanaClient_EntityLocalHeadersDoNotReachFleetRequest`
  (`internal/clients/provider_client_factory_test.go`). Note that the acceptance test configures an explicit
  `fleet_endpoint`, so under the new rule Kibana headers would still not reach Fleet there; the test must be
  rewritten, not just inverted, to cover the no-explicit-endpoint case.
- **New tests**: see tasks.
- **Docs**: generated `fleet` block docs gain `headers`; the index template's Fleet paragraph and the
  `kibana.headers` description describe inheritance and the explicit-endpoint rule.
- **Behavior change for existing users**: configurations that set `kibana.headers` and no explicit Fleet
  endpoint now also send those headers on Fleet requests (previously none). Fleet usually shares Kibana's host
  in that case, so this is the intended fix. Because inheritance stops whenever a Fleet endpoint is explicitly
  configured, cross-host setups do not receive Kibana headers. Fleet redirects across scheme or origin now fail
  when headers are present.
- **Asymmetry to document**: credentials remain inherited per field even when `fleet.endpoint` is set (a Kibana
  `api_key` still goes to an explicit Fleet endpoint unless Fleet sets its own auth); only headers are cleared
  by an explicit endpoint. Changing credentials would be a breaking change and is out of scope.
- **Out of scope**: Fleet → Kibana header inheritance; credentials behavior on an explicit endpoint; a
  Fleet-specific override on resource-level `kibana_connection`; endpoint-comparison logic; per-header unset;
  generated client changes; `transport.RoundTrip` changes.
