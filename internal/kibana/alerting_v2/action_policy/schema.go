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
	"github.com/hashicorp/terraform-plugin-framework/types"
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
					"Changing it forces a new resource. Avoid reusing the id of a deleted policy: the new policy inherits its execution history and throttling state. " +
					"Ids appear in URLs and logs, so keep them free of sensitive data.",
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
				MarkdownDescription: "Name of the action policy. 1-256 characters, without leading or trailing whitespace.",
				Required:            true,
				Validators:          []validator.String{stringvalidator.UTF8LengthBetween(1, 256), utils.NoSurroundingWhitespaceValidator()},
			},
			"description": schema.StringAttribute{
				MarkdownDescription: "Human-readable description of the action policy. 1-1024 characters, without leading or trailing whitespace (wrap a heredoc in `chomp()`).",
				Optional:            true,
				Validators:          []validator.String{stringvalidator.UTF8LengthBetween(1, 1024), utils.NoSurroundingWhitespaceValidator()},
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
			"matcher": schema.SingleNestedAttribute{
				MarkdownDescription: "Selects the alerts this policy applies to. Omit it for a catch-all policy that applies to every alert. " +
					"When set, at least one of `tags` and `expression` is required; when both are set, an alert must match both.",
				Optional: true,
				Attributes: map[string]schema.Attribute{
					"tags": schema.ListAttribute{
						MarkdownDescription: "Routing tags to match: the policy applies to alerts whose routing tags include at least one of them. " +
							"Kibana reads them from the latest alert event and falls back to the rule's current `metadata.routing_tags` when the event has none. 1-50 items of 1-128 characters.",
						Optional:    true,
						ElementType: types.StringType,
						Validators: []validator.List{
							utils.NonEmptyListValidator(),
							listvalidator.SizeAtMost(50),
							listvalidator.ValueStringsAre(stringvalidator.UTF8LengthBetween(1, 128)),
						},
					},
					"expression": schema.StringAttribute{
						MarkdownDescription: "KQL query evaluated against each alert, for example `data.host.name : web-*`. Supported fields are `alert_id`, `alert_status`, `group_hash`, " +
							"`last_event_timestamp`, `severity`, and the rule's query output columns under `data.*`. Not parsed by the provider. 1-4096 characters, without leading or trailing whitespace.",
						Optional:   true,
						Validators: []validator.String{stringvalidator.UTF8LengthBetween(1, 4096), utils.NoSurroundingWhitespaceValidator()},
					},
				},
			},
			"grouping": schema.SingleNestedAttribute{
				MarkdownDescription: "How matched alerts are batched into notifications. Omitted means one notification per alert (`per_alert`).",
				Optional:            true,
				Attributes: map[string]schema.Attribute{
					"mode": schema.StringAttribute{
						MarkdownDescription: "`per_alert` sends one notification per alert lifecycle, `all` sends a single notification for all matching alerts, and `per_field` groups alerts by `fields`.",
						Required:            true,
						Validators:          []validator.String{stringvalidator.OneOf(groupingModes...)},
					},
					"fields": schema.ListAttribute{
						MarkdownDescription: "Fields alerts are grouped by, resolved against the alert object, so the rule's query output columns " +
							"are under `data.*` (for example `data.host.name`, not `host.name`). " +
							"Required when `mode` is `per_field` and not allowed otherwise. 1-16 items of 1-256 characters, without leading or trailing whitespace.",
						Optional:    true,
						ElementType: types.StringType,
						Validators: []validator.List{
							utils.NonEmptyListValidator(),
							listvalidator.SizeAtMost(16),
							listvalidator.ValueStringsAre(stringvalidator.UTF8LengthBetween(1, 256), utils.NoSurroundingWhitespaceValidator()),
						},
					},
				},
			},
			"throttle": schema.SingleNestedAttribute{
				MarkdownDescription: "How often notifications are sent. With `per_alert` grouping (or no grouping) the strategy must be `on_status_change`, `per_status_interval`, or `every_time`; " +
					"with `all` or `per_field` grouping it must be `time_interval` or `every_time`. " +
					"Omitted means notify on status changes with `per_alert` grouping, and on every evaluation with `all` or `per_field` grouping.",
				Optional: true,
				Attributes: map[string]schema.Attribute{
					"strategy": schema.StringAttribute{
						MarkdownDescription: "`on_status_change` notifies on alert status transitions, `per_status_interval` on transitions and then every `interval`, " +
							"`time_interval` every `interval` regardless of status, and `every_time` on every evaluation.",
						Required:   true,
						Validators: []validator.String{stringvalidator.OneOf(throttleStrategies...)},
					},
					"interval": schema.StringAttribute{
						MarkdownDescription: "Notification cadence as an unsigned integer followed by `ms`, `s`, `m`, `h`, `d`, or `w` (for example `15m`), at most `365d`. " +
							"Required for `per_status_interval` and `time_interval`, not allowed otherwise.",
						Optional:   true,
						Validators: []validator.String{utils.DurationValidator()},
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
