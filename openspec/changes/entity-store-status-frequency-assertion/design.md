## Context

`TestAccDataSourceKibanaSecurityEntityStoreStatus_basic`
(`internal/kibana/security_entity_store/acc_test.go:313-369`) installs an entity store with all four
engine types (`host`, `user`, `service`, `generic`) and no `log_extraction` override
(`testdata/TestAccDataSourceKibanaSecurityEntityStoreStatus_basic/default/main.tf:11-13`), then reads
the `elasticstack_kibana_security_entity_store_status` data source. The data source's `engines`
attribute is a `ListNestedAttribute` populated directly from Kibana's
`GET /api/security/entity_store/status` response, and the response's engine order is not guaranteed
— the test's own comment at `acc_test.go:305-309` already documents this. The first step's `Check`
nonetheless asserts `engines.0.frequency == "1m"` at a fixed index (`acc_test.go:338`).

On Elastic Stack 9.6.0, `service`'s server-side default frequency changed from `1m` to `10m`, and
`generic` defaults to `30m`. Whenever `service` or `generic` lands at index 0 — which happens on an
unpredictable fraction of runs, since order is arbitrary — the fixed-index assertion fails with
whichever value that engine actually reports (`"30m"` and `"10m"` have both been observed in CI,
confirming the failure is order-dependent rather than a single bad value). This is a test-assertion
bug: the provider's data source correctly passes through whatever Kibana reports; the test's
expectation is wrong for 3 of 4 possible values at index 0 on 9.6.0.

The issue author verified exact per-type defaults across the stack's currently-supported minor
versions by running the unmodified install config against live stacks:

| Stack version | `host` | `user` | `service` | `generic` |
|---|---|---|---|---|
| 9.4.2 | `1m` | `1m` | `1m` | `1m` |
| 9.5.5 | `1m` | `1m` | `1m` | `1m` |
| 9.6.0 | `1m` | `1m` | `10m` | `30m` |

This is a test-only fix: no change to `elasticstack_kibana_security_entity_store_status`'s schema,
read logic, or version-support contract, and no change to the entity store resource. Only
`internal/kibana/security_entity_store/acc_test.go` changes.

## Human direction (final say on this change's scope)

The issue's human direction instructs implementing "approach A" from the research comment
(assert by type, not index) with three explicit, intentional deviations from that comment's own
write-up of approach A, each called out below under Decisions. Per the workflow contract, this
human direction is the final say on these design decisions and overrides the research comment's
recommendation where they differ; no contradiction with the issue body or human comments exists —
the human direction narrows an already-agreed approach rather than reversing it.

## Goals / Non-Goals

**Goals:**
- Make `TestAccDataSourceKibanaSecurityEntityStoreStatus_basic`'s `frequency` assertions
  order-independent, so the test's correctness does not depend on the arbitrary position Kibana
  happens to return each engine type at.
- Assert the real, version-dependent server defaults for all four engine types, preserving the
  test's original purpose (verifying Kibana's actual defaults) rather than replacing that coverage
  with an explicit-override round-trip.
- Keep the fix mechanical and minimal: four declarative `TestCheckTypeSetElemNestedAttrs` calls plus
  one small version-lookup helper, no new custom `TestCheckFunc` closure and no new unit tests.

**Non-Goals:**
- Any change to provider source, the data source's schema, or `generated/kbapi` (explicitly out of
  scope per human direction and consistent with the research comment's own framing).
- A custom `TestCheckFunc` closure that performs its own type-keyed lookup inside the check
  (explicitly out of scope per human direction; see Decision 1).
- Unit tests for the version/expected-value lookup logic (explicitly out of scope per human
  direction; see Decision 3).
- An "assert non-empty" fallback for `generic` on 9.4.x/9.5.x (explicitly out of scope per human
  direction; see Decision 2) — the verified default there is `"1m"`, so the test asserts that value
  directly.
- Changing the install fixture, the `delay`/`lookback_period`/`field_history_length` assertions, the
  `include_components` step, or `TestAccDataSourceKibanaSecurityEntityStoreStatus_notInstalled`.

## Decisions

### 1. Four `TestCheckTypeSetElemNestedAttrs` calls, not a custom `TestCheckFunc` closure

The research comment's write-up of approach A proposed a single custom `resource.TestCheckFunc`
closure that fetches the server version, computes expected `service`/`generic` values, and walks the
state to find the matching engine. Human direction instead calls for four separate, declarative
`resource.TestCheckTypeSetElemNestedAttrs(statusDS, "engines.*", map[string]string{"type": "<t>", "frequency": "<f>"})`
checks — one per entity type — composed into the step's existing `resource.ComposeTestCheckFunc`
list alongside the other assertions.

`TestCheckTypeSetElemNestedAttrs` already performs the type-keyed, order-independent element lookup
internally (it is proven against a `ListNestedAttribute` elsewhere in the repo, see Decision 4), so a
hand-rolled closure that re-implements the same lookup adds complexity without adding capability.
The only genuinely new logic this change needs is choosing the expected `service`/`generic` values,
which Decision 3 isolates into a small helper — keeping that helper separate from the lookup means
the lookup stays entirely declarative.

Why this matters for review: the diff is four roughly-equivalent lines per type instead of a new
multi-branch closure, which is easier to verify against the table of verified defaults above.

### 2. `generic`'s 9.4.x/9.5.x expected value is `"1m"`, not an "assert non-empty" fallback

