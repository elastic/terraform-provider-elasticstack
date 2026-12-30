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

package dataview

import (
	"context"
	"testing"

	"github.com/elastic/terraform-provider-elasticstack/generated/kbapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/utils/typeutils"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func TestPopulateFromAPI(t *testing.T) {
	ctx := context.Background()
	var diags diag.Diagnostics
	countFive := 5

	tests := []struct {
		name          string
		response      kbapi.DataViewsDataViewResponseObject
		existingModel dataViewModel
		expectedModel dataViewModel
	}{
		{
			name: "all fields",
			existingModel: dataViewModel{
				ID:      types.StringValue("existing-space-id/existing-id"),
				SpaceID: types.StringValue("existing-space-id"),
				DataView: typeutils.ObjectValueFrom(ctx, &innerModel{
					SourceFilters:   types.ListNull(types.StringType),
					FieldAttributes: NewFieldAttrsNull(getFieldAttrElemType()),
					RuntimeFieldMap: types.MapNull(getRuntimeFieldMapElemType(ctx)),
					FieldFormats:    types.MapNull(getFieldFormatElemType(ctx)),
					Namespaces:      typeutils.ListValueFrom(ctx, []string{"existing-namespace"}, types.StringType, path.Root("data_view").AtName("namespaces"), &diags),
				}, getDataViewAttrTypes(ctx), path.Root("data_view"), &diags),
			},
			response: kbapi.DataViewsDataViewResponseObject{
				DataView: &dataViewsDataViewResponseObjectInner{
					Title:         new("title"),
					Name:          new("name"),
					Id:            new("id"),
					TimeFieldName: new("time_field_name"),
					AllowNoIndex:  new(true),
					SourceFilters: &kbapi.DataViewsSourcefilters{
						{Value: "field1"},
						{Value: "field2"},
					},
					FieldAttrs: &map[string]kbapi.DataViewsFieldattrs{
						"field1": {
							CustomLabel: new("custom_label"),
							Count:       new(10),
						},
					},
					FieldFormats: &kbapi.DataViewsFieldformats{
						"field1": kbapi.DataViewsFieldformat{
							Id:     new("field1"),
							Params: nil,
						},
					},
					RuntimeFieldMap: &map[string]kbapi.DataViewsRuntimefieldmap{
						"runtime_field": {
							Type: "keyword",
							Script: dataViewsRuntimefieldmapScript{
								Source: new("emit('hello')"),
							},
						},
					},
				},
			},
			expectedModel: dataViewModel{
				ID:      types.StringValue("existing-space-id/id"),
				SpaceID: types.StringValue("existing-space-id"),
				DataView: typeutils.ObjectValueFrom(ctx, &innerModel{
					Title:         types.StringValue("title"),
					Name:          types.StringValue("name"),
					ID:            types.StringValue("id"),
					TimeFieldName: types.StringValue("time_field_name"),
					SourceFilters: typeutils.ListValueFrom(ctx, []string{"field1", "field2"}, types.StringType, path.Root("data_view").AtName("source_filters"), &diags),
					FieldAttributes: FieldAttrsValue{
						MapValue: typeutils.MapValueFrom(ctx, map[string]fieldAttrModel{
							"field1": {
								CustomLabel: types.StringValue("custom_label"),
								Count:       types.Int64Value(10),
							},
						}, getFieldAttrElemType(), path.Root("data_view").AtName("field_attrs"), &diags),
					},
					RuntimeFieldMap: typeutils.MapValueFrom(ctx, map[string]runtimeFieldModel{
						"runtime_field": {
							Type:         types.StringValue("keyword"),
							ScriptSource: types.StringValue("emit('hello')"),
						},
					}, getRuntimeFieldMapElemType(ctx), path.Root("data_view").AtName("runtime_field_map"), &diags),
					FieldFormats: typeutils.MapValueFrom(ctx, map[string]fieldFormatModel{
						"field1": {
							ID:     types.StringValue("field1"),
							Params: types.ObjectNull(getFieldFormatParamsAttrTypes(ctx)),
						},
					}, getFieldFormatElemType(ctx), path.Root("data_view").AtName("field_formats"), &diags),
					AllowNoIndex: types.BoolValue(true),
					Namespaces:   typeutils.ListValueFrom(ctx, []string{"existing-namespace"}, types.StringType, path.Root("data_view").AtName("namespaces"), &diags),
				}, getDataViewAttrTypes(ctx), path.Root("data_view"), &diags),
			},
		},
		{
			// When sending no value, the response from Kibana is ["default"]
			name: "handleNamespaces_null_default",
			existingModel: dataViewModel{
				ID:      types.StringValue("default/id"),
				SpaceID: types.StringValue("default"),
				DataView: typeutils.ObjectValueFrom(ctx, &innerModel{
					ID:              types.StringValue("id"),
					Namespaces:      typeutils.ListValueFrom[string](ctx, nil, types.StringType, path.Root("data_view").AtName("namespaces"), &diags),
					SourceFilters:   types.ListNull(types.StringType),
					FieldAttributes: NewFieldAttrsNull(getFieldAttrElemType()),
					RuntimeFieldMap: types.MapNull(getRuntimeFieldMapElemType(ctx)),
					FieldFormats:    types.MapNull(getFieldFormatElemType(ctx)),
				}, getDataViewAttrTypes(ctx), path.Root("data_view"), &diags),
			},
			response: kbapi.DataViewsDataViewResponseObject{
				DataView: &dataViewsDataViewResponseObjectInner{
					Id:         new("id"),
					Namespaces: &[]string{"default"},
				},
			},
			expectedModel: dataViewModel{
				ID:      types.StringValue("default/id"),
				SpaceID: types.StringValue("default"),
				DataView: typeutils.ObjectValueFrom(ctx, &innerModel{
					ID:              types.StringValue("id"),
					Namespaces:      typeutils.ListValueFrom[string](ctx, nil, types.StringType, path.Root("data_view").AtName("namespaces"), &diags),
					SourceFilters:   types.ListNull(types.StringType),
					FieldAttributes: NewFieldAttrsNull(getFieldAttrElemType()),
					RuntimeFieldMap: types.MapNull(getRuntimeFieldMapElemType(ctx)),
					FieldFormats:    types.MapNull(getFieldFormatElemType(ctx)),
				}, getDataViewAttrTypes(ctx), path.Root("data_view"), &diags),
			},
		},
		{
			// When sending the SpaceID as the namespace, the response from Kibana should be the same
			name: "handleNamespaces_populated_default",
			existingModel: dataViewModel{
				ID:      types.StringValue("space_id/dataview_id"),
				SpaceID: types.StringValue("space_id"),
				DataView: typeutils.ObjectValueFrom(ctx, &innerModel{
					ID:              types.StringValue("dataview_id"),
					Namespaces:      typeutils.ListValueFrom(ctx, []string{"space_id"}, types.StringType, path.Root("data_view").AtName("namespaces"), &diags),
					SourceFilters:   types.ListNull(types.StringType),
					FieldAttributes: NewFieldAttrsNull(getFieldAttrElemType()),
					RuntimeFieldMap: types.MapNull(getRuntimeFieldMapElemType(ctx)),
					FieldFormats:    types.MapNull(getFieldFormatElemType(ctx)),
				}, getDataViewAttrTypes(ctx), path.Root("data_view"), &diags),
			},
			response: kbapi.DataViewsDataViewResponseObject{
				DataView: &dataViewsDataViewResponseObjectInner{
					Id:         new("dataview_id"),
					Namespaces: &[]string{"space_id"},
				},
			},
			expectedModel: dataViewModel{
				ID:      types.StringValue("space_id/dataview_id"),
				SpaceID: types.StringValue("space_id"),
				DataView: typeutils.ObjectValueFrom(ctx, &innerModel{
					ID:              types.StringValue("dataview_id"),
					Namespaces:      typeutils.ListValueFrom(ctx, []string{"space_id"}, types.StringType, path.Root("data_view").AtName("namespaces"), &diags),
					SourceFilters:   types.ListNull(types.StringType),
					FieldAttributes: NewFieldAttrsNull(getFieldAttrElemType()),
					RuntimeFieldMap: types.MapNull(getRuntimeFieldMapElemType(ctx)),
					FieldFormats:    types.MapNull(getFieldFormatElemType(ctx)),
				}, getDataViewAttrTypes(ctx), path.Root("data_view"), &diags),
			},
		},
		{
			// When sending a populated list, the response from Kibana should be the same list
			name: "handleNamespaces_populated_default",
			existingModel: dataViewModel{
				ID:      types.StringValue("test/placeholder"),
				SpaceID: types.StringValue("test"),
				DataView: typeutils.ObjectValueFrom(ctx, &innerModel{
					ID:              types.StringValue("placeholder"),
					Namespaces:      typeutils.ListValueFrom(ctx, []string{"ns1", "ns2"}, types.StringType, path.Root("data_view").AtName("namespaces"), &diags),
					SourceFilters:   types.ListNull(types.StringType),
					FieldAttributes: NewFieldAttrsNull(getFieldAttrElemType()),
					RuntimeFieldMap: types.MapNull(getRuntimeFieldMapElemType(ctx)),
					FieldFormats:    types.MapNull(getFieldFormatElemType(ctx)),
				}, getDataViewAttrTypes(ctx), path.Root("data_view"), &diags),
			},
			response: kbapi.DataViewsDataViewResponseObject{
				DataView: &dataViewsDataViewResponseObjectInner{
					Id:         new("placeholder"),
					Namespaces: &[]string{"test", "ns1", "ns2"},
				},
			},
			expectedModel: dataViewModel{
				ID:      types.StringValue("test/placeholder"),
				SpaceID: types.StringValue("test"),
				DataView: typeutils.ObjectValueFrom(ctx, &innerModel{
					ID:              types.StringValue("placeholder"),
					Namespaces:      typeutils.ListValueFrom(ctx, []string{"ns1", "ns2"}, types.StringType, path.Root("data_view").AtName("namespaces"), &diags),
					SourceFilters:   types.ListNull(types.StringType),
					FieldAttributes: NewFieldAttrsNull(getFieldAttrElemType()),
					RuntimeFieldMap: types.MapNull(getRuntimeFieldMapElemType(ctx)),
					FieldFormats:    types.MapNull(getFieldFormatElemType(ctx)),
				}, getDataViewAttrTypes(ctx), path.Root("data_view"), &diags),
			},
		},
		{
			name: "field_attrs_omitted_strips_server_count_only",
			existingModel: dataViewModel{
				ID:      types.StringValue("existing-space-id/view-id"),
				SpaceID: types.StringValue("existing-space-id"),
				DataView: typeutils.ObjectValueFrom(ctx, &innerModel{
					ID:              types.StringValue("view-id"),
					SourceFilters:   types.ListNull(types.StringType),
					FieldAttributes: NewFieldAttrsNull(getFieldAttrElemType()),
					RuntimeFieldMap: types.MapNull(getRuntimeFieldMapElemType(ctx)),
					FieldFormats:    types.MapNull(getFieldFormatElemType(ctx)),
					Namespaces:      types.ListNull(types.StringType),
				}, getDataViewAttrTypes(ctx), path.Root("data_view"), &diags),
			},
			response: kbapi.DataViewsDataViewResponseObject{
				DataView: &dataViewsDataViewResponseObjectInner{
					Id: new("view-id"),
					FieldAttrs: &map[string]kbapi.DataViewsFieldattrs{
						"host.hostname": {
							Count: &countFive,
						},
					},
				},
			},
			expectedModel: dataViewModel{
				ID:      types.StringValue("existing-space-id/view-id"),
				SpaceID: types.StringValue("existing-space-id"),
				DataView: typeutils.ObjectValueFrom(ctx, &innerModel{
					ID:              types.StringValue("view-id"),
					SourceFilters:   types.ListNull(types.StringType),
					FieldAttributes: NewFieldAttrsNull(getFieldAttrElemType()),
					RuntimeFieldMap: types.MapNull(getRuntimeFieldMapElemType(ctx)),
					FieldFormats:    types.MapNull(getFieldFormatElemType(ctx)),
					Namespaces:      types.ListNull(types.StringType),
				}, getDataViewAttrTypes(ctx), path.Root("data_view"), &diags),
			},
		},
		{
			name: "field_attrs_omitted_strips_cleared_explicit_null_entries",
			existingModel: dataViewModel{
				ID:      types.StringValue("existing-space-id/view-id"),
				SpaceID: types.StringValue("existing-space-id"),
				DataView: typeutils.ObjectValueFrom(ctx, &innerModel{
					ID:              types.StringValue("view-id"),
					SourceFilters:   types.ListNull(types.StringType),
					FieldAttributes: NewFieldAttrsNull(getFieldAttrElemType()),
					RuntimeFieldMap: types.MapNull(getRuntimeFieldMapElemType(ctx)),
					FieldFormats:    types.MapNull(getFieldFormatElemType(ctx)),
					Namespaces:      types.ListNull(types.StringType),
				}, getDataViewAttrTypes(ctx), path.Root("data_view"), &diags),
			},
			response: kbapi.DataViewsDataViewResponseObject{
				DataView: &dataViewsDataViewResponseObjectInner{
					Id: new("view-id"),
					FieldAttrs: &map[string]kbapi.DataViewsFieldattrs{
						// Kibana echoes cleared field metadata using explicit JSON null keys.
						"host.hostname": {},
					},
				},
			},
			expectedModel: dataViewModel{
				ID:      types.StringValue("existing-space-id/view-id"),
				SpaceID: types.StringValue("existing-space-id"),
				DataView: typeutils.ObjectValueFrom(ctx, &innerModel{
					ID:              types.StringValue("view-id"),
					SourceFilters:   types.ListNull(types.StringType),
					FieldAttributes: NewFieldAttrsNull(getFieldAttrElemType()),
					RuntimeFieldMap: types.MapNull(getRuntimeFieldMapElemType(ctx)),
					FieldFormats:    types.MapNull(getFieldFormatElemType(ctx)),
					Namespaces:      types.ListNull(types.StringType),
				}, getDataViewAttrTypes(ctx), path.Root("data_view"), &diags),
			},
		},
		{
			name: "field_attrs_custom_label_omits_server_count_when_count_unset_in_plan",
			existingModel: dataViewModel{
				ID:      types.StringValue("existing-space-id/view-id"),
				SpaceID: types.StringValue("existing-space-id"),
				DataView: typeutils.ObjectValueFrom(ctx, &innerModel{
					ID:            types.StringValue("view-id"),
					SourceFilters: types.ListNull(types.StringType),
					FieldAttributes: FieldAttrsValue{
						MapValue: typeutils.MapValueFrom(ctx, map[string]fieldAttrModel{
							"host.hostname": {
								CustomLabel: types.StringValue("Host"),
								Count:       types.Int64Null(),
							},
						}, getFieldAttrElemType(), path.Root("data_view").AtName("field_attrs"), &diags),
					},
					RuntimeFieldMap: types.MapNull(getRuntimeFieldMapElemType(ctx)),
					FieldFormats:    types.MapNull(getFieldFormatElemType(ctx)),
					Namespaces:      types.ListNull(types.StringType),
				}, getDataViewAttrTypes(ctx), path.Root("data_view"), &diags),
			},
			response: kbapi.DataViewsDataViewResponseObject{
				DataView: &dataViewsDataViewResponseObjectInner{
					Id: new("view-id"),
					FieldAttrs: &map[string]kbapi.DataViewsFieldattrs{
						"host.hostname": {
							CustomLabel: new("Host"),
							Count:       &countFive,
						},
					},
				},
			},
			expectedModel: dataViewModel{
				ID:      types.StringValue("existing-space-id/view-id"),
				SpaceID: types.StringValue("existing-space-id"),
				DataView: typeutils.ObjectValueFrom(ctx, &innerModel{
					ID:            types.StringValue("view-id"),
					SourceFilters: types.ListNull(types.StringType),
					FieldAttributes: FieldAttrsValue{
						MapValue: typeutils.MapValueFrom(ctx, map[string]fieldAttrModel{
							"host.hostname": {
								CustomLabel: types.StringValue("Host"),
								Count:       types.Int64Null(),
							},
						}, getFieldAttrElemType(), path.Root("data_view").AtName("field_attrs"), &diags),
					},
					RuntimeFieldMap: types.MapNull(getRuntimeFieldMapElemType(ctx)),
					FieldFormats:    types.MapNull(getFieldFormatElemType(ctx)),
					Namespaces:      types.ListNull(types.StringType),
				}, getDataViewAttrTypes(ctx), path.Root("data_view"), &diags),
			},
		},
	}

	require.Empty(t, diags)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			diags := tt.existingModel.populateFromAPI(ctx, &tt.response, tt.existingModel.SpaceID.ValueString())
			require.Equal(t, tt.expectedModel, tt.existingModel)
			require.Empty(t, diags)
		})
	}
}

