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

	"github.com/elastic/terraform-provider-elasticstack/generated/kbapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/entitycore"
	"github.com/elastic/terraform-provider-elasticstack/internal/kibana/kbschema"
	"github.com/hashicorp/go-version"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// minVersion is the first Elastic Stack version whose action policy PUT
// accepts enabled (elastic/kibana#304516).
var minVersion = version.Must(version.NewVersion("9.7.0-SNAPSHOT"))

const destinationTypeWorkflow = "workflow"

type Model struct {
	entitycore.ResourceTimeoutsField
	entitycore.KibanaConnectionField
	ID             types.String `tfsdk:"id"`
	ActionPolicyID types.String `tfsdk:"action_policy_id"`
	entitycore.SpaceIDField
	Name         types.String       `tfsdk:"name"`
	Description  types.String       `tfsdk:"description"`
	Enabled      types.Bool         `tfsdk:"enabled"`
	Destinations []destinationModel `tfsdk:"destinations"`
	Matcher      *matcherModel      `tfsdk:"matcher"`
	Grouping     *groupingModel     `tfsdk:"grouping"`
	Throttle     *throttleModel     `tfsdk:"throttle"`
	CreatedAt    types.String       `tfsdk:"created_at"`
	UpdatedAt    types.String       `tfsdk:"updated_at"`
}

type destinationModel struct {
	Type types.String `tfsdk:"type"`
	ID   types.String `tfsdk:"id"`
}

// GetVersionRequirements enforces the 9.7.0 minimum on every lifecycle operation.
func (m Model) GetVersionRequirements(_ context.Context) ([]entitycore.VersionRequirement, diag.Diagnostics) {
	return entitycore.SingleVersionRequirement(
		*minVersion,
		"Alerting v2 action policies require Elastic Stack v"+minVersion.Core().String()+" or later.",
	), nil
}

func (m Model) GetID() types.String         { return m.ID }
func (m Model) GetResourceID() types.String { return m.ActionPolicyID }

func (m Model) toAPIPutBody(ctx context.Context) (kbapi.KibanaHTTPAPIsAlertingPutActionPolicy, diag.Diagnostics) {
	var diags diag.Diagnostics
	body := kbapi.KibanaHTTPAPIsAlertingPutActionPolicy{
		Name:         m.Name.ValueString(),
		Description:  m.Description.ValueStringPointer(),
		Enabled:      m.Enabled.ValueBoolPointer(),
		Destinations: destinationsToAPI(m.Destinations, &diags),
		Grouping:     m.Grouping.toAPI(ctx, &diags),
		Throttle:     m.Throttle.toAPI(&diags),
	}
	body.Matcher = m.Matcher.toAPI(ctx, &diags)
	return body, diags
}

func (m *Model) populateFromAPI(ctx context.Context, resp *kbapi.KibanaHTTPAPIsAlertingActionPolicyResponse) diag.Diagnostics {
	var diags diag.Diagnostics

	m.Name = types.StringValue(resp.Name)
	m.Description = types.StringPointerValue(resp.Description)
	m.Enabled = types.BoolValue(resp.Enabled)
	m.Destinations = destinationsFromAPI(resp.Destinations, &diags)
	m.Matcher = matcherFromAPI(ctx, resp.Matcher, &diags)
	m.Grouping = groupingFromAPI(ctx, resp.Grouping, &diags)
	m.Throttle = throttleFromAPI(resp.Throttle, &diags)
	m.CreatedAt = types.StringValue(resp.CreatedAt.UTC().Format(kbschema.KibanaTimestampLayout))
	m.UpdatedAt = types.StringValue(resp.UpdatedAt.UTC().Format(kbschema.KibanaTimestampLayout))

	return diags
}

func destinationsToAPI(in []destinationModel, diags *diag.Diagnostics) []kbapi.KibanaHTTPAPIsAlertingActionPolicyDestination {
	out := make([]kbapi.KibanaHTTPAPIsAlertingActionPolicyDestination, 0, len(in))
	for i, d := range in {
		attrPath := path.Root("destinations").AtListIndex(i).AtName("type")
		var destination kbapi.KibanaHTTPAPIsAlertingActionPolicyDestination
		switch d.Type.ValueString() {
		case destinationTypeWorkflow:
			if err := destination.FromKibanaHTTPAPIsAlertingWorkflowActionPolicyDestination(kbapi.KibanaHTTPAPIsAlertingWorkflowActionPolicyDestination{
				Type: kbapi.KibanaHTTPAPIsAlertingWorkflowActionPolicyDestinationTypeWorkflow,
				Id:   d.ID.ValueString(),
			}); err != nil {
				diags.AddAttributeError(attrPath, "Failed to build destination", err.Error())
				continue
			}
		default:
			diags.AddAttributeError(attrPath, "Unsupported destination type", `Destination type "`+d.Type.ValueString()+`" is not supported. Supported types: "`+destinationTypeWorkflow+`".`)
			continue
		}
		out = append(out, destination)
	}
	return out
}

func destinationsFromAPI(in []kbapi.KibanaHTTPAPIsAlertingActionPolicyDestination, diags *diag.Diagnostics) []destinationModel {
	out := make([]destinationModel, 0, len(in))
	for i, destination := range in {
		attrPath := path.Root("destinations").AtListIndex(i)
		discriminator, err := destination.Discriminator()
		if err != nil {
			diags.AddAttributeError(attrPath, "Failed to read destination", err.Error())
			continue
		}
		switch discriminator {
		case destinationTypeWorkflow:
			workflow, err := destination.AsKibanaHTTPAPIsAlertingWorkflowActionPolicyDestination()
			if err != nil {
				diags.AddAttributeError(attrPath, "Failed to read workflow destination", err.Error())
				continue
			}
			out = append(out, destinationModel{
				Type: types.StringValue(string(workflow.Type)),
				ID:   types.StringValue(workflow.Id),
			})
		default:
			diags.AddAttributeError(attrPath, "Unsupported destination type", unsupportedFromServer("destination type", discriminator))
		}
	}
	return out
}
