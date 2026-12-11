# Spec Delta

## ADDED Requirements

### Requirement: Create-only write under strict create

When the provider's `strict_create` setting is enabled, the resource SHALL create a new component template with the Put component template API in create-only mode (`create=true`), so that Elasticsearch refuses to replace a template that already exists. Updates SHALL NOT use create-only mode. When `strict_create` is disabled, the create request SHALL be unchanged.

#### Scenario: Create under strict create

- **GIVEN** `strict_create = true`
- **AND** no component template `tpl` exists
- **WHEN** the resource creates `tpl`
- **THEN** the Put component template request is sent in create-only mode and the template is created

#### Scenario: Template appears between the check and the write

- **GIVEN** `strict_create = true`
- **AND** a component template `tpl` is created outside Terraform after the existence checks passed
- **WHEN** the resource sends its create request
- **THEN** Elasticsearch refuses it and the error is surfaced in Terraform diagnostics
- **AND** the existing template `tpl` is unchanged

#### Scenario: Update is not create-only

- **GIVEN** `strict_create = true`
- **AND** the component template `tpl` is managed in state
- **WHEN** an in-place change is applied
- **THEN** the Put component template request is not sent in create-only mode

#### Scenario: Strict create disabled

- **GIVEN** `strict_create` is unset
- **WHEN** the resource creates a component template
- **THEN** the request is not sent in create-only mode
