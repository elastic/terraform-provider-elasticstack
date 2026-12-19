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

When at least one value was restored, the resource SHALL submit a typed update containing only `policy_id`, `policy_ids`, `output_id` and the `version` token from the preceding read and the `inputs` array as read, with compiled fields removed. When nothing was restored, it SHALL NOT submit a further update. Errors from the restoring read or update SHALL be returned, and a policy that is not found by the restoring read SHALL be an error.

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

#### Scenario: Restoring write carries only agent policy assignment, output, version and inputs

- **GIVEN** an update that removed input `config`
- **WHEN** the resource restores it
- **THEN** the restoring request body SHALL contain only `policy_id`, `policy_ids`, `output_id`, `version` and `inputs`
- **AND** fields not in the request, such as `name` and `description`, SHALL be left unchanged on the server
- **AND** `policy_id`, `policy_ids`, `output_id` and `version` SHALL keep the values from the preceding read

#### Scenario: Output kept on stacks that clear an omitted output_id

- **GIVEN** a stack before 9.0.0 and an integration policy with `output_id` set and input `config` that the update removes
- **WHEN** Terraform updates the policy and the resource restores the `config`
- **THEN** the policy SHALL still have the same `output_id` on the server

### Requirement: Update — warn when the policy was written since the snapshot (REQ-035)

When a restoring write is needed and the `revision` of the read it is based on is not the snapshot's `revision` plus one, the resource SHALL add a warning naming the policy and the revisions, stating that `config` removed by another write since the snapshot may have been restored and that `config` added by a write before the update was not written back. It SHALL still submit the restoring update and SHALL NOT fail the update for this reason.

#### Scenario: Pack removed between the snapshot and the update

- **GIVEN** recorded `config` containing Osquery packs `pack-1` and `pack-2`
- **AND** another client removes `pack-2` after the snapshot and before the simplified update
- **WHEN** the resource restores the `config`
- **THEN** it SHALL add a warning naming the policy and the revisions
- **AND** it SHALL submit the restoring update, which carries `pack-1` and `pack-2`
- **AND** the update SHALL NOT fail

#### Scenario: Policy written after the restoring read

- **GIVEN** a stack whose Kibana rejects a package policy update with an outdated `version` token
- **AND** another client writes the policy after the restoring read
- **WHEN** the resource reads the policy again after Kibana rejected the restoring update, which leaves the `revision` unchanged
- **THEN** it SHALL add a warning naming the policy and the revisions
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

#### Scenario: Every restoring update rejected

- **GIVEN** recorded `config` that the simplified update removed
- **WHEN** Kibana answers each of the 5 restoring updates with 409
- **THEN** the resource SHALL return an error saying the restoring update was rejected on each attempt
- **AND** an error stating that the removed `config` was not written back and that re-running apply does not restore it

### Requirement: Update — report a write overwritten by the restoring update (REQ-037)

When the `revision` of the restoring update's response is not the `revision` of the read it is based on plus one, Kibana accepted an outdated `version` token (Kibana before 9.6.0 does) and the restoring update replaced a write made in between. After saving state as in REQ-036, the resource SHALL return an error naming the policy and the revisions and stating that `config` added by that write may be lost. It SHALL NOT add the config not restored error.

#### Scenario: Pack added by another client during the restore on a stack that accepts an outdated token

- **GIVEN** a stack whose Kibana accepts a package policy update with an outdated `version` token
- **AND** an update that removed input `config`
- **AND** another client adds a key to the input `config` after the restoring read and before the restoring update
- **WHEN** the resource restores the `config`
- **THEN** the restored `config` SHALL be on the server
- **AND** the apply SHALL fail with an error naming the policy and the revisions
- **AND** a plan with the same configuration SHALL show no changes

### Requirement: Update — retry a rejected restoring write (REQ-038)

When Kibana answers the restoring update with 409, the resource SHALL read the policy again, merge the recorded `config` into that read and, when that restored anything, submit the restoring update again based on the new read, for at most 5 restoring updates in total. A 409 on the last attempt SHALL be an error.

#### Scenario: Config added between the restoring read and the restoring write is kept

- **GIVEN** a stack whose Kibana rejects a package policy update with an outdated `version` token (9.6.0 and later)
- **AND** an update that removed input `config`
- **AND** another client adds a key to the input `config` after the restoring read
- **WHEN** the resource submits the restoring update and Kibana rejects it with 409
- **THEN** the resource SHALL read the policy again and submit the restoring update again
- **AND** the input `config` SHALL contain both the restored `config` and the key added by the other client

#### Scenario: Nothing left to restore after a rejected restoring write

- **GIVEN** a restoring update rejected with 409
- **WHEN** the policy read again already contains the recorded `config`
- **THEN** the resource SHALL NOT submit another restoring update

#### Scenario: Every restoring write rejected

- **GIVEN** an update that removed input `config`
- **WHEN** Kibana answers each of the 5 restoring updates with 409
- **THEN** the resource SHALL return an error
