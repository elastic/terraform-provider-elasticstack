## Context

Kibana's output service (`x-pack/platform/plugins/shared/fleet/server/services/output.ts`, same logic since 8.12) handles stored values as follows:

- `isOutputSecretStorageEnabled` is true once every Fleet Server is at least 8.12.0 (always on serverless); the flag is then persisted in Fleet settings.
- Enabled, `create`/`update` call `extractAndWriteOutputSecrets` / `extractAndUpdateOutputSecrets`. Only `secrets.password` (kafka), `secrets.service_token` (remote_elasticsearch) and `secrets.ssl.key` (all types) are considered. On update, `diffSOSecretPaths` deletes every old stored path that the request does not name, and stores every string value it does name, replacing the reference. `updateData.secrets` is set from the request's `secrets` object.
- Disabled, a string under `secrets.<field>` is copied into the plain field when the plain field is absent.
- On update, Kafka `password` is nulled when absent from the request, remote Elasticsearch `service_token` likewise (from 8.13), and `ssl` is replaced by the request's `ssl` object when one is sent.

Request schema (`server/types/models/output.ts`): `secrets` is accepted on kafka (`password`, `ssl.key`), logstash (`ssl.key`) and remote_elasticsearch (`service_token`) since 8.12; `secrets.ssl.key` on elasticsearch and remote_elasticsearch only since 9.1 (base schema). The schemas are strict, so an unknown `secrets` key is a 400.

## Goals / Non-Goals

**Goals:** no Terraform update that keeps a stored-value field configured can leave an output referencing a deleted stored value; removing one is refused on stacks that cannot clear the reference; existing configurations keep working without changes; behaviour on stacks without secret storage is unchanged.

**Non-Goals:** write-only (`_wo`) attributes and `{id}` reuse for unchanged values (the `agent_download_source` approach); `otlp` outputs; Kafka `secrets.kerberos.*` / `secrets.oauth2.*` (no Terraform attributes yet).

## Decisions

### Send literals under `secrets`, omit the plain field

Kibana already handles both storage modes for this request shape, so the provider does not need to know whether storage is enabled. The plain field is omitted because the Kafka schema forbids `password` next to `secrets.password`, and for `ssl.key` the remaining `ssl` object is still sent (as `{}` when the key was its only field) so that Kibana overwrites a previously saved plain `ssl` object.

A literal is sent on every create and update, so Fleet mints a new stored value each time and deletes the previous one. Reusing the existing id when the value is unchanged would need a GET before each PUT and a way to tell an unchanged plain value from a changed one; the plain value is in state, but the gain is small: it avoids the create and delete, not the policy revisions, because Kibana's output PUT handler bumps every agent policy using the output whatever changed.

Alternative considered: keep sending the plain field and add `secrets: {}`. It does not clear the reference (see below), and it would move values out of Fleet's store into plain text on every apply, the opposite of what Fleet does for UI-managed outputs.

### Version gates on the stack version

`MinVersionOutputSecrets` = 8.13.0 rather than 8.12.0 because 8.12's update path does not null a plain `service_token` that moved under `secrets`; Kafka outputs already require 8.13.0. `MinVersionOutputSecretsSSLKeyAllTypes` = 9.1.0 for elasticsearch and remote_elasticsearch `ssl.key`, the first version whose schema accepts it. Version checks use `EnforceMinVersion`, which treats serverless as supported.

### Removing a stored value: refuse where Kibana cannot clear it

Before Kibana 9.5.7 / 9.6.0, removing a stored value leaves a dangling reference whatever the request carries. The saved-object update merges nested objects, so `secrets: {}` or omitting the path keeps the old `secrets.<field>.id`, and the request schema does not accept `null` under `secrets`. Kibana fixed this in elastic/kibana#299235 (9.5.7, 9.6.0): it sets a removed value's reference to `null`, and it also converts a plain value sent for a stored field into a stored value.

The provider therefore sends no `secrets` object when no stored-value field is configured. On a stack older than 9.5.7, an update first reads the output and fails, naming the fields, when Fleet holds a stored `kafka.password`, `ssl.key` or `service_token` that the configuration does not set. A warning is not enough: the apply would succeed and leave agents failing, as in the original bug.

The check compares with the output in Fleet rather than with prior state, because an imported output has no stored values in state, and because removing a value that Fleet keeps in the plain field is safe. It covers every field whatever the output type, since Kibana copies the output's whole `secrets` object into agent policies. An in-place `type` change that drops a stored value is therefore refused too: Kibana clears only the plain fields of the old type. Replacing the output instead was rejected: deleting an output affects the agent policies that use it.

### Read path

Fleet returns `secrets.<field> = {id}` and no plain value for stored fields. `kafka.password` and `service_token` were already preserved from configuration with `typeutils.PreserveRedactedSecret`; `ssl.key` now is too, in the common read path for all output types, including a response without an `ssl` object. On import there is no prior value and the attributes stay null, as before.

## Risks / Trade-offs

- [Every update changes the stored-value ids] → The same happens when the output is saved in the Fleet UI; updates only run when the configuration changed. Kibana bumps the revision of agent policies using the output on every update either way.
- [One extra read per update before 9.5.7] → Only on those stacks, and it prevents breaking agents.
- [An output that already references a deleted value cannot be updated before 9.5.7 without setting the field] → Its agents are already failing; setting the field repairs it.
- [Outputs with a plain stored value move into the store on the next update] → Intended; called out in the changelog.
- [Kibana does not default `sasl.mechanism` to `PLAIN` on create when the password arrives under `secrets`] → The existing SASL handling keeps an unconfigured `sasl` null in state; agents default to `PLAIN` for username/password authentication.
