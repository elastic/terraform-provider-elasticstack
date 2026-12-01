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

func TestHistogramCustomIndicator_ToAPI(t *testing.T) {
	t.Run("returns ok=false when not configured", func(t *testing.T) {
		m := tfModel{}
		ok, _, diags := m.histogramCustomIndicatorToAPI()
		require.False(t, ok)
		require.False(t, diags.HasError())
	})

	t.Run("emits error when good/total cardinality invalid", func(t *testing.T) {
		m := tfModel{HistogramCustomIndicator: []tfHistogramCustomIndicator{{
			Index:          types.StringValue("logs-*"),
			DataViewID:     types.StringNull(),
			Filter:         types.StringNull(),
			TimestampField: types.StringValue("@timestamp"),
			Good:           nil,
			Total:          nil,
		}}}

		ok, _, diags := m.histogramCustomIndicatorToAPI()
		require.True(t, ok)
		require.True(t, diags.HasError())
	})

	t.Run("maps ranges and optional pointers", func(t *testing.T) {
		m := tfModel{HistogramCustomIndicator: []tfHistogramCustomIndicator{{
			Index:          types.StringValue("logs-*"),
			DataViewID:     types.StringValue("dv-1"),
			Filter:         types.StringNull(),
			TimestampField: types.StringValue("@timestamp"),
			Good: []tfHistogramRange{{
				Aggregation: types.StringValue("sum"),
				Field:       types.StringValue("latency"),
				Filter:      types.StringValue("status:200"),
				From:        types.Float64Value(0),
				To:          types.Float64Null(),
			}},
			Total: []tfHistogramRange{{
				Aggregation: types.StringValue("sum"),
				Field:       types.StringValue("latency"),
				Filter:      types.StringNull(),
				From:        types.Float64Null(),
				To:          types.Float64Value(10),
			}},
		}}}

		ok, ind, diags := m.histogramCustomIndicatorToAPI()
		require.True(t, ok)
		require.False(t, diags.HasError())

		apiInd, err := ind.AsKibanaHTTPAPIsSLOIndicatorPropertiesHistogram()
		require.NoError(t, err)

		params := apiInd.Params
		require.NotNil(t, params.DataViewId)
		assert.Equal(t, "dv-1", *params.DataViewId)
		require.Nil(t, params.Filter)

		require.NotNil(t, params.Good.Filter)
		assert.Equal(t, "status:200", *params.Good.Filter)
		require.NotNil(t, params.Good.From)
		assert.InDelta(t, 0.0, *params.Good.From, 1e-3)
		assert.Nil(t, params.Good.To)

		assert.Nil(t, params.Total.Filter)
		assert.Nil(t, params.Total.From)
		require.NotNil(t, params.Total.To)
		assert.InDelta(t, 10.0, *params.Total.To, 1e-3)
	})
}

