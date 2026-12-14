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

package role

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	elasticsearch "github.com/elastic/go-elasticsearch/v8"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients"
	"github.com/elastic/terraform-provider-elasticstack/internal/entitycore"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type roleAPIStub struct {
	getStatus int
	getBody   map[string]any
	gets      int
	puts      int
}

func (s *roleAPIStub) client(t *testing.T) *clients.ElasticsearchScopedClient {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Elastic-Product", "Elasticsearch")
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"cluster_uuid": testLiveClusterUUID,
				"version":      map[string]any{"number": "8.19.0", "build_flavor": "default"},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/_security/role/"+testRoleName:
			s.gets++
			w.WriteHeader(s.getStatus)
			_ = json.NewEncoder(w).Encode(s.getBody)
		case r.Method == http.MethodPut && r.URL.Path == "/_security/role/"+testRoleName:
			s.puts++
			_ = json.NewEncoder(w).Encode(map[string]any{"role": map[string]any{"created": true}})
		default:
			w.WriteHeader(http.StatusTeapot)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": "unexpected request: " + r.Method + " " + r.URL.Path})
		}
	}))
	t.Cleanup(srv.Close)

	esClient, err := elasticsearch.NewTypedClient(elasticsearch.Config{Addresses: []string{srv.URL}})
	require.NoError(t, err)
	return clients.NewElasticsearchScopedClientForTest(esClient, []string{srv.URL})
}

func createRoleRequest() entitycore.WriteRequest[Data] {
	plan := Data{
		ID:   types.StringUnknown(),
		Name: types.StringValue(testRoleName),
	}
	return entitycore.WriteRequest[Data]{Plan: plan, Config: plan, WriteID: testRoleName}
}

func TestCreateRole_CreatesMissingRole(t *testing.T) {
	t.Parallel()
	stub := &roleAPIStub{getStatus: http.StatusNotFound, getBody: map[string]any{}}

	result, diags := createRole(context.Background(), stub.client(t), createRoleRequest())

	require.False(t, diags.HasError(), "unexpected diagnostics: %v", diags)
	assert.Equal(t, 1, stub.gets)
	assert.Equal(t, 1, stub.puts)
	assert.Equal(t, testLiveClusterUUID+"/"+testRoleName, result.Model.ID.ValueString())
}

func TestCreateRole_FailsWhenRoleExists(t *testing.T) {
	t.Parallel()
	stub := &roleAPIStub{
		getStatus: http.StatusOK,
		getBody:   map[string]any{testRoleName: map[string]any{"cluster": []string{"all"}}},
	}

	_, diags := createRole(context.Background(), stub.client(t), createRoleRequest())

	require.True(t, diags.HasError())
	require.Len(t, diags, 1)
	assert.Equal(t, `Security role "test-role" already exists`, diags[0].Summary())
	assert.Contains(t, diags[0].Detail(), "not in the Terraform state")
	assert.Contains(t, diags[0].Detail(), "terraform import elasticstack_elasticsearch_security_role.<name> '"+testLiveClusterUUID+"/test-role'")
	assert.Contains(t, diags[0].Detail(), `id = "`+testLiveClusterUUID+`/test-role"`)
	assert.Equal(t, 0, stub.puts)
}

func TestCreateRole_SurfacesLookupError(t *testing.T) {
	t.Parallel()
	stub := &roleAPIStub{getStatus: http.StatusInternalServerError, getBody: map[string]any{"error": "boom"}}

	_, diags := createRole(context.Background(), stub.client(t), createRoleRequest())

	require.True(t, diags.HasError())
	assert.NotContains(t, diags[0].Summary(), "already exists")
	assert.Equal(t, 0, stub.puts)
}

func TestWriteRole_UpdateDoesNotLookUpRole(t *testing.T) {
	t.Parallel()
	stub := &roleAPIStub{getStatus: http.StatusOK, getBody: map[string]any{testRoleName: map[string]any{}}}
	req := createRoleRequest()
	prior := Data{ID: types.StringValue(testLiveClusterUUID + "/" + testRoleName), Name: types.StringValue(testRoleName)}
	req.Prior = &prior

	_, diags := writeRole(context.Background(), stub.client(t), req)

	require.False(t, diags.HasError(), "unexpected diagnostics: %v", diags)
	assert.Equal(t, 0, stub.gets)
	assert.Equal(t, 1, stub.puts)
}
