## Context

`internal/clients/kibanaoapi/connector.go:ConnectorResponseToModel` turns a Kibana connector API
response into `models.KibanaActionConnector`. For connector types with a registered handler in
`connectorConfigHandlers` (`internal/clients/kibanaoapi/connector_defaults.go`) — `.webhook` among
them — it remarshals the response's raw `config` map through that type's generated Go struct
(`handler.remarshalConfig`, which for `.webhook` is `remarshalConfig[kbapi.WebhookConfig]`) before
storing it as `ConfigJSON`. This remarshal exists to strip fields Kibana returns that the schema
doesn't model, but it also means any field the generated struct doesn't define is silently dropped,
even if Kibana's response included it.

At provider v0.14.5, `kbapi.WebhookConfig` lacked `AccessTokenUrl`, `ClientId`, and `Scope`. A
`.webhook` connector configured with `authType: "webhook-oauth2-client-credentials"` sends those
three fields on create; Kibana stores and returns them; but the read-path remarshal through the
old `WebhookConfig` dropped them before they reached state, producing a `config` value in state that
didn't match the plan — the "Provider produced inconsistent result after apply" error in issue #3773.

## Deviation from the implementation research comment

The issue's implementation-research comment frames this as an open question — "does Kibana's
GET/create response actually omit these fields?" — and proposes two provider-code approaches (A: a
field-level merge in `populateFromAPI`; B: extending `ConfigValue` semantic equality) contingent on
that question resolving in favor of "yes, Kibana omits them."

Per the human direction on this issue, that premise was checked directly against a live Kibana
9.6.0 and found false: both connector creation and `GET /api/actions/connector/{id}` return
`accessTokenUrl`, `clientId`, and `scope` for an OAuth2 client-credentials `.webhook` connector.
Kibana was never omitting the fields; the provider's own read-path remarshal was dropping them
because the generated `kbapi.WebhookConfig` struct it remarshals through didn't define them yet.
That gap closed when `kbapi` was regenerated in commit `ff5f7369b` (2026-07-27), which is an ancestor
of every release from `v0.16.4` onward and of current `main`.

Because the premise behind Approaches A and B doesn't hold, this change does not adopt either of
them, and does not make any provider code change: there is nothing left to fix. The research
comment's open questions q1 ("does Kibana omit these fields") and q3–q5 (which are downstream of
q1, or scoped to Approach A/B's merge design) are moot for this reason and are not carried forward.
Research open question q2 (whether `@Bunzab`'s basic-auth report shares this root cause) remains
genuinely open and is listed below; it is explicitly out of scope for this change regardless (see
Non-Goals), since it needs its own reproduction.

## Open questions

- Which release first contains the fix commit `ff5f7369b`? **Resolved during this change's
  authoring**: `v0.16.4` is the first release tag containing it (verified with
  `git merge-base --is-ancestor ff5f7369b <tag>` against release tags `v0.14.x`–`v0.18.0`; `v0.16.3`
  does not contain it, `v0.16.4` does). Practitioners hitting this on v0.14.x–v0.16.3 should upgrade
  to v0.16.4 or later.
- Is `@Bunzab`'s `.webhook` basic-auth report (same issue thread) the same root cause? Not
  investigated here — out of scope (see Non-Goals). Basic auth's `user`/`password` are modeled as
  `secrets`, not `config`, so the mechanism, if any, is unconfirmed and likely distinct.

## Goals / Non-Goals

**Goals:**
- Add a unit test case to `Test_connectorResponseToModel` that pins down, at the
  `ConnectorResponseToModel` boundary, that `.webhook` OAuth2 client-credentials config fields
  (`accessTokenUrl`, `clientId`, `scope`) survive the read-path remarshal into `ConfigJSON`.
- Make the test fail if `kbapi.WebhookConfig` ever loses these fields again (for example, a future
  spec regeneration that happens to drop fields with no other call site referencing them), so this
  exact regression is caught before it reaches a release.

**Non-Goals:**
- Any provider source change. The bug is already fixed on `main`; there is no remaining defect to
  fix in provider code.
- Regenerating `kbapi` or changing the Kibana OpenAPI spec — already done upstream in `ff5f7369b`.
- An acceptance test. The fields round-trip through a live Kibana already (confirmed manually against
  9.6.0); a unit test at the `ConnectorResponseToModel` boundary is sufficient to guard the regression
  and does not require provisioning a stack.
- Investigating or fixing `@Bunzab`'s basic-auth report — different, unconfirmed cause, needs its own
  repro.
- Implementing implementation-research Approach A or B — their premise (Kibana omits the fields) does
  not hold; see "Deviation from the implementation research comment" above.

## Decisions

### 1. Regression-guard unit test only, no production code change

`Test_connectorResponseToModel` in `internal/clients/kibanaoapi/connector_test.go` already exercises
`ConnectorResponseToModel` directly with table-driven `ConnectorResponse` fixtures (see the existing
`.webhook` cases for empty config and missing optional fields). Adding one more case with a
`webhook-oauth2-client-credentials` config, asserting the three fields appear in the resulting
`ConfigJSON`, exercises exactly the code path that regressed (the `.webhook` entry in
`connectorConfigHandlers`'s `remarshalConfig[kbapi.WebhookConfig]`) without any mocking of HTTP or
Kibana. This is the smallest change that catches a reintroduction of the bug.

### 2. Scenario lands on the existing Config JSON mapping requirement, not a new requirement

`openspec/specs/kibana-action-connector/spec.md` already has `Requirement: Config JSON mapping
(REQ-017–REQ-018)`, which covers read-path remarshaling into a type-aware config value. The
behavior this change locks in — that connector-type-specific config fields returned by Kibana are
preserved through that remarshal — is a specific instance of what REQ-017–018 already requires in
general; it doesn't need a new requirement, just a concrete scenario under the existing one so the
`.webhook` OAuth2 case is traceable and testable going forward.
