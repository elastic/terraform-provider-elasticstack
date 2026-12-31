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

	"github.com/elastic/terraform-provider-elasticstack/internal/clients/kibanaoapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/entitycore"
	"github.com/elastic/terraform-provider-elasticstack/internal/kibana/alerting_v2/utils"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
)

var (
	_ resource.Resource                = newResource()
	_ resource.ResourceWithConfigure   = newResource()
	_ resource.ResourceWithImportState = newResource()
)

type Resource struct {
	*entitycore.KibanaResource[Model]
	*entitycore.KibanaSpaceImporter
}

func newResource() *Resource {
	return &Resource{
		KibanaResource: entitycore.NewKibanaResource[Model](
			entitycore.ComponentKibana,
			"alerting_v2_action_policy",
			entitycore.KibanaResourceOptions[Model]{
				Schema: getSchema,
				Read:   readActionPolicy,
				Delete: entitycore.SimpleKibanaDelete[Model](kibanaoapi.DeleteAlertingV2ActionPolicy),
				Create: createActionPolicy,
				Update: updateActionPolicy,
			},
		),
		KibanaSpaceImporter: entitycore.NewKibanaSpaceImporter(path.Root("id"), path.Root("space_id"), path.Root("action_policy_id")),
	}
}

// NewResource is a helper function to simplify the provider implementation.
func NewResource() resource.Resource {
	return newResource()
}

// ImportState requires an id of the form <space_id>/<action_policy_id> with
// both segments present, validated before any attribute is seeded.
func (r *Resource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	composite, ok := utils.ParseImportID(req.ID)
	if !ok {
		resp.Diagnostics.Append(utils.InvalidImportIDDiagnostic("action_policy_id", "my-policy", req.ID))
		return
	}
	r.SeedState(ctx, resp, req.ID, composite)
}

// actionPolicyNoun names the entity in shared Alerting v2 diagnostics.
const actionPolicyNoun = "action policy"
