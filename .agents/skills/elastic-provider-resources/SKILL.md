---
name: elastic-provider-resources
description: Implement and review Elastic Stack Terraform Plugin Framework resources and data sources in this repository. Load when creating, modifying, or reviewing Go resource/data-source packages, schemas, entitycore envelopes, CRUD lifecycle, plan modifiers, version gates, or API error handling.
---

# Elastic Stack Terraform Provider Resources

Repo-owned conventions and invariants for implementing and reviewing Plugin Framework entities in `terraform-provider-elasticstack`.

## Package & Envelope Layout

- **Plugin Framework only:** All new resources and data sources use `terraform-plugin-framework`. Never add SDKv2 resources.
- **Canonical layout:** Match `internal/elasticsearch/security/systemuser/`:
  - `resource.go` — factory (`New*Resource`), `entitycore` wiring, compile-time interface assertions (`var _ resource.Resource = ...`), and `ImportState`.
  - `schema.go` — `GetSchema(ctx)` plus `//go:embed` markdown for long descriptions.
  - `models.go` — Terraform model structs and API translation receivers (split into `models_*.go` when large).
  - `read.go` — `read*` callback reused by `Read` and post-write refresh.
  - `update.go` (or `write.go`) — shared `write*` callback when Create and Update share logic; inspect `req.Prior == nil` instead of creating a redundant `create.go`.
  - `delete.go` — idempotent delete callback.
  - `acc_test.go` + `testdata/<TestName>/<step>/` — acceptance tests and vanilla HCL fixtures.

### `internal/entitycore` Envelopes

Use `entitycore` envelopes instead of hand-rolling `Configure`, `Metadata`, connection-block injection, timeouts, version checks, or read-after-write orchestration:

- **Resources:** `entitycore.NewElasticsearchResource[T]` or `entitycore.NewKibanaResource[T]`
- **Data sources:** `entitycore.NewElasticsearchDataSource[T]` or `entitycore.NewKibanaDataSource[T]`
- **Schema factories:** Concrete `GetSchema` MUST NOT declare `elasticsearch_connection`, `kibana_connection`, or `timeouts`; the envelope injects them automatically.
- **Model fields:** Embed `entitycore.ResourceTimeoutsField` plus `entitycore.ElasticsearchConnectionField` (or `entitycore.KibanaConnectionField` and `entitycore.SpaceIDField`).
- **Identity & callbacks:**
  - Use `entitycore.IDAttribute()` for computed `id` (includes `stringplanmodifier.UseStateForUnknown()`).
  - Implement a meaningful, plan-safe `GetResourceID()` (e.g. username, name, rule ID)—never a placeholder constant. Implement `entitycore.WithOptionalWriteIdentity` only when the API auto-generates IDs on create.
  - Use `entitycore.UpdateNotSupportedWriteCallback[T]()` for Elasticsearch resources where all mutable attributes carry `RequiresReplace` (for Kibana resources without in-place update, return an explicit error diagnostic in `Update`).
  - Use `entitycore.CompositeIDForWrite` (Elasticsearch), `entitycore.KibanaResourceID` (Kibana), and embeddable importers (`entitycore.CompositeIDImporter`, `entitycore.KibanaSpaceImporter`, `entitycore.SpaceImporter`) where applicable.

```go
type Data struct {
    entitycore.ResourceTimeoutsField
    entitycore.ElasticsearchConnectionField
    ID   types.String `tfsdk:"id"`
    Name types.String `tfsdk:"name"`
}

func (d Data) GetID() types.String         { return d.ID }
func (d Data) GetResourceID() types.String { return d.Name }

func newMyResource() *myResource {
    return &myResource{
        ElasticsearchResource: entitycore.NewElasticsearchResource[Data](
            "my_entity",
            entitycore.ElasticsearchResourceOptions[Data]{
                Schema: GetSchema,
                Read:   readEntity,
                Delete: deleteEntity,
                Create: writeEntity, // inspect req.Prior == nil for Create vs Update
                Update: writeEntity, // or entitycore.UpdateNotSupportedWriteCallback[Data]()
            },
        ),
    }
}
```

## CRUD & Drift Invariants

- **Post-mutation `read()` owns final state:** Always derive persisted state from a `read()` call after Create/Update—never directly from mutative API responses. Envelopes enforce read-after-write by default; only use `SkipReadAfterWrite` when the callback performs its own `read()` (e.g. to roll back a generated-ID create on read failure) or performs no backend mutation.
- **Not-found contracts:**
  - **Post-write 404:** MUST return an error diagnostic (envelopes do this automatically when `read` returns `found == false`).
  - **`Read` 404:** Return `found = false, diags = nil` so the envelope calls `resp.State.RemoveResource(ctx)`.
  - **`Delete` 404:** Succeed idempotently (`diagutil.CheckHTTPErrorOrNotFound` or client not-found check).
