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

package role

import (
	"context"

	"github.com/elastic/terraform-provider-elasticstack/internal/clients"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients/elasticsearch"
	"github.com/elastic/terraform-provider-elasticstack/internal/diagutil"
	"github.com/elastic/terraform-provider-elasticstack/internal/entitycore"
	"github.com/hashicorp/go-version"
	"github.com/hashicorp/terraform-plugin-framework/diag"
)

var (
	MinSupportedRemoteIndicesVersion = version.Must(version.NewVersion("8.10.0"))
	MinSupportedDescriptionVersion   = version.Must(version.NewVersion("8.15.0"))
)

// writeRole handles both Create (req.Prior == nil) and Update. The role PUT
// API creates or replaces, so on Create it first checks that the role does not
// exist yet: writing it would silently overwrite a role that is not in the
// Terraform state.
func writeRole(ctx context.Context, client *clients.ElasticsearchScopedClient, req entitycore.WriteRequest[Data]) (entitycore.WriteResult[Data], diag.Diagnostics) {
	var diags diag.Diagnostics
	data := req.Plan
	roleID := req.WriteID

	id, idDiags := entitycore.CompositeIDForWrite(ctx, client, req)
	diags.Append(idDiags...)
	if diags.HasError() {
		return entitycore.WriteResult[Data]{}, diags
	}

	if req.Prior == nil {
		existing, getDiags := elasticsearch.GetRole(ctx, client, roleID)
		diags.Append(getDiags...)
		if diags.HasError() {
			return entitycore.WriteResult[Data]{}, diags
		}
		if existing != nil {
			diags.Append(diagutil.AlreadyExistsDiagnostic(resourceTypeName, "security role", roleID, id.ValueString()))
			return entitycore.WriteResult[Data]{}, diags
		}
	}

	// Convert to API model
	role, modelDiags := data.toAPIModel(ctx)
	diags.Append(modelDiags...)
	if diags.HasError() {
		return entitycore.WriteResult[Data]{}, diags
	}

	// Put the role
	diags.Append(elasticsearch.PutRole(ctx, client, roleID, role)...)
	if diags.HasError() {
		return entitycore.WriteResult[Data]{}, diags
	}

	data.ID = id
	return entitycore.WriteResult[Data]{Model: data}, diags
}
