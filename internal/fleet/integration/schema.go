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

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"

	"github.com/elastic/terraform-provider-elasticstack/internal/fleet/fleetschema"
	"github.com/elastic/terraform-provider-elasticstack/internal/kibana/kbschema"
)

func integrationSchema(_ context.Context) schema.Schema {
	return schema.Schema{
		Version: 1,
		Description: `Installs or uninstalls a Fleet integration package. The Kibana Fleet UI can be
used to view available packages. Additional information for managing integration
packages can be found [here](https://www.elastic.co/guide/en/fleet/current/install-uninstall-integration-assets.html).

To prevent the package from being uninstalled when the resource is destroyed,
set ` + "`skip_destroy` to `true`.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The ID of this resource.",
				Computed:    true,
			},
			attrName: schema.StringAttribute{
				Description: "The integration package name.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			attrVersion: schema.StringAttribute{
				Description: "The integration package version.",
				Required:    true,
			},
			"force": schema.BoolAttribute{
				Description: "Set to true to force the requested action.",
				Optional:    true,
			},
			"prerelease": schema.BoolAttribute{
				Description: "Set to true to allow installation of prerelease (beta, non-GA) packages.",
				Optional:    true,
			},
			"ignore_mapping_update_errors": fleetschema.IgnoreMappingUpdateErrorsAttribute(false, nil),
			"skip_data_stream_rollover":    fleetschema.SkipDataStreamRolloverAttribute(false, nil),
			"ignore_constraints": schema.BoolAttribute{
				Description: "Set to true to ignore constraint errors during package installation.",
				Optional:    true,
			},
			"allow_outdated_version": schema.BoolAttribute{
				Description: "Set to true to allow installing a version older than the latest available. Bypasses only the out-of-date version check. " +
					"Setting this attribute, even to `false`, requires server version 9.6.0 or higher.",
				Optional: true,
			},
			"acknowledge_breaking_changes": schema.BoolAttribute{
				Description: "Set to true to acknowledge the breaking changes listed in the package changelog between the installed version and `version`. " +
					"Without it, Fleet rejects upgrades that include breaking changes, even when `force` is true. " +
					"Setting this attribute, even to `false`, requires server version 9.5.7 or higher.",
				Optional: true,
			},
			"skip_destroy": fleetschema.SkipDestroyAttribute(false, nil),
			"space_id": kbschema.ResourceSpaceIDAttributeNoDefault(
				stringplanmodifier.RequiresReplace(),
			),
		},
	}
}
