# Spec Delta

## ADDED Requirements

### Requirement: Factory carries the strict-create setting

The provider SHALL resolve the `strict_create` provider attribute once during configuration and the `*clients.ProviderClientFactory` SHALL expose the resolved value to every resource. A null value SHALL resolve to disabled; an unknown value SHALL be a configuration error. Resource-level `elasticsearch_connection` and `kibana_connection` blocks SHALL NOT change it. A factory built through the external entry point used by `xpprovider` SHALL expose the value from the configuration it receives.

#### Scenario: Setting enabled in the provider block

- **GIVEN** the provider block sets `strict_create = true`
- **WHEN** a resource asks the configured factory whether strict create is enabled
- **THEN** the factory reports it enabled

#### Scenario: Setting unset

- **GIVEN** the provider block does not set `strict_create`
- **WHEN** a resource asks the configured factory whether strict create is enabled
- **THEN** the factory reports it disabled

#### Scenario: Resource-level connection does not change the setting

- **GIVEN** the provider block sets `strict_create = true`
- **AND** a resource configures its own `elasticsearch_connection` block
- **WHEN** that resource asks whether strict create is enabled
- **THEN** the factory reports it enabled

#### Scenario: Unknown value rejected at configuration

- **GIVEN** the `strict_create` value is unknown during provider configuration
- **WHEN** the provider configures
- **THEN** configuration returns an error diagnostic stating that `strict_create` must be known at plan time
- **AND** no factory is handed to resources
