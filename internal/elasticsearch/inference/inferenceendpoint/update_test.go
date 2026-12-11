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
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	elasticsearch "github.com/elastic/go-elasticsearch/v8"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients"
	"github.com/elastic/terraform-provider-elasticstack/internal/entitycore"
	"github.com/elastic/terraform-provider-elasticstack/internal/utils/customtypes"
	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testInferenceID    = "test-endpoint"
	flavorDefault      = "default"
	flavorServerless   = "serverless"
	versionPartial     = "9.5.0"
	versionBeforeCheck = "9.4.9"
)

func TestUpdateInferenceEndpoint_RequestBody(t *testing.T) {
	t.Parallel()

	const (
		settingsKey1 = `{"api_key":"key-1","model_id":"gpt-4o","url":"https://example.com/v1/chat/completions"}`
		settingsKey2 = `{"api_key":"key-2","model_id":"gpt-4o","url":"https://example.com/v1/chat/completions"}`
	)

	tests := []struct {
		name          string
		serverVersion string
		buildFlavor   string
		prior         Data
		plan          Data
		// wantBody is the expected Update API request body. Empty means no
		// request is expected.
		wantBody string
	}{
		{
			name:          "rotated secret is the only service setting sent",
			serverVersion: versionPartial,
			buildFlavor:   flavorDefault,
			prior:         testInferenceEndpointModel(settingsKey1, "", ""),
			plan:          testInferenceEndpointModel(settingsKey2, "", ""),
			wantBody:      `{"service_settings":{"api_key":"key-2"}}`,
		},
		{
			name:          "service_settings is omitted when only task_settings changes",
			serverVersion: versionPartial,
			buildFlavor:   flavorDefault,
			prior:         testInferenceEndpointModel(settingsKey1, `{"user":"a"}`, ""),
			plan:          testInferenceEndpointModel(settingsKey1, `{"user":"b"}`, ""),
			wantBody:      `{"task_settings":{"user":"b"}}`,
		},
		{
			name:          "key order and whitespace are not a change",
			serverVersion: versionPartial,
			buildFlavor:   flavorDefault,
			prior:         testInferenceEndpointModel(`{"model_id":"gpt-4o","api_key":"key-1"}`, `{"user":"a"}`, ""),
			plan:          testInferenceEndpointModel(`{ "api_key": "key-1", "model_id": "gpt-4o" }`, `{"user":"b"}`, ""),
			wantBody:      `{"task_settings":{"user":"b"}}`,
		},
		{
			name:          "a changed nested value sends its whole top-level key",
			serverVersion: versionPartial,
			buildFlavor:   flavorDefault,
			prior:         testInferenceEndpointModel(`{"api_key":"key-1","model_id":"gpt-4o","rate_limit":{"requests_per_minute":500}}`, "", ""),
			plan:          testInferenceEndpointModel(`{"api_key":"key-1","model_id":"gpt-4o","rate_limit":{"requests_per_minute":100}}`, "", ""),
			wantBody:      `{"service_settings":{"rate_limit":{"requests_per_minute":100}}}`,
		},
		{
			name:          "an added key is sent and a removed key is not",
			serverVersion: versionPartial,
			buildFlavor:   flavorDefault,
			prior:         testInferenceEndpointModel(`{"api_key":"key-1","model_id":"gpt-4o","organization_id":"org-1"}`, "", ""),
			plan:          testInferenceEndpointModel(`{"api_key":"key-1","model_id":"gpt-4o","max_input_tokens":512}`, "", ""),
			wantBody:      `{"service_settings":{"max_input_tokens":512}}`,
		},
		{
			name:          "no request is sent when a key is only removed",
			serverVersion: versionPartial,
			buildFlavor:   flavorDefault,
			prior:         testInferenceEndpointModel(`{"api_key":"key-1","model_id":"gpt-4o","organization_id":"org-1"}`, "", ""),
			plan:          testInferenceEndpointModel(`{"api_key":"key-1","model_id":"gpt-4o"}`, "", ""),
			wantBody:      "",
		},
		{
			name:          "chunking_settings is still sent when service_settings is unchanged",
			serverVersion: versionPartial,
			buildFlavor:   flavorDefault,
			prior:         testInferenceEndpointModel(settingsKey1, "", `{"strategy":"word","max_chunk_size":100,"overlap":10}`),
			plan:          testInferenceEndpointModel(settingsKey1, "", `{"strategy":"word","max_chunk_size":200,"overlap":10}`),
			wantBody:      `{"chunking_settings":{"strategy":"word","max_chunk_size":200,"overlap":10}}`,
		},
		{
			name:          "no request is sent when there is nothing to update",
			serverVersion: versionPartial,
			buildFlavor:   flavorDefault,
			prior:         testInferenceEndpointModel(settingsKey1, "", ""),
			plan:          testInferenceEndpointModel(settingsKey1, "", ""),
			wantBody:      "",
		},
		{
			name:          "no request is sent when task_settings is removed",
			serverVersion: versionPartial,
			buildFlavor:   flavorDefault,
			prior:         testInferenceEndpointModel(settingsKey1, `{"user":"a"}`, ""),
			plan:          testInferenceEndpointModel(settingsKey1, "", ""),
			wantBody:      "",
		},
		{
			name:          "before 9.5.0 all planned service settings are sent when the prior value is null",
			serverVersion: versionBeforeCheck,
			buildFlavor:   flavorDefault,
			prior:         testInferenceEndpointModel("", "", ""),
			plan:          testInferenceEndpointModel(settingsKey2, "", ""),
			wantBody:      `{"service_settings":` + settingsKey2 + `}`,
		},
		{
			name:          "a key that is null in the plan and absent from prior is not sent",
			serverVersion: versionPartial,
			buildFlavor:   flavorDefault,
			prior:         testInferenceEndpointModel(settingsKey1, "", ""),
			plan:          testInferenceEndpointModel(`{"api_key":"key-2","model_id":"gpt-4o","url":"https://example.com/v1/chat/completions","organization_id":null}`, "", ""),
			wantBody:      `{"service_settings":{"api_key":"key-2"}}`,
		},
		{
			name:          "a key that is null in the plan and absent from prior is not a change on its own",
			serverVersion: versionPartial,
			buildFlavor:   flavorDefault,
			prior:         testInferenceEndpointModel(settingsKey1, "", ""),
			plan:          testInferenceEndpointModel(`{"api_key":"key-1","model_id":"gpt-4o","url":"https://example.com/v1/chat/completions","organization_id":null}`, "", ""),
			wantBody:      "",
		},
		{
			name:          "a key that is set in prior and null in the plan is sent as null",
			serverVersion: versionPartial,
			buildFlavor:   flavorDefault,
			prior:         testInferenceEndpointModel(`{"api_key":"key-1","model_id":"gpt-4o","rate_limit":{"requests_per_minute":100}}`, "", ""),
			plan:          testInferenceEndpointModel(`{"api_key":"key-1","model_id":"gpt-4o","rate_limit":null}`, "", ""),
			wantBody:      `{"service_settings":{"rate_limit":null}}`,
		},
		{
			name:          "AWS credentials are sent as a pair when the secret key changes",
			serverVersion: versionPartial,
			buildFlavor:   flavorDefault,
			prior:         testInferenceEndpointModel(`{"access_key":"access-1","secret_key":"secret-1","region":"us-east-1","provider":"amazontitan","model":"m"}`, "", ""),
			plan:          testInferenceEndpointModel(`{"access_key":"access-1","secret_key":"secret-2","region":"us-east-1","provider":"amazontitan","model":"m"}`, "", ""),
			wantBody:      `{"service_settings":{"access_key":"access-1","secret_key":"secret-2"}}`,
		},
		{
			name:          "AWS credentials are sent as a pair when the access key changes",
			serverVersion: versionPartial,
			buildFlavor:   flavorDefault,
			prior:         testInferenceEndpointModel(`{"access_key":"access-1","secret_key":"secret-1","region":"us-east-1","provider":"amazontitan","model":"m"}`, "", ""),
			plan:          testInferenceEndpointModel(`{"access_key":"access-2","secret_key":"secret-1","region":"us-east-1","provider":"amazontitan","model":"m"}`, "", ""),
			wantBody:      `{"service_settings":{"access_key":"access-2","secret_key":"secret-1"}}`,
		},
		{
			name:          "an AWS credential that is not in the plan is not added to the pair",
			serverVersion: versionPartial,
			buildFlavor:   flavorDefault,
			prior:         testInferenceEndpointModel(`{"access_key":"access-1","secret_key":"secret-1","region":"us-east-1","provider":"amazontitan","model":"m"}`, "", ""),
			plan:          testInferenceEndpointModel(`{"secret_key":"secret-2","region":"us-east-1","provider":"amazontitan","model":"m"}`, "", ""),
			wantBody:      `{"service_settings":{"secret_key":"secret-2"}}`,
		},
		{
			name:          "serverless sends only the changed service settings",
			serverVersion: "8.11.0",
			buildFlavor:   flavorServerless,
			prior:         testInferenceEndpointModel(settingsKey1, "", ""),
			plan:          testInferenceEndpointModel(settingsKey2, "", ""),
			wantBody:      `{"service_settings":{"api_key":"key-2"}}`,
		},
		{
			name:          "before 9.5.0 all service settings are sent",
			serverVersion: versionBeforeCheck,
			buildFlavor:   flavorDefault,
			prior:         testInferenceEndpointModel(settingsKey1, "", ""),
			plan:          testInferenceEndpointModel(settingsKey2, "", ""),
			wantBody:      `{"service_settings":` + settingsKey2 + `}`,
		},
		{
			name:          "before 9.5.0 an update without changed settings still sends all service settings",
			serverVersion: versionBeforeCheck,
			buildFlavor:   flavorDefault,
			prior:         testInferenceEndpointModel(settingsKey1, "", ""),
			plan:          testInferenceEndpointModel(settingsKey1, "", ""),
			wantBody:      `{"service_settings":` + settingsKey1 + `}`,
		},
		{
			name:          "before 9.5.0 unchanged service settings are sent with task_settings",
			serverVersion: versionBeforeCheck,
			buildFlavor:   flavorDefault,
			prior:         testInferenceEndpointModel(settingsKey1, `{"user":"a"}`, ""),
			plan:          testInferenceEndpointModel(settingsKey1, `{"user":"b"}`, ""),
			wantBody:      `{"service_settings":` + settingsKey1 + `,"task_settings":{"user":"b"}}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := newInferenceUpdateTestServer(t, inferenceUpdateTestServerOptions{
				serverVersion: tt.serverVersion,
				buildFlavor:   tt.buildFlavor,
			})

			result, diags := updateInferenceEndpoint(context.Background(), server.client, entitycore.WriteRequest[Data]{
				Plan:    tt.plan,
				Prior:   &tt.prior,
				WriteID: testInferenceID,
			})

			require.False(t, diags.HasError(), "unexpected diagnostics: %s", diags)
			// State records the complete planned settings, never the reduced
			// request.
			assert.Equal(t, tt.plan.ServiceSettings, result.Model.ServiceSettings)
			assert.Empty(t, server.unexpectedRequests())

			bodies := server.updateBodies()
			if tt.wantBody == "" {
				assert.Empty(t, bodies, "no Update API request expected")
				return
			}
			require.Len(t, bodies, 1)
			assert.JSONEq(t, tt.wantBody, bodies[0])
		})
	}
}

// TestUpdateInferenceEndpoint_VersionLookupFails verifies that an update fails
// without calling the Update API when the Elasticsearch version cannot be read,
// for example because the credential lacks the monitor cluster privilege. The
// request shape depends on the version, and create needs it as well.
func TestUpdateInferenceEndpoint_VersionLookupFails(t *testing.T) {
	t.Parallel()

	server := newInferenceUpdateTestServer(t, inferenceUpdateTestServerOptions{rootStatus: http.StatusForbidden})
	prior := testInferenceEndpointModel(`{"api_key":"key-1","model_id":"gpt-4o"}`, "", "")

	_, diags := updateInferenceEndpoint(context.Background(), server.client, entitycore.WriteRequest[Data]{
		Plan:    testInferenceEndpointModel(`{"api_key":"key-2","model_id":"gpt-4o"}`, "", ""),
		Prior:   &prior,
		WriteID: testInferenceID,
	})

	require.True(t, diags.HasError(), "a failed version lookup must fail the update")
	assert.Empty(t, server.updateBodies(), "no Update API request expected")
}

// TestUpdateInferenceEndpoint_RejectedUpdate verifies that an error from the
// Update API is returned.
func TestUpdateInferenceEndpoint_RejectedUpdate(t *testing.T) {
	t.Parallel()

	server := newInferenceUpdateTestServer(t, inferenceUpdateTestServerOptions{
		serverVersion: versionPartial,
		buildFlavor:   flavorDefault,
		updateStatus:  http.StatusBadRequest,
	})
	prior := testInferenceEndpointModel(`{"api_key":"key-1","model_id":"gpt-4o"}`, "", "")

	_, diags := updateInferenceEndpoint(context.Background(), server.client, entitycore.WriteRequest[Data]{
		Plan:    testInferenceEndpointModel(`{"api_key":"key-1","model_id":"gpt-4o-mini"}`, "", ""),
		Prior:   &prior,
		WriteID: testInferenceID,
	})

	require.True(t, diags.HasError())
	assert.Empty(t, diags.Warnings())
	bodies := server.updateBodies()
	require.Len(t, bodies, 1)
	assert.JSONEq(t, `{"service_settings":{"model_id":"gpt-4o-mini"}}`, bodies[0])
}

// TestUpdateInferenceEndpoint_PriorServiceSettingsMissing verifies that on
// 9.5.0 and later, where only the changed service settings may be sent, an
// update without prior service_settings to compare with fails before the
// Update API is called instead of sending the complete object.
func TestUpdateInferenceEndpoint_PriorServiceSettingsMissing(t *testing.T) {
	t.Parallel()

	for name, prior := range map[string]Data{
		"null":    testInferenceEndpointModel("", "", ""),
		"unknown": withUnknownServiceSettings(testInferenceEndpointModel("", "", "")),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			server := newInferenceUpdateTestServer(t, inferenceUpdateTestServerOptions{
				serverVersion: versionPartial,
				buildFlavor:   flavorDefault,
			})

			_, diags := updateInferenceEndpoint(context.Background(), server.client, entitycore.WriteRequest[Data]{
				Plan:    testInferenceEndpointModel(`{"api_key":"key-2","model_id":"gpt-4o"}`, "", ""),
				Prior:   &prior,
				WriteID: testInferenceID,
			})

			require.True(t, diags.HasError())
			assert.Equal(t, "Unable to determine the changed service_settings", diags.Errors()[0].Summary())
			assert.Contains(t, diags.Errors()[0].Detail(), "Refresh the state")
			assert.Empty(t, server.updateBodies(), "no Update API request expected")
		})
	}
}

// TestUpdateInferenceEndpoint_RemovedSettingsWarning verifies the warning for
// settings removed from the configuration, which the Update API cannot remove
// from the endpoint.
func TestUpdateInferenceEndpoint_RemovedSettingsWarning(t *testing.T) {
	t.Parallel()

	const settings = `{"api_key":"key-1","model_id":"gpt-4o"}`

	tests := []struct {
		name          string
		serverVersion string
		prior         Data
		plan          Data
		updateStatus  int
		// wantWarning lists fragments of the expected warning detail. Empty
		// means no warning is expected.
		wantWarning []string
		// wantImportNote is whether the detail mentions imported defaults.
		wantImportNote bool
	}{
		{
			name:           "service_settings key removed",
			serverVersion:  versionPartial,
			prior:          testInferenceEndpointModel(`{"api_key":"key-1","model_id":"gpt-4o","organization_id":"org-1","rate_limit":{"requests_per_minute":100}}`, "", ""),
			plan:           testInferenceEndpointModel(settings, "", ""),
			wantWarning:    []string{"service_settings keys `organization_id`, `rate_limit`", `"test-endpoint"`, "Replace the resource"},
			wantImportNote: true,
		},
		{
			name:          "task_settings key removed while another one changes",
			serverVersion: versionPartial,
			prior:         testInferenceEndpointModel(settings, `{"user":"a","temperature":0.5}`, ""),
			plan:          testInferenceEndpointModel(settings, `{"user":"b"}`, ""),
			wantWarning:   []string{"task_settings keys `temperature`"},
		},
		{
			name:          "task_settings removed",
			serverVersion: versionPartial,
			prior:         testInferenceEndpointModel(settings, `{"user":"a"}`, ""),
			plan:          testInferenceEndpointModel(settings, "", ""),
			wantWarning:   []string{"task_settings keys `user`"},
		},
		{
			name:          "chunking_settings removed",
			serverVersion: versionPartial,
			prior:         testInferenceEndpointModel(settings, "", `{"strategy":"word","max_chunk_size":100,"overlap":10}`),
			plan:          testInferenceEndpointModel(settings, "", ""),
			wantWarning:   []string{"chunking_settings"},
		},
		{
			name:          "chunking_settings held as an empty object removed",
			serverVersion: versionPartial,
			prior:         testInferenceEndpointModel(settings, "", `{}`),
			plan:          testInferenceEndpointModel(settings, "", ""),
			wantWarning:   []string{"chunking_settings"},
		},
		{
			name:           "before 9.5.0 a removed key is reported as well",
			serverVersion:  versionBeforeCheck,
			prior:          testInferenceEndpointModel(`{"api_key":"key-1","model_id":"gpt-4o","organization_id":"org-1"}`, "", ""),
			plan:           testInferenceEndpointModel(settings, "", ""),
			wantWarning:    []string{"service_settings keys `organization_id`"},
			wantImportNote: true,
		},
		{
			name:          "a key whose prior value is null is not reported",
			serverVersion: versionPartial,
			prior:         testInferenceEndpointModel(`{"api_key":"key-1","model_id":"gpt-4o","organization_id":null}`, "", ""),
			plan:          testInferenceEndpointModel(settings, "", ""),
		},
		{
			name:          "a key removed from chunking_settings is not reported",
			serverVersion: versionPartial,
			prior:         testInferenceEndpointModel(settings, "", `{"strategy":"sentence","max_chunk_size":100,"sentence_overlap":1}`),
			plan:          testInferenceEndpointModel(settings, "", `{"strategy":"sentence","max_chunk_size":100}`),
		},
		{
			name:          "nothing removed",
			serverVersion: versionPartial,
			prior:         testInferenceEndpointModel(settings, `{"user":"a"}`, ""),
			plan:          testInferenceEndpointModel(`{"api_key":"key-2","model_id":"gpt-4o"}`, `{"user":"a"}`, ""),
		},
		{
			name:          "a rejected update carries no warning",
			serverVersion: versionPartial,
			prior:         testInferenceEndpointModel(settings, `{"user":"a","temperature":0.5}`, ""),
			plan:          testInferenceEndpointModel(settings, `{"user":"b"}`, ""),
			updateStatus:  http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := newInferenceUpdateTestServer(t, inferenceUpdateTestServerOptions{
				serverVersion: tt.serverVersion,
				buildFlavor:   flavorDefault,
				updateStatus:  tt.updateStatus,
			})

			_, diags := updateInferenceEndpoint(context.Background(), server.client, entitycore.WriteRequest[Data]{
				Plan:    tt.plan,
				Prior:   &tt.prior,
				WriteID: testInferenceID,
			})

			require.Equal(t, tt.updateStatus != 0, diags.HasError(), "unexpected diagnostics: %s", diags)
			if len(tt.wantWarning) == 0 {
				assert.Empty(t, diags.Warnings())
				return
			}
			require.Len(t, diags.Warnings(), 1, "%s", diags)
			assert.Equal(t, "Removed settings are kept by the inference endpoint", diags.Warnings()[0].Summary())
			detail := diags.Warnings()[0].Detail()
			for _, fragment := range tt.wantWarning {
				assert.Contains(t, detail, fragment)
			}
			if tt.wantImportNote {
				assert.Contains(t, detail, "If the endpoint was imported")
			} else {
				assert.NotContains(t, detail, "If the endpoint was imported")
			}
		})
	}
}

// TestUpdateInferenceEndpoint_InvalidSettingsSendNoUpdate verifies that
// service_settings which is valid JSON but not an object fails before the
// Update API is called. JSON null decodes into a Go map without an error, so it
// is rejected explicitly: it would otherwise compare as "no key changed" and
// the update would succeed without changing the endpoint.
func TestUpdateInferenceEndpoint_InvalidSettingsSendNoUpdate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		serverVersion string
		settings      string
	}{
		{name: "array", serverVersion: versionPartial, settings: `[]`},
		{name: "null", serverVersion: versionPartial, settings: `null`},
		{name: "null before 9.5.0", serverVersion: versionBeforeCheck, settings: `null`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := newInferenceUpdateTestServer(t, inferenceUpdateTestServerOptions{
				serverVersion: tt.serverVersion,
				buildFlavor:   flavorDefault,
			})
			prior := testInferenceEndpointModel(`{"api_key":"key-1","model_id":"gpt-4o"}`, "", "")

			_, diags := updateInferenceEndpoint(context.Background(), server.client, entitycore.WriteRequest[Data]{
				Plan:    testInferenceEndpointModel(tt.settings, "", ""),
				Prior:   &prior,
				WriteID: testInferenceID,
			})

			require.True(t, diags.HasError(), "service_settings = %s must be rejected", tt.settings)
			assert.Empty(t, server.updateBodies(), "no Update API request expected")
		})
	}
}

// TestToAPIModel_SettingsMustBeObjects covers the conversion shared by create
// and update.
func TestToAPIModel_SettingsMustBeObjects(t *testing.T) {
	t.Parallel()

	for _, settings := range []string{`null`, `[]`, `"text"`, `1`} {
		t.Run(settings, func(t *testing.T) {
			t.Parallel()

			model := testInferenceEndpointModel(settings, "", "")
			endpoint, diags := model.toAPIModel(context.Background())

			require.True(t, diags.HasError(), "service_settings = %s must be rejected", settings)
			assert.Nil(t, endpoint)
		})
	}

	t.Run("task_settings that is not an object is rejected", func(t *testing.T) {
		t.Parallel()

		model := testInferenceEndpointModel(`{}`, `[]`, "")
		_, diags := model.toAPIModel(context.Background())

		require.True(t, diags.HasError())
	})

	t.Run("chunking_settings that is not an object is rejected", func(t *testing.T) {
		t.Parallel()

		model := testInferenceEndpointModel(`{}`, "", `[]`)
		_, diags := model.toAPIModel(context.Background())

		require.True(t, diags.HasError())
	})

	t.Run("JSON null in task_settings and chunking_settings is not rejected", func(t *testing.T) {
		t.Parallel()

		model := testInferenceEndpointModel(`{}`, `null`, `null`)
		_, diags := model.toAPIModel(context.Background())

		require.False(t, diags.HasError(), "unexpected diagnostics: %s", diags)
	})

	t.Run("an empty object is accepted", func(t *testing.T) {
		t.Parallel()

		model := testInferenceEndpointModel(`{}`, "", "")
		endpoint, diags := model.toAPIModel(context.Background())

		require.False(t, diags.HasError(), "unexpected diagnostics: %s", diags)
		assert.JSONEq(t, `{}`, string(endpoint.ServiceSettings))
	})
}

func withUnknownServiceSettings(model Data) Data {
	model.ServiceSettings = jsontypes.NewNormalizedUnknown()
	return model
}

func testInferenceEndpointModel(serviceSettings, taskSettings, chunkingSettings string) Data {
	model := Data{
		ID:               types.StringValue("cluster-uuid/" + testInferenceID),
		InferenceID:      types.StringValue(testInferenceID),
		TaskType:         types.StringValue("completion"),
		Service:          types.StringValue("openai"),
		ServiceSettings:  jsontypes.NewNormalizedNull(),
		TaskSettings:     jsontypes.NewNormalizedNull(),
		ChunkingSettings: customtypes.NewJSONWithDefaultsValue(chunkingSettings, populateChunkingSettingsDefaults),
	}
	if serviceSettings != "" {
		model.ServiceSettings = jsontypes.NewNormalizedValue(serviceSettings)
	}
	if taskSettings != "" {
		model.TaskSettings = jsontypes.NewNormalizedValue(taskSettings)
	}
	return model
}

// inferenceUpdateTestServer is a fake Elasticsearch that reports a server
// version and records the body of every Inference Update API request.
type inferenceUpdateTestServer struct {
	client *clients.ElasticsearchScopedClient

	mu         sync.Mutex
	bodies     []string
	unexpected []string
}

type inferenceUpdateTestServerOptions struct {
	serverVersion string
	buildFlavor   string
	// rootStatus, when set, is the status of GET / in place of the cluster info.
	rootStatus int
	// updateStatus, when set, is the status of the Update API in place of success.
	updateStatus int
}

func newInferenceUpdateTestServer(t *testing.T, opts inferenceUpdateTestServerOptions) *inferenceUpdateTestServer {
	t.Helper()

	server := &inferenceUpdateTestServer{}
	updatePath := "/_inference/completion/" + testInferenceID + "/_update"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Elastic-Product", "Elasticsearch")
		w.Header().Set("Content-Type", "application/json")

		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/":
			if opts.rootStatus != 0 {
				w.WriteHeader(opts.rootStatus)
				_ = json.NewEncoder(w).Encode(testElasticsearchError("security_exception", "action [cluster:monitor/main] is unauthorized", opts.rootStatus))
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"cluster_uuid": "cluster-uuid",
				"version": map[string]any{
					"number":       opts.serverVersion,
					"build_flavor": opts.buildFlavor,
				},
			})
		case r.Method == http.MethodPut && r.URL.Path == updatePath:
			body, err := io.ReadAll(r.Body)
			if err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			server.mu.Lock()
			server.bodies = append(server.bodies, string(body))
			server.mu.Unlock()
			if opts.updateStatus != 0 {
				w.WriteHeader(opts.updateStatus)
				_ = json.NewEncoder(w).Encode(testElasticsearchError("status_exception", "Configuration contains settings unknown to the service", opts.updateStatus))
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"inference_id":     testInferenceID,
				"task_type":        "completion",
				"service":          "openai",
				"service_settings": map[string]any{"model_id": "gpt-4o"},
			})
		default:
			server.mu.Lock()
			server.unexpected = append(server.unexpected, r.Method+" "+r.URL.Path)
			server.mu.Unlock()
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": "unexpected request"})
		}
	}))
	t.Cleanup(srv.Close)

	esClient, err := elasticsearch.NewTypedClient(elasticsearch.Config{
		Addresses: []string{srv.URL},
		Username:  "elastic",
		Password:  "changeme",
	})
	require.NoError(t, err)
	server.client = clients.NewElasticsearchScopedClientForTest(esClient, []string{srv.URL})

	return server
}

func testElasticsearchError(errorType, reason string, status int) map[string]any {
	return map[string]any{
		"error": map[string]any{
			"type":       errorType,
			"reason":     reason,
			"root_cause": []map[string]any{{"type": errorType, "reason": reason}},
		},
		"status": status,
	}
}

func (s *inferenceUpdateTestServer) updateBodies() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.bodies...)
}

func (s *inferenceUpdateTestServer) unexpectedRequests() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.Join(s.unexpected, ", ")
}
