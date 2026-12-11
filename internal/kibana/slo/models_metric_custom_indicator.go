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
	"errors"
	"fmt"

	"github.com/elastic/terraform-provider-elasticstack/generated/kbapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/utils/typeutils"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type tfMetricCustomIndicator struct {
	Index          types.String             `tfsdk:"index"`
	DataViewID     types.String             `tfsdk:"data_view_id"`
	Filter         types.String             `tfsdk:"filter"`
	TimestampField types.String             `tfsdk:"timestamp_field"`
	Good           []tfMetricCustomEquation `tfsdk:"good"`
	Total          []tfMetricCustomEquation `tfsdk:"total"`
}

type tfMetricCustomEquation struct {
	Metrics  []tfMetricCustomMetric `tfsdk:"metrics"`
	Equation types.String           `tfsdk:"equation"`
}

type tfMetricCustomMetric struct {
	Name        types.String `tfsdk:"name"`
	Aggregation types.String `tfsdk:"aggregation"`
	Field       types.String `tfsdk:"field"`
	Filter      types.String `tfsdk:"filter"`
}

// validateMetricAggregationField checks field presence constraints for a metric aggregation:
// doc_count must have no field; all other aggregations require one.
func validateMetricAggregationField(metric tfMetricCustomMetric) error {
	if metric.Aggregation.ValueString() == metricAggregationDocCount {
		if typeutils.IsKnown(metric.Field) {
			return fmt.Errorf("field must not be set when aggregation is doc_count")
		}
	} else {
		if metric.Field.IsNull() || metric.Field.IsUnknown() || metric.Field.ValueString() == "" {
			return fmt.Errorf("field is required when aggregation is not doc_count")
		}
	}
	return nil
}

// metricItemJSON is the wire shape shared by both arms (doc_count and field-based) of the
// custom metric good/total metrics union.
type metricItemJSON struct {
	Name        string  `json:"name"`
	Aggregation string  `json:"aggregation"`
	Field       *string `json:"field,omitempty"`
	Filter      *string `json:"filter,omitempty"`
}

func metricItemFromTF(metric tfMetricCustomMetric) (metricItemJSON, error) {
	if err := validateMetricAggregationField(metric); err != nil {
		return metricItemJSON{}, err
	}
	item := metricItemJSON{
		Name:        metric.Name.ValueString(),
		Aggregation: metric.Aggregation.ValueString(),
		Filter:      typeutils.ValueStringPointer(metric.Filter),
	}
	if metric.Aggregation.ValueString() != metricAggregationDocCount {
		field := metric.Field.ValueString()
		item.Field = &field
	}
	return item, nil
}

func metricItemToTF(item metricItemJSON) tfMetricCustomMetric {
	out := tfMetricCustomMetric{
		Name:        types.StringValue(item.Name),
		Aggregation: types.StringValue(item.Aggregation),
		Field:       types.StringNull(),
		Filter:      types.StringPointerValue(item.Filter),
	}
	if item.Aggregation != metricAggregationDocCount && item.Field != nil {
		out.Field = types.StringValue(*item.Field)
	}
	return out
}

func buildGoodMetricItem(metric tfMetricCustomMetric) (kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesCustomMetric_Params_Good_Metrics_Item, error) {
	item, err := metricItemFromTF(metric)
	if err != nil {
		return kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesCustomMetric_Params_Good_Metrics_Item{}, err
	}
	return unionFromValue[kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesCustomMetric_Params_Good_Metrics_Item](item)
}

func buildTotalMetricItem(metric tfMetricCustomMetric) (kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesCustomMetric_Params_Total_Metrics_Item, error) {
	item, err := metricItemFromTF(metric)
	if err != nil {
		return kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesCustomMetric_Params_Total_Metrics_Item{}, err
	}
	return unionFromValue[kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesCustomMetric_Params_Total_Metrics_Item](item)
}

// metricItemsToTF decodes the generated metrics union items into Terraform metric models.
func metricItemsToTF[T interface{ MarshalJSON() ([]byte, error) }](items []T, label string, diags *diag.Diagnostics) []tfMetricCustomMetric {
	out := make([]tfMetricCustomMetric, 0, len(items))
	for i, it := range items {
		var item metricItemJSON
		err := unionToValue(it, &item)
		if err == nil && item.Name == "" {
			err = errors.New("unrecognised metric variant")
		}
		if err != nil {
			diags.AddError("Unexpected API response", fmt.Sprintf("%s.metrics[%d]: %s", label, i, nestedFilterDecodeError(err)))
			return nil
		}
		out = append(out, metricItemToTF(item))
	}
	return out
}

