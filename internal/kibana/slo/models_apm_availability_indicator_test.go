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
	"testing"

	"github.com/elastic/terraform-provider-elasticstack/generated/kbapi"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestApmAvailabilityIndicator_ToAPI(t *testing.T) {
	t.Run("returns ok=false when not configured", func(t *testing.T) {
		m := tfModel{}
		ok, _, diags := m.apmAvailabilityIndicatorToAPI()
		require.False(t, ok)
		require.False(t, diags.HasError())
	})

	t.Run("maps all fields with optional filter", func(t *testing.T) {
		m := tfModel{ApmAvailabilityIndicator: []tfApmAvailabilityIndicator{{
			Index:           types.StringValue("apm-*"),
			Filter:          types.StringValue("service.name:foo"),
			Service:         types.StringValue("svc"),
			Environment:     types.StringValue("prod"),
			TransactionType: types.StringValue("request"),
			TransactionName: types.StringValue("GET /"),
		}}}

		ok, ind, diags := m.apmAvailabilityIndicatorToAPI()
		require.True(t, ok)
		require.False(t, diags.HasError())

		apiInd, err := ind.AsKibanaHTTPAPIsSLOIndicatorPropertiesApmAvailability()
		require.NoError(t, err)
		assert.Equal(t, indicatorAddressToType["apm_availability_indicator"], string(apiInd.Type))
		assert.Equal(t, "svc", unionString(apiInd.Params.Service))
		assert.Equal(t, "prod", unionString(apiInd.Params.Environment))
		assert.Equal(t, "request", unionString(apiInd.Params.TransactionType))
		assert.Equal(t, "GET /", unionString(apiInd.Params.TransactionName))
		assert.Equal(t, "apm-*", apiInd.Params.Index)
		require.NotNil(t, apiInd.Params.Filter)
		assert.Equal(t, "service.name:foo", unionString(*apiInd.Params.Filter))
	})

	t.Run("omits filter when unknown", func(t *testing.T) {
		m := tfModel{ApmAvailabilityIndicator: []tfApmAvailabilityIndicator{{
			Index:           types.StringValue("apm-*"),
			Filter:          types.StringUnknown(),
			Service:         types.StringValue("svc"),
			Environment:     types.StringValue("prod"),
			TransactionType: types.StringValue("request"),
			TransactionName: types.StringValue("GET /"),
		}}}

		ok, ind, diags := m.apmAvailabilityIndicatorToAPI()
		require.True(t, ok)
		require.False(t, diags.HasError())
		apiInd, err := ind.AsKibanaHTTPAPIsSLOIndicatorPropertiesApmAvailability()
		require.NoError(t, err)
		assert.Nil(t, apiInd.Params.Filter)
	})

	t.Run("omits filter when null", func(t *testing.T) {
		m := tfModel{ApmAvailabilityIndicator: []tfApmAvailabilityIndicator{{
			Index:           types.StringValue("apm-*"),
			Filter:          types.StringNull(),
			Service:         types.StringValue("svc"),
			Environment:     types.StringValue("prod"),
			TransactionType: types.StringValue("request"),
			TransactionName: types.StringValue("GET /"),
		}}}

		ok, ind, diags := m.apmAvailabilityIndicatorToAPI()
		require.True(t, ok)
		require.False(t, diags.HasError())
		apiInd, err := ind.AsKibanaHTTPAPIsSLOIndicatorPropertiesApmAvailability()
		require.NoError(t, err)
		assert.Nil(t, apiInd.Params.Filter)
	})
}

func TestApmAvailabilityIndicator_PopulateFromAPI(t *testing.T) {
	t.Run("maps all fields with optional filter", func(t *testing.T) {
		filter := "service.name:foo"
		var api kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesApmAvailability
		api.Params.Service = mustUnion[kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesApmAvailability_Params_Service](t, "svc")
		api.Params.Environment = mustUnion[kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesApmAvailability_Params_Environment](t, "prod")
		api.Params.TransactionType = mustUnion[kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesApmAvailability_Params_TransactionType](t, "request")
		api.Params.TransactionName = mustUnion[kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesApmAvailability_Params_TransactionName](t, "GET /")
		api.Params.Index = "apm-*"
		api.Params.Filter = ptrUnion[kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesApmAvailability_Params_Filter](t, filter)

		var m tfModel
		diags := m.populateFromApmAvailabilityIndicator(api)
		require.False(t, diags.HasError())
		require.Len(t, m.ApmAvailabilityIndicator, 1)

		ind := m.ApmAvailabilityIndicator[0]
		assert.Equal(t, "svc", ind.Service.ValueString())
		assert.Equal(t, "prod", ind.Environment.ValueString())
		assert.Equal(t, "request", ind.TransactionType.ValueString())
		assert.Equal(t, "GET /", ind.TransactionName.ValueString())
		assert.Equal(t, "apm-*", ind.Index.ValueString())
		assert.Equal(t, "service.name:foo", ind.Filter.ValueString())
	})

	t.Run("sets filter to null when not present", func(t *testing.T) {
		var api kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesApmAvailability
		api.Params.Service = mustUnion[kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesApmAvailability_Params_Service](t, "svc")
		api.Params.Environment = mustUnion[kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesApmAvailability_Params_Environment](t, "prod")
		api.Params.TransactionType = mustUnion[kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesApmAvailability_Params_TransactionType](t, "request")
		api.Params.TransactionName = mustUnion[kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesApmAvailability_Params_TransactionName](t, "GET /")
		api.Params.Index = "apm-*"

		var m tfModel
		diags := m.populateFromApmAvailabilityIndicator(api)
		require.False(t, diags.HasError())
		require.Len(t, m.ApmAvailabilityIndicator, 1)
		assert.True(t, m.ApmAvailabilityIndicator[0].Filter.IsNull())
	})
}
