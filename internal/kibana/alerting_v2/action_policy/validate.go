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
	"slices"
	"strings"

	"github.com/elastic/terraform-provider-elasticstack/internal/utils/typeutils"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ resource.ResourceWithValidateConfig = newResource()

// strategiesByGrouping lists the throttle strategies the API accepts for each
// grouping mode. An omitted grouping behaves as per_alert.
var strategiesByGrouping = map[string][]string{
	groupingModePerAlert: {throttleStrategyOnStatusChange, throttleStrategyPerStatusInterval, throttleStrategyEveryTime},
	groupingModeAll:      {throttleStrategyTimeInterval, throttleStrategyEveryTime},
	groupingModePerField: {throttleStrategyTimeInterval, throttleStrategyEveryTime},
}

var intervalStrategies = []string{throttleStrategyPerStatusInterval, throttleStrategyTimeInterval}

// ValidateConfig enforces the value-dependent rules the API applies to
// matcher, grouping, and throttle. Every check is skipped while a value it
// reads is unknown, so configurations derived from other resources still plan.
func (r *Resource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var matcher, grouping, throttle types.Object
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, matcherPath, &matcher)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, groupingPath, &grouping)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, throttlePath, &throttle)...)
	if resp.Diagnostics.HasError() {
		return
	}

	validateMatcher(matcher, &resp.Diagnostics)
	validateGrouping(grouping, &resp.Diagnostics)
	validateThrottle(throttle, &resp.Diagnostics)
	validateThrottleForGrouping(grouping, throttle, &resp.Diagnostics)
}

func validateMatcher(matcher types.Object, diags *diag.Diagnostics) {
	if !typeutils.IsKnown(matcher) {
		return
	}
	tags, expression := matcher.Attributes()["tags"], matcher.Attributes()["expression"]
	if tags.IsUnknown() || expression.IsUnknown() || !tags.IsNull() || !expression.IsNull() {
		return
	}
	diags.AddAttributeError(matcherPath, "Empty matcher",
		"`matcher` must set at least one of `tags` and `expression`, or `matcher` must be omitted for a catch-all policy.")
}

func validateGrouping(grouping types.Object, diags *diag.Diagnostics) {
	mode, ok := knownString(grouping, "mode")
	if !ok {
		return
	}
	fields := grouping.Attributes()["fields"]
	if fields.IsUnknown() {
		return
	}
	fieldsPath := groupingPath.AtName("fields")
	switch {
	case mode == groupingModePerField && fields.IsNull():
		diags.AddAttributeError(fieldsPath, "Missing grouping fields", "`fields` is required for `mode = \"per_field\"`.")
	case mode != groupingModePerField && !fields.IsNull():
		diags.AddAttributeError(fieldsPath, "Grouping fields not allowed", "`fields` is only allowed with `mode = \"per_field\"`.")
	}
}

func validateThrottle(throttle types.Object, diags *diag.Diagnostics) {
	strategy, ok := knownString(throttle, "strategy")
	if !ok {
		return
	}
	interval := throttle.Attributes()["interval"]
	if interval.IsUnknown() {
		return
	}
	intervalPath := throttlePath.AtName("interval")
	needsInterval := slices.Contains(intervalStrategies, strategy)
	switch {
	case needsInterval && interval.IsNull():
		diags.AddAttributeError(intervalPath, "Missing throttle interval", "`interval` is required for `strategy = \""+strategy+"\"`.")
	case !needsInterval && !interval.IsNull():
		diags.AddAttributeError(intervalPath, "Throttle interval not allowed",
			"`interval` is only allowed with `strategy` `"+throttleStrategyPerStatusInterval+"` or `"+throttleStrategyTimeInterval+"`.")
	}
}

func validateThrottleForGrouping(grouping, throttle types.Object, diags *diag.Diagnostics) {
	strategy, ok := knownString(throttle, "strategy")
	if !ok || grouping.IsUnknown() {
		return
	}
	mode := groupingModePerAlert
	reason := "When `grouping` is omitted, notifications are sent per alert, so"
	if !grouping.IsNull() {
		configured, known := knownString(grouping, "mode")
		if !known {
			return
		}
		mode = configured
		reason = "With `grouping.mode = \"" + mode + "\"`,"
	}
	allowed, known := strategiesByGrouping[mode]
	if !known || slices.Contains(allowed, strategy) {
		return
	}
	diags.AddAttributeError(throttlePath.AtName("strategy"), "Throttle strategy incompatible with grouping",
		reason+" `throttle.strategy` must be one of: `"+strings.Join(allowed, "`, `")+"`.")
}

// knownString returns the named string attribute of a known, non-null object
// when that attribute is itself known and non-null.
func knownString(object types.Object, name string) (string, bool) {
	if !typeutils.IsKnown(object) {
		return "", false
	}
	value, ok := object.Attributes()[name].(types.String)
	if !ok || !typeutils.IsKnown(value) {
		return "", false
	}
	return value.ValueString(), true
}
