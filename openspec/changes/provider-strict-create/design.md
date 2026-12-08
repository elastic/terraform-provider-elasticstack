# Design

## Context

See `proposal.md` (Why) for the motivation. This section only records the state of the code that shapes the
approach.

- **Provider configuration.** `provider.Provider.Schema` exposes three blocks (`elasticsearch`, `kibana`,
  `fleet`) and no top-level attribute. `Configure` decodes them into `config.ProviderConfiguration` and passes
  it to `clients.NewProviderClientFactoryFromFramework`, which `xpprovider` also calls. The resulting
  `*clients.ProviderClientFactory` is the `ResourceData` of every resource, reachable through
  `entitycore.ResourceBase.Client()`.
- **Registry.** 89 resources: 88 in `provider.resources()` plus the experimental `elasticstack_kibana_tag`.
  41 use the Elasticsearch envelope (`entitycore.NewElasticsearchResource`), 42 the Kibana envelope
  (`entitycore.NewKibanaResource`, 34 Kibana and 8 Fleet), and 6 use `entitycore.NewResourceBase` with their own
  CRUD: `apm_agent_configuration`, `apm_source_map`, `kibana_import_saved_objects`, `fleet_agent_policy`,
  `fleet_integration_policy`, `fleet_elastic_defend_integration_policy`.
- **Shared write path.** Both envelopes run Create and Update through `runGenericResourceWrite`
  (`internal/entitycore/generic_resource_write.go`): decode plan → timeout → validate write identity → resolve
  the scoped client → version requirements → decode config → `invokeWrite` → read-after-write. Backend
  differences live in a `resourceWriteAdapter`. Three Elasticsearch resources replace the envelope's Create
  with their own: `index`, `security_api_key`, `ml_calendar_event`.
