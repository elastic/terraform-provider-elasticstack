## Why

Issue #3773: applying an `elasticstack_kibana_action_connector` of type `.webhook` with
`config.authType = "webhook-oauth2-client-credentials"` failed with `Provider produced inconsistent
result after apply` on provider v0.14.5. The connector was created successfully in Kibana, but the
`config` value the provider wrote to state after create was missing `accessTokenUrl`, `clientId`,
and `scope`, which were present in the plan.

Root cause (confirmed locally against a live Kibana 9.6.0, which returns `accessTokenUrl`, `clientId`
and `scope` on both create and `GET /api/actions/connector/{id}`): `ConnectorResponseToModel`
(`internal/clients/kibanaoapi/connector.go`) remarshals the Kibana response's `config` through the
connector type's generated struct (`connectorConfigHandlers[".webhook"].remarshalConfig`, which uses
`kbapi.WebhookConfig`) to strip fields Kibana may have added that the schema doesn't model. At
provider v0.14.5, `kbapi.WebhookConfig` (generated from the Kibana OpenAPI spec) did not yet define
`AccessTokenUrl`, `ClientId`, or `Scope`, so this remarshal step silently dropped all three fields
even though Kibana's response included them.

Commit `ff5f7369b` ("chore(deps): update kibana-openapi-spec digest to 83d1507 (#4321)", 2026-07-27)
regenerated `kbapi` with a `WebhookConfig` that now includes `AccessTokenUrl *string`, `ClientId
*string`, and `Scope *string` (all `omitempty`), alongside the existing `AuthType` enum's
`webhook-oauth2-client-credentials` value. That commit is an ancestor of every release tag from
`v0.16.4` onward (confirmed via `git merge-base --is-ancestor`; `v0.16.3` does not contain it), and of
current `main`. **No provider behavior change is needed**: the bug is already fixed by the generated
client update, and reproducing it today requires pinning `kbapi` back to a pre-fix commit.

This change adds **regression-guard test coverage only**, so that if `kbapi.WebhookConfig` ever loses
these three fields again (for example during a future spec regeneration that drops `omitempty`
fields not yet referenced elsewhere in the codebase), `Test_connectorResponseToModel` fails instead of
silently reintroducing this bug.

`@Bunzab`'s separate report in the same issue thread (`.webhook` with basic auth) has a different,
unconfirmed cause and needs its own reproduction; it is explicitly out of scope here.

## What Changes

- Add one test case to `Test_connectorResponseToModel` in
  `internal/clients/kibanaoapi/connector_test.go`: a `.webhook` connector response whose `Config`
  includes `authType: "webhook-oauth2-client-credentials"`, `accessTokenUrl`, `clientId`, and `scope`,
  asserting all three fields survive `ConnectorResponseToModel` into the resulting model's
  `ConfigJSON`. This test passes on `main` today (fields are preserved) and fails if
  `kbapi.WebhookConfig` regresses to a version without them (reproducing the issue's exact symptom at
  the unit level, without needing a live Kibana).
- No provider source changes, no `kbapi` regeneration, no acceptance test.

## Capabilities

### New Capabilities

- None.

### Modified Capabilities

- `kibana-action-connector`: adds a scenario to `Requirement: Config JSON mapping (REQ-017–REQ-018)`
  making explicit that connector-type-specific config fields present in the Kibana API response
  (including `.webhook` OAuth2 client-credentials fields) are preserved through the read-path
  remarshal into state, with the `.webhook` OAuth2 case as the concrete, testable scenario. No change
  to the requirement's normative behavior — it already requires preserving response fields during
  remarshal; this documents and locks in that behavior for the specific fields this issue regressed.

## Impact

- **Changed tests**: `internal/clients/kibanaoapi/connector_test.go` (new test case in
  `Test_connectorResponseToModel`).
- **Changed specs**: `openspec/changes/webhook-oauth2-config-field-regression-guard/specs/kibana-action-connector/spec.md`
  (new scenario under the existing Config JSON mapping requirement).
- **Out of scope**: any production code change (the bug is already fixed on `main` via `kbapi`'s
  `ff5f7369b` spec bump); `kbapi` regeneration; an acceptance test; `@Bunzab`'s basic-auth report.
