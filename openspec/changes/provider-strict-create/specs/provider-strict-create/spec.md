# Spec Delta

## Purpose

Defines the opt-in `strict_create` provider setting, under which creating a resource never takes over an object
that already exists on the cluster but is absent from Terraform state; adoption is always explicit.

## ADDED Requirements

### Requirement: Provider `strict_create` setting

The provider configuration SHALL accept an optional top-level boolean attribute `strict_create`. When it is unset or `false`, the provider SHALL behave exactly as it does without the attribute: no existence check, no extra API request, and no change to plans, requests or state. There SHALL be no environment variable for this setting.

#### Scenario: Setting unset keeps today's behaviour

- **GIVEN** the provider block does not set `strict_create`
- **AND** an `elasticstack_elasticsearch_security_user` named `alice` exists on the cluster but not in Terraform state
- **WHEN** a configuration declaring that user is planned and applied
- **THEN** the plan shows one resource to add
- **AND** the apply succeeds and the user's definition is replaced, as before this change

#### Scenario: Setting false keeps today's behaviour

- **GIVEN** the provider block sets `strict_create = false`
- **WHEN** any resource is planned and applied
- **THEN** the provider makes no request beyond those it makes without the setting

### Requirement: Unknown `strict_create` value is rejected

When the value of `strict_create` is unknown during provider configuration, the provider SHALL return an error diagnostic stating that `strict_create` must be known at plan time, and SHALL NOT assume either `true` or `false`.

#### Scenario: Value computed from another resource

- **GIVEN** the provider block sets `strict_create` from a value that is unknown until apply
- **WHEN** Terraform plans
- **THEN** the plan fails with an error stating that `strict_create` must be known at plan time

### Requirement: Plan-time existence check

With `strict_create = true`, when a checked resource (family A or B) has no prior state and the identity of its object is known at plan time, the provider SHALL look the object up during planning. When the object exists, the plan SHALL fail with the "already exists" error. When it does not exist, the plan SHALL proceed unchanged.

#### Scenario: Out-of-state object fails the plan

- **GIVEN** `strict_create = true`
- **AND** a security user `alice` exists on the cluster but not in Terraform state
- **WHEN** a configuration declaring `elasticstack_elasticsearch_security_user` with `username = "alice"` is planned
- **THEN** the plan fails with the "already exists" error for `alice`
- **AND** nothing is applied

#### Scenario: Absent object plans normally

- **GIVEN** `strict_create = true`
- **AND** no security user `bob` exists on the cluster
- **WHEN** a configuration declaring that user is planned
- **THEN** the plan shows one resource to add

#### Scenario: Resource already in state is not checked

- **GIVEN** `strict_create = true`
- **AND** a security user `alice` is managed by the configuration and present in state
- **WHEN** an in-place change to that user is planned and applied
- **THEN** the plan and the apply succeed without an "already exists" error

#### Scenario: Family B object fails at plan time

- **GIVEN** `strict_create = true`
- **AND** an index `logs-a` exists on the cluster but not in Terraform state
- **WHEN** a configuration declaring `elasticstack_elasticsearch_index` named `logs-a` without `use_existing` is planned
- **THEN** the plan fails with the "already exists" error instead of failing later at apply with the API's duplicate error

### Requirement: Create-time existence check

With `strict_create = true`, before creating the object of a checked resource, the provider SHALL look the object up again. When it exists, the create SHALL fail with the "already exists" error and the provider SHALL NOT send the create or write request.

#### Scenario: Object created between plan and apply

- **GIVEN** `strict_create = true`
- **AND** a plan to create security user `carol` succeeded while `carol` did not exist
- **AND** `carol` is then created on the cluster outside Terraform
- **WHEN** the plan is applied
- **THEN** the apply fails with the "already exists" error for `carol`
- **AND** the existing user `carol` is unchanged

#### Scenario: Identity only known at apply

- **GIVEN** `strict_create = true`
- **AND** a checked resource whose object name is computed from another resource and is unknown at plan time
- **AND** an object with the resulting name exists on the cluster but not in state
- **WHEN** the configuration is planned and applied
- **THEN** the plan succeeds
- **AND** the apply fails with the "already exists" error for that object

### Requirement: Checks skipped when there is nothing to check yet