- **Read callbacks.** Every envelope resource supplies a read callback returning `(model, found, diags)`:
  Elasticsearch `read(ctx, client, resourceID, model)`, Kibana `read(ctx, client, resourceID, spaceID, model)`.
  A 404 yields `found == false` without diagnostics; other API failures yield error diagnostics (e.g.
  `security_user`'s `readUser`). A lookup that succeeds but does not contain the object also yields
  `found == false`: `ml_calendar_job`'s `readCalendarJob` reports not found when the calendar exists but its
  `job_ids` omit the job.
- **Identity getters.** The envelopes pass `GetResourceID()` as the write key. The Elasticsearch envelope
  refuses an unknown key on Create unless the model allows an empty one (`WithOptionalWriteIdentity`), so every
  Elasticsearch getter already returns configured attributes. The Kibana envelope does not validate the key on
  Create: it passes `GetResourceID().ValueString()`, which is `""` when the getter returns an unknown value.
  Several Kibana getters read the computed `id`, which is unknown on a fresh create even when the user-chosen id
  is configured (audit in D3).
- **Fleet package installation is global.** Fleet installs one version of a package for the whole cluster; only
  its Kibana assets are per space. `fleet_integration`'s `writeIntegration`
  (`internal/fleet/integration/create.go`) installs the package globally, then adds the target space's assets
  when it is installed elsewhere; its read is space-aware and reports a package installed in another space as
  not found. `fleet_custom_integration` uploads an archive, which installs (or reinstalls, or upgrades) the
  package named in the archive's manifest, globally. Its own Update re-uploads over the installed package, so
  an upload over an existing installation succeeds: it is create-or-update.
- **Plan modification.** Neither envelope implements `ModifyPlan`. Twelve wrappers do: on the Elasticsearch
  envelope `index`, `component_template`, `index_template`, `index_alias`, `connector`; on the Kibana envelope
  `alerting_rule`, `alerting_v2_rule`, `space`, `install_prebuilt_rules`, `fleet_custom_integration`,
  `fleet_agent_download_source`; off-envelope `fleet_agent_policy`.
- **Import.** Every resource that would be checked supports `terraform import` except `fleet_integration` and
  `fleet_custom_integration` (`TestCustomIntegrationResource_noImportSupport` asserts the latter has none).
  Elasticsearch resources mostly import their composite state id `<cluster_uuid>/<name>`; Kibana resources use
  `<space_id>/<id>` (`KibanaSpaceImporter`), an optional space prefix (`SpaceImporter`), or a plain id.
- **Silent adoption today.** Besides the plain overwrite of family A, four resources adopt an existing object on
  create without any flag: `kibana_data_view` reads an existing view back when its POST fails and an id was
  given; `elasticsearch_rollover_index_series` adopts an existing alias; `elasticsearch_ml_trained_model_alias`
  moves an existing alias (`reassign` defaults to true); `kibana_security_list_data_streams` treats a 409 as
  success. A few resources are already strict on their own (`kibana_alerting_v2_rule`, `kibana_tag`,
  `kibana_space`, `kibana_security_role`, `kibana_alerting_rule`).
- **Terraform replacement.** For a planned replacement, Terraform core calls `PlanResourceChange` a second time
  for the create half with a null prior state, passing the private data planned in the first pass as
  `PriorPrivate` (`internal/terraform/node_resource_abstract_instance.go`, unchanged since v1.0; OpenTofu
  inherits it). The plugin framework hands that data to `ModifyPlanRequest.Private`
  (`internal/fwserver/server_planresourcechange.go`, v1.19).

## Goals / Non-Goals

**Goals:**

- One implementation of the existence check per envelope, shared by every resource on it, with a small helper
  for the six off-envelope resources.
- Reuse each resource's existing read callback as the existence check; new per-resource lookup code only for
  the few resources whose read cannot find the object from its create-safe identity (D3).
- The family of every resource is declared next to its code and enforced by a test over the registry.
- No behaviour, request or state change when `strict_create` is unset or `false`.
- Same-identity replacements of managed objects never fail at plan time, including for resources created
  before the provider upgrade.

**Non-Goals:**

- Migrating the wrappers that implement their own `ModifyPlan` to an envelope hook: they call the envelope's
  `ModifyPlan` explicitly instead.
- Changing the existing silent-adoption code paths listed in Context: the existence check runs before them.
- Resolving `create_before_destroy` with an unchanged identity: it fails at create by design (proposal).
- Per-resource configuration of strict mode, or a per-resource opt-out.
- Caching existence results between plan and apply.

## Decisions

### D1. The setting travels on the provider client factory

`strict_create` is an `Optional` boolean attribute of the provider schema (no environment variable, no
default in the schema; null means `false`). An unknown value at configuration is an error diagnostic
("must be known at plan time"), never silently `true` or `false`. `config.ProviderConfiguration` gains `StrictCreate types.Bool`;
`NewProviderClientFactoryFromFramework` stores the resolved boolean on `ProviderClientFactory`, which exposes it
through a `StrictCreate() bool` accessor. `xpprovider` gets the field through the same struct.

It is a provider-wide setting: resource-level `elasticsearch_connection` / `kibana_connection` blocks do not
change it. *Alternatives:* a package-level global (rejected: breaks parallel provider instances in tests and
`xpprovider`); a field on the scoped clients (rejected: the setting is not about a connection).

### D2. Families are declared on the resource (selected approach)

`entitycore` defines a `StrictCreateFamily` enum: unset (zero value), `A` (user-chosen key, create-or-update
API), `B` (user-chosen key, API refuses duplicates), `C` (server-generated identity), `D` (pre-exists by nature,
singleton or settings: exempt). `ElasticsearchResourceOptions` and `KibanaResourceOptions` gain a
`StrictCreateFamily` field; both envelopes implement a `WithStrictCreateFamily` interface returning it. The six
off-envelope resources implement the same interface directly.

Only A and B are checked at runtime; C and D are recorded so the classification is explicit and reviewable.
Resources with an **optional** user-chosen id (most Kibana and Fleet resources, `elasticsearch_connector`,
`kibana_dashboard`, `kibana_agentbuilder_workflow`) are A or B and are checked only when the id is set: an empty
id means the server generates one. A checked resource with an unset family under strict mode fails closed with
an internal error (the registry test prevents this from shipping).

*Alternative considered:* a central table keyed by Terraform type name, looked up by the envelope at
`Configure`. Rejected: type-name strings drift, the lookup is indirect, and the classification would live far
from the create code. The table at the end of this document is the reviewable view instead.

### D3. The existence check reuses the read callback

Throughout this design, an object's **identity** is its **create-safe identity** (below), plus the space id for
Kibana resources.

A new step in `runGenericResourceWrite`, just before `invokeWrite` and only on Create, asks the adapter whether
the object exists. The Elasticsearch adapter calls `read(ctx, client, identity, plan)`; the Kibana adapter calls
`read(ctx, client, identity, spaceID, plan)`. Only `found` and the diagnostics are used; the returned model is
discarded. The same adapter function serves the plan-time check (D4).

The step runs only when all hold: the factory says strict; the family is A or B; the identity is non-empty
(D2); the model does not opt into adoption (D6). `index`, which replaces the envelope's Create, calls the same
check through an exported helper before its own create (its `use_existing` opt-in wins). The off-envelope
resources call the helper from their Create with their own read function and the identity taken from their
configured attributes.

**Proof of absence.** The check trusts the read's outcome: `found == false` without error diagnostics means
absent, whether the API answered 404 or answered successfully without the object (a calendar whose `job_ids`
omit the job). Error diagnostics mean the lookup could not conclude, and the check fails closed (D7). A read
callback must therefore never turn a lookup error into `found == false`; the per-family read review checks this.

**Create-safe identity.** `GetResourceID()` is a write and read key, not always a create-time identity: some
getters read the computed `id`, which is unknown on a fresh create. An optional model interface,
`WithStrictCreateIdentity`, returns the identity from configured attributes, and may return diagnostics. The
shared flows use it, when the model implements it, at plan time (on the plan), at create time (on the plan),
and for the replacement marker (on the prior state, D5); otherwise they use `GetResourceID()`. On the prior
state the hook takes the identity recorded in state and reads nothing else: for `fleet_custom_integration`, the
stored `package_name`, never the archive, which may have moved or been deleted. An unknown result
skips the plan-time check; an unknown or empty result at create means an unset optional id (D2). The hook never
changes the plan: it only computes the identity to check.

**Existence override.** Where the read callback cannot find the object from the create-safe identity (it looks
the object up by a server-generated key, or it needs more than one object), the resource supplies an optional
existence function on its options, with the read callback's signature and result. The shared flows call it
instead of the read callback; the rest of the flow is unchanged.

**Identity audit (Kibana and Fleet A/B resources).** Elasticsearch getters need no hook (Context). For every
other checked resource on the Kibana envelope, the getter was read in the code:

| Resource | `GetResourceID()` on a fresh create | Create-safe identity | Read by that identity |
|---|---|---|---|
| kibana_space | computed `id`: unknown | `space_id` | yes |
| kibana_data_view | computed `id`: empty | `data_view.id` (optional) | yes |
| kibana_slo | computed `id`: unknown | `slo_id` (optional) | yes |
| kibana_security_exception_list | computed `id`: empty | `list_id` (optional) | no: reads by saved-object `id` → existence override by `list_id` |
| kibana_security_exception_item | `item_id` (fallback) | `item_id` (optional) | no: reads by saved-object `id` → existence override by `item_id` |
| kibana_security_detection_rule | `rule_id` (fallback) | `rule_id` (optional) | no: reads by `id` → existence override by `rule_id` |
| fleet_integration | hash of configured `name` and `version` | `name` (and `space_id`) | no: existence override on the global installation (D9) |
| fleet_custom_integration | computed `package_name`/`package_version`: unknown | package name from the archive manifest at `package_path` | no: existence override on the global installation (D9) |

All other Kibana and Fleet A/B getters return a configured attribute (`agent_id`, `rule_id`, `tag_id`,
`connector_id`, `name`, …). The per-family read review (Migration Plan) re-checks the reads.

*Alternative considered:* a dedicated `Exists` callback per resource. Rejected (settled decision): it duplicates
the GET each resource already has. The existence override is the exception for the few resources the audit
lists, not the rule.
*Alternative considered for the identity:* changing the getters to read the configured attributes. Rejected:
`GetResourceID()` also drives Read, Update and Delete, where the computed id is the right key.

### D4. Plan-time check in an envelope `ModifyPlan`

Both envelopes implement `resource.ResourceWithModifyPlan` through one generic function (the plan-time
counterpart of `runGenericResourceWrite`, with a small adapter for identity, client and read). Flow:

```
ModifyPlan(req)
  strict off, family C/D, or plan null (destroy)          -> return
  prior state non-null                                     -> write replacement marker (D5), return
  identity hook error diagnostics                          -> error: check failed (D7)
  create-safe identity or space unknown/empty, or
    connection unknown                                     -> return (create-time check covers it)
  marker present and equal to planned identity             -> return (same-identity replacement)
  model opts into adoption (D6), or opt-in value unknown   -> return
  resolve scoped client from plan connection; read (or existence override)
    read error diagnostics                                 -> error: check failed (D7)
    found                                                  -> error: already exists (D7)
    not found                                              -> return (plan unchanged)
```

The twelve wrappers with their own `ModifyPlan` shadow the envelope method (Go embedding), so each calls the
envelope's `ModifyPlan` explicitly first and returns on error. For a wrapper of family C or D (today only
`install_prebuilt_rules`, D), that call returns at once: no lookup, plan unchanged. `fleet_agent_policy` and the
other off-envelope resources call the shared helper from their `ModifyPlan` (adding one where missing).

