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

package slo

import (
	"fmt"
	"slices"

	"github.com/elastic/terraform-provider-elasticstack/generated/kbapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/utils/typeutils"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type tfTimesliceMetricIndicator struct {
	Index          types.String                  `tfsdk:"index"`
	DataViewID     types.String                  `tfsdk:"data_view_id"`
	TimestampField types.String                  `tfsdk:"timestamp_field"`
	Filter         types.String                  `tfsdk:"filter"`
	Metric         []tfTimesliceMetricDefinition `tfsdk:"metric"`
}

type tfTimesliceMetricDefinition struct {
	Metrics    []tfTimesliceMetricMetric `tfsdk:"metrics"`
	Equation   types.String              `tfsdk:"equation"`
	Comparator types.String              `tfsdk:"comparator"`
	Threshold  types.Float64             `tfsdk:"threshold"`
}

type tfTimesliceMetricMetric struct {
	Name        types.String  `tfsdk:"name"`
	Aggregation types.String  `tfsdk:"aggregation"`
	Field       types.String  `tfsdk:"field"`
	Percentile  types.Float64 `tfsdk:"percentile"`
	Filter      types.String  `tfsdk:"filter"`
}

// timesliceMetricItemJSON is the wire shape shared by all arms (basic, percentile and
// doc_count) of the timeslice metric item union.
type timesliceMetricItemJSON struct {
	Name        string   `json:"name"`
	Aggregation string   `json:"aggregation"`
	Field       *string  `json:"field,omitempty"`
	Percentile  *float64 `json:"percentile,omitempty"`
	Filter      *string  `json:"filter,omitempty"`
}

func buildTimesliceMetricItem(metric tfTimesliceMetricMetric, idx int) (kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesTimesliceMetric_Params_Metric_Metrics_Item, diag.Diagnostics) {
	var diags diag.Diagnostics

	item := timesliceMetricItemJSON{
		Name:        metric.Name.ValueString(),
		Aggregation: metric.Aggregation.ValueString(),
	}
	if typeutils.IsKnown(metric.Filter) {
		item.Filter = metric.Filter.ValueStringPointer()
	}

	agg := item.Aggregation
	switch {
	case slices.Contains(timesliceMetricAggregationsBasic, agg):
		field := metric.Field.ValueString()
		item.Field = &field
	case agg == timesliceMetricAggregationPercentile:
		field := metric.Field.ValueString()
		percentile := metric.Percentile.ValueFloat64()
		item.Field = &field
		item.Percentile = &percentile
	case agg == timesliceMetricAggregationDocCount:
	default:
		diags.AddError("Invalid configuration", fmt.Sprintf("metrics[%d]: unsupported aggregation '%s'", idx, agg))
		return kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesTimesliceMetric_Params_Metric_Metrics_Item{}, diags
	}

	out, err := unionFromValue[kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesTimesliceMetric_Params_Metric_Metrics_Item](item)
	if err != nil {
		diags.AddError("Invalid configuration", fmt.Sprintf("metrics[%d]: %s", idx, err.Error()))
	}
	return out, diags
}

func (m tfModel) timesliceMetricIndicatorToAPI() (bool, kbapi.KibanaHTTPAPIsSLOIndicator, diag.Diagnostics) {
	var diags diag.Diagnostics
	if len(m.TimesliceMetricIndicator) != 1 {
		return false, kbapi.KibanaHTTPAPIsSLOIndicator{}, diags
	}

	ind := m.TimesliceMetricIndicator[0]
	if len(ind.Metric) != 1 {
		diags.AddError("Invalid configuration", "timeslice_metric_indicator.metric must have exactly 1 item")
		return true, kbapi.KibanaHTTPAPIsSLOIndicator{}, diags
	}
	metricDef := ind.Metric[0]

	metrics := make([]kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesTimesliceMetric_Params_Metric_Metrics_Item, 0, len(metricDef.Metrics))
	for i, metric := range metricDef.Metrics {
		item, itemDiags := buildTimesliceMetricItem(metric, i)
		diags.Append(itemDiags...)
		if diags.HasError() {
			return true, kbapi.KibanaHTTPAPIsSLOIndicator{}, diags
		}
		metrics = append(metrics, item)
	}

	var tsIndicator kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesTimesliceMetric
	tsIndicator.Type = kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesTimesliceMetricType(indicatorAddressToType["timeslice_metric_indicator"])
	p := &tsIndicator.Params
	p.Index = ind.Index.ValueString()
	p.DataViewId = typeutils.ValueStringPointer(ind.DataViewID)
	p.TimestampField = ind.TimestampField.ValueString()
	if typeutils.IsKnown(ind.Filter) {
		f := unionOrDiag[kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesTimesliceMetric_Params_Filter](&diags, "timeslice_metric_indicator.filter", ind.Filter.ValueString())
		if diags.HasError() {
			return true, kbapi.KibanaHTTPAPIsSLOIndicator{}, diags
		}
		p.Filter = &f
	}
	p.Metric.Metrics = metrics
	p.Metric.Equation = metricDef.Equation.ValueString()
	p.Metric.Comparator = kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesTimesliceMetricParamsMetricComparator(metricDef.Comparator.ValueString())
	p.Metric.Threshold = metricDef.Threshold.ValueFloat64()

	var result kbapi.KibanaHTTPAPIsSLOIndicator
	if err := result.FromKibanaHTTPAPIsSLOIndicatorPropertiesTimesliceMetric(tsIndicator); err != nil {
		diags.AddError("Failed to build Timeslice Metric indicator", err.Error())
		return true, kbapi.KibanaHTTPAPIsSLOIndicator{}, diags
	}
	return true, result, diags
}

func (m *tfModel) populateFromTimesliceMetricIndicator(apiIndicator kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesTimesliceMetric) diag.Diagnostics {
	diags := diag.Diagnostics{}

	p := apiIndicator.Params
	ind := tfTimesliceMetricIndicator{
		Index:          types.StringValue(p.Index),
		TimestampField: types.StringValue(p.TimestampField),
		Filter:         optUnionStringOrDiag(&diags, "timeslice_metric_indicator.filter", p.Filter),

		DataViewID: typeutils.StringishPointerValue(p.DataViewId)}

	tm := make([]tfTimesliceMetricMetric, 0, len(p.Metric.Metrics))
	for _, mm := range p.Metric.Metrics {
		metric := tfTimesliceMetricMetric{
			Field:      types.StringNull(),
			Percentile: types.Float64Null(),
			Filter:     types.StringNull(),
		}
		var item timesliceMetricItemJSON
		if err := unionToValue(mm, &item); err != nil {
			diags.AddError("Unexpected API response", "timeslice metric: "+nestedFilterDecodeError(err))
			return diags
		}
		if item.Name == "" {
			diags.AddError(
				"Unrecognized timeslice metric aggregation type",
				"Could not determine the aggregation type for a timeslice metric entry. The API returned an unrecognized metric variant.",
			)
			return diags
		}
		metric.Name = types.StringValue(item.Name)
		metric.Aggregation = types.StringValue(item.Aggregation)
		metric.Filter = types.StringPointerValue(item.Filter)
		if item.Aggregation != timesliceMetricAggregationDocCount {
			metric.Field = types.StringPointerValue(item.Field)
		}
		if item.Aggregation == timesliceMetricAggregationPercentile {
			metric.Percentile = types.Float64PointerValue(item.Percentile)
		}
		tm = append(tm, metric)
	}

	ind.Metric = []tfTimesliceMetricDefinition{{
		Metrics:    tm,
		Equation:   types.StringValue(p.Metric.Equation),
		Comparator: types.StringValue(string(p.Metric.Comparator)),
		Threshold:  types.Float64Value(p.Metric.Threshold),
	}}

	m.TimesliceMetricIndicator = []tfTimesliceMetricIndicator{ind}
	return diags
}
