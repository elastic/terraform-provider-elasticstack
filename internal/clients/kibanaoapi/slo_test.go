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

package kibanaoapi

import (
	"encoding/json"
	"testing"

	"github.com/elastic/terraform-provider-elasticstack/generated/kbapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/models"
	"github.com/stretchr/testify/require"
)

const testTimestampField = "@timestamp"

// kbapiTestArtifacts is a test helper; nested field name matches generated kbapi.
//
//nolint:revive // var-naming: `Id` matches kbapi SLOsArtifacts OpenAPI
func kbapiTestArtifacts(dashboardID string) *kbapi.KibanaHTTPAPIsSLOArtifacts {
	return &kbapi.KibanaHTTPAPIsSLOArtifacts{Dashboards: &[]struct {
		Id string `json:"id"`
	}{{Id: dashboardID}}}
}

// unionFromValue builds a generated kbapi union wrapper from a Go value by
// round-tripping it through JSON.
func unionFromValue(t *testing.T, v any, dst json.Unmarshaler) {
	t.Helper()
	raw, err := json.Marshal(v)
	require.NoError(t, err)
	require.NoError(t, dst.UnmarshalJSON(raw))
}

func makeIndicator(t *testing.T, indicatorType string, params map[string]any) kbapi.KibanaHTTPAPIsSLOIndicator {
	t.Helper()
	var result kbapi.KibanaHTTPAPIsSLOIndicator
	unionFromValue(t, map[string]any{"type": indicatorType, "params": params}, &result)
	return result
}

func makeApmAvailabilityIndicator(t *testing.T) kbapi.KibanaHTTPAPIsSLOIndicator {
	t.Helper()
	return makeIndicator(t, "sli.apm.transactionErrorRate", map[string]any{
		"service":         "slo-service",
		"environment":     "slo-environment",
		"transactionType": "slo-transaction-type",
		"transactionName": "slo-transaction-name",
		"index":           "slo-index",
	})
}

// mustTimeWindow returns the 7d rolling window used across these tests.
func mustTimeWindow(t *testing.T) kbapi.KibanaHTTPAPIsSLOTimeWindow {
	t.Helper()
	tw, err := NewSloTimeWindow("rolling", "7d")
	require.NoError(t, err)
	return tw
}

// Test_indicatorUnion_allTypes verifies every indicator type survives the
// shared indicator union (which replaced the per-operation conversion helpers)
// unchanged and can be read back as its typed variant.
func Test_indicatorUnion_allTypes(t *testing.T) {
	cases := []struct {
		name   string
		typ    string
		params map[string]any
		check  func(t *testing.T, ind kbapi.KibanaHTTPAPIsSLOIndicator)
	}{
		{
			name: "apm availability", typ: "sli.apm.transactionErrorRate",
			params: map[string]any{"service": "s", "environment": "e", "transactionType": "t", "transactionName": "n", "index": "i"},
			check: func(t *testing.T, ind kbapi.KibanaHTTPAPIsSLOIndicator) {
				v, err := ind.AsKibanaHTTPAPIsSLOIndicatorPropertiesApmAvailability()
				require.NoError(t, err)
				require.Equal(t, "i", v.Params.Index)
			},
		},
		{
			name: "apm latency", typ: "sli.apm.transactionDuration",
			params: map[string]any{"service": "s", "environment": "e", "transactionType": "t", "transactionName": "n", "index": "i", "threshold": 100},
			check: func(t *testing.T, ind kbapi.KibanaHTTPAPIsSLOIndicator) {
				v, err := ind.AsKibanaHTTPAPIsSLOIndicatorPropertiesApmLatency()
				require.NoError(t, err)
				require.InDelta(t, 100, v.Params.Threshold, 0)
			},
		},
		{
			name: "custom kql", typ: "sli.kql.custom",
			params: map[string]any{"index": "i", "timestampField": testTimestampField, "good": "status:200", "total": "status:*"},
			check: func(t *testing.T, ind kbapi.KibanaHTTPAPIsSLOIndicator) {
				v, err := ind.AsKibanaHTTPAPIsSLOIndicatorPropertiesCustomKql()
				require.NoError(t, err)
				require.Equal(t, testTimestampField, v.Params.TimestampField)
			},
		},
		{
			name: "custom metric", typ: "sli.metric.custom",
			params: map[string]any{
				"index": "i", "timestampField": testTimestampField,
				"good":  map[string]any{"metrics": []map[string]any{{"name": "A", "aggregation": "sum", "field": "f"}}, "equation": "A"},
				"total": map[string]any{"metrics": []map[string]any{{"name": "A", "aggregation": "sum", "field": "f"}}, "equation": "A"},
			},
			check: func(t *testing.T, ind kbapi.KibanaHTTPAPIsSLOIndicator) {
				v, err := ind.AsKibanaHTTPAPIsSLOIndicatorPropertiesCustomMetric()
				require.NoError(t, err)
				require.Equal(t, "A", v.Params.Good.Equation)
			},
		},
		{
			name: "histogram", typ: "sli.histogram.custom",
			params: map[string]any{
				"index": "i", "timestampField": testTimestampField,
				"good":  map[string]any{"aggregation": "value_count", "field": "f"},
				"total": map[string]any{"aggregation": "value_count", "field": "f"},
			},
			check: func(t *testing.T, ind kbapi.KibanaHTTPAPIsSLOIndicator) {
				v, err := ind.AsKibanaHTTPAPIsSLOIndicatorPropertiesHistogram()
				require.NoError(t, err)
				require.Equal(t, "i", v.Params.Index)
			},
		},
		{
			name: "timeslice metric", typ: "sli.metric.timeslice",
			params: map[string]any{
				"index": "i", "timestampField": testTimestampField,
				"metric": map[string]any{
					"metrics":    []map[string]any{{"name": "A", "aggregation": "avg", "field": "f"}},
					"equation":   "A",
					"comparator": "GT",
					"threshold":  0.99,
				},
			},
			check: func(t *testing.T, ind kbapi.KibanaHTTPAPIsSLOIndicator) {
				v, err := ind.AsKibanaHTTPAPIsSLOIndicatorPropertiesTimesliceMetric()
				require.NoError(t, err)
				require.Equal(t, "A", v.Params.Metric.Equation)
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := makeIndicator(t, tc.typ, tc.params)
			raw, err := src.MarshalJSON()
			require.NoError(t, err)
			require.NotEmpty(t, raw)

			var roundTripped kbapi.KibanaHTTPAPIsSLOIndicator
			require.NoError(t, roundTripped.UnmarshalJSON(raw))
			require.JSONEq(t, string(raw), mustMarshal(t, roundTripped))
			tc.check(t, roundTripped)
		})
	}
}

