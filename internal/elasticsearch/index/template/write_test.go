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

package template

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	elasticsearch "github.com/elastic/go-elasticsearch/v8"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients"
	"github.com/elastic/terraform-provider-elasticstack/internal/entitycore"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testClusterUUID  = "abc123"
	testTemplateName = "repro"
)

type apiResponse struct {
	status int
	body   map[string]any
}

func esErrorResponse(status int, errType, reason string) apiResponse {
	return apiResponse{status: status, body: map[string]any{
		"error":  map[string]any{"type": errType, "reason": reason},
		"status": status,
	}}
}

func TestWriteIndexTemplate_Create(t *testing.T) {
	t.Parallel()

	const conflictReason = "index template [repro] has index patterns [repro-*] matching patterns from existing templates"
	existingTemplate := apiResponse{status: http.StatusOK, body: map[string]any{"index_templates": []any{
		map[string]any{"name": testTemplateName, "index_template": map[string]any{"index_patterns": []string{"repro-*"}}},
	}}}
	lookupFailure := esErrorResponse(http.StatusInternalServerError, "exception", "lookup failed")

	tests := []struct {
		name         string
		put          apiResponse
		get          *apiResponse
		wantID       string
		wantSummary  string
		wantDetail   string
		wantGetCalls int
	}{
		{
			name:   "created",
			put:    apiResponse{status: http.StatusOK, body: map[string]any{"acknowledged": true}},
			wantID: testClusterUUID + "/" + testTemplateName,
		},
		{
			name:         "exists",
			put:          esErrorResponse(http.StatusBadRequest, "illegal_argument_exception", "index template [repro] already exists"),
			get:          &existingTemplate,
			wantSummary:  `Index template "repro" already exists`,
			wantDetail:   "terraform import elasticstack_elasticsearch_index_template.<name> 'abc123/repro'",
			wantGetCalls: 1,
		},
		{
			name:         "illegal argument for a template that is not there",
			put:          esErrorResponse(http.StatusBadRequest, "illegal_argument_exception", conflictReason),
			get:          &apiResponse{status: http.StatusNotFound, body: map[string]any{}},
			wantSummary:  conflictReason,
			wantGetCalls: 1,
		},
		{
			name:         "illegal argument and the lookup fails",
			put:          esErrorResponse(http.StatusBadRequest, "illegal_argument_exception", conflictReason),
			get:          &lookupFailure,
			wantSummary:  conflictReason,
			wantGetCalls: 1,
		},
		{
			name:        "other error",
			put:         esErrorResponse(http.StatusInternalServerError, "exception", "boom"),
			wantSummary: "boom",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var puts []*http.Request
			gets := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("X-Elastic-Product", "Elasticsearch")
				w.Header().Set("Content-Type", "application/json")
				resp := apiResponse{status: http.StatusTeapot, body: map[string]any{"error": "unexpected request: " + r.Method + " " + r.URL.Path}}
				switch {
				case r.URL.Path == "/":
					resp = apiResponse{status: http.StatusOK, body: map[string]any{
						"cluster_uuid": testClusterUUID,
						"version":      map[string]any{"number": "8.19.0", "build_flavor": "default"},
					}}
				case r.Method == http.MethodPut && r.URL.Path == "/_index_template/"+testTemplateName:
					puts = append(puts, r)
					resp = tt.put
				case r.Method == http.MethodGet && r.URL.Path == "/_index_template/"+testTemplateName && tt.get != nil:
					gets++
					resp = *tt.get
				}
				w.WriteHeader(resp.status)
				_ = json.NewEncoder(w).Encode(resp.body)
			}))
			t.Cleanup(srv.Close)
			esClient, err := elasticsearch.NewTypedClient(elasticsearch.Config{Addresses: []string{srv.URL}})
			require.NoError(t, err)
			client := clients.NewElasticsearchScopedClientForTest(esClient, []string{srv.URL})

			model := testTemplateModel(t)
			result, diags := writeIndexTemplate(context.Background(), client, entitycore.WriteRequest[Model]{
				Plan: model, Config: model, WriteID: testTemplateName,
			})

			require.Len(t, puts, 1)
			assert.Equal(t, "true", puts[0].URL.Query().Get("create"))
			assert.Equal(t, tt.wantGetCalls, gets)
			if tt.wantSummary == "" {
				require.False(t, diags.HasError(), "unexpected diagnostics: %v", diags)
				assert.Equal(t, tt.wantID, result.Model.ID.ValueString())
				return
			}
			require.True(t, diags.HasError())
			assert.Contains(t, diags[0].Summary(), tt.wantSummary)
			if tt.wantDetail != "" {
				assert.Equal(t, tt.wantDetail, diags[0].Detail())
			} else {
				assert.NotContains(t, diags[0].Summary(), "already exists")
			}
		})
	}
}

func testTemplateModel(t *testing.T) Model {
	t.Helper()
	patterns, diags := types.SetValue(types.StringType, []attr.Value{types.StringValue("repro-*")})
	require.False(t, diags.HasError(), "%v", diags)
	return Model{
		ID:            types.StringUnknown(),
		Name:          types.StringValue(testTemplateName),
		IndexPatterns: patterns,
	}
}
