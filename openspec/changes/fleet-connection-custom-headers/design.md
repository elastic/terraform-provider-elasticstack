## Context

The provider's `fleet {}` connection block is hand-written in `GetFleetFWConnectionBlock()`
(`internal/schema/connection.go`), a `fwschema.ListNestedBlock` capped at one entry. It is not generated from
`connectionBlockSpec` and has one call site (the provider schema, `provider/plugin_framework.go`). There is no
entity-local `fleet_connection` block.

`fleet.Config` is a type alias of `kibanaoapi.Config`, and `fleet.NewClient` wraps
`kibanaoapi.NewClientWithLabel`. The shared `transport.RoundTrip` injects `Config.Headers` on every request for
both clients, and the cross-origin-redirect guard activates whenever `Config.Headers` is non-empty. No
transport change is needed.

`toFleetConfig()` (`internal/clients/config/kibana_oapi.go`) is a struct copy of the effective Kibana config
that nils `Headers`. It has three callers: `newFleetConfigFromFramework` (provider level),
`NewFromFrameworkKibanaResource` (`framework.go`, resource-level `kibana_connection`), and `NewFromEnv`
(`env.go`). The provider-level path then applies the `fleet {}` block's auth/endpoint/CA/insecure overrides,
and `fleetConfig.withEnvironmentOverrides()` applies `FLEET_*` env vars (including `FLEET_ENDPOINT`) after.
Credentials are inherited per field: `fleet.endpoint` replaces only the URL, and Fleet auth replaces Kibana's
only when Fleet sets its own. The reserved-header and case-collision validation for Kibana is inline in
`buildKibanaOapiConfigFromFramework` using the package-level `reservedKibanaHeaderNames`.

Direction history: the first revision followed the issue's human direction (dedicated `fleet.headers`, no
Kibana-to-Fleet forwarding, fresh spec). Review found this left Fleet entities with a resource-level
`kibana_connection` unfixable, and the direction was revised: Fleet inherits Kibana headers. A later round
added an opt-out bool, replaced by the simpler presence rule in Decision 4, and a merge of `fleet.headers` over
the inherited set, replaced by replace semantics in Decision 3. The "fresh capability spec" and "same reserved-name list via shared validator" directions are
retained.

## Goals / Non-Goals

**Goals:**
- Fleet requests carry the Kibana connection's headers by default, on both the provider-level and the
  resource-level `kibana_connection` paths.
- Setting an explicit Fleet endpoint (`fleet.endpoint` or `FLEET_ENDPOINT`) means a separate connection that
  inherits no Kibana headers.
- `fleet { headers }`, when configured, is the complete Fleet header set (no merging); `{}` sends none.
- Fleet header validation uses the same reserved-name list and case rule as Kibana via one shared helper.
- Fleet headers never flow into the Kibana connection.

**Non-Goals:**
- Fleet → Kibana header inheritance (decided: not wanted).
- Changing credential inheritance when `fleet.endpoint` is set (breaking; out of scope).
- A Fleet-specific override on the resource-level `kibana_connection` block.
- Comparing endpoint values in any form.
- Merging Fleet and Kibana headers, and per-header unset of an inherited header.
- Any change to generated clients or to `transport.RoundTrip`.

## Decisions

### 1. `toFleetConfig()` copies Kibana headers instead of clearing them

Replace `config.Headers = nil` with a copy of the map (nil stays nil). `fleetConfig(k)` is a struct copy, so
without a copy both clients would share one map; nothing mutates it today, but a future change could silently
affect the other client, so the copy is a cheap guard.

Because `NewFromFrameworkKibanaResource` and `NewFromEnv` also call `toFleetConfig()`, the resource-level Fleet
client inherits `kibana_connection.headers` with no further change except the `FLEET_ENDPOINT` rule in
Decision 4. `NewFromEnv` has no headers, so it is unaffected.

Why: fixes #5510 on both paths and removes the inconsistency that headers alone are not inherited.

Alternatives considered:
- Dedicated `fleet.headers` with no inheritance (the first revision): leaves the resource-level path broken and
  makes users configure headers twice.
- Fleet-specific override field on `kibana_connection`: a large schema change across every covered entity, and
  still requires duplicated configuration.
- Inherit only when endpoint values match: rejected; value comparison is brittle (trailing slashes, ports, DNS
  aliases) and was ruled out by human direction.

### 2. Add `headers` to `GetFleetFWConnectionBlock()`, not via `connectionBlockSpec`

Add `attrHeaders: fwschema.MapAttribute{ Optional, Sensitive, ElementType: types.StringType, MarkdownDescription:
descFleetHeaders }` to the block's `Attributes`, matching `fwConnAttrFactory.mapAttr`. `descFleetHeaders` is
adapted from `descKbHeaders` (which itself is left unchanged, since it is shared with every entity-local
`kibana_connection` block and editing it would regenerate docs for all of them), keeps its debug-log warning,
and states: Fleet inherits `kibana.headers` unless an explicit Fleet endpoint is set; `fleet.headers`, when
configured, replaces the inherited set and `{}` sends none; credentials still inherit; Kibana calls made by Fleet
entities use `kibana.headers` only. Routing `fleet {}` through `connectionBlockSpec` is rejected as disproportionate churn.