func mustMarshal(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	require.NoError(t, err)
	return string(raw)
}

func Test_SloGroupBy_roundTrip(t *testing.T) {
	require.Nil(t, TransformGroupBy(nil, true))
	require.Equal(t, []string{"a", "b"}, TransformGroupByFromResponse(*TransformGroupBy([]string{"a", "b"}, true)))
	require.Equal(t, []string{"a"}, TransformGroupByFromResponse(*TransformGroupBy([]string{"a", "b"}, false)))
}

func Test_SloResponseToModel(t *testing.T) {
	syncDelay := "2m"
	emptyStr := ""
	groupBy := *TransformGroupBy([]string{"host.name"}, true)
	trueVal := true

	tests := []struct {
		name          string
		spaceID       string
		sloResponse   *kbapi.KibanaHTTPAPIsSLOWithSummaryResponse
		expectedModel *models.Slo
	}{
		{
			name:    "should return a model with the correct values",
			spaceID: "space-id",
			sloResponse: &kbapi.KibanaHTTPAPIsSLOWithSummaryResponse{
				Id:              "slo-id",
				Name:            "slo-name",
				Description:     "slo-description",
				Indicator:       makeApmAvailabilityIndicator(t),
				TimeWindow:      mustTimeWindow(t),
				BudgetingMethod: "occurrences",
				GroupBy:         groupBy,
				Settings: kbapi.KibanaHTTPAPIsSLOSettings{
					SyncDelay: syncDelay,
				},
			},
			expectedModel: &models.Slo{
				SloID:           "slo-id",
				SpaceID:         "space-id",
				Name:            "slo-name",
				Description:     "slo-description",
				Indicator:       makeApmAvailabilityIndicator(t),
				TimeWindow:      mustTimeWindow(t),
				BudgetingMethod: "occurrences",
				Settings:        &models.SloSettings{SyncDelay: &syncDelay, Frequency: &emptyStr},
				GroupBy:         []string{"host.name"},
			},
		},
		{
			// Stacks older than 8.15 omit preventInitialBackfill; it must stay absent so the
			// provider does not send a value the user never configured back on update.
			name:    "should keep preventInitialBackfill absent when the API omits it",
			spaceID: "space-id",
			sloResponse: &kbapi.KibanaHTTPAPIsSLOWithSummaryResponse{
				Id:              "slo-id",
				Indicator:       makeApmAvailabilityIndicator(t),
				TimeWindow:      mustTimeWindow(t),
				BudgetingMethod: "occurrences",
				GroupBy:         groupBy,
				Settings:        kbapi.KibanaHTTPAPIsSLOSettings{SyncDelay: syncDelay},
			},
			expectedModel: &models.Slo{
				SloID:           "slo-id",
				SpaceID:         "space-id",
				Indicator:       makeApmAvailabilityIndicator(t),
				TimeWindow:      mustTimeWindow(t),
				BudgetingMethod: "occurrences",
				Settings:        &models.SloSettings{SyncDelay: &syncDelay, Frequency: &emptyStr},
				GroupBy:         []string{"host.name"},
			},
		},
		{
			name:    "should map an explicit preventInitialBackfill",
			spaceID: "space-id",
			sloResponse: &kbapi.KibanaHTTPAPIsSLOWithSummaryResponse{
				Id:              "slo-id",
				Indicator:       makeApmAvailabilityIndicator(t),
				TimeWindow:      mustTimeWindow(t),
				BudgetingMethod: "occurrences",
				GroupBy:         groupBy,
				Settings:        kbapi.KibanaHTTPAPIsSLOSettings{SyncDelay: syncDelay, PreventInitialBackfill: &trueVal},
			},
			expectedModel: &models.Slo{
				SloID:           "slo-id",
				SpaceID:         "space-id",
				Indicator:       makeApmAvailabilityIndicator(t),
				TimeWindow:      mustTimeWindow(t),
				BudgetingMethod: "occurrences",
				Settings:        &models.SloSettings{SyncDelay: &syncDelay, Frequency: &emptyStr, PreventInitialBackfill: &trueVal},
				GroupBy:         []string{"host.name"},
			},
		},
		{
			name:    "should return tags if available",
			spaceID: "space-id",
			sloResponse: &kbapi.KibanaHTTPAPIsSLOWithSummaryResponse{
				Id:              "slo-id",
				Name:            "slo-name",
				Description:     "slo-description",
				Indicator:       makeApmAvailabilityIndicator(t),
				TimeWindow:      mustTimeWindow(t),
				BudgetingMethod: "occurrences",
				GroupBy:         groupBy,
				Settings: kbapi.KibanaHTTPAPIsSLOSettings{
					SyncDelay: syncDelay,
				},
				Tags: []string{"tag-1", "another_tag"},
			},
			expectedModel: &models.Slo{
				SloID:           "slo-id",
				SpaceID:         "space-id",
				Name:            "slo-name",
				Description:     "slo-description",
				Indicator:       makeApmAvailabilityIndicator(t),
				TimeWindow:      mustTimeWindow(t),
				BudgetingMethod: "occurrences",
				Settings:        &models.SloSettings{SyncDelay: &syncDelay, Frequency: &emptyStr},
				Tags:            []string{"tag-1", "another_tag"},
				GroupBy:         []string{"host.name"},
			},
		},
		{
			name:          "nil response should return a nil model",
			spaceID:       "space-id",
			sloResponse:   nil,
			expectedModel: nil,
		},
		{
			name:    "maps artifacts from get SLO",
			spaceID: "space-id",
			sloResponse: &kbapi.KibanaHTTPAPIsSLOWithSummaryResponse{
				Id:              "slo-id",
				Name:            "slo-name",
				Description:     "slo-description",
				Indicator:       makeApmAvailabilityIndicator(t),
				TimeWindow:      mustTimeWindow(t),
				BudgetingMethod: "occurrences",
				GroupBy:         groupBy,
				Settings:        kbapi.KibanaHTTPAPIsSLOSettings{SyncDelay: syncDelay},
				Artifacts:       kbapiTestArtifacts("dashboard-1"),
			},
			expectedModel: &models.Slo{
				SloID:           "slo-id",
				SpaceID:         "space-id",
				Name:            "slo-name",
				Description:     "slo-description",
				Indicator:       makeApmAvailabilityIndicator(t),
				TimeWindow:      mustTimeWindow(t),
				BudgetingMethod: "occurrences",
				Settings:        &models.SloSettings{SyncDelay: &syncDelay, Frequency: &emptyStr},
				Artifacts:       kbapiTestArtifacts("dashboard-1"),
				GroupBy:         []string{"host.name"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			model := SloResponseToModel(tt.spaceID, tt.sloResponse)
			require.Equal(t, tt.expectedModel, model)
		})
	}
}