// TestPopulateFromAPI_fieldAttrsAgainstPlan covers how Kibana's field_attrs response is reconciled
// with a non-null planned field_attrs, including popularity counts Kibana adds on its own.
func TestPopulateFromAPI_fieldAttrsAgainstPlan(t *testing.T) {
	ctx := context.Background()
	var diags diag.Diagnostics
	countFive := 5

	modelWith := func(attrs map[string]fieldAttrModel) dataViewModel {
		return dataViewModel{
			ID:      types.StringValue("space/view-id"),
			SpaceID: types.StringValue("space"),
			DataView: typeutils.ObjectValueFrom(ctx, &innerModel{
				ID:            types.StringValue("view-id"),
				SourceFilters: types.ListNull(types.StringType),
				FieldAttributes: FieldAttrsValue{
					MapValue: typeutils.MapValueFrom(ctx, attrs, getFieldAttrElemType(), path.Root("data_view").AtName("field_attrs"), &diags),
				},
				RuntimeFieldMap: types.MapNull(getRuntimeFieldMapElemType(ctx)),
				FieldFormats:    types.MapNull(getFieldFormatElemType(ctx)),
				Namespaces:      types.ListNull(types.StringType),
			}, getDataViewAttrTypes(ctx), path.Root("data_view"), &diags),
		}
	}
	label := types.StringValue

	tests := []struct {
		name     string
		planned  map[string]fieldAttrModel
		response map[string]kbapi.DataViewsFieldattrs
		expected map[string]fieldAttrModel
	}{
		{
			// Regression: a count-only entry for a field the plan does not manage must not
			// reach state, or apply fails with "new element ... has appeared".
			name:    "drops server count-only entry for a field not in the plan",
			planned: map[string]fieldAttrModel{"host.name": {CustomLabel: label("Host"), Count: types.Int64Null()}},
			response: map[string]kbapi.DataViewsFieldattrs{
				"host.name":  {CustomLabel: new("Host"), Count: &countFive},
				"@timestamp": {Count: &countFive},
			},
			expected: map[string]fieldAttrModel{"host.name": {CustomLabel: label("Host"), Count: types.Int64Null()}},
		},
		{
			// Documented workaround: an empty planned entry absorbs the server count.
			name: "empty planned entry absorbs the server count",
			planned: map[string]fieldAttrModel{
				"host.name":  {CustomLabel: label("Host"), Count: types.Int64Null()},
				"@timestamp": {CustomLabel: types.StringNull(), Count: types.Int64Null()},
			},
			response: map[string]kbapi.DataViewsFieldattrs{
				"host.name":  {CustomLabel: new("Host"), Count: &countFive},
				"@timestamp": {Count: &countFive},
			},
			expected: map[string]fieldAttrModel{
				"host.name":  {CustomLabel: label("Host"), Count: types.Int64Null()},
				"@timestamp": {CustomLabel: types.StringNull(), Count: types.Int64Null()},
			},
		},
		{
			// A module passing field_attrs = {} plans an empty, non-null map; Kibana's counts
			// must not leak into state.
			name:    "empty planned map ignores server counts",
			planned: map[string]fieldAttrModel{},
			response: map[string]kbapi.DataViewsFieldattrs{
				"_id":        {Count: &countFive},
				"@timestamp": {Count: &countFive},
			},
			expected: map[string]fieldAttrModel{},
		},
		{
			// Out-of-band labels must still surface as drift.
			name:    "keeps a labelled entry for a field not in the plan",
			planned: map[string]fieldAttrModel{"host.name": {CustomLabel: label("Host"), Count: types.Int64Null()}},
			response: map[string]kbapi.DataViewsFieldattrs{
				"host.name": {CustomLabel: new("Host")},
				"user.name": {CustomLabel: new("User"), Count: &countFive},
			},
			expected: map[string]fieldAttrModel{
				"host.name": {CustomLabel: label("Host"), Count: types.Int64Null()},
				"user.name": {CustomLabel: label("User"), Count: types.Int64Value(5)},
			},
		},
	}

	require.Empty(t, diags)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			model := modelWith(tt.planned)
			resp := kbapi.DataViewsDataViewResponseObject{
				DataView: &dataViewsDataViewResponseObjectInner{Id: new("view-id"), FieldAttrs: &tt.response},
			}
			require.Empty(t, model.populateFromAPI(ctx, &resp, "space"))
			require.Equal(t, modelWith(tt.expected), model)
		})
	}
}

