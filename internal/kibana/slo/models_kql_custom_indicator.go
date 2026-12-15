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
	"encoding/json"
	"fmt"

	"github.com/elastic/terraform-provider-elasticstack/generated/kbapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/utils/typeutils"
	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// tfKqlKqlObjectAttrTypes matches the filter_kql / good_kql / total_kql SingleNestedAttribute schema
// (kql_query + list of filter rows with JSON query). Using types.Object holds unknown/null safely.
var (
	tfKqlFilterRowObjectType = types.ObjectType{AttrTypes: map[string]attr.Type{
		attrQuery: jsontypes.NormalizedType{},
	}}
	tfKqlKqlObjectAttrTypes = map[string]attr.Type{
		attrKqlQuery: types.StringType,
		attrFilters:  types.ListType{ElemType: tfKqlFilterRowObjectType},
	}
)

type tfKqlCustomIndicator struct {
	Index          types.String `tfsdk:"index"`
	DataViewID     types.String `tfsdk:"data_view_id"`
	Filter         types.String `tfsdk:"filter"`
	FilterKql      types.Object `tfsdk:"filter_kql"`
	Good           types.String `tfsdk:"good"`
	GoodKql        types.Object `tfsdk:"good_kql"`
	Total          types.String `tfsdk:"total"`
	TotalKql       types.Object `tfsdk:"total_kql"`
	TimestampField types.String `tfsdk:"timestamp_field"`
}

func (m tfModel) kqlCustomIndicatorToAPI() (bool, kbapi.KibanaHTTPAPIsSLOIndicator, diag.Diagnostics) {
	diags := diag.Diagnostics{}
	if len(m.KqlCustomIndicator) != 1 {
		return false, kbapi.KibanaHTTPAPIsSLOIndicator{}, diags
	}

	ind := m.KqlCustomIndicator[0]

	var kqlIndicator kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesCustomKql
	kqlIndicator.Type = kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesCustomKqlType(indicatorAddressToType["kql_custom_indicator"])
	kqlIndicator.Params.Index = ind.Index.ValueString()
	kqlIndicator.Params.DataViewId = typeutils.ValueStringPointer(ind.DataViewID)
	kqlIndicator.Params.TimestampField = ind.TimestampField.ValueString()

	if typeutils.IsKnown(ind.FilterKql) && !ind.FilterKql.IsNull() {
		f, fDiags := kqlTFFormToUnion[kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesCustomKql_Params_Filter](ind.FilterKql, "kql_custom_indicator.filter_kql")
		diags.Append(fDiags...)
		if diags.HasError() {
			return true, kbapi.KibanaHTTPAPIsSLOIndicator{}, diags
		}
		kqlIndicator.Params.Filter = &f
	} else if typeutils.IsKnown(ind.Filter) {
		f, err := unionFromValue[kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesCustomKql_Params_Filter](ind.Filter.ValueString())
		if err != nil {
			diags.AddError("Invalid configuration", "kql_custom_indicator.filter: "+err.Error())
			return true, kbapi.KibanaHTTPAPIsSLOIndicator{}, diags
		}
		kqlIndicator.Params.Filter = &f
	}

	// Default good and total to empty string if not provided, as they are required by the API.
	if typeutils.IsKnown(ind.GoodKql) && !ind.GoodKql.IsNull() {
		g, gDiags := kqlTFFormToUnion[kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesCustomKql_Params_Good](ind.GoodKql, "kql_custom_indicator.good_kql")
		diags.Append(gDiags...)
		if diags.HasError() {
			return true, kbapi.KibanaHTTPAPIsSLOIndicator{}, diags
		}
		kqlIndicator.Params.Good = g
	} else {
		goodStr := ""
		if typeutils.IsKnown(ind.Good) {
			goodStr = ind.Good.ValueString()
		}
		g, err := unionFromValue[kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesCustomKql_Params_Good](goodStr)
		if err != nil {
			diags.AddError("Invalid configuration", "kql_custom_indicator.good: "+err.Error())
			return true, kbapi.KibanaHTTPAPIsSLOIndicator{}, diags
		}
		kqlIndicator.Params.Good = g
	}

	if typeutils.IsKnown(ind.TotalKql) && !ind.TotalKql.IsNull() {
		t, tDiags := kqlTFFormToUnion[kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesCustomKql_Params_Total](ind.TotalKql, "kql_custom_indicator.total_kql")
		diags.Append(tDiags...)
		if diags.HasError() {
			return true, kbapi.KibanaHTTPAPIsSLOIndicator{}, diags
		}
		kqlIndicator.Params.Total = t
	} else {
		totalStr := ""
		if typeutils.IsKnown(ind.Total) {
			totalStr = ind.Total.ValueString()
		}
		t, err := unionFromValue[kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesCustomKql_Params_Total](totalStr)
		if err != nil {
			diags.AddError("Invalid configuration", "kql_custom_indicator.total: "+err.Error())
			return true, kbapi.KibanaHTTPAPIsSLOIndicator{}, diags
		}
		kqlIndicator.Params.Total = t
	}

	var result kbapi.KibanaHTTPAPIsSLOIndicator
	if err := result.FromKibanaHTTPAPIsSLOIndicatorPropertiesCustomKql(kqlIndicator); err != nil {
		diags.AddError("Failed to build KQL indicator", err.Error())
		return true, kbapi.KibanaHTTPAPIsSLOIndicator{}, diags
	}
	return true, result, diags
}

