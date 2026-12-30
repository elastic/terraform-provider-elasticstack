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
	"github.com/elastic/terraform-provider-elasticstack/generated/kbapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/utils/typeutils"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type tfHistogramCustomIndicator struct {
	Index          types.String       `tfsdk:"index"`
	DataViewID     types.String       `tfsdk:"data_view_id"`
	Filter         types.String       `tfsdk:"filter"`
	TimestampField types.String       `tfsdk:"timestamp_field"`
	Good           []tfHistogramRange `tfsdk:"good"`
	Total          []tfHistogramRange `tfsdk:"total"`
}

type tfHistogramRange struct {
	Aggregation types.String  `tfsdk:"aggregation"`
	Field       types.String  `tfsdk:"field"`
	Filter      types.String  `tfsdk:"filter"`
	From        types.Float64 `tfsdk:"from"`
	To          types.Float64 `tfsdk:"to"`
}

func (m tfModel) histogramCustomIndicatorToAPI() (bool, kbapi.KibanaHTTPAPIsSLOIndicator, diag.Diagnostics) {
	var diags diag.Diagnostics
	if len(m.HistogramCustomIndicator) != 1 {
		return false, kbapi.KibanaHTTPAPIsSLOIndicator{}, diags
	}

	ind := m.HistogramCustomIndicator[0]
	if len(ind.Good) != 1 || len(ind.Total) != 1 {
		diags.AddError("Invalid configuration", "histogram_custom_indicator.good and .total must each have exactly 1 item")
		return true, kbapi.KibanaHTTPAPIsSLOIndicator{}, diags
	}

	var histIndicator kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesHistogram
	histIndicator.Type = kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesHistogramType(indicatorAddressToType["histogram_custom_indicator"])
	p := &histIndicator.Params
	p.Index = ind.Index.ValueString()
	p.DataViewId = typeutils.ValueStringPointer(ind.DataViewID)
	p.TimestampField = ind.TimestampField.ValueString()
	if typeutils.IsKnown(ind.Filter) {
		f := unionOrDiag[kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesHistogram_Params_Filter](&diags, "histogram_custom_indicator.filter", ind.Filter.ValueString())
		p.Filter = &f
	}
	p.Good = unionOrDiag[kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesHistogram_Params_Good](&diags, "histogram_custom_indicator.good", histogramRangeToJSON(ind.Good[0]))
	p.Total = unionOrDiag[kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesHistogram_Params_Total](&diags, "histogram_custom_indicator.total", histogramRangeToJSON(ind.Total[0]))
	if diags.HasError() {
		return true, kbapi.KibanaHTTPAPIsSLOIndicator{}, diags
	}

	var result kbapi.KibanaHTTPAPIsSLOIndicator
	if err := result.FromKibanaHTTPAPIsSLOIndicatorPropertiesHistogram(histIndicator); err != nil {
		diags.AddError("Failed to build Histogram indicator", err.Error())
		return true, kbapi.KibanaHTTPAPIsSLOIndicator{}, diags
	}
	return true, result, diags
}

// histogramRangeJSON is the wire shape shared by both arms (value_count and range) of the
// histogram good/total union.
type histogramRangeJSON struct {
	Aggregation string   `json:"aggregation"`
	Field       string   `json:"field"`
	Filter      *string  `json:"filter,omitempty"`
	From        *float64 `json:"from,omitempty"`
	To          *float64 `json:"to,omitempty"`
}

func histogramRangeToJSON(r tfHistogramRange) histogramRangeJSON {
	return histogramRangeJSON{
		Aggregation: r.Aggregation.ValueString(),
		Field:       r.Field.ValueString(),
		Filter:      typeutils.ValueStringPointer(r.Filter),
		From:        typeutils.Float64PointerValue(r.From),
		To:          typeutils.Float64PointerValue(r.To),
	}
}

func histogramRangeFromJSON(r histogramRangeJSON) tfHistogramRange {
	return tfHistogramRange{
		Field:       types.StringValue(r.Field),
		Aggregation: types.StringValue(r.Aggregation),
		Filter:      types.StringPointerValue(r.Filter),
		From:        types.Float64PointerValue(r.From),
		To:          types.Float64PointerValue(r.To),
	}
}

func (m *tfModel) populateFromHistogramCustomIndicator(apiIndicator kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesHistogram) diag.Diagnostics {
	diags := diag.Diagnostics{}

	p := apiIndicator.Params

	var good, total histogramRangeJSON
	if err := unionToValue(p.Good, &good); err != nil {
		diags.AddError("Unexpected API response", "histogram indicator good: "+nestedFilterDecodeError(err))
	}
	if err := unionToValue(p.Total, &total); err != nil {
		diags.AddError("Unexpected API response", "histogram indicator total: "+nestedFilterDecodeError(err))
	}
	if diags.HasError() {
		return diags
	}

	m.HistogramCustomIndicator = []tfHistogramCustomIndicator{{
		Index:          types.StringValue(p.Index),
		TimestampField: types.StringValue(p.TimestampField),
		Filter:         optUnionStringOrDiag(&diags, "histogram_custom_indicator.filter", p.Filter),
		Good:           []tfHistogramRange{histogramRangeFromJSON(good)},
		Total:          []tfHistogramRange{histogramRangeFromJSON(total)},
		DataViewID:     typeutils.StringishPointerValue(p.DataViewId),
	}}
	return diags
}
