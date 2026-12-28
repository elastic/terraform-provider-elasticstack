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

const (
	testLiveClusterUUID  = "live-cluster-uuid-aaaa-bbbb-cccc-dddddddddddd"
	testStaleClusterUUID = "stale-cluster-uuid-1111-2222-3333-444444444444"
	testRoleName         = "test-role"
)

func TestWriteRole_UpdatePreservesPriorID(t *testing.T) {
	t.Parallel()

	staleID := types.StringValue(testStaleClusterUUID + "/" + testRoleName)
	prior := Data{
		ID:   staleID,
		Name: types.StringValue(testRoleName),
	}
	plan := Data{
		ID:   types.StringUnknown(),
		Name: types.StringValue(testRoleName),
	}

	client := newWriteRoleTestClient(t, &writeRoleStub{liveUUID: testLiveClusterUUID})
	result, diags := writeRole(context.Background(), client, entitycore.WriteRequest[Data]{
		Plan:    plan,
		Prior:   &prior,
		WriteID: testRoleName,
	})

	require.False(t, diags.HasError(), "unexpected diagnostics: %s", diags)
	assert.Equal(t, staleID, result.Model.ID)
}

// TestWriteRole_ExistenceCheck covers what the acceptance tests cannot:
// Create looks the role up and never puts over an existing one, a lookup
// error is surfaced, and Update does not look the role up.
func TestWriteRole_ExistenceCheck(t *testing.T) {
	t.Parallel()

	existingRole := map[string]any{testRoleName: map[string]any{"cluster": []string{"all"}}}
	tests := []struct {
		name        string
		update      bool
		getStatus   int
		getBody     map[string]any
		wantGets    int
		wantPuts    int
		wantSummary string
		wantDetail  string
	}{
		{
			name:      "create puts a missing role",
			getStatus: http.StatusNotFound,
			getBody:   map[string]any{},
			wantGets:  1,
			wantPuts:  1,
		},
		{
			name:        "create fails when the role exists",
			getStatus:   http.StatusOK,
			getBody:     existingRole,
			wantGets:    1,
			wantSummary: `Security role "test-role" already exists`,
			wantDetail:  "terraform import elasticstack_elasticsearch_security_role.<name> '" + testLiveClusterUUID + "/" + testRoleName + "'",
		},
		{
			name:      "create surfaces a lookup error",
			getStatus: http.StatusInternalServerError,
			getBody:   map[string]any{"error": "boom"},
			wantGets:  1,
		},
		{
			name:      "update does not look the role up",
			update:    true,
			getStatus: http.StatusOK,
			getBody:   existingRole,
			wantPuts:  1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			stub := &writeRoleStub{liveUUID: testLiveClusterUUID, getStatus: tt.getStatus, getBody: tt.getBody}
			plan := Data{ID: types.StringUnknown(), Name: types.StringValue(testRoleName)}
			req := entitycore.WriteRequest[Data]{Plan: plan, Config: plan, WriteID: testRoleName}
			if tt.update {
				prior := Data{ID: types.StringValue(testLiveClusterUUID + "/" + testRoleName), Name: types.StringValue(testRoleName)}
				req.Prior = &prior
			}

			result, diags := writeRole(context.Background(), newWriteRoleTestClient(t, stub), req)

			assert.Equal(t, tt.wantGets, stub.gets)
			assert.Equal(t, tt.wantPuts, stub.puts)
			if tt.wantPuts == 1 {
				require.False(t, diags.HasError(), "unexpected diagnostics: %v", diags)
				assert.Equal(t, testLiveClusterUUID+"/"+testRoleName, result.Model.ID.ValueString())
				return
			}
			require.True(t, diags.HasError())
			if tt.wantDetail != "" {
				require.Len(t, diags, 1)
				assert.Equal(t, tt.wantSummary, diags[0].Summary())
				assert.Equal(t, tt.wantDetail, diags[0].Detail())
			} else {
				assert.NotContains(t, diags[0].Summary(), "already exists")
			}
		})
	}
}

// writeRoleStub answers the cluster info, Get role and Put role requests, and
// counts the role requests.
type writeRoleStub struct {
	liveUUID  string
	getStatus int
	getBody   map[string]any
	gets      int
	puts      int
}

func newWriteRoleTestClient(t *testing.T, stub *writeRoleStub) *clients.ElasticsearchScopedClient {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Elastic-Product", "Elasticsearch")
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"cluster_uuid": stub.liveUUID,
				"version": map[string]any{
					"number":       "8.19.0",
					"build_flavor": "default",
				},
			})
			return
		}
		if r.URL.Path == "/_security/role/"+testRoleName {
			switch r.Method {
			case http.MethodGet:
				stub.gets++
				w.WriteHeader(stub.getStatus)
				_ = json.NewEncoder(w).Encode(stub.getBody)
				return
			case http.MethodPut:
				stub.puts++
				_ = json.NewEncoder(w).Encode(map[string]any{
					"role": map[string]any{"created": false},
				})
				return
			}
		}
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "unexpected request: " + r.Method + " " + r.URL.Path})
	}))
	t.Cleanup(srv.Close)

	esClient, err := elasticsearch.NewTypedClient(elasticsearch.Config{
		Addresses: []string{srv.URL},
		Username:  "elastic",
		Password:  "changeme",
	})
	require.NoError(t, err)
	return clients.NewElasticsearchScopedClientForTest(esClient, []string{srv.URL})
}
