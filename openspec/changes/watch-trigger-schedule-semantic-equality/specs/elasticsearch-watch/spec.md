## ADDED Requirements

### Requirement: Semantic equality for schedule trigger shorthand (REQ-032)

The `trigger` attribute SHALL use `customtypes.JSONWithDefaultsType[map[string]any]` with a trigger-specific canonicalization function. Semantic equality SHALL canonicalize both the prior and the new value into the form Elasticsearch stores a schedule trigger in, then compare the results as normalized JSON. Elasticsearch's Get Watch response returning the stored form of shorthand the practitioner wrote SHALL NOT be treated as a change.

Within `schedule`, canonicalization SHALL:

- turn `hourly.minute` and `daily.at` into arrays;
- turn a single `weekly`, `monthly` or `yearly` object into a one-element array, and the `on`, `in` and `at` fields of each entry into arrays;
- map week days (names, three-letter abbreviations, `1`–`7`, case-insensitive) to `SUN`…`SAT` and months (names, abbreviations, `1`–`12`, `first`, `last`) to `JAN`…`DEC`;
- map month days `first_day` to `1`, `last_day` to `32`, and whole-number strings to numbers; other strings (for example `NaN` or `1e1`) SHALL be kept as written;
- resolve every day time that parses (`"noon"`, `"midnight"`, `"h:mm"`/`"hh:mm"`, or an object with `hour` and `minute`) to an object with `hour` and `minute` as number arrays, an absent `hour` or `minute` being `0`, which is the identity Elasticsearch's `DayTimes` uses for equality;
- fill the default Elasticsearch applies when a field is absent or an empty array: `hourly.minute` `0`; midnight for `daily.at` and the `at` of each `weekly`, `monthly` and `yearly` entry; `MON` for `weekly` `on`; `1` for `monthly` and `yearly` `on`; `JAN` for `yearly` `in`; an empty `weekly`, `monthly` or `yearly` array SHALL become one entry with these defaults;
- de-duplicate and sort the values Elasticsearch keeps as sets (`hourly.minute`, and the days, months and day times of `weekly`, `monthly` and `yearly` entries); week days and months SHALL sort in calendar order. `daily.at` SHALL keep its order and duplicates, as Elasticsearch stores it as a list.

Spellings of the same time (`"noon"`, `"12:00"`, `{"hour":12}`) SHALL therefore collapse into one entry for `weekly`, `monthly` and `yearly`, where Elasticsearch stores only one of them. Day-time strings that do not parse SHALL be kept as written. Values the function cannot interpret, triggers without `schedule`, and the `cron`, `interval` and `timezone` fields SHALL be left unchanged. The function SHALL NOT mutate the tree it was given. As for REQ-031, canonicalization SHALL only be used for semantic equality; `fromAPIModel` SHALL store the Get Watch trigger as returned, and the Framework SHALL keep the prior value in state when the values are equal.

#### Scenario: Daily time as a string does not cause apply inconsistency

- **GIVEN** a watch `trigger` of `{"schedule":{"daily":{"at":"00:30"}}}`
- **WHEN** the resource is created and the Get Watch response returns `{"schedule":{"daily":{"at":["00:30"]}}}`
- **THEN** the apply SHALL succeed without a "Provider produced inconsistent result after apply" error
- **AND** a subsequent `terraform plan` SHALL show no changes
- **AND** Terraform state SHALL keep the practitioner's `trigger` JSON

#### Scenario: Single weekly object with a day name does not cause apply inconsistency

- **GIVEN** a watch `trigger` of `{"schedule":{"weekly":{"on":"friday","at":"17:00"}}}`
- **WHEN** the resource is updated and the Get Watch response returns `{"schedule":{"weekly":[{"on":["FRI"],"at":["17:00"]}]}}`
- **THEN** the apply SHALL succeed without a "Provider produced inconsistent result after apply" error
- **AND** a subsequent `terraform plan` SHALL show no changes

#### Scenario: Spellings of the same time do not cause apply inconsistency

- **GIVEN** a watch `trigger` of `{"schedule":{"weekly":{"on":"friday","at":["noon","12:00"]}}}`
- **WHEN** the resource is applied and the Get Watch response returns `{"schedule":{"weekly":[{"on":["FRI"],"at":["noon"]}]}}`
- **THEN** the apply SHALL succeed without a "Provider produced inconsistent result after apply" error
- **AND** a subsequent `terraform plan` SHALL show no changes

#### Scenario: Omitted schedule fields do not cause apply inconsistency

