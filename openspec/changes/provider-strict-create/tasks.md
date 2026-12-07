# Tasks

Groups 1–5 form the first implementation PR, groups 6–7 the second (Kibana and Fleet), group 8 the third
(off-envelope resources). See `design.md`, Migration Plan.

## 1. (PR1) Users can set `strict_create` and every resource reports its family

- [ ] 1.1 Add the optional `strict_create` boolean to the provider schema and `config.ProviderConfiguration`. Expose the resolved value through a `ProviderClientFactory` accessor (`xpprovider` included). An unknown value is a configuration error. Verify with unit tests for true, false, null and unknown, and for a resource-level connection block not changing the value (`provider-client-factory` delta).
- [ ] 1.2 Add the strict-create family to `ElasticsearchResourceOptions` and `KibanaResourceOptions`, the `WithStrictCreateFamily` interface on both envelopes, and the same interface on the six off-envelope resources. Assign every one of the 89 resources the family in the `design.md` table. Verify with envelope unit tests that the configured family is reported.
- [ ] 1.3 Add a registry test in `provider/`, modelled on the connection-schema coverage test. It fails when a registered resource (experimental included) has no family, or when an A/B resource lacks `ImportState`; `fleet_integration` is a named temporary exception until group 7. It also asserts the import-id override on the Elasticsearch A/B resources whose import format differs from the envelope default (task 2.3 provides them; the Kibana and Fleet list is added in 6.2). Verify that it passes, and that it fails when a family is removed.
- [ ] 1.4 Document the attribute on the provider index page: what it does, its default, that it must be known at plan time, and that this release checks Elasticsearch resources only. Verify the regenerated docs show it.

## 2. (PR1) Creating an Elasticsearch A/B resource over an out-of-state object fails at apply

- [ ] 2.1 Add the create-time existence check to the shared write path: it runs only on Create, under strict mode, for families A and B, when the identity is non-empty and the model does not opt into adoption. It uses the resource's read callback. Verify with entitycore unit tests covering found, not found, read error, strict off, empty optional identity, unset family and the adoption opt-in (`entitycore-resource-envelope` delta).
- [ ] 2.2 Produce the "already exists" and "check failed" diagnostics with the content `provider-strict-create` requires, and the default Elasticsearch import id (`<cluster_uuid>/<identity>`) with its per-model override. Verify with unit tests on the diagnostic content and the import id.
- [ ] 2.3 Implement the import-id override on every Elasticsearch A/B resource whose `ImportState` does not accept `<cluster_uuid>/<identity>` (e.g. those using a custom or composite importer). Verify with a unit test per override that the id produced is the one its `ImportState` accepts.
- [ ] 2.4 Make `elasticsearch_index` run the same create-time check from its own Create, skipped when `use_existing` is true (index model implements `AdoptsExisting()`). Verify with unit tests of the index create path.
- [ ] 2.5 Review the read callback of every Elasticsearch A/B resource for existence-check use: it must find the object from the planned model and identity alone (no state-only fields), and report not found only on a 404. Fix the callback, or give the resource an existence override, where it does not. Verify with a unit or acceptance check for each resource that needed a change, and list the reviewed resources in the PR description.
- [ ] 2.6 Verify on a local stack the uncertain Elasticsearch families, `ml_calendar` (B) and `ml_trained_model_alias` (A), before their check ships. Update the family table and the resources' families if they change. Verify that the registry test still passes.
- [ ] 2.7 Add a family A acceptance test (`elasticsearch_security_user`): create the user through the API, then apply with `strict_create = true` and an identity only known at apply; expect the create error and the user unchanged. Add a fail-closed case where the lookup is forbidden. Add a step that imports the object with the id given by the error and then plans no create. Verify that all pass on the acceptance stack.

## 3. (PR1) Planning an Elasticsearch A/B resource over an out-of-state object fails, and same-identity replacements still plan