- **Full attribute lifecycle:** Trace every optional/computed field through `unset -> set -> changed -> removed`, empty objects/blocks (`{}`), out-of-band deletions, and `""` vs `null` API responses.
  - Reuse `internal/utils/typeutils` helpers: `typeutils.StringishValue`, `typeutils.StringishPointerValue`, `typeutils.NonEmptyStringishValue`, `typeutils.SetFromAPIStringsPreserveKnownEmpty`, `typeutils.ListTypeAs`, `typeutils.SetTypeAs`, `typeutils.MapTypeAs`.
- **Presence checks:** Always use `typeutils.IsKnown(v)` (`!v.IsNull() && !v.IsUnknown()`). Never guard with `!= ""`, `> 0`, or truthy checks that silently drop valid zero values (`0`, `false`, `""`).
- **Multi-space (`space_ids`) targeting:** On read and update, target prior state's space(s) rather than newly planned `space_ids` so moving or editing across spaces finds the existing object before mutating it.
- **Avoid blanket state-preservation fallbacks:** Do not copy prior state over empty/absent API fields when newer Stack versions return those fields—that hides out-of-band deletions and cleared attributes. Fall back only when the API genuinely omits or redacts a field (e.g. `typeutils.PreserveRedactedSecret`).

## Schema Modeling & Immutability

- **Sets vs lists:** Use `schema.SetAttribute` for unordered/unique API collections (tags, roles, `space_ids`) and `schema.ListAttribute` only when order or duplicates matter.
- **Custom types (`internal/utils/customtypes` & `jsontypes`):**
  - `jsontypes.NormalizedType{}` for raw JSON string attributes.
  - `customtypes.DurationType{}` for Elastic duration strings.
  - `customtypes.NewJSONWithDefaultsType(...)` (or `customtypes.NewJSONWithContextualDefaultsType(...)`) when the API populates default keys inside a JSON blob.
- **Structured schemas over raw strings:** Model known API payloads with `SingleNestedAttribute`, `ListNestedAttribute`, or `MapAttribute` instead of opaque JSON or delimiter-encoded strings.
- **Secrets & `WriteOnly` attributes:**
  - Mark passwords, tokens, API keys, and private keys with `Sensitive: true`.
  - Any `WriteOnly: true` + `Sensitive: true` attribute MUST use `internal/utils/writeonlyhash` (`writeonlyhash.New(resourceTypeName)`, `PrivateStateKey`, `IsUpToDate`, `ComputeForPrivateState`, `AddPrivateStateUnavailableError`) to store per-resource-salted bcrypt hashes in resource private state and detect config edits at plan time without storing plaintext.
- **Plan stability:** Add `UseStateForUnknown()` on computed attributes (including `id` via `entitycore.IDAttribute()`) so unrelated updates do not show `(known after apply)`.
- **Validation placement:** Prefer declarative schema validators (`stringvalidator`, `int64validator`, `listvalidator`, etc.) before `ValidateConfig`, and defer to CRUD callbacks only when live Elastic Stack state or version is needed.
  - Use `stringvalidator.UTF8LengthBetween` / `stringvalidator.UTF8LengthAtMost` (not byte-length `LengthBetween`/`LengthAtMost`) for APIs with Unicode character limits.
- **Schema versions:** Do not bump `Schema.Version` for additive optional attributes; bump only when an incompatible state shape requires `UpgradeState`.
- **Plan-time immutability:**
  - Force `RequiresReplace` via attribute plan modifiers or `ModifyPlan` for API-immutable fields and version-gated immutable transitions—never warn or fail late during Apply.
  - Avoid over-broad `RequiresReplace` on fields the API can update in place or on credential rotation.

## Stack Compatibility, Diagnostics & Write Safety

- **Serverless-safe version gates:** Use `client.EnforceMinVersion(ctx, minVer)` (or implement `entitycore.WithVersionRequirements` so the envelope runs `entitycore.EnforceVersionRequirements`). `EnforceMinVersion` short-circuits safely on Elastic Serverless. Enforce identical version gates on both Create and Update.
- **Never drop diagnostics:** Append returned diagnostics unconditionally *before* checking `HasError()` so warnings are preserved:
  ```go
  res, callDiags := callAPI(ctx, client)
  diags.Append(callDiags...)
  if diags.HasError() {
      return zero, diags
  }
  ```
