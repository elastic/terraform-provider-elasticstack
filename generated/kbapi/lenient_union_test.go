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

package kbapi

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestUnionAccessorToleratesUnknownProperty guards the output-options.lenient-union-accessors setting in
// oapi-config.yaml. Under schema-merging-behavior v3 the generated As* accessor of a variant that declares
// additionalProperties: false returns an error for a property the union does not declare, which would make
// provider reads of a Kibana response fail as soon as Kibana adds a field the pinned spec does not know about.
func TestUnionAccessorToleratesUnknownProperty(t *testing.T) {
	t.Parallel()

	payload := []byte(`{
		"swimlane_type": "overall",
		"job_ids": ["job-1", "job-2"],
		"title": "Anomalies",
		"a_field_added_by_a_newer_kibana": {"nested": true}
	}`)

	var union KibanaHTTPAPIsMlAnomalySwimlane
	require.NoError(t, json.Unmarshal(payload, &union))

	got, err := union.AsKibanaHTTPAPIsMlAnomalySwimlane0()

	require.NoError(t, err)
	assert.Equal(t, Overall, got.SwimlaneType)
	assert.Equal(t, []string{"job-1", "job-2"}, got.JobIds)
	require.NotNil(t, got.Title)
	assert.Equal(t, "Anomalies", *got.Title)
}