### D5. Replacement marker in private state

When the envelope `ModifyPlan` runs with a non-null prior state and strict mode on, it writes a private-state
key (e.g. `strict_create_managed_identity`) holding the managed object's identity: its create-safe identity
(D3), plus the space id for Kibana, taken from the prior state. On the null-prior replan of a replacement, Terraform passes that
private data back, and the check compares it with the planned identity:

- same identity → the create half of a replacement of the managed object → no plan-time check;
- different identity (e.g. the name changed) → a new object, possibly out-of-state → checked.

For the two Fleet package resources, whose existence is the global installation (D9), the marker holds the
package name without the space: a replacement that only changes `space_id` (which forces replacement) is the
same managed package and is not checked at plan time; the create-time check still runs.

The first pass of a replacement always has a non-null prior state, so the marker is written in the same run.
This also covers resources created before the upgrade or while strict mode was off, which have no marker in
state yet.

**Limit: tainted objects.** For a tainted object, Terraform plans the replacement as a plain create: null prior
state and no private data. No marker exists and the provider cannot tell this from a fresh create, so the
plan-time check fails with "already exists". This is an accepted, documented limitation. The error detail
suggests `terraform untaint` followed by `-replace`, which takes the normal replan path. Auto-taint is rare
here: the envelope returns before setting state when a write or read-after-write fails, so a failed create
leaves no state rather than a tainted object.

