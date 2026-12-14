## MODIFIED Requirements

### Requirement: Create and update behavior (REQ-014–REQ-016)

When creating or updating a role, the resource SHALL submit the desired role definition using the Put role API and then read the role back to populate state. On create, the role definition SHALL be submitted only after the existence check of REQ-040 has found no role with that name. If the role cannot be read immediately after a successful create/update, the resource SHALL return an error indicating the role was not found after update.

#### Scenario: Post-apply read

- GIVEN a successful Put role response
- WHEN the provider refreshes state
- THEN it SHALL read the role and populate state, or error if the role is missing

## ADDED Requirements

### Requirement: Create fails when the role already exists (REQ-040)

Before creating a role, the resource SHALL check whether a role with the configured `name` already exists in Elasticsearch. If it exists, create SHALL fail with the error diagnostic of REQ-041 and SHALL NOT call the Put role API, so the existing role definition is left unchanged. If the check itself fails, create SHALL surface that error and SHALL NOT call the Put role API. Update SHALL NOT perform this check.

#### Scenario: Create over an existing role fails

- GIVEN a role `custom-repro` exists in Elasticsearch
- AND no resource in the Terraform state manages it
- WHEN a configuration that creates `elasticstack_elasticsearch_security_role` with `name = "custom-repro"` is applied
- THEN the apply SHALL fail with the error diagnostic of REQ-041
- AND the privileges and other fields of `custom-repro` SHALL be unchanged
- AND the resource SHALL NOT be added to the Terraform state

#### Scenario: Create of a new role

- GIVEN no role `custom-repro` exists in Elasticsearch
- WHEN a configuration that creates `elasticstack_elasticsearch_security_role` with `name = "custom-repro"` is applied
- THEN the role SHALL be created
- AND `id` in state SHALL equal `<cluster_uuid>/custom-repro`

#### Scenario: Import then apply

- GIVEN a create failed because the role `custom-repro` already exists
- WHEN the role is imported with the import ID given in the error diagnostic
- AND the configuration is applied again
- THEN the apply SHALL succeed and update the role in place
- AND when the configuration matches the existing role, a plan after that apply SHALL show no changes

#### Scenario: Update does not check for an existing role

- GIVEN a role managed by this resource and present in state
- WHEN a change to its privileges is applied
- THEN the provider SHALL call the Put role API without first checking whether the role exists
- AND the apply SHALL succeed

#### Scenario: Existence check fails

- GIVEN Elasticsearch returns an error other than not found when the role is looked up during create
- WHEN the create is applied
- THEN the error SHALL appear in Terraform diagnostics
- BUT the provider SHALL NOT call the Put role API

### Requirement: Already-exists diagnostic (REQ-041)

When create fails because the role already exists, the error diagnostic SHALL name the resource type `elasticstack_elasticsearch_security_role` and the role name, SHALL state that the role exists on the cluster but not in the Terraform state, and SHALL give the import ID `<cluster_uuid>/<role_name>` both in a `terraform import` command and as the `id` of an `import` block.

#### Scenario: Diagnostic content

- GIVEN the cluster UUID is `abc123`
- AND a role `custom-repro` exists in Elasticsearch but not in the Terraform state
- WHEN a create of `elasticstack_elasticsearch_security_role` with `name = "custom-repro"` fails
- THEN the diagnostic summary SHALL say that the security role `custom-repro` already exists
- AND the diagnostic detail SHALL say that it exists on the cluster but not in the Terraform state
- AND the detail SHALL contain a `terraform import` command for an `elasticstack_elasticsearch_security_role` address with the import ID `abc123/custom-repro`
- AND the detail SHALL contain an `import` block whose `id` is `"abc123/custom-repro"`
