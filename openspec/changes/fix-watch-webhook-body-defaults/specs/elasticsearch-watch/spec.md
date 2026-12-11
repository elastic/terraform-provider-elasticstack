## MODIFIED Requirements

### Requirement: Semantic equality for Watcher-injected JSON defaults (REQ-031)

The `input`, `transform`, `condition`, and `actions` attributes SHALL use a custom string type that performs semantic equality by populating known Elasticsearch-injected Watcher defaults on both the prior and new value before comparing them. Elasticsearch's Get Watch response injecting those defaults into JSON the practitioner omitted SHALL NOT be treated as a change.

The custom type SHALL be `customtypes.JSONWithDefaultsType[map[string]any]` with one generic populate function shared by `transform`, `condition` and `actions`, and an input-specific populate function for `input` that applies the same defaults and additionally tracks input-type position so that the `simple` input exclusion below can be applied. `trigger` and `metadata` SHALL remain `jsontypes.Normalized`.

Default-population SHALL recurse into JSON objects **and** JSON arrays so Watcher `chain.inputs` (an array of named wrapper objects) and any deeper nesting are visited. The populate function SHALL copy maps (and slices when descending into arrays) before inserting keys; it SHALL NOT mutate the tree it was given.

Wherever a JSON object has a `search` key whose value is an object containing a `request` object, the resource SHALL populate the following defaults on that `request` object when the corresponding key is absent:

- `rest_total_hits_as_int`: default `true`
- `search_type`: default `"query_then_fetch"`
- `indices`: default `[]`

These three keys SHALL be injected only on a `request` object reached via a `search` key. They SHALL NOT be injected into an `http` input's `request` object or any other `request` object.

Wherever a JSON object has a `script` key whose value is an object, the resource SHALL populate `lang: "painless"` on that object when `lang` is absent. The resource SHALL NOT treat arbitrary objects that merely contain `source` or `id` as scripts.

Wherever a JSON object has a `logging` key whose value is an object, the resource SHALL populate `level: "info"` on that object when `level` is absent. The resource SHALL NOT treat arbitrary objects that merely contain `level` as logging actions.

Wherever a JSON object has a `webhook` key whose value is an object (a webhook action), or an `http` key whose value is an object with a `request` object (an `http` input), the resource SHALL examine the `body` of that webhook object or `request` object. When that `body` is an object containing a `source` key whose value is a string or an object (the shape Elasticsearch treats as a Mustache-templated body), the resource SHALL populate `lang: "mustache"` on that `body` object when `lang` is absent.

When that `source` is an object, the resource SHALL also populate `options.content_type: "application/json;charset=utf-8"` when `options.content_type` is absent. It SHALL create `options` as `{"content_type": "application/json;charset=utf-8"}` when `options` itself is absent, and SHALL add only `content_type` to a clone of `options` when `options` is present as an object but lacks it. A present `options` value that is not an object SHALL be left unchanged. An object `source` combined with an explicit non-default `options.content_type` is outside this requirement, because Elasticsearch stores such a source as a string.

The rule SHALL be evaluated only on the `body` that is a direct child of a `webhook` object or of an `http` input's `request`. It SHALL NOT apply when `body` is a string, when `body` has no `source` (for example it has only an `id`), or to a `search.request.body` (a Query DSL body). It SHALL NOT treat a `body` object as a request template merely because of its own shape. A `webhook` or `http.request` key occurring inside other user-supplied literal JSON outside a `simple` input payload (for example inside `script.params`) is not distinguished from a real request template.

For the `input` attribute, the resource SHALL NOT apply this rule anywhere inside the payload of a `simple` input, including to a `webhook` or `http` key nested within that payload. Here `simple` means an input *type*: the `simple` key of the input object, or of the object a `chain` input's sub-input name maps to. A key named `simple` in any other position (an action id, a `chain` sub-input name, or a field inside an `http` request) is not a `simple` input and SHALL NOT disable the rule. This exclusion SHALL NOT change how the `search.request`, `script.lang` and `logging.level` defaults above apply, including inside a `simple` payload.

Default-population SHALL only fill a key that is **absent**; a key already present (including explicit `rest_total_hits_as_int: false`, a non-default `search_type`, a non-empty `indices` array, a non-painless `lang`, a non-info logging `level`, a non-mustache body `lang`, or an explicit `options.content_type`) SHALL be left unchanged.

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

#### Scenario: Omitted webhook body lang and content_type do not cause apply inconsistency

- **GIVEN** a webhook action whose `body` is an object with an object `source` and omits `lang` and `options`
- **WHEN** the resource is created and the Get Watch response used to refresh state includes `"lang":"mustache"` and `"options":{"content_type":"application/json;charset=utf-8"}` injected by Elasticsearch on that `body`
- **THEN** the apply SHALL succeed without a "Provider produced inconsistent result after apply" error
- **AND** a subsequent `terraform plan` SHALL show no changes
- **AND** Terraform state SHALL keep the practitioner's `body` JSON (without the injected keys)