func (m tfModel) metricCustomIndicatorToAPI() (bool, kbapi.KibanaHTTPAPIsSLOIndicator, diag.Diagnostics) {
	var diags diag.Diagnostics
	if len(m.MetricCustomIndicator) != 1 {
		return false, kbapi.KibanaHTTPAPIsSLOIndicator{}, diags
	}

	ind := m.MetricCustomIndicator[0]
	if len(ind.Good) != 1 || len(ind.Total) != 1 {
		diags.AddError("Invalid configuration", "metric_custom_indicator.good and .total must each have exactly 1 item")
		return true, kbapi.KibanaHTTPAPIsSLOIndicator{}, diags
	}

	goodMetrics := make([]kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesCustomMetric_Params_Good_Metrics_Item, 0, len(ind.Good[0].Metrics))
	for i, metric := range ind.Good[0].Metrics {
		item, err := buildGoodMetricItem(metric)
		if err != nil {
			diags.AddError("Invalid configuration", fmt.Sprintf("good.metrics[%d]: %s", i, err.Error()))
			return true, kbapi.KibanaHTTPAPIsSLOIndicator{}, diags
		}
		goodMetrics = append(goodMetrics, item)
	}

	totalMetrics := make([]kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesCustomMetric_Params_Total_Metrics_Item, 0, len(ind.Total[0].Metrics))
	for i, metric := range ind.Total[0].Metrics {
		item, err := buildTotalMetricItem(metric)
		if err != nil {
			diags.AddError("Invalid configuration", fmt.Sprintf("total.metrics[%d]: %s", i, err.Error()))
			return true, kbapi.KibanaHTTPAPIsSLOIndicator{}, diags
		}
		totalMetrics = append(totalMetrics, item)
	}

	var metricIndicator kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesCustomMetric
	metricIndicator.Type = kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesCustomMetricType(indicatorAddressToType["metric_custom_indicator"])
	p := &metricIndicator.Params
	p.Index = ind.Index.ValueString()
	p.DataViewId = typeutils.ValueStringPointer(ind.DataViewID)
	p.TimestampField = ind.TimestampField.ValueString()
	if typeutils.IsKnown(ind.Filter) {
		f := unionOrDiag[kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesCustomMetric_Params_Filter](&diags, "metric_custom_indicator.filter", ind.Filter.ValueString())
		if diags.HasError() {
			return true, kbapi.KibanaHTTPAPIsSLOIndicator{}, diags
		}
		p.Filter = &f
	}
	p.Good.Metrics = goodMetrics
	p.Good.Equation = ind.Good[0].Equation.ValueString()
	p.Total.Metrics = totalMetrics
	p.Total.Equation = ind.Total[0].Equation.ValueString()

	var result kbapi.KibanaHTTPAPIsSLOIndicator
	if err := result.FromKibanaHTTPAPIsSLOIndicatorPropertiesCustomMetric(metricIndicator); err != nil {
		diags.AddError("Failed to build Custom Metric indicator", err.Error())
		return true, kbapi.KibanaHTTPAPIsSLOIndicator{}, diags
	}
	return true, result, diags
}

func (m *tfModel) populateFromMetricCustomIndicator(apiIndicator kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesCustomMetric) diag.Diagnostics {
	diags := diag.Diagnostics{}

	p := apiIndicator.Params
	ind := tfMetricCustomIndicator{
		Index:          types.StringValue(p.Index),
		TimestampField: types.StringValue(p.TimestampField),
		Filter:         optUnionStringOrDiag(&diags, "metric_custom_indicator.filter", p.Filter),

		DataViewID: typeutils.StringishPointerValue(p.DataViewId)}

	goodMetrics := metricItemsToTF(p.Good.Metrics, "good", &diags)
	totalMetrics := metricItemsToTF(p.Total.Metrics, "total", &diags)
	if diags.HasError() {
		return diags
	}

	ind.Good = []tfMetricCustomEquation{{
		Equation: types.StringValue(p.Good.Equation),
		Metrics:  goodMetrics,
	}}
	ind.Total = []tfMetricCustomEquation{{
		Equation: types.StringValue(p.Total.Equation),
		Metrics:  totalMetrics,
	}}

	m.MetricCustomIndicator = []tfMetricCustomIndicator{ind}
	return diags
}
