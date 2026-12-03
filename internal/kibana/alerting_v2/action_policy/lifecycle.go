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

package actionpolicy

import (
	"context"

	"github.com/elastic/terraform-provider-elasticstack/internal/clients"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients/kibanaoapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/entitycore"
	"github.com/elastic/terraform-provider-elasticstack/internal/kibana/alerting_v2/utils"
	"github.com/elastic/terraform-provider-elasticstack/internal/utils/typeutils"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func createActionPolicy(ctx context.Context, client *clients.KibanaScopedClient, req entitycore.KibanaWriteRequest[Model]) (entitycore.KibanaWriteResult[Model], diag.Diagnostics) {
	plan := req.Plan
	spaceID := req.SpaceID
	generatedID := !typeutils.IsKnown(plan.ActionPolicyID)
	policyID := plan.ActionPolicyID.ValueString()
	if generatedID {
		policyID = uuid.NewString()
	}
	importID := clients.CompositeIDValue(spaceID, policyID).ValueString()

	state, diags := utils.GuardedCreate(ctx, importID, generatedID, utils.CreateOps[Model]{
		Noun: actionPolicyNoun,
		Exists: func(ctx context.Context) (bool, diag.Diagnostics) {
			existing, d := kibanaoapi.GetAlertingV2ActionPolicy(ctx, client.GetKibanaOapiClient(), spaceID, policyID)
			return existing != nil, d
		},
		Put: func(ctx context.Context) (bool, bool, diag.Diagnostics) {
			created, ambiguous, _, d := putActionPolicy(ctx, client, spaceID, policyID, plan)
			return created, ambiguous, d
		},
		Read: func(ctx context.Context) (Model, bool, diag.Diagnostics) {
			return readActionPolicy(ctx, client, policyID, spaceID, plan)
		},
		Delete: func(ctx context.Context) diag.Diagnostics {
			return kibanaoapi.DeleteAlertingV2ActionPolicy(ctx, client.GetKibanaOapiClient(), spaceID, policyID)
		},
	})
	if diags.HasError() {
		return entitycore.KibanaWriteResult[Model]{}, diags
	}

	// GuardedCreate owns the read-after-write, replacing the envelope's.
	return entitycore.KibanaWriteResult[Model]{Model: state, SkipReadAfterWrite: true}, diags
}

func updateActionPolicy(ctx context.Context, client *clients.KibanaScopedClient, req entitycore.KibanaWriteRequest[Model]) (entitycore.KibanaWriteResult[Model], diag.Diagnostics) {
	created, _, written, diags := putActionPolicy(ctx, client, req.SpaceID, req.WriteID, req.Plan)
	if diags.HasError() {
		return entitycore.KibanaWriteResult[Model]{}, diags
	}
	if created {
		importID := clients.CompositeIDValue(req.SpaceID, req.WriteID).ValueString()
		diags.AddError(
			"Alerting v2 action policy was recreated",
			"The action policy \""+importID+"\" was deleted outside Terraform after the plan was produced, and this update recreated it with a new created_at. "+
				"Run a new plan to reconcile the state with the recreated action policy.",
		)
		return entitycore.KibanaWriteResult[Model]{}, diags
	}

	return entitycore.KibanaWriteResult[Model]{Model: written}, diags
}

// putActionPolicy issues the create-or-replace write. created reports an HTTP
// 201 (created) rather than 200 (replaced); ambiguous reports a transport
// error. A body-mapping error happens before any request, so both are false.
func putActionPolicy(ctx context.Context, client *clients.KibanaScopedClient, spaceID, policyID string, plan Model) (created bool, ambiguous bool, written Model, diags diag.Diagnostics) {
	body, bodyDiags := plan.toAPIPutBody(ctx)
	diags.Append(bodyDiags...)
	if diags.HasError() {
		return false, false, plan, diags
	}

	created, ambiguous, putDiags := kibanaoapi.PutAlertingV2ActionPolicy(ctx, client.GetKibanaOapiClient(), spaceID, policyID, body)
	diags.Append(utils.WithCompositeID(putDiags, actionPolicyNoun, spaceID, policyID)...)
	if diags.HasError() {
		return created, ambiguous, plan, diags
	}

	plan.ID, plan.SpaceID = clients.CompositeIdentityValues(spaceID, policyID)
	plan.ActionPolicyID = types.StringValue(policyID)
	return created, ambiguous, plan, diags
}

func readActionPolicy(ctx context.Context, client *clients.KibanaScopedClient, resourceID, spaceID string, model Model) (Model, bool, diag.Diagnostics) {
	var diags diag.Diagnostics

	policy, getDiags := kibanaoapi.GetAlertingV2ActionPolicy(ctx, client.GetKibanaOapiClient(), spaceID, resourceID)
	diags.Append(utils.WithCompositeID(getDiags, actionPolicyNoun, spaceID, resourceID)...)
	if diags.HasError() || policy == nil {
		return model, false, diags
	}

	diags.Append(utils.WithCompositeID(model.populateFromAPI(ctx, policy), actionPolicyNoun, spaceID, resourceID)...)
	if diags.HasError() {
		return model, false, diags
	}

	model.ID, model.SpaceID = clients.CompositeIdentityValues(spaceID, resourceID)
	model.ActionPolicyID = types.StringValue(resourceID)
	return model, true, diags
}
