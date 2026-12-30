## Context

Issue #1788 asks for the Elasticsearch ingest pipeline API's `version` field to be exposed on
`elasticstack_elasticsearch_ingest_pipeline`. The research comment on the issue evaluated two
approaches and recommended Approach A (plain optional `Int64Attribute`, no `if_version` wiring).
Maintainers confirmed Approach A on the issue and ruled `if_version` (Approach B) out of scope. The
decisions below follow from that.

## Goals / Non-Goals

- **Goal**: expose `version` as a plain Optional `Int64Attribute`, readable and writable, with correct
  zero-value and unset-clears-stored-value behavior, following the two closest in-repo precedents
  (`index_template.version`, `componenttemplate.version`, and this resource's own `metadata` optional
  field).
- **Goal**: verify, with an acceptance test, the ES-docs claim that omitting `version` from a PUT
  clears a previously-stored value — this is stated in the docs but was unverified against a live
  cluster as of the research comment.
- **Non-Goal**: `if_version`-based optimistic-concurrency support (Approach B). Not implemented, not
  designed here.
- **Non-Goal**: an Elasticsearch minimum-version gate. See "ES version gate" below.

## Decisions

### Schema shape: Optional-only `Int64Attribute`, no Computed, no plan modifier

Matches `index_template.version` (`internal/elasticsearch/index/template/schema.go:97-100`) and
`componenttemplate.version` (`internal/elasticsearch/index/componenttemplate/schema.go:78-81`): both
are `Optional: true` with no `Computed`, no default, and no plan modifier. `version` does not force
replacement — it is a mutable field, updated in place via the same full-document PUT the resource
already issues for every other optional attribute.

### Zero-value handling: check "known", not "non-zero"

`buildPipelineBody` must check whether `data.Version` is known
(`typeutils.IsKnown(data.Version)`, the same helper already used for `data.Description` at
`pipeline_pf.go:218`), not whether `data.Version.ValueInt64() != 0`. A `!= 0` check would silently drop
`version = 0` from the request body, making it indistinguishable from "unset" and breaking the
round-trip for that specific value. The read path already does this correctly by construction:
`types.Int64PointerValue(pipeline.Version)` on a non-nil `*int64` pointing at `0` produces a known
`Int64Value(0)`, not null — the risk is entirely on the write side.

### Unset behavior: omitting `version` from a PUT clears the stored value

The ES docs state that a PUT that omits `version` clears a previously-stored version. This resource's
`writeIngestPipeline` already performs a full-document PUT for every update (not a partial merge), so
once `buildPipelineBody` is fixed to the "known" check above, omitting `version` from Terraform config
naturally omits it from the request body, and (per the documented behavior) Elasticsearch should clear
it. This is the same "config is authoritative" behavior the resource already has for `description` and
`metadata`.

This has **not** been verified empirically against a live cluster. The acceptance-test suite must
include a real-apply test (not `PlanOnly`), added as a `version` step in
`TestAccResourceIngestPipeline_unsetOptionals`, that: applies with `version` set,
then applies a config with `version` omitted, then asserts **strict absence** of `version` in Terraform
state (`TestCheckNoResourceAttr`, not the lenient `testCheckAttrZeroOrAbsent` helper used by
`index_template`'s own partial coverage) **and** in the raw GET response body (the key must be absent, not merely nil after decoding into
`*int64`, which would also accept an explicit `"version": null`), followed by
an empty-plan (`PlanOnly: true, ExpectNonEmptyPlan: false`) step to confirm no further drift. If this
assertion fails against the live test cluster, that is a finding for the implementer to raise, not a
license to weaken the test to the lenient helper.

### Out-of-band drift detection

Add a drift-detection test modeled directly on `TestAccResourceSecurityRoleDetectsOutOfBandDrift`
(`internal/elasticsearch/security/role/acc_test.go:327-381`): a `PreConfig` hook issues a
`PutIngestPipeline` call (bypassing Terraform) that changes only `version`. Because PUT replaces the
whole pipeline, the hook must resend the same processors, description, and other fields as the applied
config with only `version` differing; otherwise the test would also detect drift in those fields. The the following step uses
`PlanOnly: true, ExpectNonEmptyPlan: true` plus a `TestCheckResourceAttr` on the drifted value to
confirm the next refresh detects it.

### Import coverage

Extend the existing import step in `TestAccResourceIngestPipeline` (`pipeline_test.go:76-84`) —
rather than adding a new test function — to cover a pipeline created with `version` set, with
`ImportStateVerify: true`. That step reuses the `update` config directory, so `version` must be added
to the `update` config for the import to exercise the attribute.

### ES version gate: none provisionally

The minimum Elasticsearch version supporting the `version` field specifically is unverified from
available docs (the only "since" annotation found applies to the PUT/GET pipeline endpoints overall,
predating this provider's supported versions). Both sibling attributes
(`index_template.version`, `componenttemplate.version`) ship with no `entitycore.VersionRequirement`
gate. Add no gate provisionally; the implementer must run the acceptance
tests against the acceptance-test suite's lowest supported ES version and add a gate only if that run
fails.

## Risks / Trade-offs

- **Unverified unset behavior**: if the live-cluster test in "Unset behavior" above fails (e.g. ES
  returns `version: 0` instead of omitting the key, or does not clear the field at all), the design
  above needs revisiting — this is called out explicitly as a test outcome to watch, not assumed to
  pass.
- **Scope boundary with `if_version`**: `version` on ingest pipelines is documented as not
  validated/used by Elasticsearch itself (as with index templates). Users who want actual conflict
  detection on concurrent external edits will not get it from this change; that is intentional and
  could be tracked as a separate future feature.

## Open questions

- Does a PUT that omits `version` clear a previously-stored version on a live cluster, as the ES docs
  state? To be answered by the unset acceptance test (see "Unset behavior").
- What is the minimum Elasticsearch version for the `version` field? Unverified; to be answered by
  running the acceptance tests on the lowest supported version (see "ES version gate").