- **GIVEN** a watch `trigger` that omits a schedule field or sets it to an empty array, such as `{"schedule":{"weekly":{"on":"friday"}}}`, `{"schedule":{"daily":{}}}`, `{"schedule":{"daily":{"at":[]}}}` or `{"schedule":{"weekly":[]}}`
- **WHEN** the resource is applied and the Get Watch response returns the field with Elasticsearch's default, such as `{"schedule":{"weekly":[{"on":["FRI"],"at":["midnight"]}]}}`
- **THEN** the apply SHALL succeed without a "Provider produced inconsistent result after apply" error
- **AND** a subsequent `terraform plan` SHALL show no changes

#### Scenario: Real schedule changes are still detected

- **GIVEN** a watch in state with `trigger` `{"schedule":{"daily":{"at":"00:30"}}}`
- **WHEN** the practitioner changes it to `{"schedule":{"daily":{"at":"01:30"}}}`, to another week day, or to another schedule type
- **THEN** the plan SHALL show the change

#### Scenario: Reordered daily times are a change

- **GIVEN** a watch in state with `trigger` `{"schedule":{"daily":{"at":["01:00","23:00"]}}}`
- **WHEN** the practitioner changes it to `{"schedule":{"daily":{"at":["23:00","01:00"]}}}`
- **THEN** the plan SHALL show the change

## MODIFIED Requirements

### Requirement: Semantic equality for Watcher-injected JSON defaults (REQ-031)

The `input`, `transform`, `condition`, and `actions` attributes SHALL use a custom string type that performs semantic equality by populating known Elasticsearch-injected Watcher defaults on both the prior and new value before comparing them. Elasticsearch's Get Watch response injecting those defaults into JSON the practitioner omitted SHALL NOT be treated as a change.

The custom type SHALL be `customtypes.JSONWithDefaultsType[map[string]any]` with a single shared populate function for all four attributes. `metadata` SHALL remain `jsontypes.Normalized`. `trigger` SHALL use the same custom type with its own canonicalization function (REQ-032).

Default-population SHALL recurse into JSON objects **and** JSON arrays so Watcher `chain.inputs` (an array of named wrapper objects) and any deeper nesting are visited. The populate function SHALL copy maps (and slices when descending into arrays) before inserting keys; it SHALL NOT mutate the tree it was given.

Wherever a JSON object has a `search` key whose value is an object containing a `request` object, the resource SHALL populate the following defaults on that `request` object when the corresponding key is absent:

- `rest_total_hits_as_int`: default `true`
- `search_type`: default `"query_then_fetch"`
- `indices`: default `[]`

These three keys SHALL be injected only on a `request` object reached via a `search` key. They SHALL NOT be injected into an `http` input's `request` object or any other `request` object.

Wherever a JSON object has a `script` key whose value is an object, the resource SHALL populate `lang: "painless"` on that object when `lang` is absent. The resource SHALL NOT treat arbitrary objects that merely contain `source` or `id` as scripts.

Wherever a JSON object has a `logging` key whose value is an object, the resource SHALL populate `level: "info"` on that object when `level` is absent. The resource SHALL NOT treat arbitrary objects that merely contain `level` as logging actions.

Default-population SHALL only fill a key that is **absent**; a key already present (including explicit `rest_total_hits_as_int: false`, a non-default `search_type`, a non-empty `indices` array, a non-painless `lang`, or a non-info logging `level`) SHALL be left unchanged.

Default-population SHALL be used exclusively for the Plugin Framework's semantic-equality comparison (`StringSemanticEquals`), which runs after create, update, and read, and during plan. It SHALL NOT be applied as a mutation inside `fromAPIModel`. `fromAPIModel` SHALL continue to marshal the Get Watch (redaction-merged) payload into the resource model as required by REQ-023–REQ-027. When `StringSemanticEquals` reports equality, the Framework SHALL keep the prior value in Terraform state (the plan on apply, prior state on refresh), so practitioner-authored JSON is preserved. Semantic equality SHALL NOT treat the redacted sentinel `::es_redacted::` as equal to a concrete secret; redaction preservation SHALL remain the responsibility of `fromAPIModel` and SHALL run before the custom type is constructed.

On import, when Terraform has no prior plan value, the resource MAY store the API JSON including injected defaults. A subsequent plan against configuration that omits only those defaults SHALL be empty.

#### Scenario: Omitted rest_total_hits_as_int does not cause apply inconsistency

- **GIVEN** a watch `input` configured as a `search` request whose `request` object omits `rest_total_hits_as_int`
- **WHEN** the resource is created and the Get Watch response used to refresh state includes `rest_total_hits_as_int: true` injected by Elasticsearch
- **THEN** the apply SHALL succeed without a "Provider produced inconsistent result after apply" error
- **AND** a subsequent `terraform plan` SHALL show no changes
- **AND** Terraform state SHALL keep the practitioner's `input` JSON (without the injected key)

