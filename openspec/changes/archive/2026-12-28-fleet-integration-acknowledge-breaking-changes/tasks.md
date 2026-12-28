## 1. Implementation

- [x] 1.1 Add `acknowledge_breaking_changes` to the schema and model.
- [x] 1.2 Add `AcknowledgeBreakingChanges *bool` to `InstallPackageOptions` and the install request body.
- [x] 1.3 Set the option in `writeIntegration` when the value is known.
- [x] 1.4 Add `MinVersionAcknowledgeBreakingChanges` (9.5.7) and its version requirement.

## 2. Tests

- [x] 2.1 Unit: the key is omitted when unset and sent for `true` and `false`; the version gate; a rejected upgrade returns an error when `false` or unset.
- [x] 2.2 Acceptance: a breaking `aws` upgrade (6.21.0 to 7.1.7) fails when unset and when `false`, and succeeds when `true`.

## 3. Docs and spec

- [x] 3.1 Update the example and generated docs.
- [x] 3.2 Sync the delta spec into `openspec/specs/fleet-integration/spec.md`.
