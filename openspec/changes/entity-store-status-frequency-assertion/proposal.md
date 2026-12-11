## Why

`TestAccDataSourceKibanaSecurityEntityStoreStatus_basic` (`internal/kibana/security_entity_store/acc_test.go:319-347`)
fails on Elastic Stack 9.6.0, including on re-runs with different observed values:

```
Check 9/17 error: data.elasticstack_kibana_security_entity_store_status.test:
Attribute 'engines.0.frequency' expected "1m", got "30m"
```

(a re-run of the same test, same stack version, observed `"10m"` instead).

**Root cause:** the test's install step (`testdata/.../default/main.tf`) installs all four entity
Store engine types (`host`, `user`, `service`, `generic`) with no `log_extraction` override, and
Kibana returns the `engines` list in an arbitrary order on every read — the test's own code comment
at `acc_test.go:305-309` already documents this ("engine order is arbitrary"). The assertion at
`acc_test.go:338` nonetheless hardcodes `engines.0.frequency == "1m"`, which only happens to pass
when index 0 resolves to `host` or `user`. On 9.6.0, `service`'s server-side default frequency
changed from `1m` to `10m`, and `generic` defaults to `30m`; whenever one of those two types lands
at index 0, the fixed-index assertion fails with whichever value that type reports. This is a test
assertion bug, not a provider defect — the provider passes the server's `frequency` value through
unmodified, regardless of which value the test expects.

This has been reproduced and the proposed fix verified by the issue author: 5/5 passing runs on
9.6.0, plus one passing run each on 9.4.2 and 9.5.5.

## What Changes

- In `internal/kibana/security_entity_store/acc_test.go`, replace the single
  `engines.0.frequency == "1m"` assertion in `TestAccDataSourceKibanaSecurityEntityStoreStatus_basic`'s
  first step with four order-independent assertions, one per entity type, using
  `resource.TestCheckTypeSetElemNestedAttrs(statusDS, "engines.*", map[string]string{"type": "<t>", "frequency": "<f>"})`.
  This pattern already works against `ListNestedAttribute`-backed collections elsewhere in the repo
  (`internal/kibana/agentbuilderagent/acc_test.go`'s `testCheckToolAttrPair`) and keys into the
  correct engine by its `type` attribute regardless of the index Kibana happens to return it at.
- `host` and `user`'s expected frequency is always `"1m"` on every supported stack version.
- `service` and `generic`'s expected frequency depends on the connected stack version: `"1m"` below
  Elastic Stack 9.6, and `"10m"` (`service`) / `"30m"` (`generic`) from 9.6 onward and on Serverless.
  A small test helper calls `clients.AcceptanceServerInfo` to get the connected server's version and
  `isServerless` flag, compares the version (with any pre-release suffix stripped via `Core()`)
  against `9.6.0`, and returns the two expected values for the test to assert with.
- No other assertion in the test changes: `delay` (`"1m"`), `lookback_period` (`"3h"`), and
  `field_history_length` (`"10"`) are identical across all four types on 9.4.2, 9.5.5, and 9.6.0 and
  are left as fixed-index assertions. The `include_components` step, the `with_components` step, and
  `TestAccDataSourceKibanaSecurityEntityStoreStatus_notInstalled` are unaffected. The fixture's
  install config keeps no `log_extraction` override, so the test continues to check real server
  defaults rather than an explicit override round-trip.

Not breaking: this is an acceptance-test-only change. No Terraform schema, resource/data-source
behavior, or version-support contract of `elasticstack_kibana_security_entity_store_status` or
`elasticstack_kibana_security_entity_store` changes.

## Out of Scope

- Any change to provider source (`internal/kibana/security_entity_store/*.go` other than
  `acc_test.go`) or to `generated/kbapi`.
- A custom `resource.TestCheckFunc` closure that performs its own engine lookup. The four
  `TestCheckTypeSetElemNestedAttrs` calls are sufficient and keep the diff mechanical.
- Unit tests for the version/expected-value lookup. `TestCheckTypeSetElemNestedAttrs` already
  handles ordering, and the lookup itself is a handful of lines gated by one version comparison.
- An "assert non-empty" fallback for `generic` on 9.4.x/9.5.x. The verified default there is `"1m"`,
  so the test asserts that exact value instead of a weaker non-empty check.
- Changing the fixture's install config to add a `log_extraction` override, or changing the
  `include_components` step or the `notInstalled` test.

## Capabilities

### New Capabilities

_None — this adds an acceptance-test-assertion requirement to the existing
`acceptance-test-isolation` test-practices capability._

### Modified Capabilities

- `acceptance-test-isolation`: adds REQ-ACC-005, requiring
  `TestAccDataSourceKibanaSecurityEntityStoreStatus_basic` to assert each entity-store engine's
  `frequency` by `type` rather than by a fixed list index, with version/flavor-dependent expected
  values for `service` and `generic`.

## Impact

- `internal/kibana/security_entity_store/acc_test.go`: the first step's `Check` in
  `TestAccDataSourceKibanaSecurityEntityStoreStatus_basic` gains four type-keyed frequency
  assertions in place of the single fixed-index one, plus a small unexported helper that resolves
  the expected `service`/`generic` frequencies from `clients.AcceptanceServerInfo`.
- No changes to `internal/kibana/security_entity_store/testdata/`, to any other test in the package,
  or to any non-test file.
