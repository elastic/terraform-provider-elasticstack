## 1. Fixture: isolate the `"default"` subtest in its own Kibana space

- [x] 1.1 Add an `elasticstack_kibana_space` resource named `test` to
      `internal/kibana/prebuilt_rules/testdata/TestAccResourcePrebuiltRules/default/create/main.tf`,
      with `space_id` set from the existing `space_id` variable and a `name` attribute.
- [x] 1.2 Change the `elasticstack_kibana_install_prebuilt_rules.test` resource in that fixture to use
      `space_id = elasticstack_kibana_space.test.space_id` (attribute reference) instead of
      `var.space_id`, matching the convention used by `security_detection_rule`'s
      `..._QueryMinimalWithSpace` fixture.
- [x] 1.3 In `TestAccResourcePrebuiltRules`'s test table (`acc_test.go`), change the `"default"` entry's
      `spaceID` to a randomly-generated value (mirroring `"in_space"`'s
      `"security_rules" + sdkacctest.RandStringFromCharSet(4, sdkacctest.CharSetAlphaNum)` pattern),
      keeping the table entry's `name` as `"default"` and adding a code comment that the entry no longer
      targets the Kibana `default` space.
- [x] 1.4 Apply the same attribute-reference wiring to the `"in_space"` fixture, and remove
      `prebuiltRulesInSpaceConstraints` (and its unit test) and every use of it, so the tests run on
      9.4.x/9.5.x.

## 2. Deterministic rule selection in `deleteSingleDetectionRule`

- [x] 2.1 Change the `FindRulesWithResponse` call in `deleteSingleDetectionRule`
      (`internal/kibana/prebuilt_rules/acc_test.go`) to pass a large `PerPage` (e.g. `500`) instead of
      `&kbapi.FindRulesParams{}`.
- [x] 2.2 Iterate `resp.JSON200.Data`, unmarshal each entry the same way the existing code unmarshals
      the previously-hardcoded `Data[0]` (marshal the union-typed response to JSON, unmarshal into a
      `map[string]any`), and select the first entry whose `immutable` field is `true` or whose `rule_source.type` is `external`
      (`immutable` is deprecated in the generated client).
- [x] 2.3 Replace the direct `Data[0]` index with `require.NotEmpty` (or an equivalent assertion with a
      descriptive failure message) when no rule matching either eligibility condition (`immutable == true` or
      `rule_source.type == "external"`) is found, so the test fails clearly
      instead of panicking with an index-out-of-range.
- [x] 2.4 Delete the selected rule via the existing `DeleteRuleWithResponse` call, unchanged.

## 3. Strengthen `_status` delta assertions around the delete step

- [x] 3.1 Inside the step 2 `PreConfig` in `testAccResourcePrebuiltRules` (step 2 is `PlanOnly`, so
      `Check` functions do not run), before calling `deleteSingleDetectionRule`, capture the current `_status` counters
      (`rules_installed`, `rules_not_installed`, `rules_not_updated`, `timelines_not_installed`,
      `timelines_not_updated`) for the subtest's space, via `kibanaoapi.GetPrebuiltRulesStatus` using the
      client from `clients.NewAcceptanceTestingKibanaScopedClient()`.
- [x] 3.2 Still in the `PreConfig`, after `deleteSingleDetectionRule` runs, read `_status` again and assert: `rules_not_installed`
      increased by exactly 1, `rules_installed` decreased by exactly 1, and `rules_not_updated`,
      `timelines_not_installed`, and `timelines_not_updated` are unchanged from their pre-delete
      values.
- [x] 3.3 Keep step 2's existing `PlanOnly: true, ExpectNonEmptyPlan: true` check as a secondary signal
      (the plan should still be non-empty once the counters are confirmed correct), and keep step 3's
      existing post-reinstall assertions that counters return to their original pre-delete values.

## 4. Verification

- [x] 4.1 Run `go vet ./internal/kibana/prebuilt_rules/...` and `make build`.
- [x] 4.2 Run `OPENSPEC_TELEMETRY=0 ./node_modules/.bin/openspec validate prebuilt-rules-test-isolation --type change`
      and resolve any reported issues.
- [x] 4.3 (verified on 8.16.6 with `elastic_defend_integration_policy` running concurrently, and on
      9.5.5 and 9.6.0; 8.14.3 and 8.15.5 left to CI) At implementation time (not in this proposal), run the updated `TestAccResourcePrebuiltRules`
      suite against a live Elastic Stack, including a run where `elastic_defend_integration_policy`'s
      suite executes concurrently in the same shard on 8.14.3, 8.15.5, and 8.16.6, to confirm the
      originally reported collision no longer reproduces.
