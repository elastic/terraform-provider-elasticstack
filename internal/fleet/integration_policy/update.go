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

package integrationpolicy

import (
	"context"
	"fmt"

	"github.com/elastic/terraform-provider-elasticstack/internal/entitycore"
	fleetutils "github.com/elastic/terraform-provider-elasticstack/internal/fleet"
	"github.com/elastic/terraform-provider-elasticstack/internal/utils/typeutils"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
)

func (r *integrationPolicyResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var planModel integrationPolicyModel
	var stateModel integrationPolicyModel

	diags := req.Plan.Get(ctx, &planModel)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	diags = req.State.Get(ctx, &stateModel)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	client, diags := r.Client().GetKibanaClient(ctx, planModel.KibanaConnection)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	fleetClient := client.GetFleetClient()

	resp.Diagnostics.Append(entitycore.EnforceVersionRequirements(ctx, client, &planModel)...)
	if resp.Diagnostics.HasError() {
		return
	}

	feat, diags := resolveIntegrationPolicyFeatures(ctx, client)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	body, diags := planModel.toAPIModel(ctx, feat)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	policyID := planModel.PolicyID.ValueString()

	// Read the existing spaces from state to avoid updating in a space where it's not yet visible
	spaceID, diags := fleetutils.GetOperationalSpaceFromState(ctx, req.State)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Update using the operational space from STATE
	// The API will handle adding/removing policy from spaces based on space_ids in body.
	// The simplified update drops input- and stream-level config written by
	// Kibana or other Kibana features (e.g. Osquery packs), so it is
	// snapshotted first and written back afterwards.
	policy, restoreDiags, diags := updatePackagePolicyPreservingInputConfig(ctx, fleetClient, policyID, spaceID, body)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	// The simplified update has been applied even when writing the config back
	// failed. Report that only after the state and the private secret state
	// below have been saved from its response, so they match the server.
	defer func() { resp.Diagnostics.Append(restoreDiags...) }()

	diags = HandleReqRespSecrets(ctx, body, policy, resp.Private)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	stateHadInput := inputsConfigured(stateModel.Inputs)
	planHadInput := inputsConfigured(planModel.Inputs)
	plannedInputs := planModel.Inputs
	plannedVarsJSON := planModel.VarsJSON

	if policy.Package == nil {
		resp.Diagnostics.AddError(
			"Missing package information",
			fmt.Sprintf("The integration policy '%s' does not contain package information.", policyID),
		)
		return
	}

	pkg, diags := getPackageInfo(ctx, fleetClient, policy.Package.Name, policy.Package.Version, spaceID)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	diags = planModel.populateFromAPI(ctx, pkg, policy, false)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// If state didn't have input configured, ensure we don't add it now
	if !stateHadInput && !planHadInput {
		planModel.Inputs = inputsWhenUnconfigured(plannedInputs)
	}

	// After Update, the framework keeps planned values that are semantically
	// equal to the new ones, but only when Update reports no error. Do the same
	// when restoring the config failed, so that the state saved with that error
	// is the state a successful update saves and the next plan is empty.
	if restoreDiags.HasError() {
		resp.Diagnostics.Append(keepSemanticallyEqualPlannedValues(ctx, &planModel, plannedInputs, plannedVarsJSON)...)
	}

	diags = resp.State.Set(ctx, planModel)
	resp.Diagnostics.Append(diags...)
}

// keepSemanticallyEqualPlannedValues sets the inputs and vars_json of model,
// read back from the API, to their planned values where the two are
// semantically equal, as the framework does after a successful Update. A
// planned value that is not fully known is never used, since state cannot
// hold unknown values.
func keepSemanticallyEqualPlannedValues(ctx context.Context, model *integrationPolicyModel, plannedInputs InputsValue, plannedVarsJSON VarsJSONValue) diag.Diagnostics {
	var diags diag.Diagnostics
	if isFullyKnown(ctx, plannedInputs) && typeutils.IsKnown(model.Inputs) {
		equal, d := plannedInputs.MapSemanticEquals(ctx, model.Inputs)
		diags.Append(d...)
		if equal {
			model.Inputs = plannedInputs
		}
	}
	if isFullyKnown(ctx, plannedVarsJSON) && typeutils.IsKnown(model.VarsJSON) {
		equal, d := plannedVarsJSON.StringSemanticEquals(ctx, model.VarsJSON)
		diags.Append(d...)
		if equal {
			model.VarsJSON = plannedVarsJSON
		}
	}
	return diags
}

// isFullyKnown reports whether v is not null and holds no unknown value at any
// depth.
func isFullyKnown(ctx context.Context, v attr.Value) bool {
	if v.IsNull() {
		return false
	}
	tfValue, err := v.ToTerraformValue(ctx)
	return err == nil && tfValue.IsFullyKnown()
}