The plan-time check SHALL be skipped when the object's identity, or the connection the resource uses, is unknown at plan time; the create-time check then applies. For checked resources whose user-chosen id is optional, no check SHALL run when the id is not set, because the server generates the id.

#### Scenario: Unknown identity at plan time

- **GIVEN** `strict_create = true`
- **AND** a checked resource whose identity is unknown at plan time
- **WHEN** Terraform plans
- **THEN** the plan does not fail on an existence check
- **AND** the create-time check runs during apply

#### Scenario: Optional id not set

- **GIVEN** `strict_create = true`
- **AND** an `elasticstack_kibana_slo` without `slo_id`
- **WHEN** the configuration is planned and applied
- **THEN** no existence check runs and the SLO is created with a server-generated id

#### Scenario: Optional id set to an existing object

- **GIVEN** `strict_create = true`
- **AND** an `elasticstack_kibana_slo` with `slo_id = "latency"` in space `default`
- **AND** an SLO `latency` exists in that space but not in state
- **WHEN** the configuration is planned
- **THEN** the plan fails with the "already exists" error naming `latency` and space `default`

### Requirement: Identity taken from the configuration

With `strict_create = true`, the identity a checked resource looks up SHALL be the one its configuration chooses (for example `space_id` for a Kibana space, the data view's `id`, `slo_id`, or an exception list's `list_id`), even when the resource's own `id` attribute is only known after create. When that identity is known at plan time, the plan-time check SHALL run on it; when it is only known at apply, the create-time check SHALL run on it.

#### Scenario: Configured space id checked at plan time

- **GIVEN** `strict_create = true`
- **AND** a Kibana space `ops` exists but not in state
- **WHEN** a configuration declaring `elasticstack_kibana_space` with `space_id = "ops"` is planned
- **THEN** the plan fails with the "already exists" error for `ops`

#### Scenario: Configured data view id checked at create time

- **GIVEN** `strict_create = true`
- **AND** a plan to create an `elasticstack_kibana_data_view` with the configured id `logs` succeeded while no data view `logs` existed
- **AND** a data view `logs` is then created in the same space outside Terraform
- **WHEN** the plan is applied
- **THEN** the apply fails with the "already exists" error for `logs`
- **AND** the existing data view is neither changed nor read back into state

#### Scenario: Configured id only known at apply

- **GIVEN** `strict_create = true`
- **AND** an `elasticstack_kibana_slo` whose `slo_id` comes from a value unknown until apply
- **AND** an SLO with the resulting id exists in that space but not in state
- **WHEN** the configuration is planned and applied
- **THEN** the plan succeeds
- **AND** the apply fails with the "already exists" error for that SLO

### Requirement: "Already exists" error content

The "already exists" error SHALL be an error diagnostic. It SHALL name the Terraform resource type, the object's identity (and its Kibana space when applicable), and state that `strict_create` is enabled. It SHALL give the exact id to pass to `terraform import` or an `import` block. The exact wording is not part of this contract.

#### Scenario: Error names the import id

- **GIVEN** `strict_create = true`
- **AND** a security user `alice` exists on the cluster but not in state
- **WHEN** the plan fails with the "already exists" error
- **THEN** the error names `elasticstack_elasticsearch_security_user`, `alice` and `strict_create`
- **AND** the error gives an import id that `terraform import` accepts for that resource

#### Scenario: Following the error adopts the object

- **GIVEN** the "already exists" error gave an import id for an out-of-state object
- **WHEN** the object is imported with that id and the configuration is planned again
- **THEN** the plan no longer proposes to create the object

### Requirement: Import id of the found object

The import id that the "already exists" error gives SHALL identify the object the existence check found, including when the resource imports by a server-generated id that differs from the identity configured for the check.

#### Scenario: Import id differs from the configured identity

- **GIVEN** `strict_create = true`
- **AND** an exception list with `list_id` `allowlist` exists in space `default` but not in state, with a server-generated saved-object id
- **WHEN** a configuration declaring `elasticstack_kibana_security_exception_list` with `list_id = "allowlist"` is planned
- **THEN** the plan fails with the "already exists" error for `allowlist`
- **AND** the error gives the import id built from the list's saved-object id, which `terraform import` accepts
- **BUT** not an import id built from `allowlist`

### Requirement: Failed check fails closed

