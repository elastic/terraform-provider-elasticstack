// Licensed to Elasticsearch B.V. under one or more contributor
// license agreements. See the NOTICE file distributed with
// this work for additional information regarding copyright
// ownership. Elasticsearch B.V. licenses this file to you under
// the Apache License, Version 2.0 (the "License"); you may
// not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing,
// software distributed under the License is distributed on an
// "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
// KIND, either express or implied.  See the License for the
// specific language governing permissions and limitations
// under the License.

package integration

import (
	"context"
	"fmt"

	"github.com/elastic/terraform-provider-elasticstack/generated/kbapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/asyncutils"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients/fleet"
	"github.com/elastic/terraform-provider-elasticstack/internal/entitycore"
	"github.com/elastic/terraform-provider-elasticstack/internal/utils/typeutils"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func createIntegration(
	ctx context.Context,
	client *clients.KibanaScopedClient,
	req entitycore.KibanaWriteRequest[integrationModel],
) (entitycore.KibanaWriteResult[integrationModel], diag.Diagnostics) {
	return writeIntegration(ctx, client, req)
}

func writeIntegration(
	ctx context.Context,
	client *clients.KibanaScopedClient,
	req entitycore.KibanaWriteRequest[integrationModel],
) (entitycore.KibanaWriteResult[integrationModel], diag.Diagnostics) {
	var diags diag.Diagnostics

	planModel := req.Plan
	fleetClient := client.GetFleetClient()

	name := planModel.Name.ValueString()
	version := planModel.Version.ValueString()

	scope := resolveSpaceScope(planModel.SpaceID)

	installOptions := fleet.InstallPackageOptions{
		Force:             planModel.Force.ValueBool(),
		Prerelease:        planModel.Prerelease.ValueBool(),
		IgnoreConstraints: planModel.IgnoreConstraints.ValueBool(),
	}

	if typeutils.IsKnown(planModel.IgnoreMappingUpdateErrors) {
		installOptions.IgnoreMappingUpdateErrors = planModel.IgnoreMappingUpdateErrors.ValueBoolPointer()
	}

	if typeutils.IsKnown(planModel.SkipDataStreamRollover) {
		installOptions.SkipDataStreamRollover = planModel.SkipDataStreamRollover.ValueBoolPointer()
	}

	if typeutils.IsKnown(planModel.AllowOutdatedVersion) {
		installOptions.AllowOutdatedVersion = planModel.AllowOutdatedVersion.ValueBoolPointer()
	}

	if typeutils.IsKnown(planModel.AcknowledgeBreakingChanges) {
		installOptions.AcknowledgeBreakingChanges = planModel.AcknowledgeBreakingChanges.ValueBoolPointer()
	}

	installOptions.SpaceID = scope.id

	installDiags := fleet.InstallPackage(ctx, fleetClient, name, version, installOptions)
	diags.Append(installDiags...)
	if diags.HasError() {
		return entitycore.KibanaWriteResult[integrationModel]{}, diags
	}

	// Poll via the configured space API path but treat global install status only.
	// Strict target-space detection is deferred to installInSpace's later wait.
	waitErr := waitForFleetIntegrationInstalled(ctx, fleetClient, name, version, scope)
	if waitErr != nil {
		diags.AddError(
			"Failed to install Fleet integration package",
			fmt.Sprintf("Package %s/%s did not reach an installed state: %s", name, version, waitErr.Error()),
		)
		return entitycore.KibanaWriteResult[integrationModel]{}, diags
	}

	pkg, getDiags := fleet.GetPackage(ctx, fleetClient, name, version, scope.id)
	diags.Append(getDiags...)
	if diags.HasError() {
		return entitycore.KibanaWriteResult[integrationModel]{}, diags
	}

	globallyInstalled := fleet.IsPackageInstalled(pkg)
	installedInTargetSpace := fleetPackageInstalledInSpace(pkg, scope.id)
	installedElsewhere := globallyInstalled && scope.id != "" && !installedInTargetSpace

	if installedElsewhere {
		spaceDiags := installInSpace(ctx, client, fleetClient, name, version, scope.id, planModel.Force.ValueBool())
		diags.Append(spaceDiags...)
		if diags.HasError() {
			return entitycore.KibanaWriteResult[integrationModel]{}, diags
		}
	}

	planModel.ID = types.StringValue(typeutils.HashedPackageID(name, version))

	if planModel.SpaceID.IsUnknown() {
		planModel.SpaceID = installedKibanaSpaceID(pkg)
	}

	return entitycore.KibanaWriteResult[integrationModel]{Model: planModel}, diags
}

func installedKibanaSpaceID(pkg *kbapi.KibanaHTTPAPIsGetPackageInfo) types.String {
	if pkg == nil || pkg.InstallationInfo == nil {
		return types.StringNull()
	}

	return typeutils.StringishPointerValue(pkg.InstallationInfo.InstalledKibanaSpaceId)
}

func installInSpace(ctx context.Context, client clients.MinVersionEnforceable, fleetClient *fleet.Client, name, version, spaceID string, force bool) diag.Diagnostics {
	var diags diag.Diagnostics

	spaceAware, versionDiags := supportsSpaceAwareIntegration(ctx, client, spaceID)
	diags.Append(versionDiags...)
	if diags.HasError() {
		return diags
	}

	if !spaceAware {
		diags.AddWarning(
			"Package already installed in a different space",
			fmt.Sprintf("Package %s/%s is already installed in a different space. Kibana assets may not be available in space %s "+
				"because the server does not support space-aware asset installation.", name, version, spaceID),
		)
		return diags
	}

	installDiags := fleet.InstallKibanaAssets(ctx, fleetClient, name, version, spaceID, force)
	diags.Append(installDiags...)
	if diags.HasError() {
		return diags
	}

	waitErr := waitForFleetIntegrationInstalledInSpace(ctx, fleetClient, name, version, spaceScope{id: spaceID})
	if waitErr != nil {
		diags.AddError(
			"Failed to install Fleet integration package",
			fmt.Sprintf("Package %s/%s did not reach an installed state in space %s: %s", name, version, spaceID, waitErr.Error()),
		)
	}

	return diags
}

func waitForFleetIntegrationInstalled(ctx context.Context, fleetClient *fleet.Client, name, version string, scope spaceScope) error {
	return waitForFleetIntegrationInstalledState(ctx, fleetClient, name, version, scope, fleet.IsPackageInstalled)
}

func waitForFleetIntegrationInstalledInSpace(ctx context.Context, fleetClient *fleet.Client, name, version string, scope spaceScope) error {
	return waitForFleetIntegrationInstalledState(ctx, fleetClient, name, version, scope, func(pkg *kbapi.KibanaHTTPAPIsGetPackageInfo) bool {
		return fleetPackageInstalledInSpace(pkg, scope.id)
	})
}

func waitForFleetIntegrationInstalledState(
	ctx context.Context,
	fleetClient *fleet.Client,
	name, version string,
	scope spaceScope,
	installed func(*kbapi.KibanaHTTPAPIsGetPackageInfo) bool,
) error {
	return asyncutils.WaitForStateTransition(ctx, "fleet integration", typeutils.HashedPackageID(name, version), func(ctx context.Context) (bool, error) {
		pkg, getDiags := fleet.GetPackage(ctx, fleetClient, name, version, scope.id)
		if getDiags.HasError() {
			return false, fmt.Errorf("failed to read package installation status: %v", getDiags)
		}
		if pkg == nil {
			return false, nil
		}

		if installed(pkg) {
			return true, nil
		}

		if fleet.IsPackageInstallFailed(pkg) {
			return false, fmt.Errorf("package %s/%s installation failed", name, version)
		}

		return false, nil
	})
}
