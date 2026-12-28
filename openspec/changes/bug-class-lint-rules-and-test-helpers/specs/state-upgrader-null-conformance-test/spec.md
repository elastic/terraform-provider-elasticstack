## ADDED Requirements

### Requirement: Every registered state upgrader is covered without a hand-maintained resource list

A conformance test SHALL discover every resource registered with the provider that implements
`resource.ResourceWithUpgradeState`, and for each `resource.StateUpgrader` entry that resource
registers, verify the upgrader's behavior against a synthesized prior-state payload. The test SHALL
derive its resource list from the provider's own registration surface (for example,
`Provider.Resources(ctx)`), not from a list maintained separately inside the test.

#### Scenario: A newly added resource with a state upgrader is automatically covered

- **GIVEN** a new resource is added to the provider's registered resources with its own
  `UpgradeState` implementation
- **WHEN** the conformance test next runs, with no change to the test itself
- **THEN** the new resource's state upgrader SHALL be included in the test's coverage

### Requirement: Empty-string JSON fields upgrade to null

For every discovered state upgrader, the conformance test SHALL synthesize a prior-state JSON
payload containing an empty string (`""`) for every attribute the prior schema types as a JSON-
typed or string attribute eligible for this normalization, invoke the upgrader, and assert each
such field is `null` (not `""`) in the resulting state.

#### Scenario: A conforming upgrader passes

- **GIVEN** a state upgrader that calls `stateutil.NullifyEmptyString` for its JSON-typed fields
- **WHEN** the conformance test invokes that upgrader with a synthesized `""`-valued payload
- **THEN** the resulting state SHALL have `null` for those fields and the test SHALL pass

#### Scenario: A non-conforming upgrader fails with an identifiable cause

- **GIVEN** a state upgrader that does not normalize an empty-string JSON field (reproducing the
  bug independently fixed for templates, ILM, API keys, and alerting — #3914, #4167, #4173, #4166)
- **WHEN** the conformance test invokes that upgrader with a synthesized `""`-valued payload
- **THEN** the test SHALL fail and SHALL report which resource, schema version, and field did not
  normalize
