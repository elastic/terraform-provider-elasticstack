## ADDED Requirements

### Requirement: Schema exposes an optional `version` attribute

The schema returned by `GetSchema` SHALL include a `version` attribute of type `Int64Attribute` that
is `Optional`, not `Computed`, has no default, and has no plan modifier (in particular, it SHALL NOT
force resource replacement on change).

#### Scenario: Attribute is optional and mutable in place

- **WHEN** `version` is set in config and later changed to a different value
- **THEN** Terraform SHALL plan an in-place update
- **AND** SHALL NOT plan resource replacement

#### Scenario: Attribute may be omitted

- **GIVEN** a configuration that does not set `version`
- **WHEN** the configuration is applied
- **THEN** Terraform SHALL NOT report an error for the missing attribute

### Requirement: Write path sends `version` based on known state, not zero-value

`buildPipelineBody` SHALL include `body["version"]` whenever the model's `Version` field is known
(neither null nor unknown), including when its value is `0`. `buildPipelineBody` SHALL NOT omit
`body["version"]` based on the value being the Go/Terraform zero value.

#### Scenario: Zero value is sent explicitly

- **GIVEN** a planned `Data` with `Version` set to the known value `0`
- **WHEN** the create or update callback builds the request body
- **THEN** `body["version"]` SHALL be present and equal to `0`

#### Scenario: Null or unknown value is omitted

- **GIVEN** a planned `Data` with `Version` null or unknown
- **WHEN** the create or update callback builds the request body
- **THEN** `body["version"]` SHALL be absent from the request body

### Requirement: Omitting `version` from an update clears the stored value

Because `writeIngestPipeline` performs a full-document PUT for both create and update, a config that
previously set `version` and is subsequently applied with `version` omitted SHALL result in the stored
pipeline's `version` being cleared (absent on the next GET), and the resource's state SHALL reflect
`version` as absent/null, not a leftover or zero value.

#### Scenario: Apply with version, then apply without, clears the stored value

- **GIVEN** a pipeline previously applied with `version` set to a known value
- **WHEN** a config omitting `version` is applied
- **THEN** the resulting Terraform state SHALL have `version` strictly absent
- **AND** a direct GET against the pipeline SHALL also omit the `version` field
- **AND** a subsequent plan SHALL be empty

### Requirement: Read path reflects the server's `version` field

`readIngestPipeline` SHALL set `data.Version` from the API response's `version` field via
`types.Int64PointerValue(pipeline.Version)`, yielding a known value (including `0`) when the API
returns the field, and null when the API omits it.

#### Scenario: Read reflects a non-zero stored version

- **GIVEN** a pipeline exists in Elasticsearch with `version` set to a non-zero value
- **WHEN** the read callback runs
- **THEN** `data.Version` SHALL equal that value

#### Scenario: Read reflects a zero stored version

- **GIVEN** a pipeline exists in Elasticsearch with `version` set to `0`
- **WHEN** the read callback runs
- **THEN** `data.Version` SHALL be the known value `0`, not null

#### Scenario: Read reflects an absent stored version

- **GIVEN** a pipeline exists in Elasticsearch with no `version` field in the API response
- **WHEN** the read callback runs
- **THEN** `data.Version` SHALL be null

### Requirement: Out-of-band `version` drift is detected

A `version` value changed directly against the Elasticsearch API (bypassing Terraform) SHALL be
detected as drift on the next plan.

#### Scenario: Direct API change to version produces a non-empty plan

- **GIVEN** a pipeline managed by Terraform with `version` set to a known value
- **WHEN** `version` is changed directly via the Elasticsearch ingest pipeline PUT API outside Terraform
- **AND** a Terraform plan is subsequently run against unchanged configuration
- **THEN** the plan SHALL be non-empty
- **AND** SHALL show the drifted `version` value read from the API

### Requirement: Import covers a pipeline with `version` set

Importing a pipeline that has `version` set SHALL populate `version` in the imported state and SHALL
pass `ImportStateVerify`.

#### Scenario: Import a pipeline created with version set

- **GIVEN** a pipeline was created with `version` set to a known value
- **WHEN** the pipeline is imported using the `<cluster_uuid>/<pipeline_name>` identifier
- **THEN** the imported state SHALL include `version` with that value
- **AND** `ImportStateVerify` SHALL pass