The research comment flagged the pre-9.6 `generic` default as unverified from documentation alone
and recommended a conservative "assert non-empty" fallback for 9.4.x/9.5.x pending live
confirmation. The issue author has since run the unmodified install config against live 9.4.2 and
9.5.5 stacks and observed `generic` reporting `"1m"` on both (see the verified-defaults table in
Context). Human direction instructs asserting that exact value rather than keeping a weaker
fallback now that it is confirmed, so all four types get an exact expected value on every supported
minor.

### 3. A small helper around `clients.AcceptanceServerInfo`, not version lookup inside the check closure

Per Decision 1, there is no custom check closure, so the version lookup cannot live inside one. The
test instead calls `clients.AcceptanceServerInfo(ctx, client)` directly before building the step's
`Check` list — following the pattern already used by
`skipUnlessMonitoringRuntimeExperimentalSupported` in `internal/fleet/agentpolicyds/acc_test.go:69-83`,
which obtains a client via `clients.NewAcceptanceTestingElasticsearchScopedClient()`, calls
`AcceptanceServerInfo`, and handles `diags.HasError()` by returning an error (that helper is itself
a `SkipFunc`; here the equivalent is a test-setup helper called before `resource.Test`, since this
test doesn't skip — it picks between expected values).

Because the helper contacts Elasticsearch eagerly, outside `resource.Test`, it must not run in
non-acceptance mode: `skipIfUnsupported(t)` returns without skipping when `TF_ACC` is unset, and
neither client helper checks it. The test therefore calls `acctest.SkipIfNotAcceptanceTest(t)` as
its first statement, before `skipIfUnsupported(t)`, the helper, and the `t.Cleanup` registration, so
unit-test runs without a live stack skip cleanly.

The exact three-value signature is `(*version.Version, bool, fwdiag.Diagnostics)`
(`internal/clients/acceptance_testing_version.go:31`). The helper:

1. Obtains a client via `clients.NewAcceptanceTestingElasticsearchScopedClient()`.
2. Calls `clients.AcceptanceServerInfo(ctx, client)`; on `diags.HasError()`, fails the test
   (`t.Fatalf`) rather than silently picking a default — a version-lookup failure means the test
   cannot determine what to assert, so it must not proceed with a guess.
3. Compares `serverVersion.Core()` (which strips any pre-release/build suffix, so `9.6.0-SNAPSHOT`
   and `9.6.0+build` both compare equal to `9.6.0`) against `version.Must(version.NewVersion("9.6.0"))`
   using `GreaterThanOrEqual`, OR'd with the `isServerless` flag.
4. Returns the two expected frequency strings (`service`, `generic`): `("10m", "30m")` when the
   version check or `isServerless` is true, else `("1m", "1m")`.

This keeps the version/flavor decision in one small, named function with a single return path per
branch, callable once before the `Check` list is built, rather than threaded through a closure that
also does state-walking.

### 4. Precedent for `TestCheckTypeSetElemNestedAttrs` against a `ListNestedAttribute`

`engines` is a `schema.ListNestedAttribute` (`data_source_schema.go`), not a Set, but
`TestCheckTypeSetElemNestedAttrs` is already proven against exactly this situation in-repo:
`agentbuilderagent`'s `tools` attribute is also a `dsschema.ListNestedAttribute`
(`data_source_schema.go:82`), and `testCheckToolAttrPair` (`internal/kibana/agentbuilderagent/acc_test.go:61-76`)
uses `TestCheckTypeSetElemNestedAttrs(dataSourceName, "tools.*", map[string]string{"tool_id": toolID, attrName: want})`
to key into a list element by an identifying attribute regardless of its position. This change
applies the identical pattern, keyed on `type` instead of `tool_id`.

## Risks / Trade-offs

- **Future per-type default changes still require a code update.** If Kibana changes `host` or
  `user`'s default away from `1m`, or changes `service`/`generic`'s thresholds again, this test will
  need another update — the same exposure the original fixed-index assertion had, just scoped
  correctly now. Accepted: pinning exact expected values is the point of this test (verifying real
  server defaults), not something a looser assertion should hide.
- **No unit-test coverage for the version/expected-value helper.** Per human direction (Decision 1
  and the proposal's Out of Scope), this is accepted: the helper is a few lines with one boolean
  branch, and its correctness is exercised directly by the acceptance test runs across 9.4.2, 9.5.5,
  and 9.6.0 called for in the Verification section of `tasks.md`.

## Open questions

Copied verbatim from the issue's implementation-research comment:

- Was issue #4903 (referenced in the bug report as "a different 9.6.0 entity store failure") fixed
  via a similar version-gating pattern in this test file, or elsewhere in the provider? No in-repo
  reference to #4903 was found by the repository researcher — this history could not be verified
  from the codebase alone.
- Is there a documented/changelog confirmation from Elastic that the `service` type's 9.6.0 default
  change (`1m` → `10m`) is intentional and permanent, versus a transient defect that might revert in
  a later patch release? Not found in release notes during this research round.
- Was the `generic` type's `30m` default already in effect on 9.4–9.5 (making the pre-9.6 test
  already order-flaky), or is `30m` itself a value only confirmed for the current (9.6+) spec
  snapshot and API docs? Neither the pinned `oas.yaml` nor the Entity Store guide page states a
  version-qualified `generic` default, so this was unverified at research time — the issue author's
  human direction has since resolved this specific question empirically (see Decision 2: confirmed
  `"1m"` on live 9.4.2 and 9.5.5 stacks), but the other two open questions above remain unresolved
  and non-blocking for this change.
