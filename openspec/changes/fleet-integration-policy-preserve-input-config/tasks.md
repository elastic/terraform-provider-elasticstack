## 1. Fleet client

- [x] 1.1 Add generic typed-format `GetPackagePolicyTyped` and `UpdatePackagePolicyTyped` to `internal/clients/fleet/package_policy.go`, and make `GetDefendPackagePolicy` / `UpdateDefendPackagePolicy` delegate to them; verify with `go build ./...`
- [x] 1.2 Add `UpdatePackagePolicyTypedJSON`, a typed-format update that takes the request body as JSON, and make `UpdatePackagePolicyTyped` delegate to it

## 2. Snapshot and restore

- [x] 2.1 Add `internal/fleet/integration_policy/input_config.go` with `snapshotInputConfig` (inputs keyed by `type` + `policy_template`, streams additionally by `data_stream.dataset`, ambiguous identities skipped), `deepFill` (restore absent keys, including null-valued ones, and keys null now, recurse into objects, current values win), and `restoreInputConfig` (merge into the post-update typed inputs, strip `compiled_input` / `compiled_stream`, report whether anything changed)
- [x] 2.2 Add `readInputConfigSnapshot` and `restorePreservedInputConfig`, the latter issuing a typed update with only `policy_id`, `policy_ids`, `output_id` and `inputs` (no `version` token), and only when something was restored
- [x] 2.3 Wire both into `Update` in `update.go`: snapshot before the simplified update, restore after it; return errors from either step
- [x] 2.4 Count identities over all inputs and streams (with or without config) before and after the update and only snapshot/restore identities unique on both sides; treat a policy not found by the restoring read as an error
- [x] 2.5 Record the snapshot `revision`; when a restoring write is needed and the restoring read's revision is not the snapshot's plus one, add a warning naming the revisions and still send the restoring update. Extract the snapshot → simplified update → restore sequence from `Update` into `updatePackagePolicyPreservingInputConfig`
- [x] 2.6 Treat a policy not found by the snapshot read as an error (no update sent); when restoring fails after the simplified update, add an error stating that the removed config was not written back and that re-running apply does not restore it
- [x] 2.7 Send the restoring update's `inputs` as read (compiled fields removed) through `UpdatePackagePolicyTypedJSON` instead of the generated typed input type, and drop the request equality check that only the typed type's omitted nulls needed
- [x] 2.8 Return the simplified update's response together with the restore diagnostics; in `Update`, save the private state and the Terraform state from that response before reporting them, keeping the planned `inputs` and `vars_json` where they are semantically equal to the read values (as the framework does after a successful update)
- [x] 2.9 Mark the workaround with `TODO(#5570)` and reference elastic/kibana#310037

## 3. Tests

- [x] 3.1 Unit tests in `input_config_test.go` for snapshot (input, stream, empty, ambiguous, nil), deep fill (missing, null, nested, list, idempotence) and restore (APM keys restored while values written by the update are kept, no-op when nothing was lost, whole config and stream config restored, removed inputs ignored, empty snapshot)
- [x] 3.1a Unit tests for configured/unconfigured duplicate inputs and streams, identities that become ambiguous after the update, a mocked 404 on the restoring read (error, no update sent), and an empty snapshot sending no request
- [x] 3.1b Unit test that the restoring request body contains exactly `policy_id`, `policy_ids`, `output_id` and `inputs`, and no `version`
- [x] 3.1c Unit tests that nested keys with null values removed under a kept parent are restored (input and stream config), that a restored null config entry `value` is sent, and that fields the generated request types do not model (input, stream and config entry fields) are kept in the restoring request
- [x] 3.1d Unit tests with a fake Fleet API for `updatePackagePolicyPreservingInputConfig`: a failed snapshot read returns an error and sends no PUT; a failed simplified update returns an error and restores nothing; config removed by the update is restored; a pack removed between the snapshot and the simplified update produces a warning and the snapshot is still written back. Unit test that a restoring read with an unexpected revision warns and still sends the restoring PUT, without a `version`. Unit test with a fake Fleet API that rejects a stale `version`: a write between the restoring read and the restoring PUT does not stop the restore. Unit tests that a snapshot read returning 404 sends no PUT, and that when the restoring read or update fails the simplified update's response is returned with errors stating that the config was not restored
- [x] 3.1e Unit tests for `keepSemanticallyEqualPlannedValues`: semantically equal planned values are kept, differing read values are kept, and planned values that are not fully known are never used
- [x] 3.2 Acceptance test `TestAccResourceIntegrationPolicyPreservesInputConfig`: write input and stream config out of band through the typed API, update the policy from Terraform, assert the config is still present and the update was applied; failure messages never include config values
- [x] 3.2a Acceptance test `TestAccResourceIntegrationPolicyPreservesInputConfigWithOutput` (8.16+): the same flow with a non-default output; assert `output_id` is unchanged on the server after the restore
- [x] 3.3 Acceptance test `TestAccResourceIntegrationPolicyAPMPreservesAPIKeys`: create an APM integration policy (latest GA package version, or latest prerelease when the registry lists no GA version), assert Kibana stored both API keys, update an input var from Terraform, assert both API keys are still present. Run it only on stacks without elastic/kibana#274647 (8.10.0–8.19.17, 9.0.0–9.3.6 and 9.4.0–9.4.3), since Kibana restores the keys itself on the others
- [x] 3.3a Acceptance test `TestAccResourceIntegrationPolicyRestoreFailureSavesState`: through a proxy that rejects typed package policy updates, update a policy with out-of-band config and a changed `force`; assert the apply fails with the config not restored error and that a following plan is empty
- [x] 3.3b Acceptance test `TestAccResourceIntegrationPolicyRestoresAfterConcurrentWrite`: through a proxy that writes the policy just before the restoring update, update a policy with out-of-band config; assert the apply succeeds and the config is still present
- [x] 3.4 Confirm `TestAccResourceIntegrationPolicyPreservesInputConfig` and `TestAccResourceIntegrationPolicyAPMPreservesAPIKeys` fail with the restore step disabled and pass with it enabled, and that `TestAccResourceIntegrationPolicyRestoresAfterConcurrentWrite` fails on 9.6.0 when the restoring update carries the `version` token
- [x] 3.5 Run the existing `integration_policy` and `elastic_defend_integration_policy` acceptance suites and confirm no regressions

## 4. Documentation and validation

- [x] 4.1 State the cost of the workaround (two package policy and agent policy revisions, agents briefly on the revision without `config`) in the code, with links to elastic/kibana#310037 and #5570; the resource page is unchanged
- [x] 4.2 Run `make check-openspec`, unit tests, and golangci-lint and confirm they pass
