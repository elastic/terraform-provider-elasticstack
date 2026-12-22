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

package monitor

import (
	"context"
	"fmt"

	"github.com/elastic/terraform-provider-elasticstack/internal/clients"
	kibanaoapi "github.com/elastic/terraform-provider-elasticstack/internal/clients/kibanaoapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/entitycore"
	"github.com/elastic/terraform-provider-elasticstack/internal/utils/typeutils"
	"github.com/hashicorp/go-version"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	MinLabelsVersion = version.Must(version.NewVersion("8.16.0"))

	// maintenanceWindowsVersion8 is the first 8.x release whose synthetics monitor
	// schema accepts maintenance_windows (backport elastic/kibana #224617).
	maintenanceWindowsVersion8 = version.Must(version.NewVersion("8.19.0"))
	// maintenanceWindowsVersion9 is the first 9.x release whose synthetics monitor
	// schema accepts maintenance_windows (elastic/kibana #222174).
	maintenanceWindowsVersion9 = version.Must(version.NewVersion("9.1.0"))
)

// maintenanceWindowsSupported reports whether v includes synthetics monitor
// maintenance windows: 8.19.0 and later on the 8.x line, and 9.1.0 and later.
func maintenanceWindowsSupported(v *version.Version) bool {
	if v == nil {
		return false
	}
	segments := v.Segments()
	if len(segments) < 2 {
		return false
	}
	major, minor := segments[0], segments[1]
	min8 := maintenanceWindowsVersion8.Segments()
	min9 := maintenanceWindowsVersion9.Segments()
	switch {
	case major > min9[0]:
		return true
	case major == min9[0] && minor >= min9[1]:
		return true
	case major == min8[0] && minor >= min8[1]:
		return true
	default:
		return false
	}
}

func createMonitor(
	ctx context.Context,
	client *clients.KibanaScopedClient,
	req entitycore.KibanaWriteRequest[tfModelV0],
) (entitycore.KibanaWriteResult[tfModelV0], diag.Diagnostics) {
	planModel := req.Plan
	var diags diag.Diagnostics

	diags.Append(planModel.enforceVersionConstraints(ctx, client)...)
	if diags.HasError() {
		return entitycore.KibanaWriteResult[tfModelV0]{}, diags
	}

	input, apiDiags := planModel.toKibanaAPIRequest(ctx)
	diags.Append(apiDiags...)
	if diags.HasError() {
		return entitycore.KibanaWriteResult[tfModelV0]{}, diags
	}

	oapiClient := client.GetKibanaOapiClient()

	spaceID := req.SpaceID
	result, syncErrors, createDiags := kibanaoapi.CreateMonitor(ctx, oapiClient, spaceID, *input)
	diags.Append(createDiags...)
	if diags.HasError() {
		return entitycore.KibanaWriteResult[tfModelV0]{}, diags
	}

	if result == nil {
		diags.AddError(
			fmt.Sprintf("Failed to create Kibana monitor `%s`, space %s", planModel.Name.ValueString(), spaceID),
			"empty response from API",
		)
		return entitycore.KibanaWriteResult[tfModelV0]{}, diags
	}

	monitorID := typeutils.Deref(result.Id)
	if monitorID == "" {
		diags.AddError(
			fmt.Sprintf("Failed to create Kibana monitor `%s`, space %s", planModel.Name.ValueString(), spaceID),
			"The add-monitor response did not include the monitor ID, so the monitor cannot be tracked in Terraform state. "+
				"Check the Synthetics app for a monitor with this name before retrying.",
		)
		return entitycore.KibanaWriteResult[tfModelV0]{}, diags
	}

	// The add-monitor response is not always a monitor: Kibana returns only the
	// ID alongside push errors, so the remaining state comes from read-after-write.
	planModel.ID = types.StringValue((&clients.CompositeID{ClusterID: spaceID, ResourceID: monitorID}).String())
	planModel.SpaceID = types.StringValue(spaceID)

	diags.Append(createSyncErrorsWarning(planModel.Name.ValueString(), planModel.ID.ValueString(), syncErrors)...)

	return entitycore.KibanaWriteResult[tfModelV0]{Model: planModel}, diags
}
