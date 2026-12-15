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

package alertingrule

import (
	"context"

	"github.com/elastic/terraform-provider-elasticstack/internal/clients"
	"github.com/elastic/terraform-provider-elasticstack/internal/kibana/kbschema"
	"github.com/elastic/terraform-provider-elasticstack/internal/kibana/kibanacustomtypes"
	"github.com/elastic/terraform-provider-elasticstack/internal/kibana/validators"
	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/objectvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var attrTypesCache kbschema.AttrTypesCache

const (
	attrTypesKeyActions            = "actions"
	attrTypesKeyFrequency          = "frequency"
	attrTypesKeyAlertsFilter       = "alerts_filter"
	attrTypesKeyTimeframe          = "timeframe"
	attrTypesKeyFlapping           = "flapping"
	attrTypesKeyArtifacts          = "artifacts"
	attrTypesKeyInvestigationGuide = "investigation_guide"
	attrTypesKeyDashboard          = "dashboard"
)

func getSchema(_ context.Context) schema.Schema {
	return schema.Schema{
		Version:             1,
		MarkdownDescription: resourceDescription,
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Generated ID for the alerting rule.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"rule_id": schema.StringAttribute{
				Description: "The identifier for the rule. Until Kibana version 8.17.0 this should be a UUID v1 or v4, for later versions any format can be used. If it is omitted, an ID is randomly generated.",
				Computed:    true,
				Optional:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"space_id": kbschema.ResourceSpaceIDAttributeRequiresReplaceOnly(),
			"name": schema.StringAttribute{
				Description: "The name of the rule. While this name does not have to be unique, a distinctive name can help you identify a rule.",
				Required:    true,
			},
			"consumer": schema.StringAttribute{
				Description: "The name of the application or feature that owns the rule.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			attrNotifyWhen: schema.StringAttribute{
				Description: notifyWhenDescription,
				Optional:    true,
				Computed:    true,
				// REQ-041 runs before UseStateForUnknown so unknown planned notify_when is nulled when
				// per-action frequency is configured; USFU still fills remaining unknowns from state.
				PlanModifiers: []planmodifier.String{
					notifyWhenNullIfUnknownWithActionFrequency(),
					stringplanmodifier.UseStateForUnknown(),
				},
				Validators: []validator.String{
					stringvalidator.OneOf("onActionGroupChange", "onActiveAlert", "onThrottleInterval"),
				},
			},
			attrParams: schema.StringAttribute{
				Description: "The rule parameters, which differ for each rule type.",
				Required:    true,
				CustomType:  jsontypes.NormalizedType{},
			},
			attrRuleTypeID: schema.StringAttribute{
				Description: ruleTypeIDDescription,
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"interval": schema.StringAttribute{
				Description: "The check interval, which specifies how frequently the rule conditions are checked. The interval must be specified in seconds, minutes, hours or days.",
				Required:    true,
				CustomType:  kibanacustomtypes.AlertingDurationType{Units: kibanacustomtypes.AlertingDurationUnitsSubDay},
			},
			attrEnabled: schema.BoolAttribute{
				Description: "Indicates if you want to run the rule on an interval basis.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
			},
			attrTags: schema.SetAttribute{
				Description: "A list of tag names that are applied to the rule.",
				Optional:    true,
				ElementType: types.StringType,
			},
			attrThrottle: schema.StringAttribute{
				Description: throttleRuleDescription,
				Optional:    true,
				Computed:    true,
				CustomType:  kibanacustomtypes.AlertingDurationType{Units: kibanacustomtypes.AlertingDurationUnitsSubDay},
				// USFU preserves Kibana's deprecated rule-level throttle when the
				// practitioner removes it from config (the API cannot clear it on
				// PUT). The trailing StringSetUnknownIf modifier then resets the
				// plan to unknown when actions[*].frequency is newly introduced,
				// so the preserved value is not sent alongside per-action
				// frequency.
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
					throttleSetUnknownIfActionsFrequencyConfigured(),
				},
			},
			"scheduled_task_id": schema.StringAttribute{
				Description: "ID of the scheduled task that will execute the alert.",
				Computed:    true,
				// Kibana creates (or removes) the underlying task when a rule is
				// enabled (or disabled), so USFU alone would plan a stale value and
				// fail with "inconsistent result after apply". The trailing
				// modifier resets the plan to unknown when enabled changes.
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
					scheduledTaskIDSetUnknownIfEnabledChanged(),
				},
			},
			"alert_delay": schema.Int64Attribute{
				Description: "A number that indicates how many consecutive runs need to meet the rule conditions for an alert to occur.",
				Computed:    true,
				Optional:    true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"flapping": schema.SingleNestedAttribute{
				MarkdownDescription: flappingDescription,
				Optional:            true,
				Computed:            true,
				Validators: []validator.Object{
					objectvalidator.AlsoRequires(
						path.MatchRelative().AtName("look_back_window"),
						path.MatchRelative().AtName("status_change_threshold"),
					),
				},
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
				Attributes: map[string]schema.Attribute{
					"enabled": schema.BoolAttribute{
						Description: "Whether the rule may enter the flapping state. When unset, the Kibana default applies. Supported only from Elastic Stack 9.3 onward.",
						Optional:    true,
					},
					"look_back_window": schema.Int64Attribute{
						Description: "Minimum number of rule runs in which the status change threshold must be met.",
						Optional:    true,
						Validators: []validator.Int64{
							int64validator.AtLeast(1),
						},
					},
					"status_change_threshold": schema.Int64Attribute{
						Description: "Minimum number of times an alert must switch between active and recovered within the look-back window.",
						Optional:    true,
						Validators: []validator.Int64{
							int64validator.AtLeast(1),
						},
					},
				},
			},
			attrArtifacts: schema.SingleNestedAttribute{
				MarkdownDescription: artifactsDescription,
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
				Attributes: map[string]schema.Attribute{
					attrDashboards: schema.ListNestedAttribute{
						MarkdownDescription: dashboardsDescription,
						Optional:            true,
						Computed:            true,
						Validators: []validator.List{
							listvalidator.AtLeastOneOf(
								path.MatchRelative().AtParent().AtName(attrInvestigationGuide),
								path.MatchRelative().AtParent().AtName(attrDashboards),
							),
							listvalidator.SizeAtLeast(1),
						},
						PlanModifiers: []planmodifier.List{
							listplanmodifier.UseStateForUnknown(),
						},
						NestedObject: schema.NestedAttributeObject{
							Attributes: map[string]schema.Attribute{
								"id": schema.StringAttribute{
									MarkdownDescription: "The Kibana dashboard saved-object id.",
									Required:            true,
								},
							},
						},
					},
					attrInvestigationGuide: schema.SingleNestedAttribute{
						MarkdownDescription: investigationGuideDescription,
						Optional:            true,
						Computed:            true,
						Validators: []validator.Object{
							objectvalidator.AtLeastOneOf(
								path.MatchRelative().AtParent().AtName(attrInvestigationGuide),
								path.MatchRelative().AtParent().AtName(attrDashboards),
							),
						},
						PlanModifiers: []planmodifier.Object{
							objectplanmodifier.UseStateForUnknown(),
						},
						Attributes: map[string]schema.Attribute{
							attrContent: schema.StringAttribute{
								MarkdownDescription: "Inline investigation guide content (Markdown). Mutually exclusive with `content_path`.",
								Optional:            true,
								Validators: []validator.String{
									stringvalidator.ExactlyOneOf(
										path.MatchRelative().AtParent().AtName(attrContent),
										path.MatchRelative().AtParent().AtName(attrContentPath),
									),
								},
							},
							attrContentPath: schema.StringAttribute{
								MarkdownDescription: "Path to a local file whose contents are used as the investigation guide. " +
									"The provider computes a SHA-256 `checksum` of the file at plan time to detect external changes. " +
									"Mutually exclusive with `content`.",
								Optional: true,
							},
							attrChecksum: schema.StringAttribute{
								MarkdownDescription: "SHA-256 checksum of the file at `content_path`, used to detect drift. Computed; not user-settable.",
								Computed:            true,
								PlanModifiers: []planmodifier.String{
									stringplanmodifier.UseStateForUnknown(),
								},
							},
						},
					},
				},
			},
		},
		Blocks: map[string]schema.Block{
			"actions": schema.ListNestedBlock{
				Description: "An action that runs under defined conditions.",
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"group": schema.StringAttribute{
							Description: actionsGroupDescription,
							Optional:    true,
							Computed:    true,
							Default:     stringdefault.StaticString(clients.DefaultSpaceID),
						},
						"id": schema.StringAttribute{
							Description: "The identifier for the connector saved object.",
							Required:    true,
						},
						attrParams: schema.StringAttribute{
							Description: "The parameters for the action, which are sent to the connector.",
							Required:    true,
							CustomType:  jsontypes.NormalizedType{},
						},
					},
					Blocks: map[string]schema.Block{
						blockFrequency: schema.SingleNestedBlock{
							Description: actionsFrequencyDescription,
							Validators: []validator.Object{
								objectvalidator.AlsoRequires(path.MatchRelative().AtName("summary")),
								objectvalidator.AlsoRequires(path.MatchRelative().AtName("notify_when")),
							},
							Attributes: map[string]schema.Attribute{
								"summary": schema.BoolAttribute{
									Description: "Indicates whether the action is a summary.",
									Optional:    true,
									Computed:    true,
								},
								"notify_when": schema.StringAttribute{
									Description: actionsFrequencyNotifyWhenDescription,
									Optional:    true,
									Computed:    true,
									Validators: []validator.String{
										stringvalidator.OneOf("onActionGroupChange", "onActiveAlert", "onThrottleInterval"),
									},
								},
								"throttle": schema.StringAttribute{
									Description: actionsFrequencyThrottleDescription,
									Optional:    true,
									CustomType:  kibanacustomtypes.AlertingDurationType{Units: kibanacustomtypes.AlertingDurationUnitsSubDay},
								},
							},
						},
						blockAlertsFilter: schema.SingleNestedBlock{
							Description: alertsFilterDescription,
							Attributes: map[string]schema.Attribute{
								"kql": schema.StringAttribute{
									Description: "Defines a query filter that determines whether the action runs. Written in Kibana Query Language (KQL).",
									Optional:    true,
								},
							},
							Blocks: map[string]schema.Block{
								// The timeframe attributes (days, timezone, hours_start, hours_end) are
								// marked as Optional instead of Required so the block can be omitted entirely.
								// When the block IS present, the objectvalidator.AlsoRequires validators ensure
								// all fields are provided, as required by the Kibana API.
								"timeframe": schema.SingleNestedBlock{
									Description: "Defines a period that limits whether the action runs.",
									Validators: []validator.Object{
										objectvalidator.AlsoRequires(path.MatchRelative().AtName("days")),
										objectvalidator.AlsoRequires(path.MatchRelative().AtName("timezone")),
										objectvalidator.AlsoRequires(path.MatchRelative().AtName("hours_start")),
										objectvalidator.AlsoRequires(path.MatchRelative().AtName("hours_end")),
									},
									Attributes: map[string]schema.Attribute{
										"days": schema.ListAttribute{
											Description: timeframeDaysDescription,
											Optional:    true,
											ElementType: types.Int64Type,
											Validators: []validator.List{
												listvalidator.ValueInt64sAre(int64validator.Between(1, 7)),
											},
										},
										"timezone": schema.StringAttribute{
											Description: "The ISO time zone for the hours values. Values such as UTC and UTC+1 also work but lack built-in daylight savings time support and are not recommended.",
											Optional:    true,
										},
										"hours_start": schema.StringAttribute{
											Description: "Defines the range of time in a day that the action can run. The start of the time frame in 24-hour notation (hh:mm).",
											Optional:    true,
											Validators: []validator.String{
												validators.StringIsHours,
											},
										},
										"hours_end": schema.StringAttribute{
											Description: "Defines the range of time in a day that the action can run. The end of the time frame in 24-hour notation (hh:mm).",
											Optional:    true,
											Validators: []validator.String{
												validators.StringIsHours,
											},
										},
									},
								},
							},
						},
					},
				},
			},
		},
	}
}

