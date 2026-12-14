# Tasks

## 1. Creating an index template over an existing one fails with an import hint

- [x] 1.1 A shared already-exists diagnostic in `internal/diagutil` names the resource type, the object kind and name, says the object exists on the cluster but not in the Terraform state, and gives the import ID in a `terraform import` command and an `import` block (REQ-050); verified by unit tests on summary and detail
- [x] 1.2 Index template create asks Elasticsearch to reject an existing name: it creates a missing template as before and reports that rejection as the already-exists diagnostic with the `<cluster_uuid>/<name>` import ID, while other create errors and the update request are unchanged (REQ-049, REQ-050); verified by unit tests on the client's error classification and on the write callback against a stubbed Elasticsearch
- [x] 1.3 Acceptance test in `internal/elasticsearch/index/template/acc_test.go`: a template created through the API makes the create fail with "already exists" and the import ID, then import and an apply of the same configuration plan no changes; passes against a local Elastic Stack 9.5.5

## 2. Creating a security role over an existing one fails with an import hint

- [x] 2.1 Security role create looks the role up first and creates a missing role as before, fails with the already-exists diagnostic and the `<cluster_uuid>/<name>` import ID when it exists, surfaces a failed lookup, and never sends the Put role request in either case; update keeps the current Put without a lookup (REQ-040, REQ-041); verified by unit tests against a stubbed Elasticsearch
- [x] 2.2 Acceptance test in `internal/elasticsearch/security/role/acc_test.go`: a role created through the API makes the create fail with "already exists" and the import ID, then import and an apply of the same configuration plan no changes; passes against a local Elastic Stack 9.5.5

## 3. Creating a security user over an existing one fails with an import hint

- [x] 3.1 Security user create looks the user up first and creates a missing user as before, fails with the already-exists diagnostic and the `<cluster_uuid>/<username>` import ID when it exists, surfaces a failed lookup, and never sends the Put user request in either case; update keeps the current Put, password handling included, without a lookup (REQ-010–REQ-012, REQ-019, REQ-020); verified by unit tests against a stubbed Elasticsearch
- [x] 3.2 Acceptance test in `internal/elasticsearch/security/user/acc_test.go`: a user created through the API makes the create fail with "already exists" and the import ID and keeps its original password, then import, an apply that creates nothing, and a plan after it with no changes; passes against a local Elastic Stack 9.5.5

## 4. Integration checks

- [x] 4.1 The provider builds, `go vet` and the unit tests of the touched packages pass, lint passes, and `openspec validate --strict` reports nothing for this change beyond the length warnings of the two existing requirements copied whole under MODIFIED
