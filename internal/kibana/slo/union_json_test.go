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
	"errors"
	"testing"

	"github.com/elastic/terraform-provider-elasticstack/generated/kbapi"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUnionStringOrDiag(t *testing.T) {
	str := mustUnion[kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesApmLatency_Params_Filter](t, "service.name:foo")
	var diags diag.Diagnostics
	got := unionStringOrDiag(&diags, "x.filter", str)
	require.False(t, diags.HasError())
	assert.Equal(t, "service.name:foo", got.ValueString())

	obj := mustUnion[kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesApmLatency_Params_Filter](t,
		map[string]any{"kqlQuery": "status:200", "filters": []any{}})
	diags = diag.Diagnostics{}
	got = unionStringOrDiag(&diags, "x.filter", obj)
	require.True(t, diags.HasError(), "an object-form filter must not be read as an empty string")
	assert.Contains(t, diags[0].Detail(), "x.filter")
	assert.True(t, got.IsNull())
}

func TestPopulateFromApmLatencyIndicator_objectFilterIsError(t *testing.T) {
	var ind kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesApmLatency
	filter := mustUnion[kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesApmLatency_Params_Filter](t,
		map[string]any{"kqlQuery": "status:200", "filters": []any{}})
	ind.Params.Filter = &filter
	ind.Params.Service = mustUnion[kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesApmLatency_Params_Service](t, "svc")
	ind.Params.Environment = mustUnion[kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesApmLatency_Params_Environment](t, "prod")
	ind.Params.TransactionType = mustUnion[kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesApmLatency_Params_TransactionType](t, "request")
	ind.Params.TransactionName = mustUnion[kbapi.KibanaHTTPAPIsSLOIndicatorPropertiesApmLatency_Params_TransactionName](t, "GET /")
	ind.Params.Threshold = 100

	var m tfModel
	diags := m.populateFromApmLatencyIndicator(ind)
	require.True(t, diags.HasError())
	assert.Contains(t, diags[0].Detail(), "apm_latency_indicator.filter")
}

func TestNestedFilterDecodeError(t *testing.T) {
	t.Parallel()
	var item metricItemJSON
	err := json.Unmarshal([]byte(`{"name":"a","aggregation":"sum","filter":{"kqlQuery":"x"}}`), &item)
	require.Error(t, err)
	require.Contains(t, nestedFilterDecodeError(err), "filter is a KQL object")
	require.Equal(t, "boom", nestedFilterDecodeError(errors.New("boom")))
}
