## ADDED Requirements

### Requirement: Update — preserve input and stream `config` written outside Terraform (REQ-031)

The resource SHALL NOT remove input-level or stream-level `config` values from a package policy when it updates the policy. This data is written by Kibana or other Kibana features and is not managed by the resource.

#### Scenario: Config written by another Kibana feature survives a Terraform update

- **GIVEN** an integration policy whose input and stream `config` hold values written outside Terraform, such as the packs Osquery assigns in `config.osquery.value.packs`
- **WHEN** a Terraform update changes the policy
- **THEN** the updated policy SHALL contain the change
- **AND** the input and stream `config` SHALL still contain those values

#### Scenario: APM API keys survive a Terraform update on stacks without the Kibana fix

- **GIVEN** a stack without elastic/kibana#274647 (that fix ships in 8.19.18, 9.3.7, 9.4.4 and 9.5.0)
- **AND** an APM integration policy whose input `config["apm-server"].value` contains `rum.source_mapping.elasticsearch.api_key` and `agent.config.elasticsearch.api_key` written by Kibana
- **WHEN** a Terraform update changes an input var
- **THEN** the updated policy SHALL contain the changed var
- **AND** the input `config` SHALL still contain both API keys

### Requirement: Update — snapshot `config` before the update (REQ-032)

Before submitting the update, the resource SHALL read the package policy in the typed format and record its `revision` and the `config` of every input (identified by `type` and `policy_template`) and stream (identified additionally by `data_stream.dataset`). An identity shared by more than one input or stream, with or without `config`, SHALL NOT be recorded. When that read fails or does not find the policy, the resource SHALL return an error and SHALL NOT submit the update.

#### Scenario: No config means no extra write

- **GIVEN** an integration policy whose inputs and streams have no `config`
- **WHEN** Terraform updates the policy
- **THEN** exactly one update request SHALL be sent

#### Scenario: Snapshot read fails

- **GIVEN** the typed read before the update fails or does not find the policy
- **WHEN** Terraform updates the policy
- **THEN** the resource SHALL return an error
- **AND** no update request SHALL be sent

### Requirement: Update — restore `config` removed by the update (REQ-033)

After the update succeeds, the resource SHALL read the policy again in the typed format and deep-merge each recorded `config` into the matching input or stream, only when that identity is unique in the updated policy. A key present before and absent now SHALL be restored, including a key whose prior value is null; a key null now SHALL be restored when its prior value is not null; when both values are objects the merge SHALL recurse; otherwise the current value SHALL be kept.

#### Scenario: Ambiguous identities are never restored

- **GIVEN** two inputs with the same `type` and `policy_template`, only one of them with `config`
- **WHEN** Terraform updates the policy
- **THEN** no `config` SHALL be recorded or restored for that identity

#### Scenario: Values written during the update are kept

- **GIVEN** an input `config` with keys `a` and `b`
- **WHEN** the update leaves `config` containing only `b` with a new value
- **THEN** the restored `config` SHALL contain `a` with its prior value and `b` with the new value

#### Scenario: Stream config is restored

- **GIVEN** a stream with `data_stream.dataset` `d` whose `config` contains key `k`
- **WHEN** the update leaves that stream without `config`
- **THEN** the restored stream `config` SHALL contain `k` with its prior value

#### Scenario: A key left null by the update is restored

- **GIVEN** an input `config` whose key `a` has a non-null value
- **WHEN** the update leaves `a` null
- **THEN** the restored `config` SHALL contain `a` with its prior value

#### Scenario: Nested keys with null values are restored

- **GIVEN** an input `config` whose object `parent` contains `kept` and `removed`, where `removed` is null
- **WHEN** the update leaves `parent` containing only `kept`
- **THEN** the restored `parent` SHALL contain `kept` and `removed` with a null value

### Requirement: Update — restoring write (REQ-034)

When at least one value was restored, the resource SHALL submit one typed update containing only `policy_id`, `policy_ids` and `output_id` from the preceding read and the `inputs` array as read, with compiled fields removed, and no `version` token. When nothing was restored, it SHALL NOT submit a further update. Errors from the restoring read or update SHALL be returned, and a policy that is not found by the restoring read SHALL be an error.

