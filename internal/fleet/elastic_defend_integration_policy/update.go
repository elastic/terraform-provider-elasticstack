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

package elasticdefendintegrationpolicy

import (
	"context"

	fleetclient "github.com/elastic/terraform-provider-elasticstack/internal/clients/fleet"
	"github.com/elastic/terraform-provider-elasticstack/internal/entitycore"
	fleetutils "github.com/elastic/terraform-provider-elasticstack/internal/fleet"
	"github.com/hashicorp/terraform-plugin-framework/resource"
)

func (r *elasticDefendIntegrationPolicyResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var planModel elasticDefendIntegrationPolicyModel
	var stateModel elasticDefendIntegrationPolicyModel

	diags := req.Plan.Get(ctx, &planModel)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	client, diags := r.Client().GetKibanaClient(ctx, planModel.KibanaConnection)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	diags = req.State.Get(ctx, &stateModel)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(entitycore.EnforceVersionRequirements(ctx, client, &planModel)...)
	if resp.Diagnostics.HasError() {
		return
	}

	fleetClient := client.GetFleetClient()

	policyID := stateModel.PolicyID.ValueString()

	// Load private state to get artifact_manifest and version
	ps, diags := loadPrivateState(ctx, req.Private)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Use the operational space from STATE (not plan) to avoid 404s during space transitions
	spaceID, diags := fleetutils.GetOperationalSpaceFromState(ctx, req.State)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Build and send the update request with the typed policy payload
	priorAdvanced, d := advancedSettingsMapFromTerraform(ctx, stateModel.AdvancedSettings)
	resp.Diagnostics.Append(d...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Fetch the stored policy so OS blocks the configuration leaves out are sent
	// back as Kibana holds them.
	storedPolicy, d := fetchStoredPolicyData(ctx, fleetClient, policyID, spaceID)
	resp.Diagnostics.Append(d...)
	if resp.Diagnostics.HasError() {
		return
	}

	updateReq, diags := buildFinalizeRequest(ctx, &planModel, priorAdvanced, storedPolicy, ps)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	// ID is passed as the URL path parameter to UpdateDefendPackagePolicy

	// Do not use the version token from private state for normal updates.
	// Kibana may perform background processing on the document (e.g. agent
	// policy assignment reconciliation) between our Read and Update, making
	// the stored version stale. The version token is only needed for the
	// initial create finalize step where we transition from bootstrap to
	// the full typed policy. Omitting it here lets Kibana apply the update
	// with last-write-wins semantics, matching the generic integration_policy
	// resource behaviour.
	updateReq.Version = nil

	_, diags = fleetclient.UpdateDefendPackagePolicy(ctx, fleetClient, policyID, spaceID, updateReq)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// The PUT response does not include spaceIds, so do a GET to retrieve the
	// full policy state (including spaceIds and the server-managed artifact_manifest).
	policy, diags := fleetclient.GetDefendPackagePolicy(ctx, fleetClient, policyID, spaceID)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if policy == nil {
		resp.Diagnostics.AddError(
			"Defend policy not found after update",
			"The policy was updated but could not be retrieved (HTTP 404). This is unexpected; the policy may have been deleted externally.",
		)
		return
	}

	// Refresh private state from the GET response
	newPS := extractPrivateStateFromResponse(policy)
	resp.Diagnostics.Append(savePrivateState(ctx, resp.Private, newPS)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Populate state from the API response
	diags = populateModelFromAPI(ctx, &planModel, policy)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, planModel)...)
}
