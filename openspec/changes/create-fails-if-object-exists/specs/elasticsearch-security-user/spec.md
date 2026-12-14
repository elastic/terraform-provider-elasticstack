## MODIFIED Requirements

### Requirement: Create and update behavior (REQ-010–REQ-012)

Create and update SHALL be implemented via the Elasticsearch envelope, with one `WriteFunc[Data]` for create and one for update. Both callbacks SHALL receive `WriteRequest[Data]` (`Plan`, `Prior`, `Config`, `WriteID`) and SHALL build the Put user request in the same way. The create callback SHALL first apply the existence check of REQ-019 and SHALL call the Put user API only when the user does not exist. The update callback SHALL NOT perform that check and SHALL call the Put user API with the desired user definition. Both SHALL return `WriteResult[Data]` so the envelope can read-after-write.

Password handling SHALL use raw Terraform config from the request (`Config`) together with prior state (`Prior` on update) so write-only passwords (`password_wo`) and comparisons against prior plaintext/hash values behave correctly without relying solely on decoded plan models.

If the user cannot be read immediately after a successful callback (envelope read-after-write reports not found), the envelope SHALL surface an error diagnostic indicating the resource was not found after the operation.

The resource SHALL only send a password field when it is known and has changed from the prior state (for `password` and `password_hash`) or when `password_wo_version` has changed (for `password_wo`), using `Config` and `Prior` as needed for those comparisons.

Before returning from create or update, each callback SHALL set `model.ID` to the composite `<cluster_uuid>/<username>` string so read-after-write persists a model carrying the composite ID.

#### Scenario: Post-apply read

- GIVEN a successful Put user response from the envelope callback
- WHEN the envelope completes read-after-write
- THEN state SHALL reflect the refreshed user, or return an error if the user is missing

#### Scenario: Password change detection

- GIVEN `password` has not changed between plan and prior state
- WHEN update runs
- THEN the provider SHALL NOT include the password in the Put user request

#### Scenario: Update does not check for an existing user

- GIVEN a user managed by this resource and present in state
- WHEN a change to `full_name` is applied
- THEN the provider SHALL call the Put user API without first checking whether the user exists
- AND the apply SHALL succeed

## ADDED Requirements

### Requirement: Create fails when the user already exists (REQ-019)

Before creating a user, the resource SHALL check whether a user with the configured `username` already exists in Elasticsearch. If it exists, create SHALL fail with the error diagnostic of REQ-020 and SHALL NOT call the Put user API, so the existing user, including its password, is left unchanged. If the check itself fails, create SHALL surface that error and SHALL NOT call the Put user API. Update SHALL NOT perform this check.

#### Scenario: Create over an existing user fails

- GIVEN a user `repro` exists in Elasticsearch
- AND no resource in the Terraform state manages it
- WHEN a configuration that creates `elasticstack_elasticsearch_security_user` with `username = "repro"` is applied
- THEN the apply SHALL fail with the error diagnostic of REQ-020
- AND the password, roles, full name, email, metadata and enabled flag of `repro` SHALL be unchanged
- AND the resource SHALL NOT be added to the Terraform state

#### Scenario: Create of a new user

- GIVEN no user `repro` exists in Elasticsearch
- WHEN a configuration that creates `elasticstack_elasticsearch_security_user` with `username = "repro"` is applied
- THEN the user SHALL be created
- AND `id` in state SHALL equal `<cluster_uuid>/repro`

#### Scenario: Import then apply

- GIVEN a create failed because the user `repro` already exists
- WHEN the user is imported with the import ID given in the error diagnostic
- AND the configuration is applied again
- THEN the apply SHALL succeed and update the user in place
- AND when the configuration matches the existing user, a plan after that apply SHALL show no changes

#### Scenario: Existence check fails

- GIVEN Elasticsearch returns an error other than not found when the user is looked up during create
- WHEN the create is applied
- THEN the error SHALL appear in Terraform diagnostics
- BUT the provider SHALL NOT call the Put user API

### Requirement: Already-exists diagnostic (REQ-020)

When create fails because the user already exists, the error diagnostic SHALL name the resource type `elasticstack_elasticsearch_security_user` and the username, SHALL state that the user exists on the cluster but not in the Terraform state, and SHALL give the import ID `<cluster_uuid>/<username>` both in a `terraform import` command and as the `id` of an `import` block.

#### Scenario: Diagnostic content

- GIVEN the cluster UUID is `abc123`
- AND a user `repro` exists in Elasticsearch but not in the Terraform state
- WHEN a create of `elasticstack_elasticsearch_security_user` with `username = "repro"` fails
- THEN the diagnostic summary SHALL say that the security user `repro` already exists
- AND the diagnostic detail SHALL say that it exists on the cluster but not in the Terraform state
- AND the detail SHALL contain a `terraform import` command for an `elasticstack_elasticsearch_security_user` address with the import ID `abc123/repro`
- AND the detail SHALL contain an `import` block whose `id` is `"abc123/repro"`
