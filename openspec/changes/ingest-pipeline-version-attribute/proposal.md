## Why

`elasticstack_elasticsearch_ingest_pipeline` (`internal/elasticsearch/ingest/pipeline_pf.go`) wraps the
Elasticsearch ingest pipeline PUT/GET API but does not expose the API's optional top-level `version`
field (type `number`; per the ES docs, "intended for external systems only" and not validated or used
by Elasticsearch itself). Without it, Terraform cannot manage or enforce a pipeline's external version
marker, forcing that bookkeeping outside Terraform and risking drift (issue #1788).

## What Changes

- Add an Optional (not Computed) `version` `Int64Attribute` to the resource schema, mirroring the
  existing `version` attribute on `elasticstack_elasticsearch_index_template` and
  `elasticstack_elasticsearch_componenttemplate`, and the `metadata` optional-field pattern already on
  this same resource.
- Add `Version *int64 \`json:"version,omitempty"\`` to `internal/models/ingest.go`'s `IngestPipeline`.
- In `buildPipelineBody` (`pipeline_pf.go:214-248`), send `body["version"]` whenever the attribute is
  known (not null and not unknown) — explicitly including the zero value `0` — mirroring the existing
  `typeutils.IsKnown(data.Description)` check rather than a `!= 0` truthiness check, so `version = 0`
  round-trips and omitting `version` from config clears a previously-stored value on the next apply.
- In `readIngestPipeline` (`pipeline_pf.go:128-180`), set `data.Version =
  types.Int64PointerValue(pipeline.Version)`, mirroring the existing `Description` read.
- No client-level changes: `internal/clients/elasticsearch/ingest.go`'s PUT sends a raw `map[string]any`
  body and GET decodes into `models.IngestPipeline`, so both paths already pass through an added field
  once it exists in the body map / model struct.
- Out of scope: `if_version`-based optimistic-concurrency support on update. This
  proposal adds only the plain field.

## Capabilities

### Modified Capabilities

- `ingest-pipeline-resource`: adds requirements for the `version` attribute's schema shape, write
  behavior (including the zero-value and unset cases), read behavior, out-of-band drift detection, and
  import of a pipeline created with `version` set. Acceptance-test coverage for these is planned in
  `tasks.md`.

## Impact

- **Changed code** (implementation, not part of this proposal — this change is spec-only):
  `internal/elasticsearch/ingest/pipeline_pf.go` (schema, `buildPipelineBody`, `readIngestPipeline`),
  `internal/models/ingest.go` (`IngestPipeline.Version`).
- **New tests** (implementation, not part of this proposal): extend
  `internal/elasticsearch/ingest/pipeline_test.go` with a `version` zero-value and round-trip case, a
  strict unset test (extending `TestAccResourceIngestPipeline_unsetOptionals`: apply with `version`,
  apply without, assert absence in state and that the raw GET response has no `version` key, then an empty plan), an
  out-of-band drift-detection test modeled on
  `TestAccResourceSecurityRoleDetectsOutOfBandDrift`
  (`internal/elasticsearch/security/role/acc_test.go:327-381`), and an extension of the existing import
  step to cover a pipeline created with `version` set.
- **Docs**: `docs/resources/elasticsearch_ingest_pipeline.md` is generated from the schema
  (`make docs-generate` / the repo's documentation workflow) and will pick up the new attribute once the
  schema change lands; not edited directly in this proposal.
- **Example**: `examples/resources/elasticstack_elasticsearch_ingest_pipeline/resource.tf` should gain a
  `version` usage example as part of implementation; not edited in this proposal.
- **Out of scope**: `if_version` query-parameter / optimistic-concurrency support (a materially
  different feature, tracked separately if ever wanted); any change to `deprecated` or
  `field_access_pattern` (other undocumented-in-provider pipeline fields, unrelated to this issue); any
  Elasticsearch minimum-version gate (see `design.md` for the provisional no-gate decision).
- **Backward compatibility**: the schema change is additive — a new Optional attribute with no default
  and no plan modifier — and needs no state upgrader. One upgrade case needs care: a pipeline whose
  `version` was already set outside Terraform (e.g. by an external system) will have that value read
  into state on the next refresh. If the config omits `version`, the next plan proposes clearing it, and
  applying does so. Users who want to keep an existing remote `version` must add it to their config
  before upgrading. This is documented in the attribute's description and the generated docs
  (`tasks.md` 1.3, 6.1). Pipelines with no stored `version` see no change (state stays null).
