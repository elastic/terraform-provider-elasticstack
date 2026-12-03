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

	"github.com/elastic/terraform-provider-elasticstack/internal/kibana/alerting_v2/utils"
	"github.com/elastic/terraform-provider-elasticstack/internal/kibana/kbschema"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

func getSchema(_ context.Context) schema.Schema {
	return schema.Schema{
		MarkdownDescription: resourceDescription,
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Composite identifier of the action policy in the form `<space_id>/<action_policy_id>`.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"action_policy_id": schema.StringAttribute{
				MarkdownDescription: "Identifier of the action policy within the space: 1-150 characters of letters, digits, underscores, or hyphens. A UUID is generated when omitted. " +
					"Changing it forces a new resource. Ids appear in URLs and logs, so keep them free of sensitive data.",
				Optional:   true,
				Computed:   true,
				Validators: []validator.String{utils.EntityIDValidator()},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"space_id": kbschema.ResourceSpaceIDAttributeRequiresReplaceOnly(),
			"name": schema.StringAttribute{
				MarkdownDescription: "Name of the action policy. 1-256 characters.",
				Required:            true,
				Validators:          []validator.String{stringvalidator.UTF8LengthBetween(1, 256)},
			},
			"description": schema.StringAttribute{
				MarkdownDescription: "Human-readable description of the action policy. 1-1024 characters.",
				Optional:            true,
				Validators:          []validator.String{stringvalidator.UTF8LengthBetween(1, 1024)},
			},
			"enabled": schema.BoolAttribute{
				MarkdownDescription: "Whether the action policy is enabled. A disabled policy is saved but not applied to alerts. " +
					"Always sent, so a policy is created in or replaced into the configured state in one request.",
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(true),
			},
			"destinations": schema.ListNestedAttribute{
				MarkdownDescription: "Where notifications for matched alerts are sent. 1-10 items; each `type` and `id` pair must be unique.",
				Required:            true,
				Validators: []validator.List{
					listvalidator.SizeBetween(1, 10),
					destinationsUniqueValidator(),
				},
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"type": schema.StringAttribute{
							MarkdownDescription: "Destination type. Only `workflow` is supported.",
							Required:            true,
							Validators:          []validator.String{stringvalidator.OneOf(destinationTypeWorkflow)},
						},
						"id": schema.StringAttribute{
							MarkdownDescription: "Identifier of the destination, for example the `workflow_id` of an `elasticstack_kibana_agentbuilder_workflow`. 1-150 characters.",
							Required:            true,
							Validators:          []validator.String{stringvalidator.UTF8LengthBetween(1, 150)},
						},
					},
				},
			},
			"created_at": schema.StringAttribute{
				MarkdownDescription: "Timestamp of the action policy's creation in ISO 8601 format.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"updated_at": schema.StringAttribute{
				MarkdownDescription: "Timestamp of the action policy's last change in ISO 8601 format.",
				Computed:            true,
			},
		},
	}
}
