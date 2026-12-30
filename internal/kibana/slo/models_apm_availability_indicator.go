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

type tfApmAvailabilityIndicator struct {
	Index           types.String `tfsdk:"index"`
	Filter          types.String `tfsdk:"filter"`
	Service         types.String `tfsdk:"service"`
	Environment     types.String `tfsdk:"environment"`
	TransactionType types.String `tfsdk:"transaction_type"`
	TransactionName types.String `tfsdk:"transaction_name"`
}

func (m tfModel) apmAvailabilityIndicatorToAPI() (bool, kbapi.KibanaHTTPAPIsSLOIndicator, diag.Diagnostics) {
	diags := diag.Diagnostics{}
	if len(m.ApmAvailabilityIndicator) != 1 {
		return false, kbapi.KibanaHTTPAPIsSLOIndicator{}, diags
	}

	ind := m.ApmAvailabilityIndicator[0]

	var apmAvailability kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesApmAvailability
	apmAvailability.Type = kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesApmAvailabilityType(indicatorAddressToType["apm_availability_indicator"])
	p := &apmAvailability.Params
	p.Index = ind.Index.ValueString()
	p.Service = unionOrDiag[kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesApmAvailability_Params_Service](&diags, "apm_availability_indicator.service", ind.Service.ValueString())
	p.Environment = unionOrDiag[kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesApmAvailability_Params_Environment](&diags, "apm_availability_indicator.environment", ind.Environment.ValueString())
	p.TransactionType = unionOrDiag[kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesApmAvailability_Params_TransactionType](
		&diags, "apm_availability_indicator.transaction_type", ind.TransactionType.ValueString())
	p.TransactionName = unionOrDiag[kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesApmAvailability_Params_TransactionName](
		&diags, "apm_availability_indicator.transaction_name", ind.TransactionName.ValueString())
	if typeutils.IsKnown(ind.Filter) {
		f := unionOrDiag[kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesApmAvailability_Params_Filter](&diags, "apm_availability_indicator.filter", ind.Filter.ValueString())
		p.Filter = &f
	}
	if diags.HasError() {
		return true, kbapi.KibanaHTTPAPIsSLOIndicator{}, diags
	}

	var result kbapi.KibanaHTTPAPIsSLOIndicator
	if err := result.FromKibanaHTTPAPIsSLOIndicatorPropertiesApmAvailability(apmAvailability); err != nil {
		diags.AddError("Failed to build APM Availability indicator", err.Error())
		return true, kbapi.KibanaHTTPAPIsSLOIndicator{}, diags
	}
	return true, result, diags
}

func (m *tfModel) populateFromApmAvailabilityIndicator(apiIndicator kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesApmAvailability) diag.Diagnostics {
	diags := diag.Diagnostics{}

	p := apiIndicator.Params
	m.ApmAvailabilityIndicator = []tfApmAvailabilityIndicator{{
		Environment:     unionStringOrDiag(&diags, "apm_availability_indicator.environment", p.Environment),
		Service:         unionStringOrDiag(&diags, "apm_availability_indicator.service", p.Service),
		TransactionType: unionStringOrDiag(&diags, "apm_availability_indicator.transaction_type", p.TransactionType),
		TransactionName: unionStringOrDiag(&diags, "apm_availability_indicator.transaction_name", p.TransactionName),
		Index:           types.StringValue(p.Index),
		Filter:          optUnionStringOrDiag(&diags, "apm_availability_indicator.filter", p.Filter),
	}}

	return diags
}