#### Scenario: HTTP input request body receives the same Mustache-template defaults

- **GIVEN** an `http` input's `request.body` is an object with an object `source` and omits `lang` and `options`
- **WHEN** the resource is created and Elasticsearch injects `lang: "mustache"` and `options.content_type: "application/json;charset=utf-8"` onto that `body`
- **THEN** the apply SHALL succeed without a "Provider produced inconsistent result after apply" error
- **AND** a subsequent `terraform plan` SHALL show no changes

#### Scenario: String body is not given Mustache-template defaults

- **GIVEN** a webhook action or `http` input request whose `body` is a string
- **WHEN** semantic equality comparison runs
- **THEN** no `lang` or `options.content_type` default SHALL be injected onto that `body`

#### Scenario: String source is given only a lang default

- **GIVEN** a webhook action or `http` input request whose `body` is an object whose `source` is a string, and which omits `lang`
- **WHEN** the resource is created and the Get Watch response used to refresh state includes `"lang":"mustache"` and no `options`
- **THEN** the apply SHALL succeed without a "Provider produced inconsistent result after apply" error
- **AND** no `options` default SHALL be injected onto that `body`

#### Scenario: Body without a source is not given Mustache-template defaults

- **GIVEN** a webhook action or `http` input request whose `body` is an object with no `source` (for example `{"id": "stored-template"}`)
- **WHEN** semantic equality comparison runs
- **THEN** no `lang` or `options.content_type` default SHALL be injected onto that `body`

#### Scenario: Explicit lang is preserved and the remaining default is still filled

- **GIVEN** a webhook action `body` with an object `source` that explicitly sets `lang` (to `"mustache"` or any other value) and omits `options`
- **WHEN** semantic equality comparison runs
- **THEN** the explicit `lang` SHALL be preserved unchanged
- **AND** `options.content_type` SHALL still be filled with its default
- **AND** if the practitioner subsequently changes `lang` in configuration, the next plan SHALL show that change

#### Scenario: Explicit options.content_type is not overwritten

- **GIVEN** a `body` with an object `source` that explicitly sets `options.content_type` (to the default or to another value)
- **WHEN** semantic equality comparison runs
- **THEN** the explicit `options.content_type` SHALL be preserved unchanged

#### Scenario: Search request body is not given Mustache-template defaults

- **GIVEN** a watch `input` or `transform` configured as a `search` request whose `request.body` is a Query DSL object
- **WHEN** semantic equality comparison runs
- **THEN** no `lang` or `options.content_type` default SHALL be injected onto that `search.request.body`, even when it contains a `source` key whose value is an object
- **AND** the existing `search.request` defaults (`rest_total_hits_as_int`, `search_type`, `indices`) SHALL continue to apply to the `request` object unaffected

#### Scenario: Literal input payload is not given Mustache-template defaults

- **GIVEN** a watch `input` configured as a `simple` input whose payload contains `{"body": {"source": {"x": 1}}}`, or `{"webhook": {"body": {"source": {"x": 1}}}}`, or `{"http": {"request": {"body": {"source": {"x": 1}}}}}`, including when that `simple` input is a sub-input of a `chain` input
- **WHEN** semantic equality comparison runs
- **THEN** no `lang` or `options.content_type` default SHALL be injected into that payload
- **AND** adding `lang` or `options` to that payload in configuration SHALL be detected as a real change

#### Scenario: Other options keys are preserved when content_type is filled

- **GIVEN** a webhook action `body` with an object `source` and an `options` object that has other keys but no `content_type`
- **WHEN** semantic equality comparison runs
- **THEN** `options.content_type` SHALL be populated on a clone of `options`
- **AND** the other `options` keys SHALL be preserved and the input value SHALL NOT be mutated

#### Scenario: Non-object source or non-object options is left unchanged

- **GIVEN** a webhook action `body` whose `source` is neither a string nor an object, or whose `options` is present but not an object
- **WHEN** semantic equality comparison runs
- **THEN** no default SHALL be injected for the unsupported part, and the practitioner's value SHALL be left unchanged

#### Scenario: Existing defaults still apply inside a simple payload

- **GIVEN** a watch `input` configured as a `simple` input whose payload contains a `script` object without `lang`
- **WHEN** semantic equality comparison runs
- **THEN** `lang: "painless"` SHALL still be populated on that `script` object

#### Scenario: A key named simple outside the input-type position does not disable the rule

- **GIVEN** a watch whose `actions` contain an action with the id `simple` holding a webhook with an object `body.source`, or a `chain` input whose sub-input is named `simple` and holds an `http` input with such a `body`
- **WHEN** the resource is created and Elasticsearch injects `lang` and `options.content_type` onto that `body`
- **THEN** the apply SHALL succeed without a "Provider produced inconsistent result after apply" error
- **AND** a subsequent `terraform plan` SHALL show no changes
