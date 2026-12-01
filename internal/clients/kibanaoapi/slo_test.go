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

func makeApmAvailabilityIndicator(t *testing.T) kbapi.KibanaHTTPAPIsSLOIndicator {
	t.Helper()
	ind := kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesApmAvailability{
		Type: "sli.apm.transactionErrorRate",
		Params: struct {
			Environment     string  `json:"environment"`
			Filter          *string `json:"filter,omitempty"`
			Index           string  `json:"index"`
			Service         string  `json:"service"`
			TransactionName string  `json:"transactionName"`
			TransactionType string  `json:"transactionType"`
		}{
			Service:         "slo-service",
			Environment:     "slo-environment",
			TransactionType: "slo-transaction-type",
			TransactionName: "slo-transaction-name",
			Index:           "slo-index",
		},
	}
	var result kbapi.KibanaHTTPAPIsSLOIndicator
	require.NoError(t, result.FromKibanaHTTPAPIsSLOIndicatorPropertiesApmAvailability(ind))
	return result
}

func makeKqlGood(t *testing.T, kql string) kbapi.KibanaHTTPAPIsSLOKqlWithFiltersGood {
	t.Helper()
	var g kbapi.KibanaHTTPAPIsSLOKqlWithFiltersGood
	require.NoError(t, g.FromKibanaHTTPAPIsSLOKqlWithFiltersGood0(kql))
	return g
}

func makeKqlTotal(t *testing.T, kql string) kbapi.KibanaHTTPAPIsSLOKqlWithFiltersTotal {
	t.Helper()
	var to kbapi.KibanaHTTPAPIsSLOKqlWithFiltersTotal
	require.NoError(t, to.FromKibanaHTTPAPIsSLOKqlWithFiltersTotal0(kql))
	return to
}

func makeApmAvail(t *testing.T) kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesApmAvailability {
	t.Helper()
	return kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesApmAvailability{
		Type: "sli.apm.transactionErrorRate",
		Params: struct {
			Environment     string  `json:"environment"`
			Filter          *string `json:"filter,omitempty"`
			Index           string  `json:"index"`
			Service         string  `json:"service"`
			TransactionName string  `json:"transactionName"`
			TransactionType string  `json:"transactionType"`
		}{Service: "s", Environment: "e", TransactionType: "t", TransactionName: "n", Index: "i"},
	}
}

func makeApmLatency(t *testing.T) kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesApmLatency {
	t.Helper()
	return kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesApmLatency{
		Type: "sli.apm.transactionDuration",
		Params: struct {
			Environment     string  `json:"environment"`
			Filter          *string `json:"filter,omitempty"`
			Index           string  `json:"index"`
			Service         string  `json:"service"`
			Threshold       float64 `json:"threshold"`
			TransactionName string  `json:"transactionName"`
			TransactionType string  `json:"transactionType"`
		}{Service: "s", Environment: "e", TransactionType: "t", TransactionName: "n", Index: "i", Threshold: 100},
	}
}

func makeCustomKql(t *testing.T) kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesCustomKql {
	t.Helper()
	ind := kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesCustomKql{Type: "sli.kql.custom"}
	ind.Params.Index = "i"
	ind.Params.TimestampField = testTimestampField
	ind.Params.Good = makeKqlGood(t, "status:200")
	ind.Params.Total = makeKqlTotal(t, "status:*")
	return ind
}

func makeCustomMetric(t *testing.T) kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesCustomMetric {
	t.Helper()
	ind := kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesCustomMetric{Type: "sli.metric.custom"}
	ind.Params.Index = "i"
	ind.Params.TimestampField = testTimestampField
	ind.Params.Good.Equation = "A"
	ind.Params.Total.Equation = "A"
	return ind
}

func makeHistogram(t *testing.T) kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesHistogram {
	t.Helper()
	ind := kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesHistogram{Type: "sli.histogram.custom"}
	ind.Params.Index = "i"
	ind.Params.TimestampField = testTimestampField
	ind.Params.Good.Aggregation = "value_count"
	ind.Params.Good.Field = "f"
	ind.Params.Total.Aggregation = "value_count"
	ind.Params.Total.Field = "f"
	return ind
}

func makeTimesliceMetric(t *testing.T) kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesTimesliceMetric {
	t.Helper()
	ind := kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesTimesliceMetric{Type: "sli.metric.timeslice"}
	ind.Params.Index = "i"
	ind.Params.TimestampField = testTimestampField
	ind.Params.Metric.Comparator = "GT"
	ind.Params.Metric.Equation = "A"
	ind.Params.Metric.Threshold = 0.99
	return ind
}

