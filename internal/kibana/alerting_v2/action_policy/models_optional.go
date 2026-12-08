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
	"github.com/elastic/terraform-provider-elasticstack/internal/utils/typeutils"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	groupingModePerAlert = "per_alert"
	groupingModeAll      = "all"
	groupingModePerField = "per_field"

	throttleStrategyOnStatusChange    = "on_status_change"
	throttleStrategyPerStatusInterval = "per_status_interval"
	throttleStrategyTimeInterval      = "time_interval"
	throttleStrategyEveryTime         = "every_time"
)

var (
	groupingModes      = []string{groupingModePerAlert, groupingModeAll, groupingModePerField}
	throttleStrategies = []string{throttleStrategyOnStatusChange, throttleStrategyPerStatusInterval, throttleStrategyTimeInterval, throttleStrategyEveryTime}
)

type matcherModel struct {
	Tags       types.List   `tfsdk:"tags"`
	Expression types.String `tfsdk:"expression"`
}

type groupingModel struct {
	Mode   types.String `tfsdk:"mode"`
	Fields types.List   `tfsdk:"fields"`
}

type throttleModel struct {
	Strategy types.String `tfsdk:"strategy"`
	Interval types.String `tfsdk:"interval"`
}

// apiMatcher is the generated client's anonymous matcher struct.
type apiMatcher = struct {
	// Expression is the KQL query evaluated against each alert.
	Expression *string `json:"expression,omitempty"`

	// Tags are the rule routing tags this policy matches.
	Tags *[]string `json:"tags,omitempty"`
}

var (
	matcherPath  = path.Root("matcher")
	groupingPath = path.Root("grouping")
	throttlePath = path.Root("throttle")
)

func (m *matcherModel) toAPI(ctx context.Context, diags *diag.Diagnostics) *apiMatcher {
	if m == nil {
		return nil
	}
	return &apiMatcher{
		Expression: m.Expression.ValueStringPointer(),
		Tags:       stringListToAPI(ctx, m.Tags, matcherPath.AtName("tags"), diags),
	}
}

func matcherFromAPI(ctx context.Context, in *apiMatcher, diags *diag.Diagnostics) *matcherModel {
	if in == nil {
		return nil
	}
	return &matcherModel{
		Expression: types.StringPointerValue(in.Expression),
		Tags:       stringListFromAPI(ctx, in.Tags, matcherPath.AtName("tags"), diags),
	}
}

func (g *groupingModel) toAPI(ctx context.Context, diags *diag.Diagnostics) *kbapi.KibanaHTTPAPIsAlertingActionPolicyGrouping {
	if g == nil {
		return nil
	}
	var grouping kbapi.KibanaHTTPAPIsAlertingActionPolicyGrouping
	var err error
	switch mode := g.Mode.ValueString(); mode {
	case groupingModePerAlert:
		err = grouping.FromKibanaHTTPAPIsAlertingActionPolicyGroupingPerAlert(kbapi.KibanaHTTPAPIsAlertingActionPolicyGroupingPerAlert{Mode: kbapi.PerAlert})
	case groupingModeAll:
		err = grouping.FromKibanaHTTPAPIsAlertingActionPolicyGroupingAll(kbapi.KibanaHTTPAPIsAlertingActionPolicyGroupingAll{Mode: kbapi.KibanaHTTPAPIsAlertingActionPolicyGroupingAllModeAll})
	case groupingModePerField:
		var fields []string
		if f := stringListToAPI(ctx, g.Fields, groupingPath.AtName("fields"), diags); f != nil {
			fields = *f
		}
		err = grouping.FromKibanaHTTPAPIsAlertingActionPolicyGroupingPerField(kbapi.KibanaHTTPAPIsAlertingActionPolicyGroupingPerField{Mode: kbapi.PerField, Fields: fields})
	default:
		diags.AddAttributeError(groupingPath.AtName("mode"), "Unsupported grouping mode", `grouping.mode "`+mode+`" is not supported.`)
		return nil
	}
	if err != nil {
		diags.AddAttributeError(groupingPath, "Failed to build grouping", err.Error())
		return nil
	}
	return &grouping
}

func groupingFromAPI(ctx context.Context, in *kbapi.KibanaHTTPAPIsAlertingActionPolicyGrouping, diags *diag.Diagnostics) *groupingModel {
	if in == nil {
		return nil
	}
	mode, err := in.Discriminator()
	if err != nil {
		diags.AddAttributeError(groupingPath, "Failed to read grouping", err.Error())
		return nil
	}
	out := &groupingModel{Mode: types.StringValue(mode), Fields: types.ListNull(types.StringType)}
	switch mode {
	case groupingModePerAlert, groupingModeAll:
	case groupingModePerField:
		perField, err := in.AsKibanaHTTPAPIsAlertingActionPolicyGroupingPerField()
		if err != nil {
			diags.AddAttributeError(groupingPath, "Failed to read grouping", err.Error())
			return nil
		}
		out.Fields = stringListFromAPI(ctx, &perField.Fields, groupingPath.AtName("fields"), diags)
	default:
		diags.AddAttributeError(groupingPath.AtName("mode"), "Unsupported grouping mode", unsupportedFromServer("grouping mode", mode))
		return nil
	}
	return out
}

