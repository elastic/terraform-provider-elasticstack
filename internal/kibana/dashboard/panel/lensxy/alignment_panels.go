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

package lensxy

import (
	"encoding/json"
	"reflect"

	"github.com/elastic/terraform-provider-elasticstack/generated/kbapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/kibana/dashboard/lenscommon"
	"github.com/elastic/terraform-provider-elasticstack/internal/kibana/dashboard/models"
	"github.com/elastic/terraform-provider-elasticstack/internal/utils/typeutils"
	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// alignXYChartStateFromPlanPanels preserves practitioner intent for XY charts when Kibana
// injects implicit defaults on read or omits configured fields from the response.
func AlignXYChartStateFromPlanPanels(planPanels, statePanels []models.PanelModel) {
	n := min(len(statePanels), len(planPanels))
	for i := range n {
		pp, sp := xyChartConfigFromLensOrVisPlanPanel(planPanels[i]), xyChartConfigFromLensOrVisPlanPanel(statePanels[i])
		if pp == nil || sp == nil {
			continue
		}
		alignXYChartStateFromPlan(pp, sp)
	}
}

func xyChartConfigFromLensOrVisPlanPanel(pm models.PanelModel) *models.XYChartConfigModel {
	if pm.VisConfig != nil && pm.VisConfig.ByValue != nil && pm.VisConfig.ByValue.XYChartConfig != nil {
		return pm.VisConfig.ByValue.XYChartConfig
	}
	return nil
}

func alignXYChartStateFromPlan(plan, state *models.XYChartConfigModel) {
	if plan == nil || state == nil {
		return
	}

	lenscommon.AlignTitleAndDescriptionFromPlan(plan.Title, plan.Description, &state.Title, &state.Description)

	alignXYAxisStateFromPlan(plan.Axis, state.Axis)
	alignXYDecorationsStateFromPlan(plan.Decorations, state.Decorations)
	alignXYFittingStateFromPlan(plan.Fitting, state.Fitting)
	if plan.Legend != nil && (state.Legend == nil || xyLegendEffectivelyUnset(state.Legend)) {
		state.Legend = lenscommon.CloneModel(plan.Legend)
	} else {
		alignXYLegendStateFromPlan(plan.Legend, state.Legend)
	}
	alignXYLayerStateFromPlan(plan.Layers, state.Layers)
}

func alignXYFittingStateFromPlan(plan, state *models.XYFittingModel) {
	if plan == nil || state == nil {
		return
	}

	// Kibana omits fitting for some XY chart kinds (e.g. bar_horizontal with terms).
	lenscommon.PreserveKnownTfValueIfStateNull(plan.Type, &state.Type)
	lenscommon.PreserveKnownTfValueIfStateNull(plan.Dotted, &state.Dotted)
	lenscommon.PreserveKnownTfValueIfStateNull(plan.EndValue, &state.EndValue)
}

func alignXYAxisStateFromPlan(plan, state *models.XYAxisModel) {
	if plan == nil || state == nil {
		return
	}

	// When the user omits axis.x entirely, suppress any server-filled defaults.
	if plan.X == nil {
		state.X = nil
	} else {
		alignXYXAxisStateFromPlan(plan.X, state.X)
	}
	alignXYYAxisStateFromPlan(plan.Y, state.Y)

	if plan.Y2 != nil && state.Y2 == nil {
		state.Y2 = cloneYAxisConfigModel(plan.Y2)
		return
	}
	alignXYYAxisStateFromPlan(plan.Y2, state.Y2)
}

func alignXYXAxisStateFromPlan(plan, state *models.XYAxisConfigModel) {
	if plan == nil || state == nil {
		return
	}

	lenscommon.PreserveNullIfStateEquals(plan.Grid, &state.Grid, types.BoolValue(true))
	lenscommon.PreserveNullIfStateEquals(plan.Ticks, &state.Ticks, types.BoolValue(true))
	lenscommon.PreserveNullIfStateEquals(plan.LabelOrientation, &state.LabelOrientation, types.StringValue("horizontal"))
	lenscommon.PreserveNullIfStateEquals(plan.Scale, &state.Scale, types.StringValue(string(kbapi.KibanaHTTPAPIsVisApiXyAxisConfigXScaleOrdinal)))
	lenscommon.PreserveKnownTfValueIfStateNull(plan.Grid, &state.Grid)
	lenscommon.PreserveKnownTfValueIfStateNull(plan.Ticks, &state.Ticks)
	lenscommon.PreserveKnownTfValueIfStateNull(plan.LabelOrientation, &state.LabelOrientation)
	lenscommon.PreserveKnownTfValueIfStateNull(plan.Scale, &state.Scale)
	// When axis.title is omitted from config, suppress any server-filled defaults.
	if plan.Title == nil {
		state.Title = nil
	}
	preserveKnownAxisTitleIfStateBlank(plan.Title, &state.Title)
	lenscommon.PreserveNullJSONIfStateMatchesDefault(plan.DomainJSON, &state.DomainJSON, `{"type":"fit","rounding":false}`)
	lenscommon.PreservePlanJSONIfStateAddsOptionalKeys(plan.DomainJSON, &state.DomainJSON, "rounding")
}

func alignXYYAxisStateFromPlan(plan, state *models.YAxisConfigModel) {
	if plan == nil || state == nil {
		return
	}

	lenscommon.PreserveNullIfStateEquals(plan.Grid, &state.Grid, types.BoolValue(true))
	lenscommon.PreserveNullIfStateEquals(plan.Ticks, &state.Ticks, types.BoolValue(true))
	lenscommon.PreserveNullIfStateEquals(plan.LabelOrientation, &state.LabelOrientation, types.StringValue("horizontal"))
	lenscommon.PreserveKnownTfValueIfStateNull(plan.Grid, &state.Grid)
	lenscommon.PreserveKnownTfValueIfStateNull(plan.Ticks, &state.Ticks)
	lenscommon.PreserveKnownTfValueIfStateNull(plan.LabelOrientation, &state.LabelOrientation)
	lenscommon.PreserveKnownTfValueIfStateNull(plan.Scale, &state.Scale)
	// When axis.title is omitted from config, suppress any server-filled defaults.
	if plan.Title == nil {
		state.Title = nil
	}
	preserveKnownAxisTitleIfStateBlank(plan.Title, &state.Title)
	lenscommon.PreservePlanJSONIfStateAddsOptionalKeys(plan.DomainJSON, &state.DomainJSON, "rounding")
}

func alignXYDecorationsStateFromPlan(plan, state *models.XYDecorationsModel) {
	if plan == nil || state == nil {
		return
	}

	lenscommon.PreserveNullIfStateEquals(plan.ShowEndZones, &state.ShowEndZones, types.BoolValue(false))
	lenscommon.PreserveNullIfStateEquals(plan.ShowCurrentTimeMarker, &state.ShowCurrentTimeMarker, types.BoolValue(false))
	lenscommon.PreserveNullIfStateEquals(plan.PointVisibility, &state.PointVisibility, types.StringValue("auto"))
	lenscommon.PreserveNullIfStateEquals(plan.LineInterpolation, &state.LineInterpolation, types.StringValue("linear"))
	// Kibana injects bar-styling defaults (show_value_labels=false,
	// minimum_bar_height=1) for bar/bar_stacked layers even when the
	// practitioner omits decorations. Preserve the null plan so the apply
	// matches and no spurious drift appears on subsequent plans.
	lenscommon.PreserveNullIfStateEquals(plan.ShowValueLabels, &state.ShowValueLabels, types.BoolValue(false))
	lenscommon.PreserveNullIfStateEquals(plan.MinimumBarHeight, &state.MinimumBarHeight, types.Int64Value(1))
	lenscommon.PreserveKnownTfValueIfStateNull(plan.ShowEndZones, &state.ShowEndZones)
	lenscommon.PreserveKnownTfValueIfStateNull(plan.ShowCurrentTimeMarker, &state.ShowCurrentTimeMarker)
	lenscommon.PreserveKnownTfValueIfStateNull(plan.PointVisibility, &state.PointVisibility)
	lenscommon.PreserveKnownTfValueIfStateNull(plan.LineInterpolation, &state.LineInterpolation)
	lenscommon.PreserveKnownTfValueIfStateNull(plan.MinimumBarHeight, &state.MinimumBarHeight)
	lenscommon.PreserveKnownTfValueIfStateNull(plan.ShowValueLabels, &state.ShowValueLabels)
	lenscommon.PreserveKnownTfValueIfStateNull(plan.FillOpacity, &state.FillOpacity)
}

func alignXYLegendStateFromPlan(plan, state *models.XYLegendModel) {
	if plan == nil || state == nil {
		return
	}

	lenscommon.PreserveNullIfStateEquals(plan.TruncateAfterLines, &state.TruncateAfterLines, types.Int64Value(1))
	lenscommon.PreserveKnownTfValueIfStateNull(plan.Visibility, &state.Visibility)
	lenscommon.PreserveKnownTfValueIfStateNull(plan.Inside, &state.Inside)
	lenscommon.PreserveKnownTfValueIfStateNull(plan.Position, &state.Position)
	lenscommon.PreserveKnownTfValueIfStateNull(plan.Size, &state.Size)
	lenscommon.PreserveKnownTfValueIfStateNull(plan.Columns, &state.Columns)
	lenscommon.PreserveKnownTfValueIfStateNull(plan.Alignment, &state.Alignment)
}

// populateXYBreakdownDefaults extends the group-by defaults with the `limit` Kibana injects on
// XY DSL `terms` breakdowns (partition charts use `size` instead).
func populateXYBreakdownDefaults(model map[string]any) map[string]any {
	if model != nil && model["operation"] == lenscommon.OperationTerms {
		if _, exists := model["limit"]; !exists {
			model["limit"] = float64(5)
		}
	}
	return lenscommon.PopulateLensGroupByDefaults(model)
}

func alignXYLayerStateFromPlan(planLayers, stateLayers []models.XYLayerModel) {
	n := min(len(stateLayers), len(planLayers))
	for i := range n {
		planLayer, stateLayer := planLayers[i], &stateLayers[i]
		if planLayer.DataLayer != nil && stateLayer.DataLayer != nil {
			lenscommon.PreservePlanJSONIfStateAddsOptionalKeys(planLayer.DataLayer.DataSourceJSON, &stateLayer.DataLayer.DataSourceJSON, "time_field", "name")
			lenscommon.PreservePlanJSONIfStateAddsOptionalKeys(planLayer.DataLayer.XJSON, &stateLayer.DataLayer.XJSON)
			lenscommon.PreservePlanJSONIfStateOmitsOptionalKeysWithDefaults(planLayer.DataLayer.BreakdownByJSON, &stateLayer.DataLayer.BreakdownByJSON, populateXYBreakdownDefaults, "color")
			lenscommon.PreservePlanJSONIfStateAddsOptionalKeys(planLayer.DataLayer.BreakdownByJSON, &stateLayer.DataLayer.BreakdownByJSON, "color")
			lenscommon.PreservePlanNormalizedJSONWithDefaultsIfSemanticallyEqual(planLayer.DataLayer.BreakdownByJSON, &stateLayer.DataLayer.BreakdownByJSON, populateXYBreakdownDefaults)

			m := min(len(stateLayer.DataLayer.Y), len(planLayer.DataLayer.Y))
			for j := range m {
				lenscommon.PreservePlanJSONIfStateOmitsOptionalKeys(planLayer.DataLayer.Y[j].ConfigJSON, &stateLayer.DataLayer.Y[j].ConfigJSON, "color")
				lenscommon.PreservePlanJSONIfStateAddsOptionalKeys(planLayer.DataLayer.Y[j].ConfigJSON, &stateLayer.DataLayer.Y[j].ConfigJSON, "axis_id")
				lenscommon.PreservePlanNormalizedJSONWithDefaultsIfSemanticallyEqual(planLayer.DataLayer.Y[j].ConfigJSON, &stateLayer.DataLayer.Y[j].ConfigJSON, lenscommon.PopulateXYMetricDefaults)
			}
		}

		if planLayer.ReferenceLineLayer == nil || stateLayer.ReferenceLineLayer == nil {
			continue
		}

		lenscommon.PreservePlanJSONIfStateAddsOptionalKeys(planLayer.ReferenceLineLayer.DataSourceJSON, &stateLayer.ReferenceLineLayer.DataSourceJSON, "time_field", "name")
		m := min(len(stateLayer.ReferenceLineLayer.Thresholds), len(planLayer.ReferenceLineLayer.Thresholds))
		for j := range m {
			planThreshold := planLayer.ReferenceLineLayer.Thresholds[j]
			stateThreshold := &stateLayer.ReferenceLineLayer.Thresholds[j]
			restoreTypedOperationIfValueJSONOmitted(planThreshold, stateThreshold)
			drifted := reconcileThresholdAxis(planThreshold, stateThreshold)
			lenscommon.PreserveNullIfStateEquals(planThreshold.Operation, &stateThreshold.Operation, types.StringValue(operationStaticValue))
			lenscommon.PreserveNullJSONIfStateMatchesDefault(planThreshold.ColorJSON, &stateThreshold.ColorJSON, `{"type":"auto"}`)
			if !drifted {
				preserveThresholdValueJSONIfStateIsPlanValue(planThreshold.ValueJSON, &stateThreshold.ValueJSON, planThreshold.Operation)
			}
			// Kibana 9.4 adds `label: ""` to non-static operations; drop it when the plan did not set a label.
			dropEmptyLabelIfPlanOmitsIt(planThreshold.ValueJSON, &stateThreshold.ValueJSON)
			lenscommon.PreservePlanJSONIfStateAddsOptionalKeys(planThreshold.ValueJSON, &stateThreshold.ValueJSON, "axis_id", "color", thresholdAxisKey)
			if !drifted {
				lenscommon.PreservePlanJSONIfStateOmitsOptionalKeys(planThreshold.ValueJSON, &stateThreshold.ValueJSON, thresholdAxisKey)
			}
		}
	}
}

func preserveKnownAxisTitleIfStateBlank(plan *models.AxisTitleModel, state **models.AxisTitleModel) {
	if plan == nil {
		return
	}
	if *state == nil {
		*state = lenscommon.CloneModel(plan)
		return
	}

	lenscommon.PreserveKnownStringIfStateBlank(plan.Value, &(*state).Value)
	lenscommon.PreserveKnownTfValueIfStateNull(plan.Visible, &(*state).Visible)
}

func cloneYAxisConfigModel(model *models.YAxisConfigModel) *models.YAxisConfigModel {
	if model == nil {
		return nil
	}
	cloned := *lenscommon.CloneModel(model)
	cloned.Title = lenscommon.CloneModel(model.Title)
	return &cloned
}

func preserveThresholdValueJSONIfStateIsPlanValue(plan jsontypes.Normalized, state *jsontypes.Normalized, siblingOperation types.String) {
	if !typeutils.IsKnown(plan) || !typeutils.IsKnown(*state) {
		return
	}

	var planObj map[string]any
	if err := json.Unmarshal([]byte(plan.ValueString()), &planObj); err != nil {
		return
	}
	var stateVal any
	if err := json.Unmarshal([]byte(state.ValueString()), &stateVal); err != nil {
		return
	}
	if _, isMap := stateVal.(map[string]any); isMap {
		return
	}
	if !thresholdValueJSONIsStaticValue(planObj, siblingOperation) {
		return
	}
	planValue, hasValue := planObj["value"]
	if !hasValue {
		return
	}
	if reflect.DeepEqual(planValue, stateVal) {
		*state = plan
	}
}

// dropEmptyLabelIfPlanOmitsIt removes an empty-string "label" from the state JSON object when the
// plan JSON object has no "label" key. Other label values are left untouched.
func dropEmptyLabelIfPlanOmitsIt(plan jsontypes.Normalized, state *jsontypes.Normalized) {
	if !typeutils.IsKnown(plan) || !typeutils.IsKnown(*state) || jsonObjectHasKey(plan, "label") {
		return
	}
	stateObj, ok := parseJSONObject(*state)
	if !ok {
		return
	}
	if label, ok := stateObj["label"].(string); !ok || label != "" {
		return
	}
	delete(stateObj, "label")
	b, err := json.Marshal(stateObj)
	if err != nil {
		return
	}
	*state = jsontypes.NewNormalizedValue(string(b))
}

// reconcileThresholdAxis aligns the returned typed axis with the plan. An axis carried inside the plan's
// value_json is not mirrored into the typed attribute, so the returned typed axis is cleared only when it
// agrees with the authored one (an absent axis means "y" on Kibana 9.4/9.5). Otherwise it is kept and
// drifted is true, so remote drift stays visible and callers must not restore plan JSON.
func reconcileThresholdAxis(plan models.ThresholdModel, state *models.ThresholdModel) (drifted bool) {
	if plan.Axis.IsNull() {
		if planJSONAxis, ok := jsonObjectStringKey(plan.ValueJSON, thresholdAxisKey); ok {
			effective := defaultThresholdAxis
			if typeutils.IsKnown(state.Axis) {
				effective = state.Axis.ValueString()
			}
			if effective != planJSONAxis {
				return true
			}
			state.Axis = plan.Axis
			return false
		}
	}
	lenscommon.PreserveNullIfStateEquals(plan.Axis, &state.Axis, types.StringValue(defaultThresholdAxis))
	// Kibana 9.4/9.5 strip an explicit default "y" from the read-back; restore only an authored typed "y".
	if plan.Axis.Equal(types.StringValue(defaultThresholdAxis)) && state.Axis.IsNull() {
		state.Axis = plan.Axis
	}
	return false
}

// parseJSONObject decodes a known JSON object value; ok is false for unknown, invalid or non-object JSON.
func parseJSONObject(j jsontypes.Normalized) (map[string]any, bool) {
	if !typeutils.IsKnown(j) {
		return nil, false
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(j.ValueString()), &obj); err != nil {
		return nil, false
	}
	return obj, true
}

func jsonObjectStringKey(j jsontypes.Normalized, key string) (string, bool) {
	obj, ok := parseJSONObject(j)
	if !ok {
		return "", false
	}
	v, ok := obj[key].(string)
	return v, ok
}

// restoreTypedOperationIfValueJSONOmitted converts a returned whole operation object back to the typed
// operation attribute when the plan authored the threshold with typed attributes only (no value_json).
// The object must carry nothing beyond operation, axis and an empty label, so other drift is not hidden.
func restoreTypedOperationIfValueJSONOmitted(plan models.ThresholdModel, state *models.ThresholdModel) {
	if !plan.ValueJSON.IsNull() || !typeutils.IsKnown(plan.Operation) || !typeutils.IsKnown(state.ValueJSON) || !state.Operation.IsNull() {
		return
	}
	obj, ok := parseJSONObject(state.ValueJSON)
	if !ok {
		return
	}
	op, ok := obj["operation"].(string)
	if !ok || op != plan.Operation.ValueString() {
		return
	}
	for k, v := range obj {
		switch k {
		case "operation", thresholdAxisKey:
		case "label":
			if label, isStr := v.(string); !isStr || label != "" {
				return
			}
		default:
			return
		}
	}
	state.Operation = types.StringValue(op)
	state.ValueJSON = jsontypes.NewNormalizedNull()
}

func jsonObjectHasKey(j jsontypes.Normalized, key string) bool {
	obj, ok := parseJSONObject(j)
	if !ok {
		return false
	}
	_, ok = obj[key]
	return ok
}

func thresholdValueJSONIsStaticValue(planObj map[string]any, siblingOperation types.String) bool {
	if operation, hasOp := planObj["operation"]; hasOp {
		return operation == operationStaticValue
	}
	return typeutils.IsKnown(siblingOperation) && siblingOperation.ValueString() == operationStaticValue
}

func xyLegendEffectivelyUnset(m *models.XYLegendModel) bool {
	if m == nil {
		return true
	}
	return !typeutils.IsKnown(m.Visibility) &&
		!typeutils.IsKnown(m.Position) &&
		!typeutils.IsKnown(m.Size) &&
		!typeutils.IsKnown(m.Inside) &&
		!typeutils.IsKnown(m.Alignment) &&
		!typeutils.IsKnown(m.Columns) &&
		!typeutils.IsKnown(m.TruncateAfterLines) &&
		(m.Statistics.IsNull() || m.Statistics.IsUnknown())
}