// initAttrTypes reflects all attribute types out of the schema once, via the
// shared kbschema.AttrTypesCache, to avoid repeatedly parsing the schema.
func initAttrTypes(set kbschema.Set) {
	s := getSchema(context.Background())

	actionsBlock := s.Blocks["actions"].(schema.ListNestedBlock)
	set(attrTypesKeyActions, actionsBlock.NestedObject.Type().(attr.TypeWithAttributeTypes).AttributeTypes())

	freqBlock := actionsBlock.NestedObject.Blocks["frequency"].(schema.SingleNestedBlock)
	set(attrTypesKeyFrequency, freqBlock.Type().(attr.TypeWithAttributeTypes).AttributeTypes())

	filterBlock := actionsBlock.NestedObject.Blocks["alerts_filter"].(schema.SingleNestedBlock)
	set(attrTypesKeyAlertsFilter, filterBlock.Type().(attr.TypeWithAttributeTypes).AttributeTypes())

	tfBlock := filterBlock.Blocks["timeframe"].(schema.SingleNestedBlock)
	set(attrTypesKeyTimeframe, tfBlock.Type().(attr.TypeWithAttributeTypes).AttributeTypes())

	flapAttr := s.Attributes["flapping"].(schema.SingleNestedAttribute)
	set(attrTypesKeyFlapping, flapAttr.GetType().(attr.TypeWithAttributeTypes).AttributeTypes())

	artifactsAttr := s.Attributes[attrArtifacts].(schema.SingleNestedAttribute)
	set(attrTypesKeyArtifacts, artifactsAttr.GetType().(attr.TypeWithAttributeTypes).AttributeTypes())

	investigationGuideAttr := artifactsAttr.Attributes[attrInvestigationGuide].(schema.SingleNestedAttribute)
	set(attrTypesKeyInvestigationGuide, investigationGuideAttr.GetType().(attr.TypeWithAttributeTypes).AttributeTypes())

	dashboardsAttr := artifactsAttr.Attributes[attrDashboards].(schema.ListNestedAttribute)
	set(attrTypesKeyDashboard, dashboardsAttr.NestedObject.Type().(attr.TypeWithAttributeTypes).AttributeTypes())
}