With `strict_create = true`, when the existence lookup cannot conclude (for example the cluster is unreachable, the request is rejected with 401 or 403, or the server returns a 5xx error), the plan or create SHALL fail with an error diagnostic. The error SHALL name the resource type and identity and SHALL include the underlying error. The provider SHALL NOT treat the object as absent and SHALL NOT write it.

#### Scenario: Lookup forbidden

- **GIVEN** `strict_create = true`
- **AND** the credentials may create security users but the lookup of user `dave` returns 403
- **WHEN** a configuration declaring user `dave` is planned
- **THEN** the plan fails with an error saying the absence of `dave` could not be verified, including the 403 error

#### Scenario: Cluster unreachable at create time

- **GIVEN** `strict_create = true`
- **AND** the cluster becomes unreachable after a successful plan
- **WHEN** the plan is applied
- **THEN** the create fails with an error saying the absence of the object could not be verified
- **AND** no create request is sent

### Requirement: A successful lookup can prove absence

With `strict_create = true`, a lookup that completes and shows that the object is not there SHALL count as proof of absence, whether the server answers "not found" or answers successfully without the object. Only a lookup that cannot conclude SHALL fail closed.

#### Scenario: Successful lookup without the object

- **GIVEN** `strict_create = true`
- **AND** an ML calendar `holidays` exists and does not list the job `job-a`
- **WHEN** a configuration declaring `elasticstack_elasticsearch_ml_calendar_job` for `holidays` and `job-a` is planned and applied
- **THEN** the plan and the apply succeed
- **AND** the calendar lists `job-a`

### Requirement: Explicit adoption opt-ins take precedence

A resource-level opt-in that explicitly adopts an existing object SHALL take precedence over `strict_create`. With the opt-in enabled, neither check SHALL fail because the object exists. The opt-ins are `use_existing` on `elasticstack_elasticsearch_index` and `override` on `elasticstack_kibana_data_view`.

#### Scenario: Index adopted with use_existing

- **GIVEN** `strict_create = true`
- **AND** an index `logs-a` exists on the cluster but not in state
- **WHEN** a configuration declaring `elasticstack_elasticsearch_index` named `logs-a` with `use_existing = true` is planned and applied
- **THEN** the plan and the apply succeed and the index is adopted as without `strict_create`

#### Scenario: Data view adopted with override

- **GIVEN** `strict_create = true`
- **AND** a data view with the configured id exists but not in state
- **WHEN** a configuration declaring `elasticstack_kibana_data_view` with `override = true` is planned and applied
- **THEN** the plan and the apply succeed as without `strict_create`

#### Scenario: Data view without override

- **GIVEN** `strict_create = true`
- **AND** a data view with the configured id exists but not in state
- **WHEN** a configuration declaring `elasticstack_kibana_data_view` without `override` is planned
- **THEN** the plan fails with the "already exists" error
- **BUT** the existing data view is not read back into state

### Requirement: Replacing a managed object is not an adoption

With `strict_create = true`, a planned replacement that keeps the identity of an object the resource already manages SHALL NOT fail the plan-time check. This SHALL hold for resources created before `strict_create` was enabled. A replacement that changes the identity SHALL check the new identity.

#### Scenario: Forced replacement with the same name

- **GIVEN** `strict_create = true`
- **AND** an `elasticstack_elasticsearch_index` named `logs-a` is managed in state
- **WHEN** a change to an attribute that requires replacement is planned and applied, keeping the name `logs-a`
- **THEN** the plan shows the index to be replaced
- **AND** the apply deletes and recreates `logs-a` without an "already exists" error

#### Scenario: Resource created before strict mode was enabled

- **GIVEN** an index `logs-a` was created by this configuration while `strict_create` was unset
- **AND** `strict_create = true` is then set
- **WHEN** a change that requires replacement and keeps the name is planned
- **THEN** the plan succeeds and shows the index to be replaced

#### Scenario: Replacement to a new name that exists out of state

- **GIVEN** `strict_create = true`
- **AND** a managed index `logs-a` is renamed in configuration to `logs-b`
- **AND** an index `logs-b` exists on the cluster but not in state
- **WHEN** the configuration is planned
- **THEN** the plan fails with the "already exists" error for `logs-b`

### Requirement: Tainted objects are not recognised as replacements

