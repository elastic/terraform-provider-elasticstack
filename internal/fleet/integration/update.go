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

	"github.com/elastic/terraform-provider-elasticstack/internal/clients"
	"github.com/elastic/terraform-provider-elasticstack/internal/entitycore"
	"github.com/hashicorp/terraform-plugin-framework/diag"
)

func updateIntegration(
	ctx context.Context,
	client *clients.KibanaScopedClient,
	req entitycore.KibanaWriteRequest[integrationModel],
) (entitycore.KibanaWriteResult[integrationModel], diag.Diagnostics) {
	if req.Prior != nil && installInputsUnchanged(req.Plan, *req.Prior) {
		model := req.Plan
		model.ID = model.GetResourceID()
		return entitycore.KibanaWriteResult[integrationModel]{Model: model}, nil
	}

	return writeIntegration(ctx, client, req)
}

// installInputsUnchanged reports whether an update can skip the install request.
// AcknowledgeBreakingChanges is left out because Fleet only checks it when the
// version changes. KibanaConnection is compared because it can point at another
// cluster.
func installInputsUnchanged(plan, prior integrationModel) bool {
	return plan.Version.Equal(prior.Version) &&
		plan.SpaceID.Equal(prior.SpaceID) &&
		plan.KibanaConnection.Equal(prior.KibanaConnection) &&
		plan.Force.Equal(prior.Force) &&
		plan.Prerelease.Equal(prior.Prerelease) &&
		plan.IgnoreMappingUpdateErrors.Equal(prior.IgnoreMappingUpdateErrors) &&
		plan.SkipDataStreamRollover.Equal(prior.SkipDataStreamRollover) &&
		plan.IgnoreConstraints.Equal(prior.IgnoreConstraints) &&
		plan.AllowOutdatedVersion.Equal(prior.AllowOutdatedVersion)
}
