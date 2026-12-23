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

package output

import (
	"context"

	"github.com/elastic/terraform-provider-elasticstack/internal/clients"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients/fleet"
	"github.com/elastic/terraform-provider-elasticstack/internal/entitycore"
	"github.com/hashicorp/terraform-plugin-framework/diag"
)

func updateOutput(ctx context.Context, client *clients.KibanaScopedClient, req entitycore.KibanaWriteRequest[outputModel]) (entitycore.KibanaWriteResult[outputModel], diag.Diagnostics) {
	var diags diag.Diagnostics
	planModel := req.Plan

	fleetClient := client.GetFleetClient()

	sec, d := resolveOutputSecretsSupport(ctx, client)
	diags.Append(d...)
	if diags.HasError() {
		return entitycore.KibanaWriteResult[outputModel]{}, diags
	}

	body, d := planModel.toAPIUpdateModel(ctx, sec)
	diags.Append(d...)
	if diags.HasError() {
		return entitycore.KibanaWriteResult[outputModel]{}, diags
	}

	outputID := planModel.OutputID.ValueString()

	spaceID := req.SpaceID
	if req.Prior != nil {
		spaceID = req.Prior.GetSpaceID().ValueString()
	}

	if !sec.removalClears {
		current, d := fleet.GetOutput(ctx, fleetClient, outputID, spaceID)
		diags.Append(d...)
		diags.Append(checkRemovedStoredValues(ctx, current, planModel)...)
		if diags.HasError() {
			return entitycore.KibanaWriteResult[outputModel]{}, diags
		}
	}

	output, d := fleet.UpdateOutput(ctx, fleetClient, outputID, spaceID, body)
	diags.Append(d...)
	if diags.HasError() {
		return entitycore.KibanaWriteResult[outputModel]{}, diags
	}

	diags.Append(planModel.populateFromAPI(ctx, output)...)
	if diags.HasError() {
		return entitycore.KibanaWriteResult[outputModel]{}, diags
	}

	return entitycore.KibanaWriteResult[outputModel]{Model: planModel}, diags
}
