# Design

## Context

The three resources run on the entitycore Elasticsearch envelope, which takes separate `Create` and `Update` write callbacks. Today each resource passes the same callback for both:

- `security_user` (`writeUser`) and `security_role` (`writeRole`) call the Put user / Put role API, which creates or replaces. The Elasticsearch security APIs have no create-only mode.
- `index_template` (`writeIndexTemplate`) calls the Put index template API without `create`, so it also creates or replaces. That API accepts `create=true`, in which case Elasticsearch rejects the request with a 400 `illegal_argument_exception` ("index template [<name>] already exists") when the name is taken.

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

**Index template: let Elasticsearch reject the duplicate.** On create, the template is written with `create=true`. A 400 `illegal_argument_exception` whose reason says the template already exists is mapped to the already-exists diagnostic; any other error is surfaced as today. This is atomic: Elasticsearch never replaces an existing template, even one created between plan and apply. The write callback keeps serving both create and update (REQ-013–REQ-016 require the shared `WriteFunc` and the update-only `allow_custom_routing` workaround) and selects `create=true` only when `req.Prior == nil`; the update request is byte-for-byte unchanged. The client layer gains a create variant of the Put index template call that reports "already exists" as a distinct result, so the resource does not parse error strings itself. The matching on the error reason is tested in the client package.

A get-then-put check for the template was rejected: `create=true` gives the same result without an extra request and without a race.

**Security user and role: split Create from Update.** The envelope gets a dedicated create callback for each resource. It computes the composite ID, reads the object with the existing Get user / Get role client call, and fails with the already-exists diagnostic if the object exists. Otherwise it delegates to the existing write function, which remains the update callback and keeps building the Put request (user password selection against `Config`/`Prior`, role ID preservation) exactly as today. Role version gates are declared on the model and enforced by the envelope before either callback runs, so they need nothing here. Following the repository layout, the create callbacks live in `create.go` next to the existing `update.go`.

Keeping one callback and branching on `req.Prior == nil`, as the index template does, was considered. Separate callbacks were chosen because that is what the maintainer asked for, and because the envelope already offers distinct `Create` and `Update` slots: the update path stays literally untouched. The index template keeps its single callback because its spec requires it and its create differs only by one request parameter.

**One diagnostic builder for the three resources.** A small helper in `internal/diagutil` (the package that owns shared, provider-wide diagnostic construction) builds the error from the resource type, a human-readable object kind ("security user", "security role", "index template"), the object name and the import ID. Summary: `<Object kind> "<name>" already exists`. Detail: the object exists on the cluster but not in the Terraform state; import it then apply again, with a `terraform import <resource_type>.<name> '<import_id>'` command and an `import { to = <resource_type>.<name>, id = "<import_id>" }` block; otherwise use a name that is not taken. The provider does not know the resource's address in the configuration, so the address uses a `<name>` placeholder, as the Kibana tag and space resources already do in their own "already exists" errors. The import ID is single-quoted in the shell command, as the Kibana tag error does, so that names with spaces or shell characters are copied safely.

The Kibana alerting v2 resources already have an `AlreadyExistsDiagnostic` helper. It is not reused because it lives in a Kibana package, its summary is specific to alerting v2, and it gives neither an `import` block nor a resource address. Generalising it would touch those resources, which is out of scope.

**Import ID.** The diagnostic uses `<cluster_uuid>/<name>`, computed with the same client call the create path already uses for `id`, which is the format each resource's import documentation and ImportState expect.

**Testing approach.** Unit tests cover, without a cluster, the diagnostic builder, the client's "already exists" classification, and each create and update callback against a stubbed Elasticsearch HTTP endpoint (the approach the role package already uses): existing object, missing object, failed lookup, and update. One acceptance test per resource, in its existing acceptance test file, creates the object through the API, expects the create to fail with the diagnostic and the import ID, imports with that ID, and checks that applying the matching configuration plans no changes. Existing create and update acceptance tests are unchanged.

## Risks / Trade-offs

- [User and role: an object created by someone else between the existence check and the PUT is still replaced] → Accepted: the window is one request long, the Elasticsearch security APIs offer no create-only write, and the change still removes the silent overwrite in every case where the object existed before the apply started. Detecting the race after the fact (the Put responses report whether the object was created, as the alerting v2 resources exploit) was not added: the object would already be overwritten, and it needs client changes beyond what the maintainer asked for. It can follow if needed.
- [Reserved users and roles (for example `elastic`, `superuser`) now fail with "already exists, import it" instead of Elasticsearch's "reserved" error] → Both fail before anything is written. Reserved users are managed by `elasticstack_elasticsearch_security_system_user`; no special case is added.
- [Elasticsearch could reword the index template "already exists" reason] → The classification falls back to the raw Elasticsearch error, which still fails the create without overwriting anything; only the friendlier message is lost. The client unit test pins the current wording.
- [Configurations that relied on create taking over an existing object now fail] → Intended behaviour change; the diagnostic gives the import ID and both import forms. See Migration Plan.
- [One extra GET per user or role create] → Negligible; create is rare compared with refresh.

## Migration Plan

No state migration. Resources already in state are unaffected. A configuration whose create now fails imports the object with the ID shown in the error (CLI or `import` block) and applies again. Rollback is a provider downgrade.
