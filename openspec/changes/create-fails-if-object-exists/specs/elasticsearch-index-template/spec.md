## MODIFIED Requirements

### Requirement: Index template CRUD APIs (REQ-001–REQ-004)

The resource SHALL use the Elasticsearch Put index template API to create and update index templates ([docs](https://www.elastic.co/guide/en/elasticsearch/reference/current/indices-put-template.html)). The resource SHALL use the Elasticsearch Get index template API to read index templates ([docs](https://www.elastic.co/guide/en/elasticsearch/reference/current/indices-get-template.html)). The resource SHALL use the Elasticsearch Delete index template API to delete index templates ([docs](https://www.elastic.co/guide/en/elasticsearch/reference/current/indices-delete-template.html)). When Elasticsearch returns a non-success status for create, update, read, or delete requests (other than not found on read, and other than the rejection of a create because the template already exists, which REQ-049 reports with its own diagnostic), the resource SHALL surface the API error to Terraform diagnostics.

#### Scenario: API errors surfaced

- GIVEN a failing Elasticsearch response (other than 404 on read)
- WHEN the provider processes the response
- THEN diagnostics SHALL include the API error

#### Scenario: Already-exists rejection on create

- GIVEN Elasticsearch rejects a create because an index template with the same name already exists
- WHEN the provider processes the response
- THEN diagnostics SHALL contain the already-exists diagnostic of REQ-050 instead of the raw API error

## ADDED Requirements

### Requirement: Create fails when the index template already exists (REQ-049)

On create, the resource SHALL ask Elasticsearch to create the index template only if no template with the configured `name` exists, so that an existing template is never replaced, even one that appears between plan and apply. When Elasticsearch rejects the create for that reason, create SHALL fail with the error diagnostic of REQ-050 instead of the raw API error. Update SHALL keep replacing the template as before.

#### Scenario: Create over an existing index template fails

- GIVEN an index template `repro` exists in Elasticsearch
- AND no resource in the Terraform state manages it
- WHEN a configuration that creates `elasticstack_elasticsearch_index_template` with `name = "repro"` is applied
- THEN the apply SHALL fail with the error diagnostic of REQ-050
- AND the index patterns, mappings, aliases and other fields of `repro` SHALL be unchanged
- AND the resource SHALL NOT be added to the Terraform state

#### Scenario: Create of a new index template

- GIVEN no index template `repro` exists in Elasticsearch
- WHEN a configuration that creates `elasticstack_elasticsearch_index_template` with `name = "repro"` is applied
- THEN the index template SHALL be created
- AND `id` in state SHALL equal `<cluster_uuid>/repro`

#### Scenario: Import then apply

- GIVEN a create failed because the index template `repro` already exists
- WHEN the index template is imported with the import ID given in the error diagnostic
- AND the configuration is applied again
- THEN the apply SHALL succeed and update the index template in place
- AND when the configuration matches the existing index template, a plan after that apply SHALL show no changes

#### Scenario: Update replaces the template definition

- GIVEN an index template managed by this resource and present in state
- WHEN a change to its index patterns is applied
- THEN the provider SHALL replace the template definition as before
- AND the apply SHALL succeed

#### Scenario: Other create errors are unchanged

- GIVEN Elasticsearch rejects a create for a reason other than an existing template with the same name
- WHEN the create is applied
- THEN the Elasticsearch error SHALL appear in Terraform diagnostics as before

### Requirement: Already-exists diagnostic (REQ-050)

When create fails because the index template already exists, the error diagnostic SHALL name the resource type `elasticstack_elasticsearch_index_template` and the template name, SHALL state that the template exists on the cluster but not in the Terraform state, and SHALL give the import ID `<cluster_uuid>/<template_name>` both in a `terraform import` command and as the `id` of an `import` block.

#### Scenario: Diagnostic content

- GIVEN the cluster UUID is `abc123`
- AND an index template `repro` exists in Elasticsearch but not in the Terraform state
- WHEN a create of `elasticstack_elasticsearch_index_template` with `name = "repro"` fails
- THEN the diagnostic summary SHALL say that the index template `repro` already exists
- AND the diagnostic detail SHALL say that it exists on the cluster but not in the Terraform state
- AND the detail SHALL contain a `terraform import` command for an `elasticstack_elasticsearch_index_template` address with the import ID `abc123/repro`
- AND the detail SHALL contain an `import` block whose `id` is `"abc123/repro"`
