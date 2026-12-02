## 1. Fleet connection block gains a `headers` attribute

- [x] 1.1 Add a `headers` map-of-string attribute to `GetFleetFWConnectionBlock()`
      (`internal/schema/connection.go`): `Optional`, `Sensitive`, `types.StringType`, reusing `attrHeaders`,
      with a new `descFleetHeaders` adapted from `descKbHeaders` (debug-log warning; Fleet inherits
      `kibana.headers` unless an explicit Fleet endpoint is set; configuring `fleet.headers` replaces (does not
      merge with) the inherited set and `{}` sends none; credentials still inherit with an explicit endpoint;
      Kibana calls use `kibana.headers` only)
- [x] 1.2 Add `Headers types.Map` (`tfsdk:"headers"`) to `FleetConnection`
      (`internal/clients/config/provider.go`)
- [x] 1.2a Add schema/struct tests mirroring `TestKibanaConnectionBlock_acceptsSensitiveStringMapHeaders` and
      `TestKibanaConnection_headersUseSingleStringValues`
- [x] 1.3 Regenerate provider docs. Update `templates/index.md.tmpl` (the "Fleet resources will re-use any
      Kibana or Elasticsearch credentials" paragraph) to describe header inheritance, replacement by
      `fleet.headers`, and the explicit-endpoint rule. Leave `descKbHeaders` (`internal/schema/connection_constants.go`) unchanged: it is shared
      with every entity-local `kibana_connection` block, so editing it regenerates docs for all of them and
      `make check-docs` fails on any uncommitted `docs/` diff. Put the Fleet explanation only in
      `descFleetHeaders` and the index template

## 2. Shared header validation

- [x] 2.1 Extract the validation loop from `buildKibanaOapiConfigFromFramework` into
      `validateConnectionHeaders(headers, entityLabel)` returning a trimmed copy; titles exactly
      `"Invalid <label> custom header"` (reserved) and `"Invalid <label> custom headers"` (collision); keep
      sorted-key iteration; callers append diagnostics before the `HasError()` check
- [x] 2.2 Rename `reservedKibanaHeaderNames` to `reservedConnectionHeaderNames`, set unchanged
- [x] 2.3 Confirm existing Kibana header tests still pass unchanged
- [x] 2.4 Add Kibana-side tests asserting `Summary()` for both diagnostics, one diagnostic per reserved key,
      and N-1 sorted collision diagnostics

## 3. Fleet inherits Kibana headers, stops on an explicit endpoint, and replaces them with its own

- [x] 3.1 Change `toFleetConfig()` to copy `Headers` into a new map (nil stays nil) instead of setting nil
- [x] 3.2 Add one shared helper implementing the explicit-endpoint rule (`fleet.endpoint` known and non-empty,
      or `FLEET_ENDPOINT` non-empty) that clears inherited `Headers`; call it in
      `newFleetConfigFromFramework` after `toFleetConfig()` and before applying `fleet.headers`, and in
      `NewFromFrameworkKibanaResource` after `toFleetConfig()` (env only there)
- [x] 3.3 Decode `fleet.headers` in `newFleetConfigFromFramework` when known (including `{}`), validate with
      label `"Fleet"`, and return diagnostics on error
- [x] 3.4 Apply `fleet.headers`: null/absent leaves the (possibly cleared) inherited headers; known replaces
      them with the trimmed result (nil when empty); unknown sets `Headers = nil`
- [x] 3.5 Confirm credential, CA, and insecure inheritance are unchanged by an explicit endpoint, and that the
      provider-level `fleet {}` block stays ignored on the scoped path

## 4. Unit tests

- [x] 4.00 Test isolation: every new or inverted test that sends Fleet requests must truly unset
      `FLEET_ENDPOINT` (and `KIBANA_ENDPOINT`), e.g. via `unsetEnvironmentVariables` as at `fleet_test.go:84` or
      `t.Setenv` followed by `os.Unsetenv` as at `provider/acc_test.go:97-101`; `t.Setenv(..., "")` is not enough
      because `withEnvironmentOverrides` uses `LookupEnv` and would blank the URL. The shared helper
      `newScopedClientFromFactoryWithHeaders` (`provider_client_factory_test.go:~290`) does not isolate
      `FLEET_ENDPOINT` and must be updated or wrapped
- [x] 4.0 Invert, rewrite, and rename the existing tests that assert Kibana headers do NOT reach Fleet:
      `TestNewFromFramework_kibanaHeadersDoNotReachFleetRequest` (`fleet_test.go:34`; its setup uses a Fleet
      endpoint, so it needs a no-explicit-endpoint variant plus an explicit-endpoint variant that still asserts
      no header),
      `Test_newFleetConfigFromFramework_excludesProviderKibanaHeaders` (`fleet_test.go:83-157`, incl. the
      `require.Nil(fleetCfg.Headers)` at ~156), and `TestGetKibanaClient_EntityLocalHeadersDoNotReachFleetRequest`
      (`provider_client_factory_test.go:194`)
- [x] 4.1 `fleet_test.go`: with no explicit endpoint, omitted/null `fleet.headers` leaves `fleetCfg.Headers`
      equal to the Kibana headers; configured `fleet.headers` replace them (no Kibana header remains); `{}`
      yields nil `Headers`; unknown yields nil `Headers`
- [x] 4.2 Wire-level: with `fleet.headers` configured, exactly the `fleet.headers` set (and no Kibana header)
      is on the request
- [x] 4.3 Aliasing (covered by `Test_toFleetConfig_copiesHeaders` and the `fleet_test.go` table, which asserts the Kibana config is unchanged): the Kibana config's `Headers` map is unchanged and the Fleet and Kibana maps are distinct
      (not the same map identity); extend `Test_newFleetConfigFromFramework` with a case whose
      Kibana config has headers so the copy is exercised
- [x] 4.4 Reserved-name and case-duplicate rejection on `fleet.headers` behave like Kibana's; trimming works;
      inherited Kibana headers are not re-validated
- [x] 4.5 Explicit-endpoint rule: `fleet.endpoint` set (different host and same value as Kibana) clears
      inherited headers but keeps `fleet.headers`; `FLEET_ENDPOINT` non-empty clears them; empty/unset
      `FLEET_ENDPOINT` and an unknown `fleet.endpoint` inherit; Kibana credentials are still inherited with an
      explicit endpoint
- [x] 4.6 `NewFromFrameworkKibanaResource`: scoped Fleet config carries `kibana_connection.headers` without
      `FLEET_ENDPOINT` and has none with it
- [x] 4.7 Factory-level test (needs a new helper: build via `NewProviderClientFactoryFromFramework` with
      `Fleet{Headers}`; `newScopedClientFromFactoryWithHeaders` takes no provider-level Fleet; unset
      `FLEET_ENDPOINT`/`KIBANA_ENDPOINT` as `TestGetKibanaClient_ProviderFleetEndpointOnly` does): provider
      `Fleet{Endpoint, Headers}` plus a resource-level `kibana_connection` gives a scoped Fleet client that
      sends the scoped headers and not the provider-level `fleet.headers` (assert on an `httptest` server)
- [x] 4.8 `withFleetBlockFallback`: a `fleet {}`-only provider yields a Kibana config that inherits endpoint
      but has nil `Headers`; `fleet.headers` never appears in the Kibana config
- [x] 4.9 `fleet.NewClient` against an `httptest` server: a cross-origin redirect and an http→https same-host
      redirect are both rejected without forwarding headers
- [x] 4.10 A null element in `fleet.headers` is sent as an empty header; a known map containing an unknown
      element is sent as an empty header, identical to Kibana (no error diagnostic; Kibana does not raise one)

## 5. Acceptance coverage

- [x] 5.1 Rewrite `TestFleetConfiguration_excludesKibanaHeaders` (`provider/acc_test.go`) and its testdata:
      today it sets an explicit `fleet_endpoint`, which under the new rule still receives no Kibana header, so
      keep that as an "explicit endpoint stops inheritance" test (rename accordingly) and keep its env-isolation
      pattern (`PreferConfiguredKibanaEndpointEnvVar`, explicit `FLEET_ENDPOINT` handling)
- [x] 5.2 Add an acceptance test (new testdata dir `provider/testdata/<TestName>/read/main.tf`) with no explicit
      Fleet endpoint asserting an inherited Kibana header reaches a recorded Fleet request, that configured
      `fleet.headers` replace it (the Kibana header is absent), that `fleet { headers = {} }` sends none, and
      that `fleet.headers` is absent from Kibana requests
- [x] 5.3 (CI matrix instruction, not an assertion) Run across the standard supported-Stack-version matrix;
      no Stack-version gate

## 6. Reconcile with the unarchived Kibana change

- [x] 6.1 Reconciled `openspec/changes/kibana-connection-custom-headers/` in this PR: the "Fleet client excludes
      Kibana-only headers" requirement is replaced by "Fleet client inherits Kibana headers by default"
      (pointing at `provider-fleet-connection`), and its proposal, design (Goals, Non-Goals, Decision 5, tests,
      Risks) and tasks (section 4, left checked as shipped history) are marked superseded
- [x] 6.2 Do not edit `CHANGELOG.md` (its `[Unreleased]` section is auto-generated per
      `dev-docs/high-level/contributing.md`). Instead put the behavior change in the implementation PR title and
      description for release notes: Kibana headers shipped in 0.17.0 with Fleet excluded; now `kibana.headers`
      are also sent on Fleet requests unless a Fleet endpoint is explicitly configured or `fleet.headers` is set;
      Fleet redirects across scheme or origin now fail when headers are present