### 3. Shared validator; `fleet.headers` replaces the inherited set

Extract the loop from `buildKibanaOapiConfigFromFramework` into

```go
func validateConnectionHeaders(headers map[string]string, entityLabel string) (map[string]string, fwdiags.Diagnostics)
```

returning a trimmed copy. Titles are exactly `"Invalid " + label + " custom header"` (reserved name) and
`"Invalid " + label + " custom headers"` (case collision), so Kibana's strings stay byte-identical. Sorted-key
iteration is kept (one diagnostic per reserved key; N colliding keys give N-1 sorted diagnostics). The map
`reservedKibanaHeaderNames` is renamed (e.g. `reservedConnectionHeaderNames`); it is referenced nowhere else.
Existing quirks are preserved: names compare after `TrimSpace`+`ToLower`, so whitespace-only differences use
the "differ only by case" message; empty names are not rejected.

In `newFleetConfigFromFramework`, inside the `cfg.Fleet` block and after `toFleetConfig()` and the Decision 4
rule, apply `fleet.headers` as follows:
- null or absent: leave the (possibly cleared) inherited headers.
- known, including an empty map: decode (`ElementsAs`), validate with label `"Fleet"`, and set
  `config.Headers` to the trimmed result (nil when empty). This replaces the inherited set outright; nothing is
  merged, so no case-insensitive merge, delete-then-set, or collision-precedence logic is needed. A null
  element decodes to `""` as for Kibana and is sent as an empty header.
- unknown (`!IsKnown && !IsNull`): set `config.Headers = nil`. This fails closed, matching how an unknown
  `kibana.headers` sends none, instead of silently inheriting.

`withEnvironmentOverrides()` never touches `Headers`, so ordering relative to it is safe. The map copy in
Decision 1 is now defensive (nothing mutates the Fleet map), kept so the two clients never share a map.

