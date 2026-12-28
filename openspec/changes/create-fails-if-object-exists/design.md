# Design

## Context

The three resources run on the entitycore Elasticsearch envelope, which takes separate `Create` and `Update` write callbacks. Today each resource passes the same callback for both:

- `security_user` (`writeUser`) and `security_role` (`writeRole`) call the Put user / Put role API, which creates or replaces. The Elasticsearch security APIs have no create-only mode.
- `index_template` (`writeIndexTemplate`) calls the Put index template API without `create`, so it also creates or replaces. That API accepts `create=true`, in which case Elasticsearch rejects the request with a 400 `illegal_argument_exception` when the name is taken. Elasticsearch uses the same error type for invalid templates.

All three resources import a `<cluster_uuid>/<name>` ID through `ImportStatePassthroughID` (REQ-006 user, REQ-007 role, REQ-005–REQ-008 template), and their create paths already compute that composite ID from the live cluster UUID.

## Goals / Non-Goals

**Goals:**

- A create of any of the three resources never modifies an existing object (see proposal.md, Why).
- The three resources report an existing object with the same diagnostic shape, carrying the exact import ID.
- Update, read, delete and import code paths stay as they are.

**Non-Goals:**

- No plan-time existence check (`ModifyPlan`), no provider setting, no change to any other resource (proposal.md, Non-goals).
- No change to the envelope (`entitycore`) itself.

## Decisions

**Index template: let Elasticsearch reject the duplicate.** On create, the template is written with `create=true`. On a 400 `illegal_argument_exception`, the template is looked up with the existing Get index template client call: only when it is there is the rejection mapped to the already-exists diagnostic. When it is not there, or the lookup fails, the original Elasticsearch error is surfaced (with the lookup error, if any). Any other error is surfaced as today. Matching the text of the error reason was rejected as too fragile: Elasticsearch could reword it. This is atomic: Elasticsearch never replaces an existing template, even one created between plan and apply. The write callback keeps serving both create and update (REQ-013–REQ-016 require the shared `WriteFunc` and the update-only `allow_custom_routing` workaround) and selects `create=true` only when `req.Prior == nil`; the update request is byte-for-byte unchanged. The client layer gains a create variant of the Put index template call that reports "already exists" as a distinct result, so the resource does not inspect errors itself. The classification of the error status and type is tested in the client package.

A get-then-put check for the template was rejected: `create=true` never replaces an existing template, with no race. The lookup only runs after a rejection, to tell an existing template from an invalid one.

**Security user and role: check in the shared write callback.** Each resource keeps its single write callback for `Create` and `Update`. `entitycore.WriteRequest` already tells the callback which operation it is: when `req.Prior == nil` (create), the callback reads the object with the existing Get user / Get role client call after computing the composite ID, and fails with the already-exists diagnostic if the object exists. Otherwise it builds the Put request (user password selection against `Config`/`Prior`, role ID preservation) exactly as today. On update, the check is skipped. Role version gates are declared on the model and enforced by the envelope before the callback runs, so they need nothing here.

Separate create callbacks, using the envelope's distinct `Create` and `Update` slots, were considered and dropped in review: branching on `req.Prior == nil` is the existing pattern (the index template does the same), and it needs no extra file.

**One diagnostic builder for the three resources.** A small helper in `internal/diagutil` (the package that owns shared, provider-wide diagnostic construction) builds the error from the resource type, a human-readable object kind ("security user", "security role", "index template"), the object name and the import ID. Summary: `<Object kind> "<name>" already exists`. Detail: `terraform import <resource_type>.<name> '<import_id>'`, the import ID single-quoted (an inner single quote written as `'\''`) so that the shell passes it through unchanged, for example a name containing `$`. The message is kept short on purpose, as asked in review. The provider does not know the resource's address in the configuration, so the address uses a `<name>` placeholder, as the Kibana tag and space resources already do in their own "already exists" errors. Each resource declares its Terraform type name as a constant in `resource.go`: the envelope sets the type name only in `Metadata`, from the provider type name, and does not pass it to the write callbacks.

The Kibana alerting v2 resources already have an `AlreadyExistsDiagnostic` helper. It is not reused because it lives in a Kibana package, its summary is specific to alerting v2, and it gives no resource address. Generalising it would touch those resources, which is out of scope.

**Import ID.** The diagnostic uses `<cluster_uuid>/<name>`, computed with the same client call the create path already uses for `id`, which is the format each resource's import documentation and ImportState expect.

**Testing approach.** Unit tests cover, without a cluster, the diagnostic builder, the client's error classification, and each write callback against a stubbed Elasticsearch HTTP endpoint (the approach the role package already uses), as table tests in the existing `write_test.go` files. User and role: existing object, missing object, failed lookup, and update (no lookup). Index template: created, exists (400 then a lookup that finds it), a 400 for a template that is not there, and another error. One acceptance test per resource, in its existing acceptance test file, creates the object through the API, expects the create to fail with the diagnostic and the import ID, imports with that ID, and checks that applying the matching configuration plans no changes. Existing create and update acceptance tests are unchanged.

## Risks / Trade-offs

- [User and role: an object created by someone else between the existence check and the PUT is still replaced] → Accepted: the window is one request long, the Elasticsearch security APIs offer no create-only write, and the change still removes the silent overwrite in every case where the object existed before the apply started. Detecting the race after the fact (the Put responses report whether the object was created, as the alerting v2 resources exploit) was not added: the object would already be overwritten, and it needs client changes beyond what the maintainer asked for. It can follow if needed.
- [Reserved users and roles (for example `elastic`, `superuser`) now fail with "already exists, import it" instead of Elasticsearch's "reserved" error] → Both fail before anything is written. Reserved users are managed by `elasticstack_elasticsearch_security_system_user`; no special case is added.
- [Index template: the template is deleted between the rejected create and the lookup] → The original Elasticsearch error is surfaced instead of the already-exists diagnostic; the create still fails without overwriting anything.
- [One extra GET after an index template create rejected with `illegal_argument_exception`] → Only on a failing create.
- [Configurations that relied on create taking over an existing object now fail] → Intended behaviour change; the diagnostic gives the `terraform import` command with the import ID. See Migration Plan.
- [One extra GET per user or role create] → Negligible; create is rare compared with refresh.

## Migration Plan

No state migration. Resources already in state are unaffected. A configuration whose create now fails imports the object with the ID shown in the error (with `terraform import` or an `import` block) and applies again. Rollback is a provider downgrade.