func TestToAPICreateModel(t *testing.T) {
	ctx := context.Background()
	var diags diag.Diagnostics

	tests := []struct {
		name            string
		model           dataViewModel
		expectedRequest kbapi.DataViewsCreateDataViewRequestObject
	}{
		{
			name: "all fields",
			model: dataViewModel{
				SpaceID: types.StringValue("default"),
				DataView: typeutils.ObjectValueFrom(ctx, &innerModel{
					Title:         types.StringValue("title"),
					Name:          types.StringValue("name"),
					ID:            types.StringValue("id"),
					TimeFieldName: types.StringValue("time_field_name"),
					SourceFilters: typeutils.ListValueFrom(ctx, []string{"field1", "field2"}, types.StringType, path.Root("data_view").AtName("source_filters"), &diags),
					FieldAttributes: FieldAttrsValue{
						MapValue: typeutils.MapValueFrom(ctx, map[string]fieldAttrModel{
							"field1": {
								CustomLabel: types.StringValue("custom_label"),
								Count:       types.Int64Value(10),
							},
						}, getFieldAttrElemType(), path.Root("data_view").AtName("field_attrs"), &diags),
					},
					RuntimeFieldMap: typeutils.MapValueFrom(ctx, map[string]runtimeFieldModel{
						"runtime_field": {
							Type:         types.StringValue("keyword"),
							ScriptSource: types.StringValue("emit(\"hello\")"),
						},
					}, getRuntimeFieldMapElemType(ctx), path.Root("data_view").AtName("runtime_field_map"), &diags),
					FieldFormats: typeutils.MapValueFrom(ctx, map[string]fieldFormatModel{
						"field1": {
							ID: types.StringValue("field1"),
							Params: typeutils.ObjectValueFrom(ctx, &fieldFormatParamsModel{
								Pattern:       types.StringValue("0.00"),
								URLTemplate:   types.StringValue("https://test.com/{{value}}"),
								LabelTemplate: types.StringValue("{{value}}"),
								Colors:        types.ListNull(getFieldFormatParamsColorsElemType(ctx)),
								LookupEntries: types.ListNull(getFieldFormatParamsLookupEntryElemType(ctx)),
							}, getFieldFormatParamsAttrTypes(ctx), path.Root("data_view").AtName("field_formats").AtMapKey("field1").AtName("params"), &diags),
						},
						"host.uptime": {
							ID: types.StringValue("duration"),
							Params: typeutils.ObjectValueFrom(ctx, &fieldFormatParamsModel{
								InputFormat:            types.StringValue("hours"),
								OutputFormat:           types.StringValue("humanizePrecise"),
								OutputPrecision:        types.Int64Value(2),
								IncludeSpaceWithSuffix: types.BoolValue(true),
								UseShortSuffix:         types.BoolValue(true),
								Colors:                 types.ListNull(getFieldFormatParamsColorsElemType(ctx)),
								LookupEntries:          types.ListNull(getFieldFormatParamsLookupEntryElemType(ctx)),
							}, getFieldFormatParamsAttrTypes(ctx), path.Root("data_view").AtName("field_formats").AtMapKey("host.uptime").AtName("params"), &diags),
						},
						"user.last_password_change": {
							ID:     types.StringValue("relative_date"),
							Params: types.ObjectNull(getFieldFormatParamsAttrTypes(ctx)),
						},
						"user.last_login": {
							ID: types.StringValue("date"),
							Params: typeutils.ObjectValueFrom(ctx, &fieldFormatParamsModel{
								Pattern:       types.StringValue("MMM D, YYYY @ HH:mm:ss.SSS"),
								Timezone:      types.StringValue("America/New_York"),
								Colors:        types.ListNull(getFieldFormatParamsColorsElemType(ctx)),
								LookupEntries: types.ListNull(getFieldFormatParamsLookupEntryElemType(ctx)),
							}, getFieldFormatParamsAttrTypes(ctx), path.Root("data_view").AtName("field_formats").AtMapKey("user.last_login").AtName("params"), &diags),
						},
						"user.is_active": {
							ID:     types.StringValue("boolean"),
							Params: types.ObjectNull(getFieldFormatParamsAttrTypes(ctx)),
						},
						"user.status": {
							ID: types.StringValue("color"),
							Params: typeutils.ObjectValueFrom(ctx, &fieldFormatParamsModel{
								FieldType: types.StringValue("string"),
								Colors: typeutils.ListValueFrom(ctx, []colorConfigModel{
									{
										Range:      types.StringValue("-Infinity:Infinity"),
										Regex:      types.StringValue("inactive*"),
										Text:       types.StringValue("#000000"),
										Background: types.StringValue("#ffffff"),
									},
								}, getFieldFormatParamsColorsElemType(ctx), path.Root("data_view").AtName("field_formats").AtMapKey("user.status").AtName("params").AtName("colors"), &diags),
								LookupEntries: types.ListNull(getFieldFormatParamsLookupEntryElemType(ctx)),
							}, getFieldFormatParamsAttrTypes(ctx), path.Root("data_view").AtName("field_formats").AtMapKey("user.status").AtName("params"), &diags),
						},
						"user.message": {
							ID: types.StringValue("truncate"),
							Params: typeutils.ObjectValueFrom(ctx, &fieldFormatParamsModel{
								FieldLength:   types.Int64Value(10),
								Colors:        types.ListNull(getFieldFormatParamsColorsElemType(ctx)),
								LookupEntries: types.ListNull(getFieldFormatParamsLookupEntryElemType(ctx)),
							}, getFieldFormatParamsAttrTypes(ctx), path.Root("data_view").AtName("field_formats").AtMapKey("user.message").AtName("params"), &diags),
						},
						"host.name": {
							ID: types.StringValue("string"),
							Params: typeutils.ObjectValueFrom(ctx, &fieldFormatParamsModel{
								Transform:     types.StringValue("upper"),
								Colors:        types.ListNull(getFieldFormatParamsColorsElemType(ctx)),
								LookupEntries: types.ListNull(getFieldFormatParamsLookupEntryElemType(ctx)),
							}, getFieldFormatParamsAttrTypes(ctx), path.Root("data_view").AtName("field_formats").AtMapKey("host.name").AtName("params"), &diags),
						},
						"response.code": {
							ID: types.StringValue("static_lookup"),
							Params: typeutils.ObjectValueFrom(ctx, &fieldFormatParamsModel{
								Colors: types.ListNull(getFieldFormatParamsColorsElemType(ctx)),
								LookupEntries: typeutils.ListValueFrom(ctx, []lookupEntryModel{
									{
										Key:   types.StringValue("200"),
										Value: types.StringValue("OK"),
									},
									{
										Key:   types.StringValue("404"),
										Value: types.StringValue("Not Found"),
									},
								}, getFieldFormatParamsLookupEntryElemType(ctx), path.Root("data_view").AtName("field_formats").AtMapKey("response.code").AtName("params").AtName("lookup_entries"), &diags),
								UnknownKeyValue: types.StringValue("Unknown"),
							}, getFieldFormatParamsAttrTypes(ctx), path.Root("data_view").AtName("field_formats").AtMapKey("response.code").AtName("params"), &diags),
						},
						"url.original": {
							ID: types.StringValue("url"),
							Params: typeutils.ObjectValueFrom(ctx, &fieldFormatParamsModel{
								Type:          types.StringValue("a"),
								URLTemplate:   types.StringValue("URL TEMPLATE"),
								LabelTemplate: types.StringValue("LABEL TEMPLATE"),
								Colors:        types.ListNull(getFieldFormatParamsColorsElemType(ctx)),
								LookupEntries: types.ListNull(getFieldFormatParamsLookupEntryElemType(ctx)),
							}, getFieldFormatParamsAttrTypes(ctx), path.Root("data_view").AtName("field_formats").AtMapKey("url.original").AtName("params"), &diags),
						},
						"user.profile_picture": {
							ID: types.StringValue("url"),
							Params: typeutils.ObjectValueFrom(ctx, &fieldFormatParamsModel{
								Type:          types.StringValue("img"),
								URLTemplate:   types.StringValue("URL TEMPLATE"),
								LabelTemplate: types.StringValue("LABEL TEMPLATE"),
								Width:         types.Int64Value(6),
								Height:        types.Int64Value(4),
								Colors:        types.ListNull(getFieldFormatParamsColorsElemType(ctx)),
								LookupEntries: types.ListNull(getFieldFormatParamsLookupEntryElemType(ctx)),
							}, getFieldFormatParamsAttrTypes(ctx), path.Root("data_view").AtName("field_formats").AtMapKey("user.profile_picture").AtName("params"), &diags),
						},
						"user.answering_message": {
							ID: types.StringValue("url"),
							Params: typeutils.ObjectValueFrom(ctx, &fieldFormatParamsModel{
								Type:          types.StringValue("audio"),
								URLTemplate:   types.StringValue("URL TEMPLATE"),
								LabelTemplate: types.StringValue("LABEL TEMPLATE"),
								Colors:        types.ListNull(getFieldFormatParamsColorsElemType(ctx)),
								LookupEntries: types.ListNull(getFieldFormatParamsLookupEntryElemType(ctx)),
							}, getFieldFormatParamsAttrTypes(ctx), path.Root("data_view").AtName("field_formats").AtMapKey("user.answering_message").AtName("params"), &diags),
						},
					}, getFieldFormatElemType(ctx), path.Root("data_view").AtName("field_formats"), &diags),
					AllowNoIndex: types.BoolValue(true),
					Namespaces:   typeutils.ListValueFrom(ctx, []string{"backend", "o11y"}, types.StringType, path.Root("data_view").AtName("namespaces"), &diags),
				}, getDataViewAttrTypes(ctx), path.Root("data_view"), &diags),
				Override: types.BoolValue(true),
			},
			expectedRequest: kbapi.DataViewsCreateDataViewRequestObject{
				DataView: kbapi.DataViewsCreateDataViewRequestObjectInner{
					AllowNoIndex: new(true),
					FieldAttrs: &map[string]kbapi.DataViewsFieldattrs{
						"field1": {
							CustomLabel: new("custom_label"),
							Count:       new(10),
						},
					},
					FieldFormats: &kbapi.DataViewsFieldformats{
						"field1": kbapi.DataViewsFieldformat{
							Id: new("field1"),
							Params: &kbapi.DataViewsFieldformatParams{
								Pattern:       new("0.00"),
								UrlTemplate:   new("https://test.com/{{value}}"),
								LabelTemplate: new("{{value}}"),
							},
						},
						"host.uptime": kbapi.DataViewsFieldformat{
							Id: new("duration"),
							Params: &kbapi.DataViewsFieldformatParams{
								InputFormat:            new("hours"),
								OutputFormat:           new("humanizePrecise"),
								OutputPrecision:        new(2),
								IncludeSpaceWithSuffix: new(true),
								UseShortSuffix:         new(true),
							},
						},
						"user.last_password_change": kbapi.DataViewsFieldformat{
							Id: new("relative_date"),
						},
						"user.last_login": kbapi.DataViewsFieldformat{
							Id: new("date"),
							Params: &kbapi.DataViewsFieldformatParams{
								Pattern:  new("MMM D, YYYY @ HH:mm:ss.SSS"),
								Timezone: new("America/New_York"),
							},
						},
						"user.is_active": kbapi.DataViewsFieldformat{
							Id: new("boolean"),
						},
						"user.status": kbapi.DataViewsFieldformat{
							Id: new("color"),
							Params: &kbapi.DataViewsFieldformatParams{
								FieldType: new("string"),
								Colors: &[]kbapi.DataViewsFieldformatParamsColor{
									{
										Range:      new("-Infinity:Infinity"),
										Regex:      new("inactive*"),
										Text:       new("#000000"),
										Background: new("#ffffff"),
									},
								},
							},
						},
						"user.message": kbapi.DataViewsFieldformat{
							Id: new("truncate"),
							Params: &kbapi.DataViewsFieldformatParams{
								FieldLength: new(10),
							},
						},
						"host.name": kbapi.DataViewsFieldformat{
							Id: new("string"),
							Params: &kbapi.DataViewsFieldformatParams{
								Transform: new("upper"),
							},
						},
						"response.code": kbapi.DataViewsFieldformat{
							Id: new("static_lookup"),
							Params: &kbapi.DataViewsFieldformatParams{
								LookupEntries: &[]kbapi.DataViewsFieldformatParamsLookup{
									{
										Key:   new("200"),
										Value: new("OK"),
									},
									{
										Key:   new("404"),
										Value: new("Not Found"),
									},
								},
								UnknownKeyValue: new("Unknown"),
							},
						},
						"url.original": kbapi.DataViewsFieldformat{
							Id: new("url"),
							Params: &kbapi.DataViewsFieldformatParams{
								Type:          new("a"),
								UrlTemplate:   new("URL TEMPLATE"),
								LabelTemplate: new("LABEL TEMPLATE"),
							},
						},
						"user.profile_picture": kbapi.DataViewsFieldformat{
							Id: new("url"),
							Params: &kbapi.DataViewsFieldformatParams{
								Type:          new("img"),
								UrlTemplate:   new("URL TEMPLATE"),
								LabelTemplate: new("LABEL TEMPLATE"),
								Width:         new(6),
								Height:        new(4),
							},
						},
						"user.answering_message": kbapi.DataViewsFieldformat{
							Id: new("url"),
							Params: &kbapi.DataViewsFieldformatParams{
								Type:          new("audio"),
								UrlTemplate:   new("URL TEMPLATE"),
								LabelTemplate: new("LABEL TEMPLATE"),
							},
						},
					},
					Id:         new("id"),
					Name:       new("name"),
					Namespaces: &[]string{"backend", "o11y", "default"},
					RuntimeFieldMap: &map[string]kbapi.DataViewsRuntimefieldmap{
						"runtime_field": {
							Type: "keyword",
							Script: dataViewsRuntimefieldmapScript{
								Source: new("emit(\"hello\")"),
							},
						},
					},
					SourceFilters: &[]dataViewsSourcefilterItem{
						{Value: "field1"},
						{Value: "field2"},
					},
					TimeFieldName: new("time_field_name"),
					Title:         "title",
				},
				Override: new(true),
			},
		},
		{
			name: "nil collections",
			model: dataViewModel{
				SpaceID: types.StringValue("default"),
				DataView: typeutils.ObjectValueFrom(ctx, &innerModel{
					Title:           types.StringValue("title"),
					Name:            types.StringValue("name"),
					ID:              types.StringValue("id"),
					TimeFieldName:   types.StringValue("time_field_name"),
					SourceFilters:   types.ListNull(types.StringType),
					FieldAttributes: NewFieldAttrsNull(getFieldAttrElemType()),
					RuntimeFieldMap: types.MapNull(getRuntimeFieldMapElemType(ctx)),
					FieldFormats:    types.MapNull(getFieldFormatElemType(ctx)),
					AllowNoIndex:    types.BoolValue(true),
					Namespaces:      types.ListNull(types.StringType),
				}, getDataViewAttrTypes(ctx), path.Root("data_view"), &diags),
			},
			expectedRequest: kbapi.DataViewsCreateDataViewRequestObject{
				Override: nil,
				DataView: kbapi.DataViewsCreateDataViewRequestObjectInner{
					AllowNoIndex:  new(true),
					Id:            new("id"),
					Name:          new("name"),
					TimeFieldName: new("time_field_name"),
					Title:         "title",
				},
			},
		},
	}

	require.Empty(t, diags)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request, diags := tt.model.toAPICreateModel(ctx)
			require.Equal(t, tt.expectedRequest, request)
			require.Empty(t, diags)
		})
	}
}

