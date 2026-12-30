## 1. Regression-guard unit test

- [x] 1.1 In `internal/clients/kibanaoapi/connector_test.go`, add a new case to the `tests` table in
      `Test_connectorResponseToModel` (alongside the existing `.webhook` cases) named something like
      "should preserve webhook OAuth2 client credentials fields". Its `response.Config` SHALL include
      `authType: "webhook-oauth2-client-credentials"`, `accessTokenUrl`, `clientId`, and `scope` (all
      non-empty string values) plus `hasAuth: true` and a `url`. Its `expectedModel.ConfigJSON` SHALL
      be the JSON-marshaled form of that same config (matching the existing table style, where
      `ConfigJSON` is an exact expected JSON string), asserting all three fields are present.
- [x] 1.2 Run `go test ./internal/clients/kibanaoapi/... -run Test_connectorResponseToModel -v` and confirm
      the new case passes against `main` (it should — `kbapi.WebhookConfig` already defines
      `AccessTokenUrl`, `ClientId`, and `Scope` as of commit `ff5f7369b`).
- [x] 1.3 Sanity-check the regression guard: temporarily remove `AccessTokenUrl`, `ClientId`, and
      `Scope` from `kbapi.WebhookConfig` in a scratch copy (do not commit this), re-run the same test,
      and confirm it fails. Revert the scratch edit; do not modify `generated/kbapi` in this change.

## 2. Specs and validation

- [x] 2.1 Keep
      `openspec/changes/webhook-oauth2-config-field-regression-guard/specs/kibana-action-connector/spec.md`
      in step with task 1: the new scenario's GIVEN/WHEN/THEN SHALL match the test case's fixture and
      assertion.
- [x] 2.2 Run `OPENSPEC_TELEMETRY=0 ./node_modules/.bin/openspec validate
      webhook-oauth2-config-field-regression-guard --type change` and resolve any reported problems.

## 3. Delivery (implementation PR, separate from this proposal PR)

- [x] 3.1 Implementation PR: run `go test ./internal/clients/kibanaoapi/...` and `make build` on a
      clean tree per `dev-docs/high-level/testing.md`. No `TF_ACC` run is required — this change adds
      no acceptance test.
- [x] 3.2 Implementation PR: use a conventional title such as
      `test(kibana_action_connector): add webhook OAuth2 config field regression guard`, and do not
      hand-edit `CHANGELOG.md` (it is generated); a test-only change may carry `no-changelog`.
- [x] 3.3 Implementation PR: optionally run `openspec-verify-change` first, then run `openspec-sync-specs`
      and `openspec-archive-change` so the REQ-017–REQ-018 scenario lands in
      `openspec/specs/kibana-action-connector/spec.md` and this change is archived. Verification does
      not replace archiving.
