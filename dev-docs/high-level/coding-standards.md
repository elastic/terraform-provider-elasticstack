# Coding Standards

This document outlines the coding standards and conventions used in the terraform-provider-elasticstack repository. For step-by-step implementation and test checklists tailored to this repository, see the companion agent skills in [`.agents/skills/elastic-provider-resources/SKILL.md`](../../.agents/skills/elastic-provider-resources/SKILL.md) and [`.agents/skills/elastic-provider-tests/SKILL.md`](../../.agents/skills/elastic-provider-tests/SKILL.md).

## General Principles

- Write idiomatic Go.
  - [Effective Go](https://go.dev/doc/effective_go)
  - [Code Review Comments](https://go.dev/wiki/CodeReviewComments)
  - The [Google Styleguide](https://google.github.io/styleguide/go/index#about)

## Project Structure

- Use the Plugin Framework for all new resources (not SDKv2).
- Follow the code organization pattern of [the `system_user` resource](../../internal/elasticsearch/security/systemuser) for new Plugin Framework resources, using [`internal/entitycore`](../../internal/entitycore/) envelopes (`entitycore.NewElasticsearchResource` or `entitycore.NewKibanaResource`) to centralize lifecycle wiring:
  - [`testdata/`](../../internal/elasticsearch/security/systemuser/testdata) - Terraform definitions used within the resource acceptance tests. In most cases, this contains a subdirectory for each test, which then contain subdirectories for individual named test steps.
  - [`acc_test.go`](../../internal/elasticsearch/security/systemuser/acc_test.go) - Acceptance tests for the resource.
  - [`delete.go`](../../internal/elasticsearch/security/systemuser/delete.go) - Delete callback passed to the `entitycore` envelope.
  - [`models.go`](../../internal/elasticsearch/security/systemuser/models.go) - Golang models used by the resource. Embed `entitycore.ResourceTimeoutsField` and the appropriate connection field (`entitycore.ElasticsearchConnectionField` or `entitycore.KibanaConnectionField`), and implement value-receiver `GetID()` and a real, plan-safe `GetResourceID()` (returning the actual resource identifier such as `Username` or `Name`—not a placeholder or the computed `id`; for APIs that auto-generate IDs on create, implement `entitycore.WithOptionalWriteIdentity`). Non-trivial models should also define receivers for translating between Terraform models and API client models.
  - [`read.go`](../../internal/elasticsearch/security/systemuser/read.go) - Read callback passed to the `entitycore` envelope. The envelope automatically reuses this callback for read-after-write after `Create` and `Update` to populate the final Terraform state.
  - [`resource.go`](../../internal/elasticsearch/security/systemuser/resource.go) - Contains:
    - A factory function for creating the resource (e.g. `NewSystemUserResource`) that wires the `entitycore` envelope (`entitycore.NewElasticsearchResource` / `entitycore.NewKibanaResource`) with its schema factory and lifecycle callbacks. The envelope owns `Metadata`, `Configure`, `Schema` (injecting the connection block and `timeouts` attribute), `Create`, `Read`, `Update`, and `Delete`.
    - Optional framework hooks not owned by the envelope, such as `ImportState` (and `ModifyPlan` or `ValidateConfig` when needed).
    - Type assertions ensuring the resource implements the relevant Plugin Framework interfaces (e.g. `var _ resource.ResourceWithConfigure = newSystemUserResource()`).
  - [`schema.go`](../../internal/elasticsearch/security/systemuser/schema.go) - Contains the `GetSchema` factory defining the resource's schema (without connection or `timeouts` blocks, which the envelope injects). Use `entitycore.IDAttribute()` for the standard computed `"id"` attribute.
  - [`update.go`](../../internal/elasticsearch/security/systemuser/update.go) (and [`create.go`](../../internal/fleet/output/create.go) when create and update diverge) - Write callbacks receiving `entitycore.WriteRequest` (or `entitycore.KibanaWriteRequest`). When create and update share a single callback, inspect `req.Prior == nil` to distinguish create from update. For immutable Elasticsearch resources where all mutable attributes carry `RequiresReplace`, pass `entitycore.UpdateNotSupportedWriteCallback` for `Update`.
  - Some resources may define other files, for example:
    - [`models_*.go`](../../internal/kibana/security_detection_rule/) - Complex APIs may result in significant model-related logic. Split these files as appropriate if they become large.
    - Custom [plan modifiers](../../internal/elasticsearch/security/apikey/resource/set_unknown_if_access_has_changes.go), [validators](../../internal/elasticsearch/security/apikey/validators.go) and [types](../../internal/elasticsearch/security/apikey/attributes_common.go) (with defaults helpers in [`role_descriptor_defaults.go`](../../internal/elasticsearch/security/apikey/role_descriptor_defaults.go)) - Resource-specific plan modifiers, validators, and custom types should live within the resource package (or a shared parent package when reused across resource/ephemeral/data source flavors).
    - [`state_upgrade.go`](../../internal/elasticsearch/security/apikey/resource/state_upgrade.go) - Resources requiring state upgrades should place the `UpgradeState` method within this file.
- Avoid adding catch-all helpers under `internal/utils/`. Instead:
  - Code should live as close as possible to its consumers.
  - Resource, area, or application-specific shared logic should live at that level. For example within `internal/kibana` for Kibana-specific shared logic.
  - Provider-wide shared logic should be packaged together by a logical concept. For example [`diagutil`](../../internal/diagutil) contains shared code for managing Terraform Diagnostics, and translating between errors, SDKv2 diags, and Plugin Framework diags.
- Prefer using existing util functions over longer form, duplicated code:
  - `typeutils.IsKnown(val)` instead of `!val.IsNull() && !val.IsUnknown()`
  - `typeutils.ListTypeAs` instead of `val.ElementsAs` or similar for other collection types
  - `typeutils.StringishValue` instead of casting to a string e.g. `types.StringValue(string(apiResp.Id))`. Use `typeutils.StringishPointerValue` for pointers
- The final state for a resource should be derived from a read request following a mutative request (e.g. create or update), which `entitycore` resource envelopes enforce by default. We should not use the response from a mutative request to build the final resource state.

## Schema Definitions

- Use custom types to model attribute specific behaviour.
  - Use [`jsontypes.NormalizedType{}`](https://github.com/hashicorp/terraform-plugin-framework-jsontypes/blob/main/jsontypes/normalized_type.go) custom type for string attributes containing JSON blobs.
  - Use [`customtypes.DurationType{}`](../../internal/utils/customtypes/duration_type.go) for duration-based string attributes.
  - Use [`customtypes.JSONWithDefaultsType`](../../internal/utils/customtypes/json_with_defaults_type.go) (via `customtypes.NewJSONWithDefaultsType`) to allow users to specify only a subset of a JSON blob.
- Always include comprehensive descriptions for all resources, and attributes.
- Long, multiline descriptions should be stored in an external markdown file, which is imported via Golang embedding. For [example](../../internal/elasticsearch/security/systemuser/resource-description.md).
- Use schema validation wherever possible. Only perform validation within create/read/update functions as a last resort.
  - For example, any validation that relies on the actual Elastic Stack components (e.g. Elasticsearch version)
    can only be performed during the create/read/update phase.
- Kibana and Fleet resources will be backed by the Kibana API. The schema definition should closely follow the defined API request/response models defined in the [Kibana API specification](../../generated/kbapi/kibana.json).
  - Further details may be found in the [API documentation](https://www.elastic.co/docs/api/doc/kibana/v9/)
- Elasticsearch resources will be backed by the [go-elasticsearch](https://github.com/elastic/go-elasticsearch) client.
  - Further details may be found in the [API documentation](https://www.elastic.co/docs/api/doc/elasticsearch/)
- Enforce minimum Elastic Stack versions to ensure the backing applications support the defined fields.
  - The provider supports a wide range of Stack versions, and so newer features will not be available in all versions.
  - For `entitycore` envelope resources, implement `GetVersionRequirements` (`entitycore.WithVersionRequirements`) on the model so the envelope evaluates them automatically via `EnforceMinVersion`. See [`GetVersionRequirements`](../../internal/fleet/output/models.go) for an example using `entitycore.AppendVersionRequirementIf`.
  - Outside envelope models (e.g. custom read/delete paths), call `EnforceMinVersion` directly on the scoped client.

### Write-only secret attributes

Resources exposing `WriteOnly` + `Sensitive` attributes (passwords, tokens, API secrets) MUST detect drift using the shared [`internal/utils/writeonlyhash`](../../internal/utils/writeonlyhash/) helper. The helper stores bcrypt hashes of applied values in resource private state, surfacing in-config edits as plan-time updates without revealing the value. See [`writeonly-secret-hashing.md`](./writeonly-secret-hashing.md) for the contract, threat model, and a worked adoption example.

## JSON Handling

- Use [`jsontypes.NormalizedType{}`](https://github.com/hashicorp/terraform-plugin-framework-jsontypes/blob/main/jsontypes/normalized_type.go) for JSON string attributes to ensure proper normalization and comparison.
- Use [`customtypes.JSONWithDefaultsType`](../../internal/utils/customtypes/json_with_defaults_type.go) (via `customtypes.NewJSONWithDefaultsType`) if API level defaults may be applied automatically.

## Testing

- Use table-driven unit tests when possible with `t.Run()` for test cases
- Use testify library (`assert`, `require`) for test assertions
- Ensure that *every* resource attribute is covered by at least one acceptance test case whenever possible.
  - Features that *require* external services are likely the only excuse to not include acceptance test coverage.
- Organize acceptance tests in `acc_test.go` files
- Test Terraform code should be vanilla, valid Terraform
  - Store test Terraform modules in `testdata/<test_name>/<step_description>` directories.
  - Define any required variables within the module
  - Reference the test code via `ConfigDirectory: acctest.NamedTestCaseDirectory("<step description>")`
  - Define any required variables via `ConfigVariables`
- Existing acceptance tests predominantly use `Check:` (`resource.TestCheckFunc`, e.g. `resource.ComposeAggregateTestCheckFunc`), while `ConfigStateChecks` (`statecheck`) is also supported (avoid mixing both on the same step).
- Use `ConfigPlanChecks` with `plancheck.ExpectResourceAction` (for immutability / `RequiresReplace` checks) and `plancheck.ExpectEmptyPlan` (for state upgrade and no-op plan checks) where applicable.
- Resources should include tests for the following
  - Creating a resource
  - Updating a resource
  - Deleting a resource
  - Importing a resource
  - Creating a resource in another space (if applicable)

## API Client Usage

- Use generated API clients from [`generated/kbapi/`](../../generated/kbapi/) for new Kibana API interactions