func (m *tfModel) populateFromKqlCustomIndicator(apiIndicator kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesCustomKql) diag.Diagnostics {
	diags := diag.Diagnostics{}

	p := apiIndicator.Params
	ind := tfKqlCustomIndicator{
		Index:          types.StringValue(p.Index),
		TimestampField: types.StringValue(p.TimestampField),
		Filter:         types.StringNull(),
		FilterKql:      types.ObjectNull(tfKqlKqlObjectAttrTypes),
		Good:           types.StringNull(),
		GoodKql:        types.ObjectNull(tfKqlKqlObjectAttrTypes),
		Total:          types.StringNull(),
		TotalKql:       types.ObjectNull(tfKqlKqlObjectAttrTypes),
		DataViewID:     types.StringNull(),
	}

	if p.Filter != nil {
		s, k, kDiags := kqlUnionToTF(p.Filter)
		diags.Append(kDiags...)
		ind.Filter = s
		ind.FilterKql = k
	}
	g, gK, gDiags := kqlUnionToTF(p.Good)
	diags.Append(gDiags...)
	ind.Good, ind.GoodKql = g, gK
	t, tK, tDiags := kqlUnionToTF(p.Total)
	diags.Append(tDiags...)
	ind.Total, ind.TotalKql = t, tK

	ind.DataViewID = typeutils.StringishPointerValue(p.DataViewId)

	m.KqlCustomIndicator = []tfKqlCustomIndicator{ind}
	return diags
}

// kqlTFFormToUnion converts a Terraform KQL object form to a generated union type.
func kqlTFFormToUnion[T any, PT interface {
	*T
	UnmarshalJSON(data []byte) error
}](obj types.Object, errPrefix string) (T, diag.Diagnostics) {
	var diags diag.Diagnostics
	var zero T
	one, d := kqlTFFormToAPI1(obj, errPrefix)
	diags.Append(d...)
	if diags.HasError() {
		return zero, diags
	}
	out, err := unionFromValue[T, PT](one)
	if err != nil {
		diags.AddError("Invalid configuration", errPrefix+": "+err.Error())
		return zero, diags
	}
	return out, diags
}

// kqlTFFormToAPI1 maps Terraform object-form KQL to the kbapi object union arm (KqlQuery + Filters).
func kqlTFFormToAPI1(obj types.Object, errPrefix string) (kbapi.KibanaHTTPAPIsSLOKqlWithFilters, diag.Diagnostics) {
	var diags diag.Diagnostics
	attrs := obj.Attributes()
	var kq string
	if k, ok := attrs[attrKqlQuery].(types.String); ok && typeutils.IsKnown(k) {
		if s := k.ValueString(); s != "" {
			kq = s
		}
	}
	// The API requires both fields, so default to an empty list rather than omitting it.
	filters := []kbapi.KibanaHTTPAPIsSLOFilter{}
	fl, ok := attrs[attrFilters].(types.List)
	if ok && typeutils.IsKnown(fl) && !fl.IsNull() {
		elems := fl.Elements()
		if len(elems) > 0 {
			rows := make([]kbapi.KibanaHTTPAPIsSLOFilter, 0, len(elems))
			for i, e := range elems {
				rowObj, ok := e.(types.Object)
				if !ok {
					diags.AddError("Invalid configuration", errPrefix+fmt.Sprintf(".filters[%d]", i)+": expected object row")
					continue
				}
				qv, has := rowObj.Attributes()[attrQuery]
				if !has {
					diags.AddError("Invalid configuration", errPrefix+fmt.Sprintf(".filters[%d]", i)+": missing query")
					continue
				}
				n, ok := qv.(jsontypes.Normalized)
				if !ok {
					diags.AddError("Invalid configuration", errPrefix+fmt.Sprintf(".filters[%d]", i)+": query is not JSON")
					continue
				}
				// A known null filter query is not the same as unknown: IsKnown is false for
				// both, so we must inspect null/unknown on the value directly.
				if n.IsUnknown() {
					diags.AddError("Invalid configuration", fmt.Sprintf("%s.filters[%d].query: value is not yet known", errPrefix, i))
					continue
				}
				if n.IsNull() {
					diags.AddError("Invalid configuration", fmt.Sprintf("%s.filters[%d].query: a JSON object is required for a filter row in this list (null is not valid)", errPrefix, i))
					continue
				}
				qm := make(map[string]any)
				if err := json.Unmarshal([]byte(n.ValueString()), &qm); err != nil {
					diags.AddError("Invalid configuration", fmt.Sprintf("%s.filters[%d]: query JSON: %s", errPrefix, i, err))
					continue
				}
				rows = append(rows, kbapi.KibanaHTTPAPIsSLOFilter{Query: qm})
			}
			if diags.HasError() {
				return kbapi.KibanaHTTPAPIsSLOKqlWithFilters{}, diags
			}
			filters = rows
		}
	}
	// Allow object form with only filters (KqlQuery optional) or only kql_query.
	return kbapi.KibanaHTTPAPIsSLOKqlWithFilters{KqlQuery: kq, Filters: filters}, diags
}