With `strict_create = true`, when an object marked tainted (for example with `terraform taint`) is replaced without changing its identity, the plan SHALL fail with the "already exists" error, because the provider cannot tell this replacement from a fresh create. The error detail SHALL suggest `terraform untaint` followed by a `-replace` apply. The provider documentation SHALL describe this limitation.

#### Scenario: Tainted index planned for replacement

- **GIVEN** `strict_create = true`
- **AND** a managed index `logs-a` has been marked tainted with `terraform taint`
- **WHEN** the configuration is planned
- **THEN** the plan fails with the "already exists" error for `logs-a`
- **AND** the error suggests `terraform untaint` and `-replace`

#### Scenario: Replacement requested with -replace

- **GIVEN** `strict_create = true`
- **AND** a managed index `logs-a`
- **WHEN** `terraform apply -replace` is run for that index
- **THEN** the plan and the apply succeed and `logs-a` is recreated

### Requirement: `create_before_destroy` with an unchanged identity fails at create

With `strict_create = true`, when a resource with `create_before_destroy` is replaced without changing its object's identity, the create SHALL fail with the "already exists" error, because the object still exists when the new instance is created. The provider documentation SHALL describe this interaction.

#### Scenario: Same-name replacement with create_before_destroy

- **GIVEN** `strict_create = true`
- **AND** a managed security role `ops` whose resource sets `lifecycle { create_before_destroy = true }`
- **WHEN** a change requiring replacement that keeps the name `ops` is applied
- **THEN** the apply fails with the "already exists" error for `ops`
- **AND** the role `ops` and its state are unchanged

### Requirement: Every resource belongs to one family

Every resource the provider registers SHALL belong to exactly one family: A (user-chosen identity, create-or-update API), B (user-chosen identity, API refuses duplicates), C (server-generated identity) or D (object that exists by nature, singleton or settings, or a resource this change leaves out of strict mode: the Fleet package resources). Under `strict_create`, only A and B SHALL be checked. A registered resource without a family SHALL fail the provider's test suite.

#### Scenario: Server-generated identity is not checked

- **GIVEN** `strict_create = true`
- **WHEN** an `elasticstack_elasticsearch_security_api_key` (family C) is planned and applied
- **THEN** no existence check runs and the key is created

#### Scenario: Singleton is not checked

- **GIVEN** `strict_create = true`
- **WHEN** an `elasticstack_elasticsearch_cluster_settings` (family D) is planned and applied
- **THEN** no existence check runs and the settings are applied as without `strict_create`

#### Scenario: Pre-existing built-in object is checked when its resource is A or B

- **GIVEN** `strict_create = true`
- **AND** the Kibana space `default`, which exists on every cluster
- **WHEN** a configuration declaring `elasticstack_kibana_space` with `space_id = "default"` is planned without importing it
- **THEN** the plan fails with the "already exists" error asking to import `default`

#### Scenario: Fleet package resources are not checked

- **GIVEN** `strict_create = true`
- **AND** a Fleet package is installed on the stack but no `elasticstack_fleet_integration` or `elasticstack_fleet_custom_integration` for it is in state
- **WHEN** a configuration declaring that package with either resource is planned and applied
- **THEN** no existence check runs
- **AND** the plan and the apply behave as without `strict_create`

#### Scenario: New resource without a family

- **GIVEN** a resource is added to the provider registry without a family
- **WHEN** the provider's unit tests run
- **THEN** the test suite fails, naming that resource

### Requirement: Checked resources can be imported

Every checked resource (family A or B) SHALL support `terraform import`, so that the "already exists" error can always be followed.

#### Scenario: Checked resource without import

- **GIVEN** a family A or B resource that does not support import
- **WHEN** the provider's unit tests run
- **THEN** the test suite fails, naming that resource

### Requirement: Strict mode only affects creation

`strict_create` SHALL NOT make any user-visible change to read, update, delete or import of resources, nor to data sources, ephemeral resources or actions.

#### Scenario: Import and refresh unaffected

- **GIVEN** `strict_create = true`
- **WHEN** an existing object is imported and then refreshed
- **THEN** import and refresh behave exactly as with `strict_create` unset

#### Scenario: Destroy unaffected

- **GIVEN** `strict_create = true`
- **WHEN** a managed resource is destroyed
- **THEN** the destroy behaves exactly as with `strict_create` unset
