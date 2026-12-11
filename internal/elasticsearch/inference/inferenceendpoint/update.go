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

	"github.com/elastic/terraform-provider-elasticstack/internal/clients"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients/elasticsearch"
	"github.com/elastic/terraform-provider-elasticstack/internal/entitycore"
	"github.com/hashicorp/terraform-plugin-framework/diag"
)

func updateInferenceEndpoint(ctx context.Context, client *clients.ElasticsearchScopedClient, req entitycore.WriteRequest[Data]) (entitycore.WriteResult[Data], diag.Diagnostics) {
	var diags diag.Diagnostics
	plan := req.Plan
	resourceID := req.WriteID

	support, versionDiags := readUpdateSupport(ctx, client)
	diags.Append(versionDiags...)
	if diags.HasError() {
		return entitycore.WriteResult[Data]{Model: plan}, diags
	}

	update, modelDiags := plan.toUpdateModel(ctx, req.Prior, support)
	diags.Append(modelDiags...)
	if diags.HasError() {
		return entitycore.WriteResult[Data]{Model: plan}, diags
	}

	// The Update API rejects an empty request. Without anything to send, such
	// as when only timeouts changed, there is nothing to update.
	if len(update.ServiceSettings) > 0 || len(update.TaskSettings) > 0 || update.ChunkingSettings != nil {
		diags.Append(elasticsearch.UpdateInferenceEndpoint(ctx, client, resourceID, plan.TaskType.ValueString(), update)...)
		if diags.HasError() {
			return entitycore.WriteResult[Data]{Model: plan}, diags
		}
	}

	// State now holds the configured service_settings, so a key they lack is
	// a removal, also when they equal the settings an import took.
	if req.Private != nil {
		diags.Append(req.Private.SetKey(ctx, importedSettingsPrivateStateKey, nil)...)
	}
	return entitycore.WriteResult[Data]{Model: plan}, diags
}