func (th *throttleModel) toAPI(diags *diag.Diagnostics) *kbapi.KibanaHTTPAPIsAlertingActionPolicyThrottle {
	if th == nil {
		return nil
	}
	var throttle kbapi.KibanaHTTPAPIsAlertingActionPolicyThrottle
	var err error
	interval := th.Interval.ValueString()
	switch strategy := th.Strategy.ValueString(); strategy {
	case throttleStrategyOnStatusChange:
		err = throttle.FromKibanaHTTPAPIsAlertingActionPolicyThrottleOnStatusChange(kbapi.KibanaHTTPAPIsAlertingActionPolicyThrottleOnStatusChange{Strategy: kbapi.OnStatusChange})
	case throttleStrategyPerStatusInterval:
		err = throttle.FromKibanaHTTPAPIsAlertingActionPolicyThrottlePerStatusInterval(kbapi.KibanaHTTPAPIsAlertingActionPolicyThrottlePerStatusInterval{
			Strategy: kbapi.PerStatusInterval,
			Interval: interval,
		})
	case throttleStrategyTimeInterval:
		err = throttle.FromKibanaHTTPAPIsAlertingActionPolicyThrottleTimeInterval(kbapi.KibanaHTTPAPIsAlertingActionPolicyThrottleTimeInterval{Strategy: kbapi.TimeInterval, Interval: interval})
	case throttleStrategyEveryTime:
		err = throttle.FromKibanaHTTPAPIsAlertingActionPolicyThrottleEveryTime(kbapi.KibanaHTTPAPIsAlertingActionPolicyThrottleEveryTime{Strategy: kbapi.EveryTime})
	default:
		diags.AddAttributeError(throttlePath.AtName("strategy"), "Unsupported throttle strategy", `throttle.strategy "`+strategy+`" is not supported.`)
		return nil
	}
	if err != nil {
		diags.AddAttributeError(throttlePath, "Failed to build throttle", err.Error())
		return nil
	}
	return &throttle
}

func throttleFromAPI(in *kbapi.KibanaHTTPAPIsAlertingActionPolicyThrottle, diags *diag.Diagnostics) *throttleModel {
	if in == nil {
		return nil
	}
	strategy, err := in.Discriminator()
	if err != nil {
		diags.AddAttributeError(throttlePath, "Failed to read throttle", err.Error())
		return nil
	}
	out := &throttleModel{Strategy: types.StringValue(strategy), Interval: types.StringNull()}
	switch strategy {
	case throttleStrategyOnStatusChange, throttleStrategyEveryTime:
	case throttleStrategyPerStatusInterval:
		v, err := in.AsKibanaHTTPAPIsAlertingActionPolicyThrottlePerStatusInterval()
		if err != nil {
			diags.AddAttributeError(throttlePath, "Failed to read throttle", err.Error())
			return nil
		}
		out.Interval = types.StringValue(v.Interval)
	case throttleStrategyTimeInterval:
		v, err := in.AsKibanaHTTPAPIsAlertingActionPolicyThrottleTimeInterval()
		if err != nil {
			diags.AddAttributeError(throttlePath, "Failed to read throttle", err.Error())
			return nil
		}
		out.Interval = types.StringValue(v.Interval)
	default:
		diags.AddAttributeError(throttlePath.AtName("strategy"), "Unsupported throttle strategy", unsupportedFromServer("throttle strategy", strategy))
		return nil
	}
	return out
}

func unsupportedFromServer(what, value string) string {
	return `Kibana returned ` + what + ` "` + value + `", which this provider version does not support. Upgrade the provider to manage this action policy.`
}

func stringListToAPI(ctx context.Context, list types.List, attrPath path.Path, diags *diag.Diagnostics) *[]string {
	if !typeutils.IsKnown(list) {
		return nil
	}
	var out []string
	diags.Append(diagsAt(list.ElementsAs(ctx, &out, false), attrPath)...)
	return &out
}

func stringListFromAPI(ctx context.Context, in *[]string, attrPath path.Path, diags *diag.Diagnostics) types.List {
	if in == nil {
		return types.ListNull(types.StringType)
	}
	list, d := types.ListValueFrom(ctx, types.StringType, *in)
	diags.Append(diagsAt(d, attrPath)...)
	return list
}

// diagsAt scopes path-less conversion diagnostics to the attribute they concern.
func diagsAt(in diag.Diagnostics, attrPath path.Path) diag.Diagnostics {
	out := make(diag.Diagnostics, 0, len(in))
	for _, d := range in {
		if d.Severity() == diag.SeverityError {
			out = append(out, diag.NewAttributeErrorDiagnostic(attrPath, d.Summary(), d.Detail()))
			continue
		}
		out = append(out, d)
	}
	return out
}