func kqlAPIFilterRowToTF(f kbapi.KibanaHTTPAPIsSLOFilter) (types.Object, diag.Diagnostics) {
	var diags diag.Diagnostics
	if f.Query == nil {
		qn := jsontypes.NewNormalizedNull()
		row, oDiags := types.ObjectValue(tfKqlFilterRowObjectType.AttrTypes, map[string]attr.Value{
			attrQuery: qn,
		})
		diags.Append(oDiags...)
		return row, diags
	}
	b, err := json.Marshal(f.Query)
	if err != nil {
		diags.AddError("Unexpected API response", "SLO filter query: "+err.Error())
		return types.ObjectNull(tfKqlFilterRowObjectType.AttrTypes), diags
	}
	qn := jsontypes.NewNormalizedValue(string(b))
	row, oDiags := types.ObjectValue(tfKqlFilterRowObjectType.AttrTypes, map[string]attr.Value{
		attrQuery: qn,
	})
	diags.Append(oDiags...)
	return row, diags
}

func kqlObjectShapeAPIToTF(kq string, filters []kbapi.KibanaHTTPAPIsSLOFilter) (types.Object, diag.Diagnostics) {
	var diags diag.Diagnostics
	// The API always returns kqlQuery; an empty value means it was not configured.
	kqlStr := types.StringNull()
	if kq != "" {
		kqlStr = types.StringValue(kq)
	}
	var listVal types.List
	if len(filters) == 0 {
		empty, lDiags := types.ListValue(tfKqlFilterRowObjectType, []attr.Value{})
		diags.Append(lDiags...)
		listVal = empty
	} else {
		rows := make([]attr.Value, 0, len(filters))
		for i := range filters {
			row, d := kqlAPIFilterRowToTF(filters[i])
			diags.Append(d...)
			if diags.HasError() {
				return types.ObjectNull(tfKqlKqlObjectAttrTypes), diags
			}
			rows = append(rows, row)
		}
		lv, lDiags := types.ListValue(tfKqlFilterRowObjectType, rows)
		diags.Append(lDiags...)
		listVal = lv
	}
	obj, oDiags := types.ObjectValue(tfKqlKqlObjectAttrTypes, map[string]attr.Value{
		attrKqlQuery: kqlStr,
		attrFilters:  listVal,
	})
	diags.Append(oDiags...)
	return obj, diags
}

func kqlObjectAPIToTFFormIfRich(o kbapi.KibanaHTTPAPIsSLOKqlWithFilters) (types.String, types.Object, diag.Diagnostics) {
	var diags diag.Diagnostics
	if len(o.Filters) > 0 {
		obj, d := kqlObjectShapeAPIToTF(o.KqlQuery, o.Filters)
		diags.Append(d...)
		if diags.HasError() {
			return types.StringNull(), types.ObjectNull(tfKqlKqlObjectAttrTypes), diags
		}
		return types.StringNull(), obj, diags
	}
	return types.StringValue(o.KqlQuery), types.ObjectNull(tfKqlKqlObjectAttrTypes), diags
}

// kqlUnionToTF maps any generated string-or-object KQL union to the legacy string and/or _kql
// object attributes in Terraform state.
func kqlUnionToTF(union interface{ MarshalJSON() ([]byte, error) }) (types.String, types.Object, diag.Diagnostics) {
	nullResult := func(d diag.Diagnostics) (types.String, types.Object, diag.Diagnostics) {
		return types.StringNull(), types.ObjectNull(tfKqlKqlObjectAttrTypes), d
	}

	raw, err := union.MarshalJSON()
	if err != nil || len(raw) == 0 || string(raw) == "null" {
		return nullResult(diag.Diagnostics{})
	}

	var str string
	if err := json.Unmarshal(raw, &str); err == nil {
		return types.StringValue(str), types.ObjectNull(tfKqlKqlObjectAttrTypes), diag.Diagnostics{}
	}

	var o kbapi.KibanaHTTPAPIsSLOKqlWithFilters
	if err := json.Unmarshal(raw, &o); err == nil {
		return kqlObjectAPIToTFFormIfRich(o)
	}
	return nullResult(diag.Diagnostics{})
}