#### Scenario: Config survives unchanged

- **GIVEN** an integration policy whose input `config` is not affected by the update
- **WHEN** Terraform updates the policy
- **THEN** no restoring update request SHALL be sent

#### Scenario: Fields the generated client does not model are kept

- **GIVEN** inputs or streams that carry a field the generated request types do not model, or a `config` entry not shaped `{value, type, frozen}`
- **WHEN** the resource restores `config`
- **THEN** the restoring request SHALL carry those fields and entries unchanged

#### Scenario: Restored null value

- **GIVEN** recorded `config` whose entry had a null `value`
- **WHEN** the update removed only that `value`
- **THEN** the restoring request SHALL carry the entry with a null `value`

#### Scenario: Policy deleted before the restoring read

- **GIVEN** recorded `config` and a policy that is not found by the restoring read
- **WHEN** the resource restores the `config`
- **THEN** it SHALL return an error and SHALL NOT submit an update

#### Scenario: Restoring write carries only agent policy assignment, output and inputs

- **GIVEN** an update that removed input `config`
- **WHEN** the resource restores it
- **THEN** the restoring request body SHALL contain only `policy_id`, `policy_ids`, `output_id` and `inputs`
- **AND** fields not in the request, such as `name` and `description`, SHALL be left unchanged on the server
- **AND** `policy_id`, `policy_ids` and `output_id` SHALL keep the values from the preceding read

#### Scenario: Policy written between the restoring read and the restoring write

- **GIVEN** an update that removed input `config`
- **AND** another client writes the policy after the restoring read
- **WHEN** the resource submits the restoring update
- **THEN** the restoring update SHALL NOT carry a `version` token
- **AND** the `config` SHALL be restored without an error

#### Scenario: Output kept on stacks that clear an omitted output_id

- **GIVEN** a stack before 9.0.0 and an integration policy with `output_id` set and input `config` that the update removes
- **WHEN** Terraform updates the policy and the resource restores the `config`
- **THEN** the policy SHALL still have the same `output_id` on the server

### Requirement: Update — warn when the policy was written since the snapshot (REQ-035)

When a restoring write is needed and the `revision` of the restoring read is not the snapshot's `revision` plus one, the policy was also written after the snapshot. The resource SHALL then add a warning that names the policy and the revisions and states that `config` removed by that other write may have been restored. It SHALL still submit the restoring update, and SHALL NOT fail the update for this reason.

#### Scenario: Pack removed between the snapshot and the update

- **GIVEN** recorded `config` containing Osquery packs `pack-1` and `pack-2`
- **AND** another client removes `pack-2` after the snapshot and before the simplified update
- **WHEN** the resource restores the `config`
- **THEN** it SHALL add a warning naming the policy and the revisions
- **AND** it SHALL submit the restoring update, which carries `pack-1` and `pack-2`
- **AND** the update SHALL NOT fail

### Requirement: Update — save state, then report `config` that could not be restored (REQ-036)

When the restoring read or the restoring update fails after the simplified update was applied, the resource SHALL first save the private state and the Terraform state from the simplified update's response, as for a successful update. It SHALL then return, in addition to the error of the failing step, an error stating that `config` removed by the update was not written back and that re-running apply does not restore it.

#### Scenario: State is saved when restoring fails

- **GIVEN** recorded `config` that the simplified update removed
- **WHEN** the restoring update fails
- **THEN** the apply SHALL fail with the errors above
- **AND** the Terraform state SHALL hold the values of the applied update
- **AND** a plan with the same configuration SHALL show no changes

#### Scenario: Restoring read fails after the update

- **GIVEN** recorded `config` and a simplified update that succeeded
- **WHEN** the restoring read fails
- **THEN** the resource SHALL return the read error
- **AND** an error stating that the removed `config` was not written back and that re-running apply does not restore it

#### Scenario: Restoring update fails after the update

- **GIVEN** recorded `config` that the simplified update removed
- **WHEN** the restoring update fails
- **THEN** the resource SHALL return the restoring update error
- **AND** an error stating that the removed `config` was not written back and that re-running apply does not restore it