The create-time check ignores the marker on purpose. In destroy-then-create the old object is already deleted,
so the check passes. In `create_before_destroy` the old object still exists, so the create fails by design. The
envelope's Create, and the helper `index` calls from its own Create, clear the key, so it does not persist in
the new object's private state. On Update plans the
marker is persisted with the state's private data; this is harmless and invisible to users.

*Alternative considered:* the planned resource identity (`PriorIdentity`). Rejected: only resources that
implement resource identity have one, which is few here.

### D6. Adoption opt-ins skip both checks

A model-level interface (`AdoptsExisting() bool`) lets a resource say that its configuration explicitly
adopts an existing object. `kibana_data_view` returns its existing `override` value and `elasticsearch_index`
returns its `use_existing` value, so both the envelope `ModifyPlan` and the create-time helper that `index`
calls from its own Create (D3) skip the check. An unknown opt-in value at plan time skips the
plan-time check, and the create-time check then decides.

### D7. Diagnostics and fail-closed

- **Already exists** (error). The summary names the resource type and the object (`identity`, plus the space for
  Kibana). The detail explains that `strict_create` is enabled and the object exists on the cluster but not in
  this resource's state. It gives the exact import id to use, both as a `terraform import` argument and as an
  `import` block `id`.
- **Check failed** (error). If the existence read returns error diagnostics (unreachable, 401/403, 5xx), the
  operation fails. The read's diagnostics are attached, along with a summary saying that strict mode could not
  verify the object is absent. Nothing is written.
- **Import id.** By default the envelope builds it the way the resource builds its state id. For Elasticsearch
  this is the scoped client's composite id `<cluster_uuid>/<name>` (`ElasticsearchScopedClient.ID`). For Kibana
  it is the composite `<space_id>/<id>` rule. A resource whose `ImportState` expects another format implements an
  optional `StrictCreateImportID(...)` override on its model. Example: an id without a space prefix in the
  default space.

### D8. Native create-only mode for templates

The Elasticsearch `WriteRequest` gains a `StrictCreate bool` set by the envelope on Create when strict mode is
on. `KibanaWriteRequest` does not: no Kibana or Fleet API used here has a create-only mode. The index
template and component template write callbacks then send `create=true`. This
closes the race between the existence check and the write, with the API's own "already exists" error.

### D9. Families and imports

