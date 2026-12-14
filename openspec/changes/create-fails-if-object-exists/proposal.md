# Proposal

## Why

Creating `elasticstack_elasticsearch_security_user`, `elasticstack_elasticsearch_security_role` or `elasticstack_elasticsearch_index_template` when an object with the same name already exists on the cluster, but is absent from the Terraform state, silently replaces that object ([#5561](https://github.com/elastic/terraform-provider-elasticstack/issues/5561)). The plan only says "1 to add", yet the apply overwrites the existing definition: a user's password is reset and its other fields are dropped, a role's privileges are replaced rather than merged, and a template's mappings and aliases are lost.

This breaks the expectation that the plan describes what the apply will do. It happens in routine operations: after a `terraform state rm`, a state move between configurations, a lost state, or when two configurations target the same cluster. The Terraform convention is that a create never takes over an existing object, and that adopting one is an explicit `terraform import`.

## What Changes

- **BREAKING** (bug fix): creating one of the three resources fails when an object with the same name already exists on the cluster and is not in the Terraform state. For the index template, Elasticsearch itself refuses the create, so the existing template is never replaced. For the user and the role, the provider checks for the object just before writing it, so an existing object is left unchanged unless it is created by someone else between that check and the write.
- The error says that the object exists on the cluster but not in the Terraform state, names the resource type and the object, and gives the exact import ID, both in a `terraform import` command and in an `import` block. The three resources report it in the same way.
- After importing the object, applying the same configuration behaves as an ordinary update.
- Update, read, delete and import of the three resources are unchanged.

Non-goals:

- No plan-time check: the existence check happens when the create is applied, not when it is planned.
- No provider-level setting or opt-in: the safe behaviour is the default.
- No change to any other resource, and no classification of other resources. Other resources with the same problem can be fixed the same way when they are reported.
- No automatic adoption of an existing object (no "use existing" option).
- No change to the `elasticstack_elasticsearch_security_user`, `elasticstack_elasticsearch_security_role` and `elasticstack_elasticsearch_index_template` data sources.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `elasticsearch-security-user`: create fails with an "already exists, import it" error when the user already exists; create and update are no longer one shared behaviour.
- `elasticsearch-security-role`: create fails with an "already exists, import it" error when the role already exists.
- `elasticsearch-index-template`: create fails with an "already exists, import it" error when the index template already exists.

## Impact

- `internal/elasticsearch/security/user`, `internal/elasticsearch/security/role` and `internal/elasticsearch/index/template`: create paths, with unit and acceptance tests.
- Index template client calls in `internal/clients/elasticsearch`.
- A shared error builder so the three messages stay consistent.
- `openspec/specs/elasticsearch-security-user`, `elasticsearch-security-role` and `elasticsearch-index-template`.
- Users: a configuration that relied on create taking over an existing user, role or index template now fails on apply. Migration: import the object (`terraform import` or an `import` block, with the ID given in the error), then apply. Existing state is unaffected: resources already in state keep updating as before.
