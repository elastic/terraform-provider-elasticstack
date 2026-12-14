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

package securityuser

import (
	"context"
	"encoding/json"
	"io"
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
	testClusterUUID = "abc123"
	testUsername    = "repro"
)

type userAPIStub struct {
	getStatus int
	getBody   map[string]any
	gets      int
	putBodies []map[string]any
}

func (s *userAPIStub) client(t *testing.T) *clients.ElasticsearchScopedClient {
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
		case r.Method == http.MethodGet && r.URL.Path == "/_security/user/"+testUsername:
			s.gets++
			w.WriteHeader(s.getStatus)
			_ = json.NewEncoder(w).Encode(s.getBody)
		case r.Method == http.MethodPut && r.URL.Path == "/_security/user/"+testUsername:
			body, _ := io.ReadAll(r.Body)
			var decoded map[string]any
			_ = json.Unmarshal(body, &decoded)
			s.putBodies = append(s.putBodies, decoded)
			_ = json.NewEncoder(w).Encode(map[string]any{"created": true})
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

func createUserRequest(t *testing.T) entitycore.WriteRequest[Data] {
	t.Helper()
	roles, diags := types.SetValue(types.StringType, []attr.Value{types.StringValue("kibana_admin")})
	require.False(t, diags.HasError(), "%v", diags)
	plan := Data{
		ID:       types.StringUnknown(),
		Username: types.StringValue(testUsername),
		Password: types.StringValue("password-B-456"),
		Roles:    roles,
		Enabled:  types.BoolValue(true),
	}
	return entitycore.WriteRequest[Data]{Plan: plan, Config: plan, WriteID: testUsername}
}

func existingUserBody() map[string]any {
	return map[string]any{testUsername: map[string]any{
		"username":  testUsername,
		"roles":     []string{"kibana_admin"},
		"full_name": "before",
		"email":     nil,
		"metadata":  map[string]any{},
		"enabled":   true,
	}}
}

func TestCreateUser_CreatesMissingUser(t *testing.T) {
	t.Parallel()
	stub := &userAPIStub{getStatus: http.StatusNotFound, getBody: map[string]any{}}

	result, diags := createUser(context.Background(), stub.client(t), createUserRequest(t))

	require.False(t, diags.HasError(), "unexpected diagnostics: %v", diags)
	assert.Equal(t, 1, stub.gets)
	require.Len(t, stub.putBodies, 1)
	assert.Equal(t, "password-B-456", stub.putBodies[0]["password"])
	assert.Equal(t, testClusterUUID+"/"+testUsername, result.Model.ID.ValueString())
}

func TestCreateUser_FailsWhenUserExists(t *testing.T) {
	t.Parallel()
	stub := &userAPIStub{getStatus: http.StatusOK, getBody: existingUserBody()}

	_, diags := createUser(context.Background(), stub.client(t), createUserRequest(t))

	require.True(t, diags.HasError())
	require.Len(t, diags, 1)
	assert.Equal(t, `Security user "repro" already exists`, diags[0].Summary())
	assert.Contains(t, diags[0].Detail(), "not in the Terraform state")
	assert.Contains(t, diags[0].Detail(), "terraform import elasticstack_elasticsearch_security_user.<name> 'abc123/repro'")
	assert.Contains(t, diags[0].Detail(), `id = "abc123/repro"`)
	assert.Empty(t, stub.putBodies)
}

func TestCreateUser_SurfacesLookupError(t *testing.T) {
	t.Parallel()
	stub := &userAPIStub{
		getStatus: http.StatusInternalServerError,
		getBody:   map[string]any{"error": map[string]any{"type": "exception", "reason": "boom"}, "status": 500},
	}

	_, diags := createUser(context.Background(), stub.client(t), createUserRequest(t))

	require.True(t, diags.HasError())
	assert.NotContains(t, diags[0].Summary(), "already exists")
	assert.Empty(t, stub.putBodies)
}

func TestWriteUser_UpdateDoesNotLookUpUser(t *testing.T) {
	t.Parallel()
	stub := &userAPIStub{getStatus: http.StatusOK, getBody: existingUserBody()}
	req := createUserRequest(t)
	prior := req.Plan
	prior.ID = types.StringValue(testClusterUUID + "/" + testUsername)
	req.Prior = &prior

	_, diags := writeUser(context.Background(), stub.client(t), req)

	require.False(t, diags.HasError(), "unexpected diagnostics: %v", diags)
	assert.Equal(t, 0, stub.gets)
	require.Len(t, stub.putBodies, 1)
	assert.NotContains(t, stub.putBodies[0], "password")
}