- All 89 resources receive a family in the first implementation PR (table below).
- **Fleet packages: existence is the global installation.** A package's installation is global and only its
  Kibana assets are per space (Context), so a check limited to the target space would let a create upgrade or
  downgrade a package another space uses. Both package resources therefore use an existence override (D3) that
  reads the package's global installation by name (installed version, and the space that installed it), and
  never pass on a lookup error.
  - `fleet_integration` (A) gains `ImportState`; its import id format is chosen at implementation. Its read
    looks a package up by name **and version** and is space-aware, so it cannot serve as the check. The
    override decides:
    - installed in the target space, at any version → "already exists", with the import id of the installed
      version and space;
    - installed only in other spaces, at a version other than the configured one → "already exists": the
      create would change that installation. The error names the installed version and space (no import id,
      see below);
    - installed only in other spaces, at the configured version, without `force` → absent: the create only adds
      the target space's assets and leaves the installation unchanged. This keeps the resource's one-resource-
      per-space pattern working under strict mode. With `force = true` the install would reinstall the
      package, so it counts as existing;
    - on a stack without space-aware Fleet, any installation counts as existing in the target.
    - An unset `space_id` (unknown in the plan) means the default space for both package resources, not an
      unknown identity: the plan-time check still runs.
    - The cross-space errors cannot be resolved by import (importing the other space's installation would plan
      a replacement into the configured space), so they carry no import id and tell the user to configure the
      installed version or to manage the package from the space that installed it.
  - `fleet_custom_integration` is A, not C: its package name and version come from the archive's manifest, and
    an upload over an installed package succeeds (Context). Its create-safe identity is the package name read
    from the manifest at `package_path` (the provider already parses manifests of zip and tar.gz archives),
    before any upload: in `ModifyPlan` when `package_path` is known, and again in Create. A manifest that cannot
    be read fails closed ("check failed"). Every upload reinstalls the package globally, so the override counts
    the package as existing when it is installed at any version in any space. It gains `ImportState`, with an
    import id naming the package name and version (and the space), format chosen at implementation; after
    import, the configuration's `package_path` has no recorded checksum, so the next plan is an in-place
    re-upload, not a create.
  - *Alternative considered:* any installation of the package, in any space, counts as existing for
    `fleet_integration` too. Rejected: the second resource of a multi-space configuration could then neither
    be created nor imported (the read is space-aware), although its create cannot change the installation.
- The provider documentation for strict mode states that packages Fleet installs by itself (`system`,
  `fleet_server`, …) must be imported.
- `kibana_stream` is A: built-in root streams are checked like any other object, and strict mode asks to import
  them (settled: no per-object exception).
- Spec placement. The strict-mode behaviour of every resource, including the off-envelope ones and the
  adoption opt-ins of `elasticsearch_index` and `kibana_data_view`, is stated once in the new
  `provider-strict-create` capability. Per-resource specs change only where a resource's own requirements change:
  `elasticsearch-index-template` and `elasticsearch-index-component-template` (`create=true`, D8), and
  `fleet-integration` and `fleet-custom-integration` (gain import support; existence is the global
  installation).

**Family table.** E = Elasticsearch envelope, K = Kibana envelope, — = off-envelope. "opt. id" = checked only when the
user-chosen id is set. Totals: A 25, B 39, C 10, D 15 (64 checked).