func TestHistogramCustomIndicator_PopulateFromAPI(t *testing.T) {
	t.Run("maps ranges and optional pointers", func(t *testing.T) {
		dvID := "dv-1"
		goodFilter := "status:200"
		goodFrom := float64(0.0)
		totalTo := float64(10.0)

		api := kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesHistogram{
			Params: struct {
				DataViewId *string `json:"dataViewId,omitempty"` //nolint:revive // var-naming: API struct field
				Filter     *string `json:"filter,omitempty"`
				Good       struct {
					Aggregation kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesHistogramParamsGoodAggregation `json:"aggregation"`
					Field       string                                                                   `json:"field"`
					Filter      *string                                                                  `json:"filter,omitempty"`
					From        *float64                                                                 `json:"from,omitempty"`
					To          *float64                                                                 `json:"to,omitempty"`
				} `json:"good"`
				Index          string `json:"index"`
				TimestampField string `json:"timestampField"`
				Total          struct {
					Aggregation kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesHistogramParamsTotalAggregation `json:"aggregation"`
					Field       string                                                                    `json:"field"`
					Filter      *string                                                                   `json:"filter,omitempty"`
					From        *float64                                                                  `json:"from,omitempty"`
					To          *float64                                                                  `json:"to,omitempty"`
				} `json:"total"`
			}{
				Index:          "logs-*",
				DataViewId:     &dvID,
				Filter:         nil,
				TimestampField: "@timestamp",
				Good: struct {
					Aggregation kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesHistogramParamsGoodAggregation `json:"aggregation"`
					Field       string                                                                   `json:"field"`
					Filter      *string                                                                  `json:"filter,omitempty"`
					From        *float64                                                                 `json:"from,omitempty"`
					To          *float64                                                                 `json:"to,omitempty"`
				}{
					Aggregation: "sum",
					Field:       "latency",
					Filter:      &goodFilter,
					From:        &goodFrom,
					To:          nil,
				},
				Total: struct {
					Aggregation kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesHistogramParamsTotalAggregation `json:"aggregation"`
					Field       string                                                                    `json:"field"`
					Filter      *string                                                                   `json:"filter,omitempty"`
					From        *float64                                                                  `json:"from,omitempty"`
					To          *float64                                                                  `json:"to,omitempty"`
				}{
					Aggregation: "sum",
					Field:       "latency",
					Filter:      nil,
					From:        nil,
					To:          &totalTo,
				},
			},
		}

		var m tfModel
		diags := m.populateFromHistogramCustomIndicator(api)
		require.False(t, diags.HasError())
		require.Len(t, m.HistogramCustomIndicator, 1)

		ind := m.HistogramCustomIndicator[0]
		assert.Equal(t, "dv-1", ind.DataViewID.ValueString())
		require.Len(t, ind.Good, 1)
		require.Len(t, ind.Total, 1)
		assert.Equal(t, "status:200", ind.Good[0].Filter.ValueString())
		assert.InDelta(t, 0.0, ind.Good[0].From.ValueFloat64(), 1e-9)
		assert.True(t, ind.Good[0].To.IsNull())
		assert.True(t, ind.Total[0].From.IsNull())
		assert.InDelta(t, 10.0, ind.Total[0].To.ValueFloat64(), 1e-9)
	})

	t.Run("sets optional fields to null when not present", func(t *testing.T) {
		api := kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesHistogram{
			Params: struct {
				DataViewId *string `json:"dataViewId,omitempty"` //nolint:revive // var-naming: API struct field
				Filter     *string `json:"filter,omitempty"`
				Good       struct {
					Aggregation kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesHistogramParamsGoodAggregation `json:"aggregation"`
					Field       string                                                                   `json:"field"`
					Filter      *string                                                                  `json:"filter,omitempty"`
					From        *float64                                                                 `json:"from,omitempty"`
					To          *float64                                                                 `json:"to,omitempty"`
				} `json:"good"`
				Index          string `json:"index"`
				TimestampField string `json:"timestampField"`
				Total          struct {
					Aggregation kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesHistogramParamsTotalAggregation `json:"aggregation"`
					Field       string                                                                    `json:"field"`
					Filter      *string                                                                   `json:"filter,omitempty"`
					From        *float64                                                                  `json:"from,omitempty"`
					To          *float64                                                                  `json:"to,omitempty"`
				} `json:"total"`
			}{
				Index:          "logs-*",
				DataViewId:     nil,
				Filter:         nil,
				TimestampField: "@timestamp",
				Good: struct {
					Aggregation kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesHistogramParamsGoodAggregation `json:"aggregation"`
					Field       string                                                                   `json:"field"`
					Filter      *string                                                                  `json:"filter,omitempty"`
					From        *float64                                                                 `json:"from,omitempty"`
					To          *float64                                                                 `json:"to,omitempty"`
				}{
					Aggregation: "sum",
					Field:       "latency",
					Filter:      nil,
					From:        nil,
					To:          nil,
				},
				Total: struct {
					Aggregation kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesHistogramParamsTotalAggregation `json:"aggregation"`
					Field       string                                                                    `json:"field"`
					Filter      *string                                                                   `json:"filter,omitempty"`
					From        *float64                                                                  `json:"from,omitempty"`
					To          *float64                                                                  `json:"to,omitempty"`
				}{
					Aggregation: "sum",
					Field:       "latency",
					Filter:      nil,
					From:        nil,
					To:          nil,
				},
			},
		}

		var m tfModel
		diags := m.populateFromHistogramCustomIndicator(api)
		require.False(t, diags.HasError())
		require.Len(t, m.HistogramCustomIndicator, 1)

		ind := m.HistogramCustomIndicator[0]
		assert.True(t, ind.DataViewID.IsNull())
		assert.True(t, ind.Filter.IsNull())
		assert.True(t, ind.Good[0].Filter.IsNull())
		assert.True(t, ind.Good[0].From.IsNull())
		assert.True(t, ind.Good[0].To.IsNull())
	})
}