func TestToAPIUpdateModel(t *testing.T) {
	ctx := context.Background()
	var diags diag.Diagnostics

	tests := []struct {
		name            string
		model           dataViewModel
		expectedRequest kbapi.DataViewsUpdateDataViewRequestObject
	}{
		{
			name: "all fields",
			model: dataViewModel{
				DataView: typeutils.ObjectValueFrom(ctx, &innerModel{
					Title:         types.StringValue("title"),
					Name:          types.StringValue("name"),
					ID:            types.StringValue("id"),
					TimeFieldName: types.StringValue("time_field_name"),
					SourceFilters: typeutils.ListValueFrom(ctx, []string{"field1", "field2"}, types.StringType, path.Root("data_view").AtName("source_filters"), &diags),
					FieldAttributes: FieldAttrsValue{
						MapValue: typeutils.MapValueFrom(ctx, map[string]fieldAttrModel{
							"field1": {
								CustomLabel: types.StringValue("custom_label"),
								Count:       types.Int64Value(10),
							},
						}, getFieldAttrElemType(), path.Root("data_view").AtName("field_attrs"), &diags),
					},
					RuntimeFieldMap: typeutils.MapValueFrom(ctx, map[string]runtimeFieldModel{
						"runtime_field": {
							Type:         types.StringValue("keyword"),
							ScriptSource: types.StringValue("emit(\"hello\")"),
						},
					}, getRuntimeFieldMapElemType(ctx), path.Root("data_view").AtName("runtime_field_map"), &diags),
					FieldFormats: typeutils.MapValueFrom(ctx, map[string]fieldFormatModel{
						"field1": {
							ID: types.StringValue("field1"),
							Params: typeutils.ObjectValueFrom(ctx, &fieldFormatParamsModel{
								Pattern:       types.StringValue("0.00"),
								URLTemplate:   types.StringValue("https://test.com/{{value}}"),
								LabelTemplate: types.StringValue("{{value}}"),
								Colors:        types.ListNull(getFieldFormatParamsColorsElemType(ctx)),
								LookupEntries: types.ListNull(getFieldFormatParamsLookupEntryElemType(ctx)),
							}, getFieldFormatParamsAttrTypes(ctx), path.Root("data_view").AtName("field_formats").AtMapKey("field1").AtName("params"), &diags),
						},
						"host.uptime": {
							ID: types.StringValue("duration"),
							Params: typeutils.ObjectValueFrom(ctx, &fieldFormatParamsModel{
								InputFormat:            types.StringValue("hours"),
								OutputFormat:           types.StringValue("humanizePrecise"),
								OutputPrecision:        types.Int64Value(2),
								IncludeSpaceWithSuffix: types.BoolValue(true),
								UseShortSuffix:         types.BoolValue(true),
								Colors:                 types.ListNull(getFieldFormatParamsColorsElemType(ctx)),
								LookupEntries:          types.ListNull(getFieldFormatParamsLookupEntryElemType(ctx)),
							}, getFieldFormatParamsAttrTypes(ctx), path.Root("data_view").AtName("field_formats").AtMapKey("host.uptime").AtName("params"), &diags),
						},
						"user.last_password_change": {
							ID:     types.StringValue("relative_date"),
							Params: types.ObjectNull(getFieldFormatParamsAttrTypes(ctx)),
						},
						"user.last_login": {
							ID: types.StringValue("date"),
							Params: typeutils.ObjectValueFrom(ctx, &fieldFormatParamsModel{
								Pattern:       types.StringValue("MMM D, YYYY @ HH:mm:ss.SSS"),
								Timezone:      types.StringValue("America/New_York"),
								Colors:        types.ListNull(getFieldFormatParamsColorsElemType(ctx)),
								LookupEntries: types.ListNull(getFieldFormatParamsLookupEntryElemType(ctx)),
							}, getFieldFormatParamsAttrTypes(ctx), path.Root("data_view").AtName("field_formats").AtMapKey("user.last_login").AtName("params"), &diags),
						},
						"user.is_active": {
							ID:     types.StringValue("boolean"),
							Params: types.ObjectNull(getFieldFormatParamsAttrTypes(ctx)),
						},
						"user.status": {
							ID: types.StringValue("color"),
							Params: typeutils.ObjectValueFrom(ctx, &fieldFormatParamsModel{
								FieldType: types.StringValue("string"),
								Colors: typeutils.ListValueFrom(ctx, []colorConfigModel{
									{
										Range:      types.StringValue("-Infinity:Infinity"),
										Regex:      types.StringValue("inactive*"),
										Text:       types.StringValue("#000000"),
										Background: types.StringValue("#ffffff"),
									},
								}, getFieldFormatParamsColorsElemType(ctx), path.Root("data_view").AtName("field_formats").AtMapKey("user.status").AtName("params").AtName("colors"), &diags),
								LookupEntries: types.ListNull(getFieldFormatParamsLookupEntryElemType(ctx)),
							}, getFieldFormatParamsAttrTypes(ctx), path.Root("data_view").AtName("field_formats").AtMapKey("user.status").AtName("params"), &diags),
						},
						"user.message": {
							ID: types.StringValue("truncate"),
							Params: typeutils.ObjectValueFrom(ctx, &fieldFormatParamsModel{
								FieldLength:   types.Int64Value(10),
								Colors:        types.ListNull(getFieldFormatParamsColorsElemType(ctx)),
								LookupEntries: types.ListNull(getFieldFormatParamsLookupEntryElemType(ctx)),
							}, getFieldFormatParamsAttrTypes(ctx), path.Root("data_view").AtName("field_formats").AtMapKey("user.message").AtName("params"), &diags),
						},
						"host.name": {
							ID: types.StringValue("string"),
							Params: typeutils.ObjectValueFrom(ctx, &fieldFormatParamsModel{
								Transform:     types.StringValue("upper"),
								Colors:        types.ListNull(getFieldFormatParamsColorsElemType(ctx)),
								LookupEntries: types.ListNull(getFieldFormatParamsLookupEntryElemType(ctx)),
							}, getFieldFormatParamsAttrTypes(ctx), path.Root("data_view").AtName("field_formats").AtMapKey("host.name").AtName("params"), &diags),
						},
						"response.code": {
							ID: types.StringValue("static_lookup"),
							Params: typeutils.ObjectValueFrom(ctx, &fieldFormatParamsModel{
								LookupEntries: typeutils.ListValueFrom(ctx, []lookupEntryModel{
									{
										Key:   types.StringValue("200"),
										Value: types.StringValue("OK"),
									},
									{
										Key:   types.StringValue("404"),
										Value: types.StringValue("Not Found"),
									},
								}, getFieldFormatParamsLookupEntryElemType(ctx), path.Root("data_view").AtName("field_formats").AtMapKey("response.code").AtName("params").AtName("lookup_entries"), &diags),
								UnknownKeyValue: types.StringValue("Unknown"),
								Colors:          types.ListNull(getFieldFormatParamsColorsElemType(ctx)),
							}, getFieldFormatParamsAttrTypes(ctx), path.Root("data_view").AtName("field_formats").AtMapKey("response.code").AtName("params"), &diags),
						},
						"url.original": {
							ID: types.StringValue("url"),
							Params: typeutils.ObjectValueFrom(ctx, &fieldFormatParamsModel{
								Type:          types.StringValue("a"),
								URLTemplate:   types.StringValue("URL TEMPLATE"),
								LabelTemplate: types.StringValue("LABEL TEMPLATE"),
								Colors:        types.ListNull(getFieldFormatParamsColorsElemType(ctx)),
								LookupEntries: types.ListNull(getFieldFormatParamsLookupEntryElemType(ctx)),
							}, getFieldFormatParamsAttrTypes(ctx), path.Root("data_view").AtName("field_formats").AtMapKey("url.original").AtName("params"), &diags),
						},
						"user.profile_picture": {
							ID: types.StringValue("url"),
							Params: typeutils.ObjectValueFrom(ctx, &fieldFormatParamsModel{
								Type:          types.StringValue("img"),
								URLTemplate:   types.StringValue("URL TEMPLATE"),
								LabelTemplate: types.StringValue("LABEL TEMPLATE"),
								Width:         types.Int64Value(6),
								Height:        types.Int64Value(4),
								Colors:        types.ListNull(getFieldFormatParamsColorsElemType(ctx)),
								LookupEntries: types.ListNull(getFieldFormatParamsLookupEntryElemType(ctx)),
							}, getFieldFormatParamsAttrTypes(ctx), path.Root("data_view").AtName("field_formats").AtMapKey("user.profile_picture").AtName("params"), &diags),
						},
						"user.answering_message": {
							ID: types.StringValue("url"),
							Params: typeutils.ObjectValueFrom(ctx, &fieldFormatParamsModel{
								Type:          types.StringValue("audio"),
								URLTemplate:   types.StringValue("URL TEMPLATE"),
								LabelTemplate: types.StringValue("LABEL TEMPLATE"),
								Colors:        types.ListNull(getFieldFormatParamsColorsElemType(ctx)),
								LookupEntries: types.ListNull(getFieldFormatParamsLookupEntryElemType(ctx)),
							}, getFieldFormatParamsAttrTypes(ctx), path.Root("data_view").AtName("field_formats").AtMapKey("user.answering_message").AtName("params"), &diags),
						},
					}, getFieldFormatElemType(ctx), path.Root("data_view").AtName("field_formats"), &diags),
					AllowNoIndex: types.BoolValue(true),
					Namespaces:   typeutils.ListValueFrom(ctx, []string{"default", "o11y"}, types.StringType, path.Root("data_view").AtName("namespaces"), &diags),
				}, getDataViewAttrTypes(ctx), path.Root("data_view"), &diags),
			},
			expectedRequest: kbapi.DataViewsUpdateDataViewRequestObject{
				DataView: kbapi.DataViewsUpdateDataViewRequestObjectInner{
					AllowNoIndex: new(true),
					FieldFormats: &kbapi.DataViewsFieldformats{
						"field1": {
							Id: new("field1"),
							Params: &kbapi.DataViewsFieldformatParams{
								Pattern:       new("0.00"),
								UrlTemplate:   new("https://test.com/{{value}}"),
								LabelTemplate: new("{{value}}"),
							},
						},
						"host.uptime": {
							Id: new("duration"),
							Params: &kbapi.DataViewsFieldformatParams{
								InputFormat:            new("hours"),
								OutputFormat:           new("humanizePrecise"),
								OutputPrecision:        new(2),
								IncludeSpaceWithSuffix: new(true),
								UseShortSuffix:         new(true),
							},
						},
						"user.last_password_change": {
							Id: new("relative_date"),
						},
						"user.last_login": {
							Id: new("date"),
							Params: &kbapi.DataViewsFieldformatParams{
								Pattern:  new("MMM D, YYYY @ HH:mm:ss.SSS"),
								Timezone: new("America/New_York"),
							},
						},
						"user.is_active": {
							Id: new("boolean"),
						},
						"user.status": {
							Id: new("color"),
							Params: &kbapi.DataViewsFieldformatParams{
								FieldType: new("string"),
								Colors: &[]kbapi.DataViewsFieldformatParamsColor{
									{
										Range:      new("-Infinity:Infinity"),
										Regex:      new("inactive*"),
										Text:       new("#000000"),
										Background: new("#ffffff"),
									},
								},
							},
						},
						"user.message": {
							Id: new("truncate"),
							Params: &kbapi.DataViewsFieldformatParams{
								FieldLength: new(10),
							},
						},
						"host.name": {
							Id: new("string"),
							Params: &kbapi.DataViewsFieldformatParams{
								Transform: new("upper"),
							},
						},
						"response.code": {
							Id: new("static_lookup"),
							Params: &kbapi.DataViewsFieldformatParams{
								LookupEntries: &[]kbapi.DataViewsFieldformatParamsLookup{
									{
										Key:   new("200"),
										Value: new("OK"),
									},
									{
										Key:   new("404"),
										Value: new("Not Found"),
									},
								},
								UnknownKeyValue: new("Unknown"),
							},
						},
						"url.original": {
							Id: new("url"),
							Params: &kbapi.DataViewsFieldformatParams{
								Type:          new("a"),
								UrlTemplate:   new("URL TEMPLATE"),
								LabelTemplate: new("LABEL TEMPLATE"),
							},
						},
						"user.profile_picture": {
							Id: new("url"),
							Params: &kbapi.DataViewsFieldformatParams{
								Type:          new("img"),
								UrlTemplate:   new("URL TEMPLATE"),
								LabelTemplate: new("LABEL TEMPLATE"),
								Width:         new(6),
								Height:        new(4),
							},
						},
						"user.answering_message": {
							Id: new("url"),
							Params: &kbapi.DataViewsFieldformatParams{
								Type:          new("audio"),
								UrlTemplate:   new("URL TEMPLATE"),
								LabelTemplate: new("LABEL TEMPLATE"),
							},
						},
					},
					Name: new("name"),
					RuntimeFieldMap: &map[string]kbapi.DataViewsRuntimefieldmap{
						"runtime_field": {
							Type: "keyword",
							Script: dataViewsRuntimefieldmapScript{
								Source: new("emit(\"hello\")"),
							},
						},
					},
					SourceFilters: &[]dataViewsSourcefilterItem{
						{Value: "field1"},
						{Value: "field2"},
					},
					TimeFieldName: new("time_field_name"),
					Title:         new("title"),
				},
			},
		},
		{
			name: "nil collections",
			model: dataViewModel{
				DataView: typeutils.ObjectValueFrom(ctx, &innerModel{
					Title:           types.StringValue("title"),
					Name:            types.StringValue("name"),
					ID:              types.StringValue("id"),
					TimeFieldName:   types.StringValue("time_field_name"),
					AllowNoIndex:    types.BoolValue(true),
					SourceFilters:   types.ListNull(types.StringType),
					FieldAttributes: NewFieldAttrsNull(getFieldAttrElemType()),
					RuntimeFieldMap: types.MapNull(getRuntimeFieldMapElemType(ctx)),
					FieldFormats:    types.MapNull(getFieldFormatElemType(ctx)),
					Namespaces:      types.ListNull(types.StringType),
				}, getDataViewAttrTypes(ctx), path.Root("data_view"), &diags),
			},
			expectedRequest: kbapi.DataViewsUpdateDataViewRequestObject{
				DataView: kbapi.DataViewsUpdateDataViewRequestObjectInner{
					AllowNoIndex: new(true),
					// Empty (not nil) so PUT actually clears prior server-side values.
					FieldFormats:    &kbapi.DataViewsFieldformats{},
					Name:            new("name"),
					RuntimeFieldMap: &map[string]kbapi.DataViewsRuntimefieldmap{},
					SourceFilters:   &[]dataViewsSourcefilterItem{},
					TimeFieldName:   new("time_field_name"),
					Title:           new("title"),
				},
			},
		},
	}

	require.Empty(t, diags)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request, diags := tt.model.toAPIUpdateModel(ctx)
			require.Equal(t, tt.expectedRequest, request)
			require.Empty(t, diags)
		})
	}
}

func Test_dataViewModel_getViewIDAndSpaceID(t *testing.T) {
	tests := []struct {
		name            string
		model           dataViewModel
		expectedViewID  string
		expectedSpaceID string
	}{
		{
			name: "gets the view and space id from the composite id if set",
			model: dataViewModel{
				ID: types.StringValue("space-id/view-id"),
			},
			expectedViewID:  "view-id",
			expectedSpaceID: "space-id",
		},
		{
			name: "gets the view and space id from the data view if id is not a valid composite id",
			model: dataViewModel{
				ID:      types.StringValue("view-id"),
				SpaceID: types.StringValue("space-id"),
			},
			expectedViewID:  "view-id",
			expectedSpaceID: "space-id",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			viewID, spaceID := tt.model.getViewIDAndSpaceID()
			require.Equal(t, tt.expectedViewID, viewID)
			require.Equal(t, tt.expectedSpaceID, spaceID)
		})
	}
}