| Resource (`elasticstack_…`) | Family | Env. | Notes |
|---|---|---|---|
| elasticsearch_index | B | E | own Create and ModifyPlan; `use_existing` wins |
| elasticsearch_component_template | A | E | own ModifyPlan; `create=true` in strict mode |
| elasticsearch_security_api_key | C | E | own Create; server-generated key id |
| elasticsearch_data_stream | B | E | |
| elasticsearch_data_stream_lifecycle | D | E | setting on an existing stream |
| elasticsearch_index_lifecycle | A | E | |
| elasticsearch_index_template | A | E | own ModifyPlan; `create=true` in strict mode |
| elasticsearch_security_system_user | D | E | built-in users |
| elasticsearch_security_user | A | E | |
| elasticsearch_security_role | A | E | |
| elasticsearch_inference_endpoint | B | E | |
| elasticsearch_watch | A | E | |
| elasticsearch_cluster_settings | D | E | singleton |
| elasticsearch_script | A | E | |
| elasticsearch_logstash_pipeline | A | E | |
| elasticsearch_enrich_policy | B | E | |
| elasticsearch_synonym_set | A | E | |
| elasticsearch_connector | A | E | own ModifyPlan; opt. id |
| elasticsearch_query_ruleset | A | E | |
| elasticsearch_ingest_pipeline | A | E | |
| elasticsearch_security_role_mapping | A | E | |
| elasticsearch_index_alias | A | E | own ModifyPlan |
| elasticsearch_rollover_index_series | A | E | checked on its alias; adopts silently today |
| elasticsearch_index_mappings | D | E | attaches to an existing index |
| elasticsearch_index_settings | D | E | attaches to an existing index |
| elasticsearch_index_template_ilm_attachment | D | E | patches an `@custom` template |
| elasticsearch_ml_datafeed | B | E | |
| elasticsearch_ml_anomaly_detection_job | B | E | |
| elasticsearch_ml_calendar | B | E | to verify |
| elasticsearch_ml_calendar_event | C | E | own Create; server-generated event id |
| elasticsearch_ml_calendar_job | A | E | calendar/job association |
| elasticsearch_ml_filter | B | E | |
| elasticsearch_ml_trained_model_alias | A | E | `reassign` moves an alias silently today; to verify |
| elasticsearch_ml_job_state | D | E | state of an existing job |
| elasticsearch_ml_trained_model_deployment | B | E | |
| elasticsearch_ml_datafeed_state | D | E | state of an existing datafeed |
| elasticsearch_snapshot_lifecycle | A | E | |
| elasticsearch_snapshot_repository | A | E | |
| elasticsearch_transform | B | E | |
| elasticsearch_ccr_follower_index | B | E | |
| elasticsearch_ccr_auto_follow_pattern | A | E | |
| apm_agent_configuration | B | — | create without `overwrite`; to verify |
| apm_source_map | C | — | server-generated artifact id |
| kibana_import_saved_objects | D | — | one-shot import operation; own `overwrite` |
| kibana_alerting_rule | B | K | own ModifyPlan; opt. id; 409 today |
| kibana_alerting_v2_rule | B | K | own ModifyPlan; already strict |
| kibana_dashboard | A | K | opt. id (PUT upsert) |
| kibana_data_view | B | K | opt. id; create-safe identity; `override` wins; adopts silently today |
| kibana_default_data_view | D | K | per-space setting |
| kibana_synthetics_parameter | C | K | |
| kibana_synthetics_private_location | C | K | |
| kibana_synthetics_monitor | C | K | |
| kibana_action_connector | B | K | opt. id |
| kibana_agentbuilder_agent | B | K | to verify |
| kibana_agentbuilder_skill | B | K | to verify |
| kibana_agentbuilder_tool | B | K | to verify |
| kibana_agentbuilder_workflow | B | K | opt. id; to verify |
| kibana_case_field_definition | C | K | |
| kibana_case_template | C | K | |
| kibana_maintenance_window | C | K | |
| kibana_osquery_pack | C | K | to verify |
| kibana_osquery_saved_query | B | K | to verify |
| kibana_security_detection_rule | B | K | opt. id; existence override |
| kibana_slo | B | K | opt. id; create-safe identity |
| kibana_install_prebuilt_rules | D | K | own ModifyPlan; installs prebuilt content |
| kibana_security_enable_rule | D | K | acts on existing rules |
| kibana_security_list_item | B | K | opt. id |
| kibana_security_list | B | K | opt. id |
| kibana_security_list_data_streams | D | K | per-space singleton; 409 treated as success today |
| kibana_security_exception_list | B | K | opt. id; create-safe identity; existence override |
| kibana_security_exception_item | B | K | opt. id; existence override |
| kibana_security_entity_store_entity_link | A | K | provisional; to verify |
| kibana_security_role | B | K | already create-only |
| kibana_security_entity_store | D | K | per-space installation |
| kibana_security_entity_store_entity | B | K | |
| kibana_space | B | K | own ModifyPlan; create-safe identity; already strict; `default` space imported |
| kibana_stream | A | K | built-in root streams imported; to verify |
| kibana_tag | B | K | experimental; opt. id; already strict |
| fleet_agent_policy | B | — | own ModifyPlan; opt. id |
| fleet_integration | A | K | create-safe identity; gains ImportState; existence is the global installation; auto-installed packages imported |
| fleet_integration_policy | B | — | opt. id |
| fleet_custom_integration | A | K | own ModifyPlan; identity from the archive manifest; gains ImportState; existence is the global installation |
| fleet_elastic_defend_integration_policy | B | — | opt. id |
| fleet_managed_integration | B | K | opt. id |
| fleet_output | B | K | opt. id |
| fleet_agent_download_source | B | K | own ModifyPlan; opt. id |
| fleet_server_host | B | K | opt. id |
| fleet_space_settings | D | K | per-space settings |
| fleet_proxy | B | K | opt. id |