Why replace, not merge: consistent with the explicit-endpoint rule ("configure Fleet explicitly and you own
it"); one-sentence mental model; removes the collision/spelling/aliasing/null-element edge cases. Cost: a user
adding one Fleet-only header must repeat shared headers (a Terraform local keeps it DRY), and this differs from
an earlier "merge, Fleet wins" expectation, so the attribute description states it plainly. `headers = {}` is
the explicit "send none" form.

Alternatives considered:
- Merge with Fleet winning: friendlier for the shared-plus-one case, but needs case-insensitive merge and
  precedence rules, has an untestable name-spelling requirement, and silently carries Kibana headers when a
  user only meant to add one.

### 4. An explicit Fleet endpoint stops inheritance (headers only)

Define "explicit Fleet endpoint" as `fleet.endpoint` known and non-empty, or `FLEET_ENDPOINT` set to a non-empty
value. When true, drop the inherited headers (`config.Headers = nil`) before applying `fleet.headers`.

- Provider level: in `newFleetConfigFromFramework`, evaluate the rule. The `FLEET_ENDPOINT` part must run
  outside the `if len(cfg.Fleet) > 0` block (a provider with no `fleet {}` block and `FLEET_ENDPOINT` set must
  still clear inherited headers); the `fleetCfg.Endpoint` part runs inside it. Read `os.Getenv("FLEET_ENDPOINT")` after `toFleetConfig()` and before applying `fleet.headers` in Decision 3. Clearing must
  happen first, never after, or it would wipe `fleet.headers` too.
- Scoped path: in `NewFromFrameworkKibanaResource`, after `toFleetConfig()`, clear `Headers` when
  `FLEET_ENDPOINT` is non-empty. There is no `fleet {}` block there.
- Implement as one small helper shared by both call sites so the definition cannot drift.
- An unknown `fleet.endpoint` (`ValueString()` is `""`) does not override the URL today, so it is not explicit
  and inherits; this is consistent because the headers go to the same URL the client actually uses.
- Existing quirk, unchanged: `withEnvironmentOverrides()` uses `os.LookupEnv`, so `FLEET_ENDPOINT=""` sets the
  URL to `""`. The new rule keys off non-empty only, so an empty value inherits (and the URL is still empty).

Why:
- Presence-based, never value comparison, so it does not contradict the "no endpoint comparison" direction and
  has no brittleness (an explicit endpoint equal to Kibana's still stops inheritance, which is the expected and
  documented cost).
- Same-host users (the #5510 case) have no `fleet.endpoint` and still inherit.
- It closes the cross-host leak, the `FLEET_ENDPOINT` env path, and the scoped-path `FLEET_ENDPOINT` path
  without any new schema attribute.

Why headers only: credentials are inherited per field today (a Kibana `api_key` goes to an explicit
`fleet.endpoint` unless Fleet sets its own auth). Making an explicit endpoint drop credentials would break
users who rely on that. Headers are new behavior, so the stricter rule costs nothing. The asymmetry is
documented.

Alternatives considered:
- `inherit_kibana_headers` bool opt-out: explicit, but with Decision 4 its only remaining job would be a
  cross-host Fleet with no explicit endpoint, which cannot occur. Rejected as an unneeded attribute (it also
  needed an unknown-value rule and more scenarios).
- Null/empty-string value unsets a header, or an exclude list: overloaded value semantics or extra surface for no
  known demand.
- Presence rule applied to credentials too: breaking change, out of scope.

### 5. Fleet headers never reach Kibana

`withFleetBlockFallback` copies only URL, credentials, CA certs and `Insecure` from `fleet {}` to the Kibana
config and is not extended to headers. A `fleet {}`-only provider therefore sends Kibana requests to the Fleet
endpoint without headers.

Unchanged and out of scope: when Kibana has headers but no `kibana.endpoints`, and `fleet.endpoint` is set,
`withFleetBlockFallback` gives the *Kibana* client the Fleet URL, so `kibana.headers` go to that host on Kibana
requests. That is existing Kibana-side behavior; Decision 4 only governs what the Fleet client inherits. A known
map containing an unknown element does not error: `ElementsAs` decodes it to an empty value, so it is sent as an
empty header, identically for Kibana and Fleet (verified by tests; the original text here claimed an error).

### 6. Relationship to `provider-kibana-connection`

The requirement "Fleet client excludes Kibana-only headers" exists only in the **unarchived** change
`openspec/changes/kibana-connection-custom-headers/` (not in the canonical spec). This change supersedes it. Per
the "fresh spec" direction, `provider-kibana-connection` is not amended here, but the superseded requirement
and scenario must be removed or reversed in that change before it is archived (tasks 6.x), or the canonical
specs will contradict each other. Two canonical `provider-kibana-connection` requirements interact:
- "Provider-level Kibana ↔ Fleet field inheritance is bidirectional": stays accurate; headers are outside it in
  the Fleet → Kibana direction and the new spec says so.
- "Resource-level kibana_connection retains unified-override semantics": still holds in that the scoped Fleet
  client is derived from `kibana_connection` (now including its headers) and the provider-level `fleet {}` block
  is ignored. It is not literally the sole source today, because `FLEET_ENDPOINT` and other `FLEET_*` env vars
  are applied; the Decision 4 rule makes headers respect that.

## Open questions

- Can `/api/fleet/*` be fronted by a different hostname than the rest of Kibana? Unverified; with the presence
  rule it only affects documentation emphasis, not behavior.
- Fleet → Kibana header inheritance is **decided: not wanted** (Decision 5). Because Fleet entities also call
  the Kibana client, a `fleet {}`-only configuration behind a proxy still fails on those calls; users set
  `kibana.headers` too.
- Whether to later add one warning covering credentials and headers when an explicit Fleet endpoint differs
  from Kibana's. It would be endpoint comparison, is not in this change, and would be a separate proposal.

## Risks / Trade-offs

- **Behavior change for existing users** → Anyone with `kibana.headers` and no explicit Fleet endpoint now also
  sends them to Fleet. That host is Kibana's, so it is the intended fix. Explicit Fleet endpoints are excluded
  by Decision 4. Release notes and docs must call it out.
- **Previously shipped behavior is reversed** → Kibana headers shipped in 0.17.0 (#5482) with Fleet excluded.
  To be filed as a user-visible behavior change in the changelog.
- **Presence rule has a sharp edge** → A user who sets an explicit `fleet.endpoint` equal to the proxy host
  loses inheritance and must repeat headers in `fleet.headers`. Documented in the attribute description.
- **Credentials vs headers asymmetry** → An explicit endpoint clears inherited headers but not inherited
  credentials. Documented; credentials are out of scope.
- **Shared-map aliasing** → Guarded by the copy in Decision 1; a test asserts the maps are distinct.
- **`Sensitive: true` redacts CLI/plan output only** → Provider-level config is not persisted to state. Values
  can still appear in debug logs and request recordings, as with `kibana.headers`.
- **Redirect guard now applies to Fleet whenever any header is inherited or configured** → Fleet users with
  `kibana.headers` behind a proxy that redirects http→https on the same host (scheme counts as origin in
  `sameOrigin`) newly fail instead of following the redirect. Covered by scenarios and tests; called out in the
  release notes.
- **Replace semantics can surprise** → A user adding one Fleet header loses inherited ones. The attribute
  description and docs say so; `{}` is the explicit "none" form; null still inherits.
- **No env-var equivalent for headers** → `fleet {}` has `FLEET_*` env vars but no header env var (Kibana has
  none either).
- **Extracting the validator touches Kibana's validation** → Kibana titles/messages/ordering pinned by tests
  (task 2.4); no existing test asserts `Summary()`.