- **Client-generated IDs & rollback safety (`PUT`-based create):**
  - Check existence via `GET` before `PUT` and return `diagutil.AlreadyExistsDiagnostic(resourceType, objectKind, name, importID)` if present.
  - When Create generated the ID and either `PUT` committed (`201`) / failed ambiguously (transport/timeout error) or post-write `read()` failed, clean up the orphan with an idempotent `DELETE` on a detached context with a fresh timeout:
    ```go
    cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), rollbackTimeout)
    defer cancel()
    if delDiags := deleteFn(cleanupCtx, client, id); delDiags.HasError() {
        diags.AddError("Failed to roll back partially created resource", "...")
        diags.Append(delDiags...)
    }
    ```
  - Never roll back on definitive HTTP 4xx errors (nothing was created), and always surface `DELETE` diagnostics so unmanaged orphans are visible.
- **Confirm 400 "already exists" via `GET`:** Do not rely on brittle error-message string matching when a Create returns HTTP 400. Perform a `GET` lookup to confirm existence, preserve any `GET` 5xx/transport error instead of masking it, and return `diagutil.AlreadyExistsDiagnostic` only when existence is confirmed.
- **JSON & numeric fidelity:**
  - Preserve arbitrary JSON numbers with `json.RawMessage` or `json.Decoder.UseNumber()`; never round-trip arbitrary JSON through `map[string]any` / `float64` where large integers lose precision.
  - Reject `NaN` and `±Inf` (`math.IsNaN` / `math.IsInf`) wherever `strconv.ParseFloat` is used in normalizers or canonicalizers.
- **Kibana API clients & HTTP diagnostics:** Use `generated/kbapi` (via `internal/clients/kibanaoapi`) for Kibana/Fleet APIs and `internal/diagutil` helpers (`ReportKibanaBoomHTTPError`, `UnwrapJSON200`, `UnwrapJSONStatus`, `HandleStatusResponse`, `CheckHTTPErrorOrNotFound`).
- **Exhaustiveness tests for field allowlists:** Guard any hand-maintained struct-field allowlist/denylist (diffing, hashing, sanitization, mapping) with a reflection-based exhaustiveness unit test so adding a field fails tests immediately instead of silently drifting.

## Repo Helpers Quick Reference

| Package | Verified helpers to prefer |
|---|---|
| `internal/entitycore` | `NewElasticsearchResource`, `NewKibanaResource`, `NewElasticsearchDataSource`, `NewKibanaDataSource`, `IDAttribute`, `UpdateNotSupportedWriteCallback`, `CompositeIDForWrite`, `KibanaResourceID`, `EnforceVersionRequirements`, `SimpleKibanaRead`, `SimpleKibanaCreate`, `SimpleKibanaUpdate`, `SimpleKibanaDelete`, `CompositeIDImporter`, `KibanaSpaceImporter`, `SpaceImporter` |
| `internal/utils/typeutils` | `IsKnown`, `StringishValue`, `StringishPointerValue`, `NonEmptyStringishValue`, `SetFromAPIStringsPreserveKnownEmpty`, `ListTypeAs`, `SetTypeAs`, `MapTypeAs`, `ObjectTypeAs`, `PreserveRedactedSecret`, `MarshalToNormalized` |
| `internal/utils/customtypes` | `DurationType`, `NewJSONWithDefaultsType`, `NewJSONWithContextualDefaultsType` |
| `internal/utils/writeonlyhash` | `New`, `PrivateStateKey`, `IsUpToDate`, `ComputeForPrivateState`, `AddPrivateStateUnavailableError` |
| `internal/diagutil` | `AlreadyExistsDiagnostic`, `CheckHTTPErrorFromFW`, `CheckHTTPErrorOrNotFound`, `ReportKibanaBoomHTTPError`, `ReportUnknownHTTPError`, `HandleStatusResponse`, `UnwrapJSON200`, `UnwrapJSONStatus`, `ErrDiag` |
| `generated/kbapi` | Generated Kibana/Fleet OpenAPI client & models (accessed via `internal/clients/kibanaoapi`) |

## Review Checklist

1. Does the entity use `entitycore` envelopes, `IDAttribute()`, `WriteRequest.Prior == nil`, and a real `GetResourceID()`?
2. Does Create/Update derive final state from `read()`, error on post-write 404, remove state on `Read` 404, and succeed on `Delete` 404?
3. Are valid zero values (`0`, `false`, `""`) preserved via `typeutils.IsKnown` rather than dropped by truthy checks?
4. Are unordered sets `SetAttribute`, secrets `Sensitive` (with `writeonlyhash` for `WriteOnly`), and immutable/version-gated transitions marked `RequiresReplace` at plan time?
5. Are version gates using `EnforceMinVersion` consistently across Create/Update, and are diagnostics appended before `HasError()`?
6. Are generated-ID rollbacks, JSON number preservation, `NaN`/`Inf` guards, and field-allowlist reflection tests in place where applicable?