### D10. Testing strategy

- **Unit (entitycore).**
  - Envelope tests with fake callbacks cover the create-time and plan-time flows: strict on and off; each
    family; empty and unknown identity; unknown connection; the adoption opt-in; read error leading to fail
    closed; a successful lookup reporting not found leading to a normal create; and found leading to "already
    exists" with the expected import id.
  - They cover the create-safe identity hook and the existence override: with a getter that returns an unknown
    computed id and a hook that returns the configured id, both the plan-time and the create-time checks look
    up the configured id.
  - They also cover the marker: written with a prior state, matching identity skipped, different identity
    checked, and the marker cleared on Create.
- **Registry test (provider package).**
  - It follows `TestProviderEntities_ConnectionSchemas`: it walks every registered resource (experimental
    included) and fails if one does not implement `WithStrictCreateFamily` or returns the unset family.
  - Every A/B resource must implement `ImportState`.
  - The test also lists the A/B resources whose import format differs from the envelope default and asserts
    that each implements the import id override.
- **Wrappers that shadow `ModifyPlan`.** One test per wrapper guards the explicit call to the envelope's
  `ModifyPlan`, with an expectation that depends on the wrapper's family:
  - a checked wrapper (A or B): with strict mode on and an existing object, its plan fails;
  - an exempt wrapper (C or D; today `install_prebuilt_rules`): with strict mode on, no existence lookup is
    made and the plan is the same as with strict mode off.
  - Each test uses the cheapest level that runs the real wrapper's `ModifyPlan`: an `httptest` stub when the
    read callback can be pointed at one, otherwise an extra step in that resource's existing acceptance test.
    There are no new acceptance suites for this.
- **Configured identities.** For each resource of the identity audit (D3), a test with the user-chosen id
  configured and an existing object expects a plan error (plan time) and, for an object created between plan
  and apply, a create error (create time). The Fleet package tests include a package installed in another space
  at another version.
- **Acceptance (one per checked family, plus adoption and replacement).** Each test creates the object through
  the API in a `PreConfig`, then applies with `strict_create = true` and expects:
  - a plan error, and a create error (for objects created between plan and apply, or with identities only
    known at apply);
  - explicit adoption still working (`use_existing`);
  - a same-identity forced replacement planning and applying;
  - a resource created with strict mode off whose same-identity replacement plans under strict mode (the
    pre-upgrade case);
  - `create_before_destroy` with an unchanged identity failing at create.
  - a `-replace` of a managed object succeeding, and a tainted object failing the plan with the untaint /
    `-replace` hint.
  - The tests run on the existing Docker stack used by the acceptance suite.

## Risks / Trade-offs

- [A read callback turns a lookup error into "not found", or needs state-only fields to find the object] →
  the check would wrongly pass or wrongly fail. A successful response that does not contain the object is a
  valid "not found" (D3). → Each checked resource's read is reviewed when its family is enabled; acceptance
  tests per family; the create-time `create=true` (templates) or the API's own duplicate refusal (B) remains as
  a backstop.
- [A checked resource whose identity getter reads a computed attribute, now or in a future resource] → both
  checks are skipped on a fresh create. → The identity audit (D3) and its configured-identity tests; the
  per-family read review re-checks every getter.
- [A Fleet package is installed by another space at the configured version] → the create proceeds and only adds
  the target space's assets (D9); nothing of the existing installation changes. Verified on a local stack before
  the check ships.
- [A wrapper that shadows the envelope `ModifyPlan` forgets to call it, now or in a future resource] → the
  plan-time check is silently missing for that resource (the create-time check still runs). → One test per
  wrapper (D10); listed in Open Questions whether a generic guard is possible.
- [Terraform or OpenTofu stops passing planned private data into the replacement replan] → same-identity
  replacements would fail at plan time. → Behaviour stable since Terraform 1.0; covered by the replacement
  acceptance test on the CI Terraform version.
- [Plan-time reads add latency and API load] → one GET per resource being created, per plan, plus one at
  create; none for resources already in state; only when `strict_create = true`.
- [Credentials that may write but not read an object type] → the check fails closed with a 403. → Documented:
  strict mode needs read access to the objects it creates.