- [ ] 3.1 Implement `ModifyPlan` on the Elasticsearch envelope with the plan-time flow of design D4: it skips on unknown or empty identity, unknown connection, a destroy plan, adoption or an unknown opt-in value, and C/D families, and fails on found, on a read error, or on an unset family. Verify with entitycore unit tests for each branch.
- [ ] 3.2 Record the managed identity in private state when planning with a prior state. Skip the plan-time check when it matches a null-prior plan, check when it differs, and clear it in Create (including `index`'s own Create). Verify with unit tests, including a resource whose state has no recorded identity yet (created before strict mode).
- [ ] 3.3 Make `index`, `component_template`, `index_template`, `index_alias` and `connector` call the envelope's `ModifyPlan` first from their own. Verify with one test per wrapper that a strict plan over an existing object fails. Use the cheapest level that runs the real wrapper: an httptest stub if the read callback can point at it, otherwise an extra step in that resource's existing acceptance test.
- [ ] 3.4 Add acceptance tests on `elasticsearch_security_user` (A) and `elasticsearch_index` (B). Each test expects a plan error for an out-of-state object, `use_existing` adoption working, and a same-name forced replacement planning and applying, including for an index created with strict mode off. It also expects a rename onto an existing out-of-state name to fail, `-replace` to succeed, a tainted index to fail the plan with the untaint/`-replace` hint, and `create_before_destroy` with an unchanged name to fail at create. Verify that all pass on the acceptance stack.
- [ ] 3.5 Document the plan-time check, the replacement behaviour, the `create_before_destroy` and taint limitations, and the read access strict mode needs, on the provider index page. Verify the regenerated docs.

## 4. (PR1) C and D Elasticsearch resources are unaffected by strict mode

- [ ] 4.1 Verify, with acceptance steps under `strict_create = true`, that a family C resource (`elasticsearch_security_api_key`) and a family D resource (`elasticsearch_cluster_settings`) plan and apply exactly as without it. Verify also that importing, refreshing and destroying a checked resource behave as with strict mode off.

## 5. (PR1) Index and component templates are created in create-only mode under strict mode

- [ ] 5.1 Tell write callbacks about strict create on Create through the Elasticsearch `WriteRequest`, and report it off on Update. Verify with an envelope unit test for Create and for Update.
- [ ] 5.2 Send `create=true` on create from the index template and component template write callbacks when the write request reports strict create, and never on update. Verify with unit tests on the request built for create and update, strict on and off (both template spec deltas).
- [ ] 5.3 Add an acceptance step showing that a template created between the existence checks and the write is refused by Elasticsearch and left unchanged, or, if that race cannot be staged, that a create-only request to an existing template is refused. Verify that it passes on the acceptance stack.

## 6. (PR2) Kibana and Fleet A/B resources fail on out-of-state objects at plan and at apply

- [ ] 6.1 Add the create-time check and `ModifyPlan` with the replacement marker (resource id plus space) to the Kibana envelope, sharing the generic flows of groups 2 and 3. The default import id is `<space_id>/<id>`. Verify with entitycore unit tests mirroring groups 2 and 3, including an empty optional id, an unknown space and a replacement into another space (`entitycore-kibana-resource-envelope` delta).
- [ ] 6.2 Implement the import-id override on every Kibana and Fleet A/B resource whose `ImportState` does not accept `<space_id>/<id>` (plain-id importers, optional space prefix). Add them to the registry test's override list. Verify with a unit test per override that the id produced is accepted by its `ImportState`.
- [ ] 6.3 Review the read callback of every Kibana and Fleet A/B resource for existence-check use, as in 2.5. Verify the same way.
- [ ] 6.4 Make `alerting_rule`, `alerting_v2_rule`, `space`, `install_prebuilt_rules`, `fleet_custom_integration` and `fleet_agent_download_source` call the envelope's `ModifyPlan` first from their own. Verify with one test per wrapper at the cheapest level, as in 3.3.
- [ ] 6.5 Wire the existing `override` attribute of `kibana_data_view` into `AdoptsExisting()`. Verify with acceptance steps: with `override` the existing data view is adopted; without it the plan fails and the view is not read back.
- [ ] 6.6 Verify on a local stack the uncertain Kibana and Fleet families listed in design Open Questions: agentbuilder, osquery, built-in Kibana streams, `fleet_custom_integration` and `entity_store_entity_link`. Update the family table and any family that changes. Verify that the registry test still passes.
- [ ] 6.7 Add Kibana acceptance tests: for a family B resource with an optional id (e.g. `kibana_slo`), a plan error when the id is set to an existing object and no check when the id is unset; for `elasticstack_kibana_space` with `space_id = "default"`, a plan error asking to import it. Update the provider docs to cover Kibana and Fleet. Verify the tests pass and the docs regenerate.

## 7. (PR2) `fleet_integration` can be imported and is checked under strict mode

- [ ] 7.1 Add `ImportState` to `fleet_integration`, with an import id naming the package, version and space where applicable. Remove its exception from the registry test. Verify with acceptance steps: import an installed package (default and non-default space) and plan no change, and get an error for a missing package and for a malformed id (`fleet-integration` delta).
- [ ] 7.2 Make `fleet_integration`'s existence check find the package by name (and space) at any installed version, through the per-resource existence override, with the installed version in the error's import id. Verify with an acceptance step: a package installed at another version fails the strict plan and is not upgraded.
- [ ] 7.3 Document, in the strict-mode section of the provider docs and on the resource page, that packages Fleet installs by itself (`system`, `fleet_server`, …) must be imported under strict mode. Verify the regenerated docs.

## 8. (PR3) Off-envelope resources follow strict mode

- [ ] 8.1 Expose the create-time and plan-time checks as a shared entitycore helper. Call it from the Create and `ModifyPlan` of `apm_agent_configuration`, `fleet_agent_policy`, `fleet_integration_policy` and `fleet_elastic_defend_integration_policy` (adding a `ModifyPlan` where missing), after reviewing their reads as in 2.5. Verify with unit tests of the helper's create-time and plan-time paths (found, not found, read error), and an acceptance step per checked resource where the plan fails over an existing object.
- [ ] 8.2 Verify `apm_agent_configuration`'s family (B) on a local stack before its check ships. Update the family table if it changes, and verify that the registry test still passes.
- [ ] 8.3 Update the provider docs to state that strict mode covers all resources. Verify the regenerated docs.

## Workflow follow-up

- Archive the change after the last implementation PR (group 8) is merged.
- Verify the archived specs and remove the `TBD` purpose placeholders this change touches if review asks for it.
