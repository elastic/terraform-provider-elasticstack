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

package inferenceendpoint

import (
	"context"
	"fmt"
	"strings"

	"github.com/elastic/terraform-provider-elasticstack/internal/clients"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients/elasticsearch"
	"github.com/elastic/terraform-provider-elasticstack/internal/entitycore"
	"github.com/hashicorp/terraform-plugin-framework/diag"
)

func updateInferenceEndpoint(ctx context.Context, client *clients.ElasticsearchScopedClient, req entitycore.WriteRequest[Data]) (entitycore.WriteResult[Data], diag.Diagnostics) {
	var diags diag.Diagnostics
	plan := req.Plan
	resourceID := req.WriteID

	// From 9.5.0 Elasticsearch rejects an update that carries service settings
	// it cannot update in place, so only the changed ones are sent. Earlier
	// versions need the complete object: they require the service's secret
	// whenever service_settings is present.
	//
	// Reading the version needs the monitor cluster privilege, which a
	// credential limited to managing inference endpoints does not have. When
	// the version cannot be read the complete object is sent, the request this
	// resource sent before it needed the version, so such updates keep working
	// on the versions that accept it.
	onlyChangedServiceSettings, versionDiags := client.EnforceMinVersion(ctx, MinVersionPartialServiceSettingsUpdate)
	if versionDiags.HasError() {
		onlyChangedServiceSettings = false
	}

	update, modelDiags := plan.toUpdateModel(ctx, req.Prior, onlyChangedServiceSettings)
	diags.Append(modelDiags...)
	if diags.HasError() {
		return entitycore.WriteResult[Data]{Model: plan}, diags
	}

	if len(update.ServiceSettings) == 0 && len(update.TaskSettings) == 0 && update.ChunkingSettings == nil {
		// Nothing the Update API can change, and it rejects an empty request.
		return entitycore.WriteResult[Data]{Model: plan}, diags
	}

	diags.Append(elasticsearch.UpdateInferenceEndpoint(ctx, client, resourceID, plan.TaskType.ValueString(), update)...)
	if diags.HasError() {
		if versionDiags.HasError() {
			diags.AddWarning(
				"Unable to determine the Elasticsearch version",
				"The update carried the complete service_settings because the Elasticsearch version could not be read. "+
					"Elasticsearch 9.5.0 and later reject that request with an error about settings unknown to the service. "+
					"If that is the error reported for this update, grant the `monitor` cluster privilege, which reading the version requires, "+
					"so that only the changed settings are sent. "+
					fmt.Sprintf("The version lookup failed with: %s", diagnosticsSummary(versionDiags)),
			)
		}
		return entitycore.WriteResult[Data]{Model: plan}, diags
	}

	return entitycore.WriteResult[Data]{Model: plan}, diags
}

// diagnosticsSummary joins the summary and detail of every diagnostic.
func diagnosticsSummary(diags diag.Diagnostics) string {
	parts := make([]string, 0, len(diags))
	for _, d := range diags {
		parts = append(parts, strings.TrimSpace(d.Summary()+" "+d.Detail()))
	}
	return strings.Join(parts, "; ")
}