#### Scenario: Omitted search_type does not cause apply inconsistency

- **GIVEN** a watch `input` configured as a `search` request whose `request` object omits `search_type`
- **WHEN** the resource is created and the Get Watch response used to refresh state includes `search_type: "query_then_fetch"` injected by Elasticsearch
- **THEN** the apply SHALL succeed without a "Provider produced inconsistent result after apply" error
- **AND** a subsequent `terraform plan` SHALL show no changes

#### Scenario: Omitted indices does not cause apply inconsistency

- **GIVEN** a watch `input` configured as a `search` request whose `request` object omits `indices`
- **WHEN** the resource is created and the Get Watch response used to refresh state includes `indices: []` injected by Elasticsearch
- **THEN** the apply SHALL succeed without a "Provider produced inconsistent result after apply" error
- **AND** a subsequent `terraform plan` SHALL show no changes

#### Scenario: transform search request defaults

- **GIVEN** a watch `transform` configured as a `search` request whose `request` object omits `rest_total_hits_as_int`, `search_type`, and `indices`
- **WHEN** the resource is created and the Get Watch response used to refresh state includes those keys injected by Elasticsearch
- **THEN** the apply SHALL succeed without a "Provider produced inconsistent result after apply" error
- **AND** a subsequent `terraform plan` SHALL show no changes

#### Scenario: Chained search sub-inputs each default independently

- **GIVEN** a watch `input` configured as a `chain` input whose `inputs` array contains two or more named sub-inputs, each a `search` request omitting `rest_total_hits_as_int`, `search_type`, and/or `indices`
- **WHEN** the resource is created and Elasticsearch injects those defaults independently into each chained search request's `request` object
- **THEN** the apply SHALL succeed without a "Provider produced inconsistent result after apply" error
- **AND** a subsequent `terraform plan` SHALL show no changes

#### Scenario: Action-level search transform defaults

- **GIVEN** a watch `actions` JSON containing a search transform whose `request` object omits `rest_total_hits_as_int`, `search_type`, and/or `indices`
- **WHEN** the resource is created and Elasticsearch injects those defaults into that nested `request` object
- **THEN** the apply SHALL succeed without a "Provider produced inconsistent result after apply" error
- **AND** a subsequent `terraform plan` SHALL show no changes

#### Scenario: Omitted script lang does not cause apply inconsistency

- **GIVEN** a watch `condition` or `transform` configured as a `script` whose script object omits `lang`
- **WHEN** the resource is created and the Get Watch response includes `lang: "painless"` injected by Elasticsearch
- **THEN** the apply SHALL succeed without a "Provider produced inconsistent result after apply" error
- **AND** a subsequent `terraform plan` SHALL show no changes

#### Scenario: Omitted logging action level does not cause apply inconsistency

- **GIVEN** a watch `actions` JSON containing a logging action whose `logging` object omits `level`
- **WHEN** the resource is created and the Get Watch response includes `level: "info"` injected by Elasticsearch
- **THEN** the apply SHALL succeed without a "Provider produced inconsistent result after apply" error
- **AND** a subsequent `terraform plan` SHALL show no changes

#### Scenario: Explicit non-default values are preserved and still detected as real changes

- **GIVEN** a watch `input` search request that explicitly sets `rest_total_hits_as_int = false`, `search_type = "dfs_query_then_fetch"`, and a non-empty `indices` array
- **WHEN** the resource is created and read back
- **THEN** the state SHALL preserve the practitioner's explicit values unchanged
- **AND** a subsequent `terraform plan` SHALL show no changes
- **AND** if the practitioner subsequently changes any of those values in configuration, the next plan SHALL show that change

#### Scenario: HTTP input request is not given search-request defaults

- **GIVEN** a watch `input` configured as an `http` input (which has a `request` object that is not a Watcher search request)
- **WHEN** semantic equality comparison runs
- **THEN** no `rest_total_hits_as_int`, `search_type`, or `indices` defaults SHALL be injected onto that `http.request` object
- **AND** existing key-order/whitespace-insensitive comparison SHALL be unchanged for that input

#### Scenario: Import then plan with omitted defaults is empty

- **GIVEN** a watch is imported and first state stores Get Watch JSON including injected search-request defaults
- **AND** configuration omits those defaults
- **WHEN** `terraform plan` runs
- **THEN** the plan SHALL show no changes on `input` / `transform` / `condition` / `actions` for those omitted defaults
