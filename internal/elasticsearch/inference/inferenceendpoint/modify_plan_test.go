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

package inferenceendpoint

import (
	"context"
	"encoding/json"
	"testing"

	estypes "github.com/elastic/go-elasticsearch/v8/typedapi/types"
	"github.com/elastic/terraform-provider-elasticstack/internal/entitycore"
	"github.com/elastic/terraform-provider-elasticstack/internal/utils/customtypes"
	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	// Elasticsearch 9.5.0 and later, and serverless.
	supportFrom950 = updateSupport{from950: true, from922: true}
	// Elasticsearch 9.2.2 to 9.4.x.
	supportFrom922 = updateSupport{from922: true}
	// Elasticsearch before 9.2.2.
	supportBefore922 = updateSupport{}
)

func TestSettingsRequiringReplace(t *testing.T) {
	t.Parallel()

	const (
		openAI     = `{"api_key":"key-1","model_id":"gpt-4o","rate_limit":{"requests_per_minute":100}}`
		inCluster  = `{"model_id":".elser_model_2","num_allocations":1,"num_threads":1}`
		wordChunks = `{"strategy":"word","max_chunk_size":100,"overlap":20}`
	)
	serviceSettings := path.Paths{path.Root("service_settings")}
	taskSettings := path.Paths{path.Root("task_settings")}
	chunkingSettings := path.Paths{path.Root("chunking_settings")}

	tests := []struct {
		name     string
		service  string
		prior    Data
		plan     Data
		imported bool
		support  updateSupport
		want     path.Paths
	}{
		{
			name:    "a rotated credential is updated in place",
			prior:   testInferenceEndpointModel(openAI, "", ""),
			plan:    testInferenceEndpointModel(`{"api_key":"key-2","model_id":"gpt-4o","rate_limit":{"requests_per_minute":100}}`, "", ""),
			support: supportFrom950,
		},
		{
			name:    "a rotated credential is updated in place before 9.5.0",
			prior:   testInferenceEndpointModel(openAI, "", ""),
			plan:    testInferenceEndpointModel(`{"api_key":"key-2","model_id":"gpt-4o","rate_limit":{"requests_per_minute":100}}`, "", ""),
			support: supportBefore922,
		},
		{
			name:    "a changed rate_limit is updated in place from 9.5.0",
			prior:   testInferenceEndpointModel(openAI, "", ""),
			plan:    testInferenceEndpointModel(`{"api_key":"key-1","model_id":"gpt-4o","rate_limit":{"requests_per_minute":200}}`, "", ""),
			support: supportFrom950,
		},
		{
			name:    "an added rate_limit is updated in place from 9.5.0",
			prior:   testInferenceEndpointModel(`{"api_key":"key-1","model_id":"gpt-4o"}`, "", ""),
			plan:    testInferenceEndpointModel(openAI, "", ""),
			support: supportFrom950,
		},
		{
			name:    "a changed rate_limit is ignored before 9.5.0",
			prior:   testInferenceEndpointModel(openAI, "", ""),
			plan:    testInferenceEndpointModel(`{"api_key":"key-1","model_id":"gpt-4o","rate_limit":{"requests_per_minute":200}}`, "", ""),
			support: supportFrom922,
			want:    serviceSettings,
		},
		{
			name:    "a changed rate_limit of a service that does not update it",
			service: "deepseek",
			prior:   testInferenceEndpointModel(openAI, "", ""),
			plan:    testInferenceEndpointModel(`{"api_key":"key-1","model_id":"gpt-4o","rate_limit":{"requests_per_minute":200}}`, "", ""),
			support: supportFrom950,
			want:    serviceSettings,
		},
		{
			name:    "a changed model_id",
			prior:   testInferenceEndpointModel(openAI, "", ""),
			plan:    testInferenceEndpointModel(`{"api_key":"key-1","model_id":"gpt-4o-mini","rate_limit":{"requests_per_minute":100}}`, "", ""),
			support: supportFrom950,
			want:    serviceSettings,
		},
		{
			name:    "a changed model_id before 9.5.0",
			prior:   testInferenceEndpointModel(openAI, "", ""),
			plan:    testInferenceEndpointModel(`{"api_key":"key-1","model_id":"gpt-4o-mini","rate_limit":{"requests_per_minute":100}}`, "", ""),
			support: supportBefore922,
			want:    serviceSettings,
		},
		{
			name:    "an added setting that is not updated in place",
			prior:   testInferenceEndpointModel(openAI, "", ""),
			plan:    testInferenceEndpointModel(`{"api_key":"key-1","model_id":"gpt-4o","organization_id":"org","rate_limit":{"requests_per_minute":100}}`, "", ""),
			support: supportFrom950,
			want:    serviceSettings,
		},
		{
			name:    "a removed service setting",
			prior:   testInferenceEndpointModel(openAI, "", ""),
			plan:    testInferenceEndpointModel(`{"api_key":"key-1","model_id":"gpt-4o"}`, "", ""),
			support: supportFrom950,
			want:    serviceSettings,
		},
		{
			name:    "a removed service setting whose stored value is null",
			prior:   testInferenceEndpointModel(`{"api_key":"key-1","model_id":"gpt-4o","rate_limit":null}`, "", ""),
			plan:    testInferenceEndpointModel(`{"api_key":"key-1","model_id":"gpt-4o"}`, "", ""),
			support: supportFrom950,
		},
		{
			name:    "a service setting set to null",
			prior:   testInferenceEndpointModel(openAI, "", ""),
			plan:    testInferenceEndpointModel(`{"api_key":"key-1","model_id":"gpt-4o","rate_limit":null}`, "", ""),
			support: supportFrom950,
			want:    serviceSettings,
		},
		{
			name:    "a null setting that state does not have",
			prior:   testInferenceEndpointModel(`{"api_key":"key-1","model_id":"gpt-4o"}`, "", ""),
			plan:    testInferenceEndpointModel(`{"api_key":"key-1","model_id":"gpt-4o","organization_id":null}`, "", ""),
			support: supportFrom950,
		},
		{
			name:    "key order and whitespace are not a change",
			prior:   testInferenceEndpointModel(openAI, "", ""),
			plan:    testInferenceEndpointModel(`{ "rate_limit": {"requests_per_minute": 100}, "model_id": "gpt-4o", "api_key": "key-1" }`, "", ""),
			support: supportFrom950,
		},
		{
			name:     "after an import, settings the configuration does not list are not removals",
			prior:    testInferenceEndpointModel(`{"model_id":"gpt-4o","rate_limit":{"requests_per_minute":500},"similarity":"cosine"}`, "", ""),
			plan:     testInferenceEndpointModel(`{"api_key":"key-1","model_id":"gpt-4o"}`, "", ""),
			imported: true,
			support:  supportFrom950,
		},
		{
			name:     "after an import, a setting that differs from the endpoint's",
			prior:    testInferenceEndpointModel(`{"model_id":"gpt-4o","rate_limit":{"requests_per_minute":500}}`, "", ""),
			plan:     testInferenceEndpointModel(`{"api_key":"key-1","model_id":"gpt-4o-mini"}`, "", ""),
			imported: true,
			support:  supportFrom950,
			want:     serviceSettings,
		},
		{
			name:    "state without service_settings",
			prior:   testInferenceEndpointModel("", "", ""),
			plan:    testInferenceEndpointModel(openAI, "", ""),
			support: supportFrom950,
			want:    serviceSettings,
		},
		{
			name:    "service_settings that are not known yet",
			prior:   testInferenceEndpointModel(openAI, "", ""),
			plan:    withUnknownServiceSettings(testInferenceEndpointModel("", "", "")),
			support: supportFrom950,
			want:    serviceSettings,
		},
		{
			name:    "service_settings that are not a JSON object are left to validatePlannedSettings",
			prior:   testInferenceEndpointModel(openAI, "", ""),
			plan:    testInferenceEndpointModel(`[]`, "", ""),
			support: supportFrom950,
		},
		{
			name:    "a rotated custom service secret is updated in place",
			service: "custom",
			prior:   testInferenceEndpointModel(`{"secret_parameters":{"api_key":"key-1"},"url":"https://example.com"}`, "", ""),
			plan:    testInferenceEndpointModel(`{"secret_parameters":{"api_key":"key-2"},"url":"https://example.com"}`, "", ""),
			support: supportBefore922,
		},
		{
			name:    "a rotated OAuth client secret is updated in place",
			service: "azureopenai",
			prior:   testInferenceEndpointModel(`{"client_id":"id","client_secret":"secret-1","resource_name":"r"}`, "", ""),
			plan:    testInferenceEndpointModel(`{"client_id":"id","client_secret":"secret-2","resource_name":"r"}`, "", ""),
			support: supportFrom922,
		},
		{
			name:    "changed num_allocations of an in-cluster endpoint from 9.5.0",
			service: "elasticsearch",
			prior:   testInferenceEndpointModel(inCluster, "", ""),
			plan:    testInferenceEndpointModel(`{"model_id":".elser_model_2","num_allocations":2,"num_threads":1}`, "", ""),
			support: supportFrom950,
		},
		{
			name:    "changed num_allocations of an in-cluster endpoint from 9.2.2",
			service: "elasticsearch",
			prior:   testInferenceEndpointModel(inCluster, "", ""),
			plan:    testInferenceEndpointModel(`{"model_id":".elser_model_2","num_allocations":2,"num_threads":1}`, "", ""),
			support: supportFrom922,
		},
		{
			name:    "changed num_allocations of an in-cluster endpoint before 9.2.2",
			service: "elser",
			prior:   testInferenceEndpointModel(inCluster, "", ""),
			plan:    testInferenceEndpointModel(`{"model_id":".elser_model_2","num_allocations":2,"num_threads":1}`, "", ""),
			support: supportBefore922,
		},
		{
			name:    "changed adaptive_allocations of an in-cluster endpoint from 9.5.0",
			service: "elasticsearch",
			prior:   testInferenceEndpointModel(`{"model_id":".elser_model_2","num_threads":1,"adaptive_allocations":{"enabled":true,"max_number_of_allocations":2}}`, "", ""),
			plan:    testInferenceEndpointModel(`{"model_id":".elser_model_2","num_threads":1,"adaptive_allocations":{"enabled":true,"max_number_of_allocations":4}}`, "", ""),
			support: supportFrom950,
		},
		{
			name:    "changed adaptive_allocations of an in-cluster endpoint from 9.2.2",
			service: "elasticsearch",
			prior:   testInferenceEndpointModel(`{"model_id":".elser_model_2","num_threads":1,"adaptive_allocations":{"enabled":true,"max_number_of_allocations":2}}`, "", ""),
			plan:    testInferenceEndpointModel(`{"model_id":".elser_model_2","num_threads":1,"adaptive_allocations":{"enabled":true,"max_number_of_allocations":4}}`, "", ""),
			support: supportFrom922,
		},
		{
			name:    "changed adaptive_allocations of an in-cluster endpoint before 9.2.2",
			service: "elasticsearch",
			prior:   testInferenceEndpointModel(`{"model_id":".elser_model_2","num_threads":1,"adaptive_allocations":{"enabled":true,"max_number_of_allocations":2}}`, "", ""),
			plan:    testInferenceEndpointModel(`{"model_id":".elser_model_2","num_threads":1,"adaptive_allocations":{"enabled":true,"max_number_of_allocations":4}}`, "", ""),
			support: supportBefore922,
			want:    serviceSettings,
		},
		{
			name:    "a key removed inside adaptive_allocations is kept by an update",
			service: "elasticsearch",
			prior:   testInferenceEndpointModel(`{"model_id":".elser_model_2","num_threads":1,"adaptive_allocations":{"enabled":true,"min_number_of_allocations":1,"max_number_of_allocations":2}}`, "", ""),
			plan:    testInferenceEndpointModel(`{"model_id":".elser_model_2","num_threads":1,"adaptive_allocations":{"enabled":true,"max_number_of_allocations":2}}`, "", ""),
			support: supportFrom950,
			want:    serviceSettings,
		},
		{
			name:    "a key set to null inside rate_limit",
			prior:   testInferenceEndpointModel(openAI, "", ""),
			plan:    testInferenceEndpointModel(`{"api_key":"key-1","model_id":"gpt-4o","rate_limit":{"requests_per_minute":null}}`, "", ""),
			support: supportFrom950,
			want:    serviceSettings,
		},
		{
			name:    "changed num_threads of an in-cluster endpoint",
			service: "elasticsearch",
			prior:   testInferenceEndpointModel(inCluster, "", ""),
			plan:    testInferenceEndpointModel(`{"model_id":".elser_model_2","num_allocations":1,"num_threads":2}`, "", ""),
			support: supportFrom950,
			want:    serviceSettings,
		},
		{
			name:    "num_allocations of a service that does not run in the cluster",
			prior:   testInferenceEndpointModel(`{"api_key":"key-1","model_id":"gpt-4o","num_allocations":1}`, "", ""),
			plan:    testInferenceEndpointModel(`{"api_key":"key-1","model_id":"gpt-4o","num_allocations":2}`, "", ""),
			support: supportFrom950,
			want:    serviceSettings,
		},
		{
			name:    "a changed task setting is updated in place",
			prior:   testInferenceEndpointModel(openAI, `{"user":"a"}`, ""),
			plan:    testInferenceEndpointModel(openAI, `{"user":"b"}`, ""),
			support: supportBefore922,
		},
		{
			name:    "an added task setting is updated in place",
			prior:   testInferenceEndpointModel(openAI, "", ""),
			plan:    testInferenceEndpointModel(openAI, `{"user":"a"}`, ""),
			support: supportFrom950,
		},
		{
			name:    "a removed task setting",
			prior:   testInferenceEndpointModel(openAI, `{"user":"a","headers":{"x":"y"}}`, ""),
			plan:    testInferenceEndpointModel(openAI, `{"user":"a"}`, ""),
			support: supportFrom950,
			want:    taskSettings,
		},
		{
			name:    "removed task_settings",
			prior:   testInferenceEndpointModel(openAI, `{"user":"a"}`, ""),
			plan:    testInferenceEndpointModel(openAI, "", ""),
			support: supportFrom950,
			want:    taskSettings,
		},
		{
			name:    "removed task_settings that held no setting",
			prior:   testInferenceEndpointModel(openAI, `{}`, ""),
			plan:    testInferenceEndpointModel(openAI, "", ""),
			support: supportFrom950,
		},
		{
			name:    "a task setting set to null",
			prior:   testInferenceEndpointModel(openAI, `{"user":"a"}`, ""),
			plan:    testInferenceEndpointModel(openAI, `{"user":null}`, ""),
			support: supportFrom950,
			want:    taskSettings,
		},
		{
			name:    "a key removed inside a task setting is replaced with the setting",
			prior:   testInferenceEndpointModel(openAI, `{"headers":{"x-a":"1","x-b":"2"}}`, ""),
			plan:    testInferenceEndpointModel(openAI, `{"headers":{"x-a":"1"}}`, ""),
			support: supportFrom950,
		},
		{
			name:    "task_settings that are JSON null",
			prior:   testInferenceEndpointModel(openAI, `{"user":"a"}`, ""),
			plan:    testInferenceEndpointModel(openAI, `null`, ""),
			support: supportFrom950,
			want:    taskSettings,
		},
		{
			name:    "task_settings that are not known yet could remove a stored setting",
			prior:   testInferenceEndpointModel(openAI, `{"user":"a"}`, ""),
			plan:    withUnknownTaskSettings(testInferenceEndpointModel(openAI, "", "")),
			support: supportFrom950,
			want:    taskSettings,
		},
		{
			name:    "task_settings that are not known yet with nothing stored to remove",
			prior:   testInferenceEndpointModel(openAI, "", ""),
			plan:    withUnknownTaskSettings(testInferenceEndpointModel(openAI, "", "")),
			support: supportFrom950,
		},
		{
			name:    "removed chunking_settings",
			prior:   testInferenceEndpointModel(openAI, "", wordChunks),
			plan:    testInferenceEndpointModel(openAI, "", ""),
			support: supportFrom950,
			want:    chunkingSettings,
		},
		{
			name:    "removed chunking_settings that held only defaults",
			prior:   testInferenceEndpointModel(openAI, "", `{}`),
			plan:    testInferenceEndpointModel(openAI, "", ""),
			support: supportFrom950,
			want:    chunkingSettings,
		},
		{
			name:    "changed chunking_settings are replaced in place from 9.5.0",
			prior:   testInferenceEndpointModel(openAI, "", wordChunks),
			plan:    testInferenceEndpointModel(openAI, "", `{"strategy":"word","max_chunk_size":200,"overlap":20}`),
			support: supportFrom950,
		},
		{
			name:    "a setting removed from chunking_settings is removed in place from 9.5.0",
			prior:   testInferenceEndpointModel(openAI, "", wordChunks),
			plan:    testInferenceEndpointModel(openAI, "", `{"strategy":"word","max_chunk_size":100}`),
			support: supportFrom950,
		},
		{
			name:    "changed chunking_settings before 9.5.0",
			prior:   testInferenceEndpointModel(openAI, "", wordChunks),
			plan:    testInferenceEndpointModel(openAI, "", `{"strategy":"word","max_chunk_size":200,"overlap":20}`),
			support: supportFrom922,
			want:    chunkingSettings,
		},
		{
			name:    "added chunking_settings before 9.5.0",
			prior:   testInferenceEndpointModel(openAI, "", ""),
			plan:    testInferenceEndpointModel(openAI, "", wordChunks),
			support: supportFrom922,
			want:    chunkingSettings,
		},
		{
			name:    "chunking_settings that differ only by defaults before 9.5.0",
			prior:   testInferenceEndpointModel(openAI, "", `{"strategy":"word","max_chunk_size":250,"overlap":100}`),
			plan:    testInferenceEndpointModel(openAI, "", `{"strategy":"word"}`),
			support: supportFrom922,
		},
		{
			name:    "added chunking_settings from 9.5.0",
			prior:   testInferenceEndpointModel(openAI, "", ""),
			plan:    testInferenceEndpointModel(openAI, "", wordChunks),
			support: supportFrom950,
		},
		{
			name:    "chunking_settings that are JSON null from 9.5.0",
			prior:   testInferenceEndpointModel(openAI, "", wordChunks),
			plan:    testInferenceEndpointModel(openAI, "", `null`),
			support: supportFrom950,
			want:    chunkingSettings,
		},
		{
			name:    "chunking_settings that are JSON null before 9.5.0",
			prior:   testInferenceEndpointModel(openAI, "", wordChunks),
			plan:    testInferenceEndpointModel(openAI, "", `null`),
			support: supportFrom922,
			want:    chunkingSettings,
		},
		{
			name:    "chunking_settings that are JSON null and not stored, before 9.5.0",
			prior:   testInferenceEndpointModel(openAI, "", ""),
			plan:    testInferenceEndpointModel(openAI, "", `null`),
			support: supportFrom922,
		},
		{
			name:    "chunking_settings that are not known yet could be removed",
			prior:   testInferenceEndpointModel(openAI, "", wordChunks),
			plan:    withUnknownChunkingSettings(testInferenceEndpointModel(openAI, "", "")),
			support: supportFrom950,
			want:    chunkingSettings,
		},
		{
			name:    "chunking_settings that are not known yet and not stored, from 9.5.0",
			prior:   testInferenceEndpointModel(openAI, "", ""),
			plan:    withUnknownChunkingSettings(testInferenceEndpointModel(openAI, "", "")),
			support: supportFrom950,
		},
		{
			name:    "chunking_settings that are not known yet and not stored, before 9.5.0",
			prior:   testInferenceEndpointModel(openAI, "", ""),
			plan:    withUnknownChunkingSettings(testInferenceEndpointModel(openAI, "", "")),
			support: supportFrom922,
			want:    chunkingSettings,
		},
		{
			name:    "every attribute that cannot be updated is reported",
			prior:   testInferenceEndpointModel(openAI, `{"user":"a"}`, wordChunks),
			plan:    testInferenceEndpointModel(`{"api_key":"key-1","model_id":"gpt-4o-mini"}`, "", ""),
			support: supportFrom950,
			want:    path.Paths{path.Root("service_settings"), path.Root("task_settings"), path.Root("chunking_settings")},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if tt.service != "" {
				tt.prior.Service = types.StringValue(tt.service)
				tt.plan.Service = types.StringValue(tt.service)
			}

			got, diags := settingsRequiringReplace(context.Background(), tt.prior, tt.plan, tt.imported, tt.support)

			require.False(t, diags.HasError(), "unexpected diagnostics: %s", diags)
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestValidatePlannedSettings verifies that a settings value that is not a JSON
// object is reported during planning, before a replacement could delete the
// endpoint.
func TestValidatePlannedSettings(t *testing.T) {
	t.Parallel()

	const openAI = `{"api_key":"key-1","model_id":"gpt-4o"}`

	tests := []struct {
		name string
		plan Data
		want path.Paths
	}{
		{name: "JSON objects", plan: testInferenceEndpointModel(openAI, `{"user":"a"}`, `{"strategy":"word"}`)},
		{name: "null task_settings and chunking_settings", plan: testInferenceEndpointModel(openAI, "", "")},
		{name: "JSON null task_settings and chunking_settings", plan: testInferenceEndpointModel(openAI, `null`, `null`)},
		{name: "service_settings not known yet", plan: withUnknownServiceSettings(testInferenceEndpointModel("", "", ""))},
		{name: "JSON null service_settings", plan: testInferenceEndpointModel(`null`, "", ""), want: path.Paths{path.Root("service_settings")}},
		{name: "service_settings array", plan: testInferenceEndpointModel(`[]`, "", ""), want: path.Paths{path.Root("service_settings")}},
		{name: "task_settings array", plan: testInferenceEndpointModel(openAI, `[]`, ""), want: path.Paths{path.Root("task_settings")}},
		{name: "chunking_settings string", plan: testInferenceEndpointModel(openAI, "", `"word"`), want: path.Paths{path.Root("chunking_settings")}},
		{
			name: "every invalid attribute is reported",
			plan: testInferenceEndpointModel(`1`, `true`, `[]`),
			want: path.Paths{path.Root("service_settings"), path.Root("task_settings"), path.Root("chunking_settings")},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			diags := validatePlannedSettings(tt.plan)

			var got path.Paths
			for _, d := range diags.Errors() {
				withPath, ok := d.(diag.DiagnosticWithPath)
				require.True(t, ok, "diagnostic without an attribute path: %s", d)
				got = append(got, withPath.Path())
			}
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestImportRecord verifies when state holds the settings an import took, and
// when planning drops the record of the import.
func TestImportRecord(t *testing.T) {
	t.Parallel()

	const (
		reported = `{"model_id":"gpt-4o","url":"http://localhost/v1","rate_limit":{"requests_per_minute":500}}`
		written  = `{"model_id":"gpt-4o","url":"http://localhost/v1","rate_limit":{"requests_per_minute":600}}`
	)
	record := settingsFingerprint(jsontypes.NewNormalizedValue(reported))

	tests := []struct {
		name         string
		record       []byte
		state        Data
		plan         Data
		wantImported bool
		wantRecord   bool
	}{
		{
			name:  "no record",
			state: testInferenceEndpointModel(reported, "", ""),
			plan:  testInferenceEndpointModel(`{"api_key":"key-1","model_id":"gpt-4o"}`, "", ""),
		},
		{
			name:         "configured settings with a credential",
			record:       record,
			state:        testInferenceEndpointModel(reported, "", ""),
			plan:         testInferenceEndpointModel(`{"api_key":"key-1","model_id":"gpt-4o"}`, "", ""),
			wantImported: true,
			wantRecord:   true,
		},
		{
			name:         "configured settings in another key order",
			record:       record,
			state:        testInferenceEndpointModel(reported, "", ""),
			plan:         testInferenceEndpointModel(`{"model_id":"gpt-4o","rate_limit":{"requests_per_minute":500},"url":"http://localhost/v1"}`, "", ""),
			wantImported: true,
			wantRecord:   true,
		},
		{
			name:         "settings not known yet",
			record:       record,
			state:        testInferenceEndpointModel(reported, "", ""),
			plan:         withUnknownServiceSettings(testInferenceEndpointModel("", "", "")),
			wantImported: true,
			wantRecord:   true,
		},
		{
			name:         "configured settings equal to the ones in state",
			record:       record,
			state:        testInferenceEndpointModel(reported, "", ""),
			plan:         testInferenceEndpointModel(reported, "", ""),
			wantImported: true,
		},
		{
			name:   "an update wrote other settings, and the configuration goes back to the reported ones",
			record: record,
			state:  testInferenceEndpointModel(written, "", ""),
			plan:   testInferenceEndpointModel(reported, "", ""),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			private := testPrivateState{}
			if tt.record != nil {
				private[importedSettingsPrivateStateKey] = tt.record
			}

			imported, diags := importRecord(context.Background(), tt.state, tt.plan, private)

			require.False(t, diags.HasError(), "unexpected diagnostics: %s", diags)
			assert.Equal(t, tt.wantImported, imported, "imported")
			_, kept := private[importedSettingsPrivateStateKey]
			assert.Equal(t, tt.wantRecord, kept, "record kept")
		})
	}
}

// TestFromAPIModel_TaskSettingsJSONNull verifies that task_settings that are
// JSON null stay so when Elasticsearch reports default task settings, as after
// a replacement planned for jsonencode(null).
func TestFromAPIModel_TaskSettingsJSONNull(t *testing.T) {
	t.Parallel()

	data := testInferenceEndpointModel(`{"api_key":"key-1","model_id":"gpt-4o"}`, `null`, "")
	endpoint := &estypes.InferenceEndpointInfo{
		InferenceId:     testInferenceID,
		Service:         "openai",
		ServiceSettings: json.RawMessage(`{"model_id":"gpt-4o"}`),
		TaskSettings:    json.RawMessage(`{"user":"default"}`),
	}

	diags := data.fromAPIModel(context.Background(), endpoint)

	require.False(t, diags.HasError(), "unexpected diagnostics: %s", diags)
	assert.Equal(t, jsontypes.NewNormalizedValue(`null`), data.TaskSettings)
}

// TestPlanningConnection verifies that the version is read through the
// connection in state while the planned connection is not fully known.
func TestPlanningConnection(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	stored := types.ListValueMust(types.StringType, []attr.Value{types.StringValue("stored")})
	known := types.ListValueMust(types.StringType, []attr.Value{types.StringValue("planned")})
	partlyUnknown := types.ListValueMust(types.StringType, []attr.Value{types.StringUnknown()})
	none := types.ListNull(types.StringType)

	assert.Equal(t, known, planningConnection(ctx, known, stored), "a known planned connection")
	assert.Equal(t, none, planningConnection(ctx, none, stored), "no planned connection")
	assert.Equal(t, stored, planningConnection(ctx, partlyUnknown, stored), "a planned connection with an unknown value")
	assert.Equal(t, stored, planningConnection(ctx, types.ListUnknown(types.StringType), stored), "an unknown planned connection")
}

// TestUpdatesInPlace pins the service settings that are updated in place, per
// service and Elasticsearch version.
func TestUpdatesInPlace(t *testing.T) {
	t.Parallel()

	everyVersion := []updateSupport{supportBefore922, supportFrom922, supportFrom950}

	for _, support := range everyVersion {
		for _, key := range []string{"access_key", "api_key", "client_secret", "entra_id", "secret_key", "secret_parameters", "service_account_json"} {
			assert.True(t, support.updatesInPlace("openai", key), "%s with %+v", key, support)
		}
		for _, key := range []string{"model_id", "url", "dimensions", "similarity", "num_threads", "organization_id", "max_input_tokens"} {
			assert.False(t, support.updatesInPlace("openai", key), "%s with %+v", key, support)
			assert.False(t, support.updatesInPlace("elasticsearch", key), "%s with %+v", key, support)
		}
		for _, service := range []string{"deepseek", "elastic", "amazon_sagemaker", "elasticsearch", "a-service-added-later"} {
			assert.False(t, support.updatesInPlace(service, "rate_limit"), "%s with %+v", service, support)
		}
		for _, service := range []string{"elasticsearch", "elser"} {
			assert.True(t, support.updatesInPlace(service, "num_allocations"), "%s with %+v", service, support)
		}
		assert.False(t, support.updatesInPlace("openai", "num_allocations"), "%+v", support)
		assert.False(t, support.updatesInPlace("openai", "adaptive_allocations"), "%+v", support)
	}

	for _, service := range []string{
		"ai21", "alibabacloud-ai-search", "amazonbedrock", "anthropic", "azureaistudio", "azureopenai", "cohere", "contextualai",
		"custom", "fireworksai", "googleaistudio", "googlevertexai", "groq", "hugging_face", "jinaai", "llama", "mistral", "nvidia",
		"openai", "openshift_ai", "voyageai", "watsonxai",
	} {
		assert.True(t, supportFrom950.updatesInPlace(service, "rate_limit"), service)
		assert.False(t, supportFrom922.updatesInPlace(service, "rate_limit"), service)
		assert.False(t, supportBefore922.updatesInPlace(service, "rate_limit"), service)
	}

	for _, service := range []string{"elasticsearch", "elser"} {
		assert.True(t, supportFrom950.updatesInPlace(service, "adaptive_allocations"), service)
		assert.True(t, supportFrom922.updatesInPlace(service, "adaptive_allocations"), service)
		assert.False(t, supportBefore922.updatesInPlace(service, "adaptive_allocations"), service)
	}
}

// TestChangedServiceSettingsOnly pins which update requests carry the changed
// service settings alone.
func TestChangedServiceSettingsOnly(t *testing.T) {
	t.Parallel()

	assert.True(t, supportFrom950.changedServiceSettingsOnly("openai"))
	assert.False(t, supportFrom922.changedServiceSettingsOnly("openai"))
	assert.False(t, supportBefore922.changedServiceSettingsOnly("openai"))

	for _, service := range []string{"elasticsearch", "elser"} {
		assert.True(t, supportFrom950.changedServiceSettingsOnly(service), service)
		assert.True(t, supportFrom922.changedServiceSettingsOnly(service), service)
		assert.False(t, supportBefore922.changedServiceSettingsOnly(service), service)
	}
}

// TestPostReadInferenceEndpoint verifies that a read which takes
// service_settings from Elasticsearch records their fingerprint, and that the
// fingerprint stops matching once state holds other settings.
func TestPostReadInferenceEndpoint(t *testing.T) {
	t.Parallel()

	const reported = `{"model_id":"gpt-4o","rate_limit":{"requests_per_minute":500}}`

	t.Run("state had no service_settings", func(t *testing.T) {
		t.Parallel()

		private := testPrivateState{}
		state := testInferenceEndpointModel(reported, "", "")

		got, diags := postReadInferenceEndpoint(context.Background(), entitycore.ElasticsearchPostReadRequest[Data]{
			Prior:   testInferenceEndpointModel("", "", ""),
			State:   state,
			Private: private,
		})

		require.False(t, diags.HasError(), "unexpected diagnostics: %s", diags)
		assert.Equal(t, state.ServiceSettings, got.ServiceSettings)
		assert.Equal(t, settingsFingerprint(state.ServiceSettings), private[importedSettingsPrivateStateKey])
		assert.NotEqual(t, settingsFingerprint(jsontypes.NewNormalizedValue(`{"api_key":"key-1","model_id":"gpt-4o"}`)), private[importedSettingsPrivateStateKey])
	})

	t.Run("state had service_settings", func(t *testing.T) {
		t.Parallel()

		private := testPrivateState{}

		_, diags := postReadInferenceEndpoint(context.Background(), entitycore.ElasticsearchPostReadRequest[Data]{
			Prior:   testInferenceEndpointModel(`{"api_key":"key-1","model_id":"gpt-4o"}`, "", ""),
			State:   testInferenceEndpointModel(`{"api_key":"key-1","model_id":"gpt-4o"}`, "", ""),
			Private: private,
		})

		require.False(t, diags.HasError(), "unexpected diagnostics: %s", diags)
		assert.Empty(t, private)
	})
}

// TestReadUpdateSupport verifies what is read from the Elasticsearch version.
func TestReadUpdateSupport(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		serverVersion string
		buildFlavor   string
		want          updateSupport
	}{
		"8.18.0":     {serverVersion: "8.18.0", buildFlavor: flavorDefault, want: supportBefore922},
		"9.2.1":      {serverVersion: "9.2.1", buildFlavor: flavorDefault, want: supportBefore922},
		"9.2.2":      {serverVersion: "9.2.2", buildFlavor: flavorDefault, want: supportFrom922},
		"9.4.9":      {serverVersion: versionBeforeCheck, buildFlavor: flavorDefault, want: supportFrom922},
		"9.5.0":      {serverVersion: versionPartial, buildFlavor: flavorDefault, want: supportFrom950},
		"serverless": {serverVersion: "8.11.0", buildFlavor: flavorServerless, want: supportFrom950},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			server := newInferenceUpdateTestServer(t, inferenceUpdateTestServerOptions{serverVersion: tt.serverVersion, buildFlavor: tt.buildFlavor})

			got, diags := readUpdateSupport(context.Background(), server.client)

			require.False(t, diags.HasError(), "unexpected diagnostics: %s", diags)
			assert.Equal(t, tt.want, got)
		})
	}

	t.Run("the version cannot be read", func(t *testing.T) {
		t.Parallel()

		server := newInferenceUpdateTestServer(t, inferenceUpdateTestServerOptions{rootStatus: 403})

		_, diags := readUpdateSupport(context.Background(), server.client)

		assert.True(t, diags.HasError())
	})
}

func withUnknownTaskSettings(model Data) Data {
	model.TaskSettings = jsontypes.NewNormalizedUnknown()
	return model
}

func withUnknownChunkingSettings(model Data) Data {
	model.ChunkingSettings = customtypes.NewJSONWithDefaultsUnknown(populateChunkingSettingsDefaults)
	return model
}