- [Race between check and write] → an object created in between is still overwritten by family A. → The
  create-time check narrows the window; templates use `create=true`; family B APIs refuse duplicates anyway.
- [`strict_create` set from a value unknown at plan time] → configuration fails. → Documented; users set a
  literal or a variable.
- [A tainted object replaced under strict mode fails the plan (D5)] → documented limitation; the error suggests
  `untaint` + `-replace`; covered by an acceptance scenario.
- [The private-state marker key name] → a key is permanent once released. → Namespaced key name; documented in
  code.
- [An in-place Update of `fleet_custom_integration` whose new archive names another package uploads it and
  uninstalls the old one; strict mode checks only creation, so an out-of-state package of that new name can
  still be overwritten] → accepted for this change (strict mode only affects creation, proposal); documented on
  the resource page; listed in Open Questions.
- [`create_before_destroy` with an unchanged identity fails under strict mode] → accepted, because today it
  overwrites and then deletes the object. → Documented on the provider page.

## Migration Plan

Default `false`: no change for existing configurations or state. Turning the setting on needs no state
migration; the replacement marker is written lazily (D5). Rollback is unsetting the attribute.

Delivery follows the settled order, each PR leaving the provider releasable:

1. **PR1.** This PR contains:
   - the provider attribute and the factory accessor;
   - the create-time check in `runGenericResourceWrite`;
   - the envelope `ModifyPlan` with the replacement marker;
   - the five Elasticsearch wrappers that call it;
   - the create-safe identity hook and the existence override in the shared flows (unused by Elasticsearch
     resources);
   - the family of all 89 resources and the registry test;
   - the check enabled on Elasticsearch families A and B (including `index`);
   - `create=true` for templates;
   - the documentation, which states the setting currently covers Elasticsearch resources.
2. **PR2.** The check on the Kibana envelope (Kibana and Fleet A/B resources). It adds the six Kibana-envelope
   wrappers, the create-safe identities and existence overrides of the identity audit (D3), the wiring of the
   existing `override` attribute of `kibana_data_view` into `AdoptsExisting()`, and `ImportState` on
   `fleet_integration` and `fleet_custom_integration` with their global-installation checks. It also updates the
   documentation, including the Fleet auto-installed packages.
3. **PR3.** The six off-envelope resources, through the shared helper, and the final documentation.

In PR1, the registry test names `fleet_integration` and `fleet_custom_integration` as its only temporary
exceptions to "A/B resources support import". This is harmless because Kibana-envelope resources are not checked
yet, and PR2 removes the exceptions when it adds the imports.

Until PR2 and PR3 ship, Kibana, Fleet and off-envelope resources keep today's behaviour even with
`strict_create = true`. The documentation says so explicitly.

## Open Questions

- The attribute's name (`strict_create`, or another name agreed in #5561).
- Family assignments to verify on a local stack:
  - `ml_calendar` (B);
  - the agentbuilder resources (agent, skill, tool: B; workflow: B with optional id). Their duplicate refusal is
    assumed, not read in code;
  - `apm_agent_configuration` (B);
  - osquery: `saved_query` B, `pack` C; the duplicate refusal is assumed;
  - `ml_trained_model_alias` (A);
  - built-in Kibana streams (A, import required);
  - `kibana_security_entity_store_entity_link` (provisionally A; duplicate behaviour not visible in code).
- Fleet package behaviours to confirm on a local stack (they do not change the families): that installing a
  package at its installed version from another space, without `force`, leaves the installation unchanged; and
  what an upload of an older version of an installed custom package does.
- Whether to add an environment variable fallback, if maintainers want one.
- Whether a generic guard (beyond per-wrapper tests) can ensure a wrapper's own `ModifyPlan` calls the
  envelope's.
- Is the cost of plan-time reads acceptable to maintainers? `elasticsearch_index_alias` already reads at plan
  time.
- The import id formats for `fleet_integration` and `fleet_custom_integration`.
- A same-identity replacement whose `elasticsearch_connection` / `kibana_connection` also changes to another
  cluster: the marker matches and the plan-time check is skipped (the create-time check still runs).
- Replacement edge cases beyond D5, if any appear in review (e.g. `moved` blocks combined with a replacement).
- Whether a `fleet_custom_integration` Update that switches to another package name should be checked as well,
  either by treating a package-name change as a replacement or by checking the new name on Update.
