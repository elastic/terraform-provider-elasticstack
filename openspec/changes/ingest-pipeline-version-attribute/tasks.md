## 1. Model and schema

- [ ] 1.1 Add `Version *int64 \`json:"version,omitempty"\`` to `IngestPipeline` in
      `internal/models/ingest.go`
- [ ] 1.2 Add `Version types.Int64 \`tfsdk:"version"\`` to the `Data` struct in
      `internal/elasticsearch/ingest/pipeline_pf.go`
- [ ] 1.3 Add a `"version": schema.Int64Attribute{Optional: true, MarkdownDescription: "..."}` entry to
      `GetSchema` in `pipeline_pf.go`, with no `Computed`, default, or plan modifier (mirrors
      `index_template.version` and `componenttemplate.version`)

## 2. Write and read paths

- [ ] 2.1 In `buildPipelineBody` (`pipeline_pf.go`), set `body["version"] = data.Version.ValueInt64()`
      guarded by `typeutils.IsKnown(data.Version)` — not a `!= 0` check — so `version = 0` is sent and
      an unset/null `version` is omitted from the PUT body entirely
- [ ] 2.2 In `readIngestPipeline` (`pipeline_pf.go`), set
      `data.Version = types.Int64PointerValue(pipeline.Version)`

## 3. Acceptance tests (`internal/elasticsearch/ingest/pipeline_test.go` unless noted)

- [ ] 3.1 Add a `version` zero-value and round-trip case: create with `version = 0`, assert
      `resource.TestCheckResourceAttr(resourceName, "version", "0")`; update to a non-zero value,
      assert the new value and that it does not force replacement
- [ ] 3.2 Extend `TestAccResourceIngestPipeline_unsetOptionals` with a strict `version` unset check: apply a config with `version` set, then apply a
      config with `version` omitted (a real apply, not `PlanOnly`); assert
      `resource.TestCheckNoResourceAttr(resourceName, "version")` on the second apply's state, assert a
      direct `elasticsearch.GetIngestPipeline` call against the pipeline also omits `version`, then add
      a follow-up `PlanOnly: true, ExpectNonEmptyPlan: false` step to confirm no further drift — do
      **not** reuse the lenient `testCheckAttrZeroOrAbsent` helper (`index_template`'s `acc_test.go`)
      for either absence assertion
- [ ] 3.3 Add an out-of-band drift-detection test (new test function, modeled on
      `TestAccResourceSecurityRoleDetectsOutOfBandDrift`,
      `internal/elasticsearch/security/role/acc_test.go:327-381`): a `PreConfig` hook calls
      `elasticsearch.PutIngestPipeline` directly with the full applied pipeline body (processors,
      description, etc. — PUT replaces the whole document) and only `version` changed, followed by a
      `PlanOnly: true, ExpectNonEmptyPlan: true` step with a `TestCheckResourceAttr` on the drifted
      value
- [ ] 3.4 Extend the existing import step in `TestAccResourceIngestPipeline` (`pipeline_test.go:76-84`)
      to cover a pipeline created with `version` set (add `version` to the `update` config directory the
      import step reuses), keeping `ImportStateVerify: true`

## 4. ES version gate (conditional)

- [ ] 4.1 Run the full acceptance-test suite above against the acceptance-test suite's lowest
      supported Elasticsearch version
- [ ] 4.2 If all tests pass, add no `entitycore.VersionRequirement` gate
- [ ] 4.3 If any test fails specifically on `version` support, add a version gate scoped to the
      `version` attribute only, and record the minimum supported version in `design.md` and the
      schema's `MarkdownDescription`

## 5. Docs, example, and spec sync

- [ ] 5.1 Regenerate `docs/resources/elasticsearch_ingest_pipeline.md` via the repo's documentation
      generation workflow once the schema change lands
- [ ] 5.2 Add a `version` usage example to
      `examples/resources/elasticstack_elasticsearch_ingest_pipeline/resource.tf`
- [ ] 5.3 After implementation and review, sync this change's `specs/ingest-pipeline-resource/spec.md`
      delta into `openspec/specs/ingest-pipeline-resource/spec.md` and archive the change

## 6. Validate

- [ ] 6.1 Run `make build`
- [ ] 6.2 Run `go test ./internal/elasticsearch/ingest/...` (unit tests) and the new/updated
      `TestAcc*` tests from section 3 with `TF_ACC=1` against a running Elasticsearch, per
      `dev-docs/high-level/testing.md`
- [ ] 6.3 Run `OPENSPEC_TELEMETRY=0 ./node_modules/.bin/openspec validate
      ingest-pipeline-version-attribute --type change`