// getActionsAttrTypes returns the attribute types for actions list elements.
func getActionsAttrTypes() map[string]attr.Type {
	return attrTypesCache.Get(attrTypesKeyActions, initAttrTypes)
}

// getFrequencyAttrTypes returns the attribute types for frequency object.
func getFrequencyAttrTypes() map[string]attr.Type {
	return attrTypesCache.Get(attrTypesKeyFrequency, initAttrTypes)
}

// getAlertsFilterAttrTypes returns the attribute types for alerts_filter object.
func getAlertsFilterAttrTypes() map[string]attr.Type {
	return attrTypesCache.Get(attrTypesKeyAlertsFilter, initAttrTypes)
}

// getTimeframeAttrTypes returns the attribute types for timeframe object.
func getTimeframeAttrTypes() map[string]attr.Type {
	return attrTypesCache.Get(attrTypesKeyTimeframe, initAttrTypes)
}

// getFlappingAttrTypes returns the attribute types for the flapping object.
func getFlappingAttrTypes() map[string]attr.Type {
	return attrTypesCache.Get(attrTypesKeyFlapping, initAttrTypes)
}

// getArtifactsAttrTypes returns the attribute types for the artifacts object.
func getArtifactsAttrTypes() map[string]attr.Type {
	return attrTypesCache.Get(attrTypesKeyArtifacts, initAttrTypes)
}

// getInvestigationGuideAttrTypes returns the attribute types for the
// investigation_guide object.
func getInvestigationGuideAttrTypes() map[string]attr.Type {
	return attrTypesCache.Get(attrTypesKeyInvestigationGuide, initAttrTypes)
}

// getDashboardAttrTypes returns the attribute types for a single dashboards
// list element.
func getDashboardAttrTypes() map[string]attr.Type {
	return attrTypesCache.Get(attrTypesKeyDashboard, initAttrTypes)
}

// getDashboardsElementType returns the object type of a dashboards list element.
func getDashboardsElementType() types.ObjectType {
	return types.ObjectType{AttrTypes: getDashboardAttrTypes()}
}
