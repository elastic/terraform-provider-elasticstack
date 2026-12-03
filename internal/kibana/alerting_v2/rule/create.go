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

package rule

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

const ruleNoun = "rule"

func createRule(ctx context.Context, client *clients.KibanaScopedClient, req entitycore.KibanaWriteRequest[Model]) (entitycore.KibanaWriteResult[Model], diag.Diagnostics) {
	plan := req.Plan
	spaceID := req.SpaceID
	generatedID := !typeutils.IsKnown(plan.RuleID)
	ruleID := plan.RuleID.ValueString()
	if generatedID {
		ruleID = uuid.NewString()
	}
	importID := clients.CompositeIDValue(spaceID, ruleID).ValueString()

	state, diags := utils.GuardedCreate(ctx, importID, generatedID, utils.CreateOps[Model]{
		Noun: ruleNoun,
		Exists: func(ctx context.Context) (bool, diag.Diagnostics) {
			existing, d := kibanaoapi.GetAlertingV2Rule(ctx, client.GetKibanaOapiClient(), spaceID, ruleID)
			return existing != nil, d
		},
		Put: func(ctx context.Context) (bool, bool, diag.Diagnostics) {
			created, ambiguous, _, d := putRule(ctx, client, spaceID, ruleID, plan)
			return created, ambiguous, d
		},
		Read: func(ctx context.Context) (Model, bool, diag.Diagnostics) {
			return readRule(ctx, client, ruleID, spaceID, plan)
		},
		Delete: func(ctx context.Context) diag.Diagnostics {
			return kibanaoapi.DeleteAlertingV2Rule(ctx, client.GetKibanaOapiClient(), spaceID, ruleID)
		},
	})
	if diags.HasError() {
		return entitycore.KibanaWriteResult[Model]{}, diags
	}

	// GuardedCreate owns the read-after-write, replacing the envelope's.
	return entitycore.KibanaWriteResult[Model]{Model: state, SkipReadAfterWrite: true}, diags
}

// putRule issues the create-or-replace write. created reports an HTTP 201
// (created) rather than 200 (replaced); ambiguous reports a transport error, so
// the caller can tell "the rule may have been committed" from a definitive
// failure. A body-mapping error happens before any request, so both are false.
func putRule(ctx context.Context, client *clients.KibanaScopedClient, spaceID, ruleID string, plan Model) (created bool, ambiguous bool, written Model, diags diag.Diagnostics) {
	body, bodyDiags := plan.toAPIPutBody(ctx)
	diags.Append(bodyDiags...)
	if diags.HasError() {
		return false, false, plan, diags
	}

	created, ambiguous, putDiags := kibanaoapi.PutAlertingV2Rule(ctx, client.GetKibanaOapiClient(), spaceID, ruleID, body)
	// Prefix the write diagnostics with the composite id, as readRule does, so
	// a failed write still names the rule to import.
	diags.Append(withCompositeID(putDiags, spaceID, ruleID)...)
	if diags.HasError() {
		return created, ambiguous, plan, diags
	}

	plan.ID, plan.SpaceID = clients.CompositeIdentityValues(spaceID, ruleID)
	plan.RuleID = types.StringValue(ruleID)
	return created, ambiguous, plan, diags
}
