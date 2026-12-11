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
	"github.com/hashicorp/terraform-plugin-framework/diag"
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
		service       string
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
			name:          "before 9.5.0 chunking_settings is left out",
			serverVersion: versionBeforeCheck,
			buildFlavor:   flavorDefault,
			prior:         testInferenceEndpointModel(settingsKey1, "", `{"strategy":"word","max_chunk_size":100,"overlap":10}`),
			plan:          testInferenceEndpointModel(settingsKey2, "", `{"strategy":"word","max_chunk_size":100,"overlap":10}`),
			wantBody:      `{"service_settings":` + settingsKey2 + `}`,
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
			name:          "a key that is set in prior and null in the plan is not sent",
			serverVersion: versionPartial,
			buildFlavor:   flavorDefault,
			prior:         testInferenceEndpointModel(`{"api_key":"key-1","model_id":"gpt-4o","rate_limit":{"requests_per_minute":100}}`, "", ""),
			plan:          testInferenceEndpointModel(`{"api_key":"key-2","model_id":"gpt-4o","rate_limit":null}`, "", ""),
			wantBody:      `{"service_settings":{"api_key":"key-2"}}`,
		},
		{
			name:          "an in-cluster endpoint sends only the changed service settings from 9.2.2",
			serverVersion: "9.2.2",
			buildFlavor:   flavorDefault,
			service:       "elasticsearch",
			prior:         testInferenceEndpointModel(`{"model_id":".elser_model_2","num_allocations":1,"num_threads":1}`, "", ""),
			plan:          testInferenceEndpointModel(`{"model_id":".elser_model_2","num_allocations":2,"num_threads":1}`, "", ""),
			wantBody:      `{"service_settings":{"num_allocations":2}}`,
		},
		{
			name:          "an in-cluster endpoint sends no service settings from 9.2.2 when none changed",
			serverVersion: versionBeforeCheck,
			buildFlavor:   flavorDefault,
			service:       "elasticsearch",
			prior:         testInferenceEndpointModel(`{"model_id":".rerank-v1","num_allocations":1,"num_threads":1}`, `{"return_documents":true}`, ""),
			plan:          testInferenceEndpointModel(`{"model_id":".rerank-v1","num_allocations":1,"num_threads":1}`, `{"return_documents":false}`, ""),
			wantBody:      `{"task_settings":{"return_documents":false}}`,
		},
		{
			name:          "an in-cluster endpoint sends all service settings before 9.2.2",
			serverVersion: "9.2.1",
			buildFlavor:   flavorDefault,
			service:       "elasticsearch",
			prior:         testInferenceEndpointModel(`{"model_id":".elser_model_2","num_allocations":1,"num_threads":1}`, "", ""),
			plan:          testInferenceEndpointModel(`{"model_id":".elser_model_2","num_allocations":2,"num_threads":1}`, "", ""),
			wantBody:      `{"service_settings":{"model_id":".elser_model_2","num_allocations":2,"num_threads":1}}`,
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
			name:          "an AWS credential that is null in the plan is not added to the pair",
			serverVersion: versionPartial,
			buildFlavor:   flavorDefault,
			prior:         testInferenceEndpointModel(`{"access_key":"access-1","secret_key":"secret-1","region":"us-east-1","provider":"amazontitan","model":"m"}`, "", ""),
			plan:          testInferenceEndpointModel(`{"access_key":null,"secret_key":"secret-2","region":"us-east-1","provider":"amazontitan","model":"m"}`, "", ""),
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

			if tt.service != "" {
				tt.prior.Service = types.StringValue(tt.service)
				tt.plan.Service = types.StringValue(tt.service)
			}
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

// TestUpdateInferenceEndpoint_ClearsImportedSettings verifies that a write
// drops the record of an import: state then holds the configured
// service_settings, also when they equal the settings Elasticsearch reported,
// and a key they lack is a removal again. It covers an update that sends a
// request and one that has nothing to send.
func TestUpdateInferenceEndpoint_ClearsImportedSettings(t *testing.T) {
	t.Parallel()

	const reported = `{"model_id":"gpt-4o","rate_limit":{"requests_per_minute":500}}`
	prior := testInferenceEndpointModel(reported, "", "")

	tests := []struct {
		name     string
		plan     Data
		wantBody bool
	}{
		{name: "only timeouts changed", plan: testInferenceEndpointModel(reported, "", "")},
		{name: "a task setting added", plan: testInferenceEndpointModel(reported, `{"user":"b"}`, ""), wantBody: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := newInferenceUpdateTestServer(t, inferenceUpdateTestServerOptions{
				serverVersion: versionPartial,
				buildFlavor:   flavorDefault,
			})
			private := testPrivateState{importedSettingsPrivateStateKey: settingsFingerprint(prior.ServiceSettings)}

			_, diags := updateInferenceEndpoint(context.Background(), server.client, entitycore.WriteRequest[Data]{
				Plan:    tt.plan,
				Prior:   &prior,
				WriteID: testInferenceID,
				Private: private,
			})

			require.False(t, diags.HasError(), "unexpected diagnostics: %s", diags)
			assert.Equal(t, tt.wantBody, len(server.updateBodies()) == 1)
			assert.NotContains(t, private, importedSettingsPrivateStateKey)
		})
	}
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
	private := testPrivateState{importedSettingsPrivateStateKey: settingsFingerprint(prior.ServiceSettings)}

	_, diags := updateInferenceEndpoint(context.Background(), server.client, entitycore.WriteRequest[Data]{
		Plan:    testInferenceEndpointModel(`{"api_key":"key-1","model_id":"gpt-4o-mini"}`, "", ""),
		Prior:   &prior,
		WriteID: testInferenceID,
		Private: private,
	})

	require.True(t, diags.HasError())
	assert.Contains(t, private, importedSettingsPrivateStateKey, "a failed update keeps the record of an import")
	bodies := server.updateBodies()
	require.Len(t, bodies, 1)
	assert.JSONEq(t, `{"service_settings":{"model_id":"gpt-4o-mini"}}`, bodies[0])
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

// testPrivateState is an in-memory resource private state.
type testPrivateState map[string][]byte

func (p testPrivateState) GetKey(_ context.Context, key string) ([]byte, diag.Diagnostics) {
	return p[key], nil
}

func (p testPrivateState) SetKey(_ context.Context, key string, value []byte) diag.Diagnostics {
	if value == nil {
		delete(p, key)
	} else {
		p[key] = value
	}
	return nil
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