func makeResponseIndicator(t *testing.T, ind any) kbapi.KibanaHTTPAPIsSLOIndicator {
	t.Helper()
	var result kbapi.KibanaHTTPAPIsSLOIndicator
	var err error
	switch v := ind.(type) {
	case kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesApmAvailability:
		err = result.FromKibanaHTTPAPIsSLOIndicatorPropertiesApmAvailability(v)
	case kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesApmLatency:
		err = result.FromKibanaHTTPAPIsSLOIndicatorPropertiesApmLatency(v)
	case kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesCustomKql:
		err = result.FromKibanaHTTPAPIsSLOIndicatorPropertiesCustomKql(v)
	case kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesCustomMetric:
		err = result.FromKibanaHTTPAPIsSLOIndicatorPropertiesCustomMetric(v)
	case kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesHistogram:
		err = result.FromKibanaHTTPAPIsSLOIndicatorPropertiesHistogram(v)
	case kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesTimesliceMetric:
		err = result.FromKibanaHTTPAPIsSLOIndicatorPropertiesTimesliceMetric(v)
	default:
		t.Fatalf("unhandled indicator type in test helper: %T", ind)
	}
	require.NoError(t, err)
	return result
}

func Test_applyResponseIndicator_allTypes(t *testing.T) {
	cases := []struct {
		name string
		ind  any
	}{
		{name: "apm availability", ind: makeApmAvail(t)},
		{name: "apm latency", ind: makeApmLatency(t)},
		{name: "custom kql", ind: makeCustomKql(t)},
		{name: "custom metric", ind: makeCustomMetric(t)},
		{name: "histogram", ind: makeHistogram(t)},
		{name: "timeslice metric", ind: makeTimesliceMetric(t)},
	}

	for _, tc := range cases {
		t.Run(tc.name+"/create", func(t *testing.T) {
			src := makeResponseIndicator(t, tc.ind)
			got, err := ResponseIndicatorToCreateIndicator(src)
			require.NoError(t, err)
			require.NotEmpty(t, got)
		})
		t.Run(tc.name+"/update", func(t *testing.T) {
			src := makeResponseIndicator(t, tc.ind)
			got, err := ResponseIndicatorToUpdateIndicator(src)
			require.NoError(t, err)
			require.NotEmpty(t, got)
		})
	}
}

func Test_SloResponseToModel(t *testing.T) {
	syncDelay := "2m"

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
				TimeWindow:      kbapi.KibanaHTTPAPIsSLOTimeWindow{Duration: "7d", Type: "rolling"},
				BudgetingMethod: "occurrences",
				Settings: kbapi.KibanaHTTPAPIsSLOSettings{
					SyncDelay: &syncDelay,
				},
			},
			expectedModel: &models.Slo{
				SloID:           "slo-id",
				SpaceID:         "space-id",
				Name:            "slo-name",
				Description:     "slo-description",
				Indicator:       makeApmAvailabilityIndicator(t),
				TimeWindow:      kbapi.KibanaHTTPAPIsSLOTimeWindow{Duration: "7d", Type: "rolling"},
				BudgetingMethod: "occurrences",
				Settings:        &kbapi.KibanaHTTPAPIsSLOSettings{SyncDelay: &syncDelay},
				GroupBy:         nil,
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
				TimeWindow:      kbapi.KibanaHTTPAPIsSLOTimeWindow{Duration: "7d", Type: "rolling"},
				BudgetingMethod: "occurrences",
				Settings: kbapi.KibanaHTTPAPIsSLOSettings{
					SyncDelay: &syncDelay,
				},
				Tags: []string{"tag-1", "another_tag"},
			},
			expectedModel: &models.Slo{
				SloID:           "slo-id",
				SpaceID:         "space-id",
				Name:            "slo-name",
				Description:     "slo-description",
				Indicator:       makeApmAvailabilityIndicator(t),
				TimeWindow:      kbapi.KibanaHTTPAPIsSLOTimeWindow{Duration: "7d", Type: "rolling"},
				BudgetingMethod: "occurrences",
				Settings:        &kbapi.KibanaHTTPAPIsSLOSettings{SyncDelay: &syncDelay},
				Tags:            []string{"tag-1", "another_tag"},
				GroupBy:         nil,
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
				TimeWindow:      kbapi.KibanaHTTPAPIsSLOTimeWindow{Duration: "7d", Type: "rolling"},
				BudgetingMethod: "occurrences",
				Settings:        kbapi.KibanaHTTPAPIsSLOSettings{SyncDelay: &syncDelay},
				Artifacts:       kbapiTestArtifacts("dashboard-1"),
			},
			expectedModel: &models.Slo{
				SloID:           "slo-id",
				SpaceID:         "space-id",
				Name:            "slo-name",
				Description:     "slo-description",
				Indicator:       makeApmAvailabilityIndicator(t),
				TimeWindow:      kbapi.KibanaHTTPAPIsSLOTimeWindow{Duration: "7d", Type: "rolling"},
				BudgetingMethod: "occurrences",
				Settings:        &kbapi.KibanaHTTPAPIsSLOSettings{SyncDelay: &syncDelay},
				Artifacts:       kbapiTestArtifacts("dashboard-1"),
				GroupBy:         nil,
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
