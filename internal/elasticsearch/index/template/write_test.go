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

type templatePutStub struct {
	status int
	body   map[string]any
	puts   []*http.Request
}

func (s *templatePutStub) client(t *testing.T) *clients.ElasticsearchScopedClient {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Elastic-Product", "Elasticsearch")
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"cluster_uuid": testClusterUUID,
				"version":      map[string]any{"number": "8.19.0", "build_flavor": "default"},
			})
		case r.Method == http.MethodPut && r.URL.Path == "/_index_template/"+testTemplateName:
			s.puts = append(s.puts, r)
			w.WriteHeader(s.status)
			_ = json.NewEncoder(w).Encode(s.body)
		default:
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": "unexpected request: " + r.Method + " " + r.URL.Path})
		}
	}))
	t.Cleanup(srv.Close)

	esClient, err := elasticsearch.NewTypedClient(elasticsearch.Config{Addresses: []string{srv.URL}})
	require.NoError(t, err)
	return clients.NewElasticsearchScopedClientForTest(esClient, []string{srv.URL})
}

func esErrorBody(errType, reason string) map[string]any {
	return map[string]any{
		"error":  map[string]any{"type": errType, "reason": reason},
		"status": http.StatusBadRequest,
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

func TestWriteIndexTemplate_CreateSendsCreateTrue(t *testing.T) {
	t.Parallel()
	stub := &templatePutStub{status: http.StatusOK, body: map[string]any{"acknowledged": true}}
	model := testTemplateModel(t)

	result, diags := writeIndexTemplate(context.Background(), stub.client(t), entitycore.WriteRequest[Model]{
		Plan: model, Config: model, WriteID: testTemplateName,
	})

	require.False(t, diags.HasError(), "unexpected diagnostics: %v", diags)
	require.Len(t, stub.puts, 1)
	assert.Equal(t, "true", stub.puts[0].URL.Query().Get("create"))
	assert.Equal(t, testClusterUUID+"/"+testTemplateName, result.Model.ID.ValueString())
}

func TestWriteIndexTemplate_CreateOverExistingTemplateFails(t *testing.T) {
	t.Parallel()
	stub := &templatePutStub{
		status: http.StatusBadRequest,
		body:   esErrorBody("illegal_argument_exception", "index template [repro] already exists"),
	}
	model := testTemplateModel(t)

	_, diags := writeIndexTemplate(context.Background(), stub.client(t), entitycore.WriteRequest[Model]{
		Plan: model, Config: model, WriteID: testTemplateName,
	})

	require.True(t, diags.HasError())
	require.Len(t, diags, 1)
	assert.Equal(t, `Index template "repro" already exists`, diags[0].Summary())
	assert.Contains(t, diags[0].Detail(), "not in the Terraform state")
	assert.Contains(t, diags[0].Detail(), "terraform import elasticstack_elasticsearch_index_template.<name> 'abc123/repro'")
	assert.Contains(t, diags[0].Detail(), `id = "abc123/repro"`)
}

func TestWriteIndexTemplate_CreateSurfacesOtherErrors(t *testing.T) {
	t.Parallel()
	stub := &templatePutStub{
		status: http.StatusBadRequest,
		body:   esErrorBody("illegal_argument_exception", "index template [repro] has index patterns [repro-*] matching patterns from existing templates"),
	}
	model := testTemplateModel(t)

	_, diags := writeIndexTemplate(context.Background(), stub.client(t), entitycore.WriteRequest[Model]{
		Plan: model, Config: model, WriteID: testTemplateName,
	})

	require.True(t, diags.HasError())
	assert.Contains(t, diags[0].Summary(), "matching patterns from existing templates")
	assert.NotContains(t, diags[0].Detail(), "terraform import")
}

func TestWriteIndexTemplate_UpdateDoesNotSendCreate(t *testing.T) {
	t.Parallel()
	stub := &templatePutStub{status: http.StatusOK, body: map[string]any{"acknowledged": true}}
	model := testTemplateModel(t)
	prior := model
	prior.ID = types.StringValue("prior-uuid/" + testTemplateName)

	result, diags := writeIndexTemplate(context.Background(), stub.client(t), entitycore.WriteRequest[Model]{
		Plan: model, Config: model, Prior: &prior, WriteID: testTemplateName,
	})

	require.False(t, diags.HasError(), "unexpected diagnostics: %v", diags)
	require.Len(t, stub.puts, 1)
	assert.False(t, stub.puts[0].URL.Query().Has("create"))
	assert.Equal(t, prior.ID, result.Model.ID)
}
