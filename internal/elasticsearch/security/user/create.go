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

package securityuser

import (
	"context"

	"github.com/elastic/terraform-provider-elasticstack/internal/clients"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients/elasticsearch"
	"github.com/elastic/terraform-provider-elasticstack/internal/diagutil"
	"github.com/elastic/terraform-provider-elasticstack/internal/entitycore"
	"github.com/hashicorp/terraform-plugin-framework/diag"
)

const resourceTypeName = "elasticstack_elasticsearch_security_user"

// createUser fails when the user already exists: the Put user API creates or
// replaces, so writing it would silently overwrite a user that is not in the
// Terraform state, including its password.
func createUser(ctx context.Context, client *clients.ElasticsearchScopedClient, req entitycore.WriteRequest[Data]) (entitycore.WriteResult[Data], diag.Diagnostics) {
	var diags diag.Diagnostics
	username := req.Plan.GetResourceID().ValueString()

	existing, getDiags := elasticsearch.GetUser(ctx, client, username)
	diags.Append(getDiags...)
	if diags.HasError() {
		return entitycore.WriteResult[Data]{Model: req.Plan}, diags
	}
	if existing != nil {
		id, idDiags := client.ID(ctx, username)
		diags.Append(idDiags...)
		if diags.HasError() {
			return entitycore.WriteResult[Data]{Model: req.Plan}, diags
		}
		diags.Append(diagutil.AlreadyExistsDiagnostic(resourceTypeName, "security user", username, id.String()))
		return entitycore.WriteResult[Data]{Model: req.Plan}, diags
	}

	return writeUser(ctx, client, req)
}
