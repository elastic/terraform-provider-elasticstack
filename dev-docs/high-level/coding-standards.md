# Coding Standards

This document outlines the coding standards, provider invariants, and testing conventions used in the `terraform-provider-elasticstack` repository.

## General Principles

- Write idiomatic Go.
  - [Effective Go](https://go.dev/doc/effective_go)
  - [Code Review Comments](https://go.dev/wiki/CodeReviewComments)
  - The [Google Styleguide](https://google.github.io/styleguide/go/index#about)

## Project Structure

- Use the Plugin Framework for all new resources and data sources (never SDKv2).
- Follow the code organization pattern of [the `system_user` resource](../../internal/elasticsearch/security/systemuser), using [`internal/entitycore`](../../internal/entitycore/) envelopes (`entitycore.NewElasticsearchResource`, `entitycore.NewKibanaResource`, `entitycore.NewElasticsearchDataSource`, `entitycore.NewKibanaDataSource`) to centralize lifecycle wiring:
  - [`testdata/`](../../internal/elasticsearch/security/systemuser/testdata) - Vanilla Terraform modules used by acceptance tests, organized as `testdata/<TestName>/<step_description>/` (or `testdata/<TestName>/` for single-directory tests).
  - [`acc_test.go`](../../internal/elasticsearch/security/systemuser/acc_test.go) - Acceptance tests for the resource (`package <pkg>_test`).
  - [`delete.go`](../../internal/elasticsearch/security/systemuser/delete.go) - Idempotent delete callback passed to the `entitycore` envelope.
  - [`models.go`](../../internal/elasticsearch/security/systemuser/models.go) - Terraform models and API translation receivers. Embed `entitycore.ResourceTimeoutsField` (resource models only—data-source envelopes inject only the connection block, not `timeouts`) and the appropriate connection field (`entitycore.ElasticsearchConnectionField`, or `entitycore.KibanaConnectionField` and `entitycore.SpaceIDField`), and implement value-receiver `GetID()` and a real, plan-safe `GetResourceID()` (returning the actual resource identifier such as `Username` or `Name`—never a placeholder constant or the computed `id`; for APIs that auto-generate IDs on create, implement `entitycore.WithOptionalWriteIdentity`).
  - [`read.go`](../../internal/elasticsearch/security/systemuser/read.go) - Read callback passed to the `entitycore` envelope, reused automatically for read-after-write after `Create` and `Update`.
  - [`resource.go`](../../internal/elasticsearch/security/systemuser/resource.go) - Factory function (e.g. `NewSystemUserResource`) wiring the `entitycore` envelope (which owns `Metadata`, `Configure`, `Schema` connection/`timeouts` injection, `Create`, `Read`, `Update`, and `Delete`), optional framework hooks not owned by the envelope (`ImportState`, `ModifyPlan`, `ValidateConfig`), and compile-time interface assertions (e.g. `var _ resource.ResourceWithConfigure = newSystemUserResource()`). Prefer embeddable importers (`entitycore.CompositeIDImporter`, `entitycore.KibanaSpaceImporter`, `entitycore.SpaceImporter`) and identity helpers (`entitycore.CompositeIDForWrite`, `entitycore.KibanaResourceID`) where applicable.
  - [`schema.go`](../../internal/elasticsearch/security/systemuser/schema.go) - `GetSchema` factory defining the resource schema (without `elasticsearch_connection`, `kibana_connection`, or `timeouts`, which the envelope injects). Use `entitycore.IDAttribute()` for the standard computed `"id"` attribute (includes `UseStateForUnknown()`).
  - [`update.go`](../../internal/elasticsearch/security/systemuser/update.go) (and [`create.go`](../../internal/fleet/output/create.go) only when create and update diverge) - Write callbacks receiving `entitycore.WriteRequest` or `entitycore.KibanaWriteRequest`. When create and update share a single callback, inspect `req.Prior == nil` to distinguish create from update. For immutable Elasticsearch resources where all mutable attributes carry `RequiresReplace`, pass `entitycore.UpdateNotSupportedWriteCallback` for `Update` (for immutable Kibana resources, return an explicit error diagnostic in `Update`).
  - Additional package files when needed:
    - [`models_*.go`](../../internal/kibana/security_detection_rule/) - Split large model/translation files as appropriate.
    - Custom [plan modifiers](../../internal/elasticsearch/security/apikey/resource/set_unknown_if_access_has_changes.go), [validators](../../internal/elasticsearch/security/apikey/validators.go), and [types](../../internal/elasticsearch/security/apikey/attributes_common.go) (with defaults helpers in [`role_descriptor_defaults.go`](../../internal/elasticsearch/security/apikey/role_descriptor_defaults.go)) - Keep inside the resource package (or shared parent package when reused across resource/ephemeral/data-source flavors).
    - [`state_upgrade.go`](../../internal/elasticsearch/security/apikey/resource/state_upgrade.go) - Place `UpgradeState` here when schema state upgrades are required.
- Avoid adding catch-all helpers under `internal/utils/`. Instead:
  - Keep code as close as possible to its consumers.
  - Put area-specific shared logic at that level (e.g. `internal/kibana`).
  - Package provider-wide shared logic by logical concept (e.g. [`internal/diagutil`](../../internal/diagutil) for diagnostics and HTTP error translation, [`internal/utils/typeutils`](../../internal/utils/typeutils) for Framework type conversions).
- Prefer existing `typeutils` helpers over duplicated boilerplate:
  - `typeutils.IsKnown(val)` instead of `!val.IsNull() && !val.IsUnknown()`. Never guard optional fields with `!= ""`, `> 0`, or truthy checks that silently drop valid zero values (`0`, `false`, `""`).
  - `typeutils.ListTypeAs`, `typeutils.SetTypeAs`, `typeutils.MapTypeAs`, `typeutils.ObjectTypeAs` instead of hand-rolled `ElementsAs` / `As`.
  - `typeutils.StringishValue`, `typeutils.StringishPointerValue`, `typeutils.NonEmptyStringishValue`, `typeutils.SetFromAPIStringsPreserveKnownEmpty`, `typeutils.PreserveRedactedSecret`, `typeutils.MarshalToNormalized`.

## CRUD & Drift Invariants

- **Post-mutation `read()` owns final state:** Always derive final state from a `read()` request following Create/Update—never directly from mutative API responses. `entitycore` envelopes enforce this by default; only use `SkipReadAfterWrite` when the callback performs its own `read()` (e.g. to roll back a generated-ID create on read failure) or performs no backend mutation.
- **Not-found (404) contracts:**
  - **Post-write 404:** MUST return an error diagnostic (envelopes do this automatically when `read` returns `found == false`).
  - **`Read` 404:** Return `found = false, diags = nil` so the envelope removes the resource from state (`resp.State.RemoveResource(ctx)`).
  - **`Delete` 404:** Succeed idempotently (`diagutil.CheckHTTPErrorOrNotFound` or client not-found check).
- **Full attribute lifecycle:** Trace every optional/computed field through `unset -> set -> changed -> removed`, empty objects/blocks (`{}`), out-of-band deletions, and `""` vs `null` API responses. Ensure removing a field or JSON key is actually sent/cleared rather than silently merged or kept by the API, and avoid semantic equality that over-normalizes ordered lists.
- **Multi-space (`space_ids`) targeting:** On read and update, target prior state's space(s) rather than newly planned `space_ids` so moving or editing across spaces finds the existing object before mutating it.
- **Avoid blanket state-preservation fallbacks:** Do not copy prior state over empty/absent API fields when newer Stack versions return those fields—that hides out-of-band deletions and cleared attributes. Fall back only when the API genuinely omits or redacts a field (e.g. `typeutils.PreserveRedactedSecret`).

## Schema Definitions & Immutability

- **Sets vs lists:** Use `schema.SetAttribute` for unordered/unique API collections (`tags`, `roles`, `space_ids`) and `schema.ListAttribute` only when order or duplicates matter.
- **Structured schemas over raw strings:** Model known API payloads with `SingleNestedAttribute`, `ListNestedAttribute`, or `MapAttribute` instead of opaque JSON or delimiter-encoded strings.
- **Custom types:**
  - [`jsontypes.NormalizedType{}`](https://github.com/hashicorp/terraform-plugin-framework-jsontypes/blob/main/jsontypes/normalized_type.go) for raw JSON string attributes.
  - [`customtypes.DurationType{}`](../../internal/utils/customtypes/duration_type.go) for Elastic duration strings.
  - [`customtypes.JSONWithDefaultsType`](../../internal/utils/customtypes/json_with_defaults_type.go) via `customtypes.NewJSONWithDefaultsType` (or `customtypes.NewJSONWithContextualDefaultsType`) when the API populates default keys inside a JSON blob.
- **Descriptions:** Include comprehensive `MarkdownDescription`s for all resources and attributes. Store long multiline descriptions in external markdown files imported via `//go:embed` (e.g. [`resource-description.md`](../../internal/elasticsearch/security/systemuser/resource-description.md)).
- **Plan stability:** Add `UseStateForUnknown()` on computed attributes that remain stable across updates (including `id` via `entitycore.IDAttribute()`) so unrelated updates do not show `(known after apply)`. Do **not** add `UseStateForUnknown()` to server-owned fields that change on writes (such as `version` or `updated_at`), which must stay unknown during update plans to avoid `Provider produced inconsistent result after apply`.
- **Validation placement:** Prefer declarative schema validators (`stringvalidator`, `int64validator`, `listvalidator`, etc.) before `ValidateConfig`, and defer to CRUD callbacks only when live Elastic Stack state or version is needed.
  - Use `stringvalidator.UTF8LengthBetween` / `stringvalidator.UTF8LengthAtMost` (not byte-length `LengthBetween`/`LengthAtMost`) for APIs with Unicode character limits.
- **Schema versions:** Do not bump `Schema.Version` for additive optional attributes; bump only when an incompatible state shape requires `UpgradeState`.
- **Plan-time immutability:** Force `RequiresReplace` via attribute plan modifiers or `ModifyPlan` for API-immutable fields and version-gated immutable transitions—never warn or fail late during Apply. Avoid over-broad `RequiresReplace` on fields the API can update in place or on credential rotation.
- **Secrets & `WriteOnly` attributes:**
  - Mark passwords, tokens, API keys, and private keys with `Sensitive: true`.
  - Resources exposing `WriteOnly` + `Sensitive` attributes MUST detect drift using [`internal/utils/writeonlyhash`](../../internal/utils/writeonlyhash/), which stores per-resource-salted bcrypt hashes in resource private state so in-config edits surface at plan time without storing plaintext. See [`writeonly-secret-hashing.md`](./writeonly-secret-hashing.md).

## Stack Compatibility, Diagnostics & Write Safety

- **API clients:**
  - Back Kibana and Fleet resources with generated clients from [`generated/kbapi/`](../../generated/kbapi/) (via `internal/clients/kibanaoapi`), closely following [`generated/kbapi/kibana.json`](../../generated/kbapi/kibana.json) ([Kibana API docs](https://www.elastic.co/docs/api/doc/kibana/v9/)). Use [`internal/diagutil`](../../internal/diagutil) helpers (`ReportKibanaBoomHTTPError`, `UnwrapJSON200`, `UnwrapJSONStatus`, `HandleStatusResponse`, `CheckHTTPErrorOrNotFound`).
  - Back Elasticsearch resources with [go-elasticsearch](https://github.com/elastic/go-elasticsearch) ([Elasticsearch API docs](https://www.elastic.co/docs/api/doc/elasticsearch/)).
- **Serverless-safe version gates:** Always enforce minimum Elastic Stack versions via `EnforceMinVersion` (which short-circuits safely on Elastic Serverless)—never raw version comparisons.
  - For `entitycore` envelope resources, implement `GetVersionRequirements` (`entitycore.WithVersionRequirements`) on the model so the envelope runs `entitycore.EnforceVersionRequirements` automatically (see [`GetVersionRequirements`](../../internal/fleet/output/models.go) using `entitycore.AppendVersionRequirementIf`).
  - Outside envelope models, call `client.EnforceMinVersion(ctx, minVer)` directly. Keep version gates and fallbacks consistent across Create and Update.
- **Never drop diagnostics:** Append returned diagnostics unconditionally *before* checking `HasError()` so warnings are preserved (`diags.Append(callDiags...); if diags.HasError() { ... }`).
- **Client-generated IDs & `PUT`-based create rollback:**
  - Check existence via `GET` before `PUT` and return `diagutil.AlreadyExistsDiagnostic` if the object already exists.
  - When Create generated the ID and either `PUT` committed (`201`) / failed ambiguously (transport/timeout error) or post-write `read()` failed, clean up the orphan with an idempotent `DELETE` on a detached context with a fresh timeout (`context.WithTimeout(context.WithoutCancel(ctx), rollbackTimeout)`).
  - Never roll back on definitive HTTP 4xx errors (nothing was created), and always surface `DELETE` diagnostics so unmanaged orphans are visible.
- **Confirm HTTP 400 "already exists" via `GET`:** Do not rely on brittle error-message string matching when Create returns HTTP 400. Confirm existence via `GET`, preserve any `GET` 5xx/transport error instead of masking it, and return `diagutil.AlreadyExistsDiagnostic` only when existence is confirmed.
- **JSON & numeric fidelity:**
  - Preserve arbitrary JSON numbers with `json.RawMessage` or `json.Decoder.UseNumber()`; never round-trip arbitrary JSON through `map[string]any` / `float64` where large integers lose precision.
  - Reject `NaN` and `±Inf` (`math.IsNaN` / `math.IsInf`) wherever `strconv.ParseFloat` is used in normalizers or canonicalizers.
  - Explicitly preserve the distinction between JSON `null` and omitted keys whenever API semantics differ (for example, when explicit `null` clears a field or metadata while omitting the key leaves it unchanged).
- **Exhaustiveness tests for field allowlists:** Guard any hand-maintained struct-field allowlist/denylist (diffing, hashing, sanitization, mapping) with a reflection-based exhaustiveness unit test so adding a field fails tests immediately instead of silently drifting.

## Testing

For how to run unit and acceptance tests locally (including worktree `.env` ports and `TF_ACC_TERRAFORM_VERSION` for provider-defined actions), see [`testing.md`](./testing.md).

- **Unit tests:**
  - Use table-driven tests with `t.Run()` and `testify` (`assert`, `require`).
  - Exercise real Framework / `entitycore` entrypoints (`ModifyPlan`, envelope `Create`/`Read`/`Update`/`Delete`, `Schema`) rather than only private inner helpers that bypass decoding, plan modifiers, timeouts, or version middleware.
- **Acceptance test structure & fixtures:**
  - Organize acceptance tests in `acc_test.go` (`package <pkg>_test`), using `PreCheck: func() { acctest.PreCheck(t) }` and `ProtoV6ProviderFactories: acctest.Providers`.
  - Call `acctest.SkipIfNotAcceptanceTest(t)` first in any test that performs live-stack setup before `resource.Test(...)` so unit runs skip cleanly.
  - Store vanilla, valid Terraform fixtures in `testdata/<TestName>/<step_description>/` (no inline HCL strings in Go tests), load them via `ConfigDirectory: acctest.NamedTestCaseDirectory("<step_description>")`, and pass dynamic inputs through `ConfigVariables`.
  - Reuse `internal/acctest/checks` helpers (`KibanaResourceDestroyCheck`, `KibanaResourceDestroyCheckCompositeID`, `TestCheckResourceAttrJSONSubset`, `CheckUserCanAuthenticate`).
- **Required acceptance coverage:**
  - Cover *every* schema attribute whenever possible (only features requiring unavailable external services may be omitted).
  - Create, Update, Delete (with `CheckDestroy` when the resource creates deletable backend state).
  - Import (`ImportState: true`, `ImportStateVerify: true`), limiting `ImportStateVerifyIgnore` strictly to attributes the API never returns (passwords, write-only secrets, client-only options).
  - Cross-space management in a non-default space (`space_id` / `space_ids`) for space-scoped Kibana/Fleet resources.
  - Optional & nullable attribute lifecycles (`unset -> empty -> set -> changed -> removed` and empty blocks `{}`), using `acctest.AttributeLifecycleSteps` when available or explicit step sequences.
  - Version-gated steps/tests using [`internal/versionutils`](../../internal/versionutils/) (`CheckIfVersionIsUnsupported`, `CheckIfVersionIsSupported`, `SkipIfUnsupported`, etc.).
  - Older-provider upgrade test (`ExternalProviders` creating the resource with the prior published provider, then upgrading to the current provider with `plancheck.ExpectEmptyPlan()`) whenever adding optional attributes or changing state/schema behavior on an existing resource.
- **Assertions & check styles:**
  - Existing acceptance tests predominantly use `Check:` (`resource.TestCheckFunc`, e.g. `resource.ComposeAggregateTestCheckFunc`), while `ConfigStateChecks` (`[]statecheck.StateCheck`) is also supported and useful for explicit `null` (e.g. `WriteOnly`) or typed nested assertions. Never mix `Check` and `ConfigStateChecks` on the same step.
  - Use `ConfigPlanChecks` with `plancheck.ExpectResourceAction` (for `Replace` vs `Update` / `Noop` verification) and `plancheck.ExpectEmptyPlan` (for upgrade and no-op checks).
  - Assert concrete state values and real server-side behavior, not merely an empty plan or `TestCheckResourceAttrSet`.
- **Test fidelity & anti-patterns:**
  - **Live Stack acceptance step for API/consistency fixes:** Any fix touching Elastic/Kibana response parsing, defaults, drift, or apply-time consistency MUST include an acceptance step against a live Stack (unit mocks alone do not verify real Stack serialization or server defaults).
  - **Never silently skip the changed path in default CI:** Do not gate the modified path behind optional env vars or external keys absent in default keyless CI.
  - **Import test for state-preservation fallbacks:** Add an `ImportState` step on read-capable Stack versions whenever `Read` uses state-preservation fallbacks, proving `Read` populates readable fields directly from the API.
  - **No allowlist-mirror tests:** Copying a production field list into a test proves nothing; assert exhaustiveness via reflection against the real struct, schema, or API model.
  - **No whitespace-brittle `ExpectError` regexes:** Terraform wraps diagnostic lines; match stable error codes or short phrases joined with `\s+`.
