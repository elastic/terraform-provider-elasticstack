# Proposal

## Why

Creating a resource whose object already exists on the cluster, but not in the Terraform state (an
**out-of-state object**), silently replaces that object: the plan says `1 to add`, the apply reports
`Creation complete`, and the previous definition is gone. For `elasticstack_elasticsearch_security_user` this
resets the user's password; for roles and index templates it drops privileges, mappings and aliases. A
reproduction on 0.17.0 is in [#5561](https://github.com/elastic/terraform-provider-elasticstack/issues/5561).

Out-of-state objects are routine: `terraform state rm`, `state mv` or a re-import after an incident are everyday
operations, and several Terraform configurations often manage objects on one shared cluster. Terraform's core
promise is that the plan is the contract: reviewing it is enough to apply safely. A plan that shows a creation
for an object that will in fact be overwritten breaks that promise, and plan review can no longer catch the
mistake. Nothing in the provider today lets a user rule this out.

Create-or-update is the natural semantics of the Elasticsearch APIs and stays the provider's default. The goal
is an opt-in mode that follows Terraform's own model: a create never takes over an existing object, and
**adoption** is always explicit (by import, or by an existing resource-level opt-in). The provider already
behaves this way for `elasticstack_elasticsearch_index` with `use_existing`, and other providers do it generally
(e.g. azurerm's "A resource with the ID ... already exists - to be managed via Terraform this resource needs to
be imported into the State").

## What Changes

- New optional provider-level boolean attribute `strict_create`, default `false` (the name is open to discussion
  in #5561). When unset or `false`, behaviour is unchanged. There is no environment variable for it.
- With `strict_create = true`, creating a resource first runs an **existence check** for the object it is about
  to create:
  - at **plan time**, when the resource has no prior state and its object's identity is already known, so the
    plan itself fails and nothing is applied;
  - again at **create time**, which covers identities only known at apply and objects created between plan and
    apply.
- If the object exists, the operation fails with an error naming the resource type, the object, and the exact
  `terraform import` ID to use. The existing object's content is never compared with the configuration.
- The object checked is the one the configuration names (e.g. a space's `space_id`, a data view's id, the
  package named in a custom integration's archive manifest), even where the resource's own `id` is only known
  after create.
- If the existence check itself cannot conclude (cluster unreachable, 403, 5xx), the operation fails rather
  than assume the object is absent (fail closed). A lookup that succeeds without finding the object proves
  absence.
- A Fleet package is installed once for the whole stack, with per-space assets: strict mode never lets a create
  upgrade, downgrade or reinstall a package installed out of state, whatever space installed it. Adding a
  package's assets to another space at the installed version, which changes nothing of the installation, still
  proceeds.
- Replacing an object the resource already manages is not an adoption: a planned replacement that keeps the
  object's identity never fails the plan-time check, and a destroy-then-create replacement creates normally.
  A `create_before_destroy` replacement that keeps the same identity fails at create time, by design: today it
  overwrites the object and the old instance's delete then removes it. This is documented. A replacement of an
  object marked with `terraform taint` is indistinguishable from a fresh create for the provider and fails the
  plan-time check; `-replace` is the supported way to replace under strict mode.
- An explicit resource-level adoption opt-in (`use_existing` on `elasticstack_elasticsearch_index`, `override`
  on `elasticstack_kibana_data_view`) keeps precedence over `strict_create`.
- Where the API has a native create-only mode, strict mode uses it as well (index templates and component
  templates are created with `create=true`).
- Every resource is assigned once to a family, by how its object's identity is chosen, and a test fails when a
  resource has no family, so new resources cannot skip the decision:
  - **A**: user-chosen key, create-or-update API (users, roles, role mappings, templates, ILM policies, ingest
    pipelines, Fleet packages including custom integrations, …): checked;
  - **B**: user-chosen key, the API already refuses duplicates (indices, data streams, ML jobs, transforms, most
    Kibana and Fleet objects created with a provided ID, …): checked as well, so the failure moves to plan time
    with the same message;
  - **C**: server-generated identity (API keys, …): nothing to check;
  - **D**: objects that pre-exist by nature, and singletons (`security_system_user`, cluster settings, index
    settings, per-space settings, …): exempt.
- A checked resource (A or B) that cannot be imported today gains import support, since strict mode's error
  points users to `terraform import`. Such a resource is never exempted, as that would bring back the silent
  overwrite.
- Non-goals:
  - changing the default create-or-update behaviour;
  - allowing a create when the existing object matches the configuration;
  - per-object exceptions such as the Kibana `default` space; under strict mode such objects are imported;
  - new resource-level adoption opt-ins beyond `use_existing` and `override`;
  - data sources, ephemeral resources and actions, which do not create objects.
- Open questions are listed in `design.md`: the attribute's name, a few family assignments and Fleet package
  behaviours to verify, the cost of plan-time reads, whether to add an environment variable if maintainers want
  one, the import id formats of the two Fleet package resources, and replacement edge cases beyond the rule
  above.

## Capabilities

### New Capabilities

- `provider-strict-create`: the `strict_create` provider setting; the existence check at plan time and create
  time; the replacement rule; the "already exists" and "check failed" errors; precedence of resource-level
  adoption opt-ins; import support for checked resources; and the rule that every resource belongs to exactly
  one family A–D.

### Modified Capabilities

- `entitycore-resource-envelope`: the Elasticsearch resource envelope runs the existence check before create
  and the plan-time check for resources without prior state, both inactive unless `strict_create` is enabled.
- `entitycore-kibana-resource-envelope`: the same for the Kibana resource envelope, which Kibana and Fleet
  resources use.
- `provider-client-factory`: the provider client factory carries the `strict_create` setting to resources.
- `elasticsearch-index-template`: under strict mode the template is created with the API's create-only mode.
- `elasticsearch-index-component-template`: under strict mode the component template is created with the API's
  create-only mode.
- `fleet-integration`: the resource supports `terraform import`, so that strict mode's "import it" error can be
  followed; under strict mode its existence check considers the package's installation in every space (see
  `design.md`, D9).
- `fleet-custom-integration`: the resource supports `terraform import`; under strict mode it is checked against
  the package named in its archive, installed at any version in any space. With `fleet-integration`, these are
  the only checked resources without import today.

## Impact

- **Users**: none unless they set `strict_create = true`. With it, plans that would silently overwrite an
  out-of-state object fail and point to `terraform import`. Checked resources make one extra read per resource
  being created, at plan time and again at create time; resources already in state make none.
  `create_before_destroy` replacements with an unchanged identity fail under strict mode.
- **Coverage during rollout**: the work ships in several releases; until the last one, `strict_create` checks
  only part of the resources (Elasticsearch first), and the documentation says which.
- **Provider configuration**: `strict_create` is the provider block's first top-level attribute outside the
  connection blocks.
- **Shared resource code**: the Elasticsearch and Kibana resource envelopes. Resources not built on the shared
  envelopes get the same behaviour individually.
- **Resources**: every resource receives a family; checked resources need their identity from the
  configuration, at plan time where possible, and import support where missing; a few Kibana resources whose
  own `id` is computed get a configuration-based identity for the checks; index and component templates use
  `create=true` in strict mode.
- **Tests**: a classification test over every registered resource, envelope unit tests, and one acceptance
  test per checked family (object created through the API, then with `strict_create = true`: plan error,
  create error, explicit adoption still works).
- **Documentation**: the provider index page (the new attribute, its behaviour and the `create_before_destroy`
  interaction) and regenerated docs.
