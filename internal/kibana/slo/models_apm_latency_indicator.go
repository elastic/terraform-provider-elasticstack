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
	"math"

	"github.com/elastic/terraform-provider-elasticstack/generated/kbapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/utils/typeutils"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type tfApmLatencyIndicator struct {
	Index           types.String `tfsdk:"index"`
	Filter          types.String `tfsdk:"filter"`
	Service         types.String `tfsdk:"service"`
	Environment     types.String `tfsdk:"environment"`
	TransactionType types.String `tfsdk:"transaction_type"`
	TransactionName types.String `tfsdk:"transaction_name"`
	Threshold       types.Int64  `tfsdk:"threshold"`
}

func (m tfModel) apmLatencyIndicatorToAPI() (bool, kbapi.KibanaHTTPAPIsSLOIndicator, diag.Diagnostics) {
	diags := diag.Diagnostics{}
	if len(m.ApmLatencyIndicator) != 1 {
		return false, kbapi.KibanaHTTPAPIsSLOIndicator{}, diags
	}

	ind := m.ApmLatencyIndicator[0]

	var apmLatency kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesApmLatency
	apmLatency.Type = kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesApmLatencyType(indicatorAddressToType["apm_latency_indicator"])
	p := &apmLatency.Params
	p.Index = ind.Index.ValueString()
	p.Service = unionOrDiag[kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesApmLatency_Params_Service](&diags, "apm_latency_indicator.service", ind.Service.ValueString())
	p.Environment = unionOrDiag[kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesApmLatency_Params_Environment](&diags, "apm_latency_indicator.environment", ind.Environment.ValueString())
	p.TransactionType = unionOrDiag[kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesApmLatency_Params_TransactionType](&diags, "apm_latency_indicator.transaction_type", ind.TransactionType.ValueString())
	p.TransactionName = unionOrDiag[kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesApmLatency_Params_TransactionName](&diags, "apm_latency_indicator.transaction_name", ind.TransactionName.ValueString())
	if typeutils.IsKnown(ind.Filter) {
		f := unionOrDiag[kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesApmLatency_Params_Filter](&diags, "apm_latency_indicator.filter", ind.Filter.ValueString())
		p.Filter = &f
	}
	p.Threshold = float64(ind.Threshold.ValueInt64())
	if diags.HasError() {
		return true, kbapi.KibanaHTTPAPIsSLOIndicator{}, diags
	}

	var result kbapi.KibanaHTTPAPIsSLOIndicator
	if err := result.FromKibanaHTTPAPIsSLOIndicatorPropertiesApmLatency(apmLatency); err != nil {
		diags.AddError("Failed to build APM Latency indicator", err.Error())
		return true, kbapi.KibanaHTTPAPIsSLOIndicator{}, diags
	}
	return true, result, diags
}

func (m *tfModel) populateFromApmLatencyIndicator(apiIndicator kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesApmLatency) diag.Diagnostics {
	var diags diag.Diagnostics
	if apiIndicator.Params.Threshold != apiIndicator.Params.Threshold { // NaN check
		diags.AddError("Invalid API response", "indicator.params.threshold must be a valid number")
		return diags
	}
	threshold := float64(apiIndicator.Params.Threshold)
	if math.IsInf(threshold, 0) || threshold < 0 {
		diags.AddError("Invalid API response", "indicator.params.threshold must be a non-negative finite number")
		return diags
	}

	p := apiIndicator.Params
	m.ApmLatencyIndicator = []tfApmLatencyIndicator{{
		Environment:     unionStringOrDiag(&diags, "apm_latency_indicator.environment", p.Environment),
		Service:         unionStringOrDiag(&diags, "apm_latency_indicator.service", p.Service),
		TransactionType: unionStringOrDiag(&diags, "apm_latency_indicator.transaction_type", p.TransactionType),
		TransactionName: unionStringOrDiag(&diags, "apm_latency_indicator.transaction_name", p.TransactionName),
		Index:           types.StringValue(p.Index),
		Filter:          optUnionStringOrDiag(&diags, "apm_latency_indicator.filter", p.Filter),
		Threshold:       types.Int64Value(int64(p.Threshold)),
	}}

	return diags
}
