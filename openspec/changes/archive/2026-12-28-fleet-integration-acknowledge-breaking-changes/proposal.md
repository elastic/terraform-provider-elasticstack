## Why

Since 9.5.7, Fleet rejects a package upgrade whose changelog range includes breaking changes unless the install request sends `acknowledge_breaking_changes: true`. `force` does not bypass the check. `elasticstack_fleet_integration` cannot send the field, so such upgrades fail with HTTP 400 (`breaking_changes_not_acknowledged`) and must be completed outside Terraform.

The generated client already has `KibanaHTTPAPIsInstallPackageFromRegistryRequest.AcknowledgeBreakingChanges`, so no `kbapi` regeneration is needed.

## What Changes

- Add an Optional `acknowledge_breaking_changes` bool to `elasticstack_fleet_integration`, used by create and update.
- Send the field only when it is configured, and require Kibana 9.5.7 or higher when it is.

## Capabilities

### Modified Capabilities

- `fleet-integration`: Adds the Optional `acknowledge_breaking_changes` attribute. Configurations that never set it are unchanged.

## Impact

- **Code**: `internal/fleet/integration/`, `internal/clients/fleet/packages.go`.
- **Docs**: `docs/resources/fleet_integration.md` and the resource example.
- **Compatibility**: Additive. The request body is unchanged when the attribute is unset.
