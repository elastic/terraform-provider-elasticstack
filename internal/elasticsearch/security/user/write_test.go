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

// TestWriteUser_ExistenceCheck covers what the acceptance tests cannot:
// Create looks the user up and never puts over an existing one, a lookup
// error is surfaced, and Update does not look the user up.
func TestWriteUser_ExistenceCheck(t *testing.T) {
	t.Parallel()

	existingUser := map[string]any{testUsername: map[string]any{
		"username":  testUsername,
		"roles":     []string{"kibana_admin"},
		"full_name": "before",
		"email":     nil,
		"metadata":  map[string]any{},
		"enabled":   true,
	}}
	tests := []struct {
		name         string
		update       bool
		getStatus    int
		getBody      map[string]any
		wantGets     int
		wantPassword any
		wantPut      bool
		wantSummary  string
		wantDetail   string
	}{
		{
			name:         "create puts a missing user with its password",
			getStatus:    http.StatusNotFound,
			getBody:      map[string]any{},
			wantGets:     1,
			wantPut:      true,
			wantPassword: "password-B-456",
		},
		{
			name:        "create fails when the user exists",
			getStatus:   http.StatusOK,
			getBody:     existingUser,
			wantGets:    1,
			wantSummary: `Security user "repro" already exists`,
			wantDetail:  "terraform import elasticstack_elasticsearch_security_user.<name> 'abc123/repro'",
		},
		{
			name:      "create surfaces a lookup error",
			getStatus: http.StatusInternalServerError,
			getBody:   map[string]any{"error": map[string]any{"type": "exception", "reason": "boom"}, "status": 500},
			wantGets:  1,
		},
		{
			name:      "update does not look the user up",
			update:    true,
			getStatus: http.StatusOK,
			getBody:   existingUser,
			wantPut:   true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			stub := &writeUserStub{getStatus: tt.getStatus, getBody: tt.getBody}
			roles, rolesDiags := types.SetValue(types.StringType, []attr.Value{types.StringValue("kibana_admin")})
			require.False(t, rolesDiags.HasError(), "%v", rolesDiags)
			plan := Data{
				ID:       types.StringUnknown(),
				Username: types.StringValue(testUsername),
				Password: types.StringValue("password-B-456"),
				Roles:    roles,
				Enabled:  types.BoolValue(true),
			}
			req := entitycore.WriteRequest[Data]{Plan: plan, Config: plan, WriteID: testUsername}
			if tt.update {
				prior := plan
				prior.ID = types.StringValue(testClusterUUID + "/" + testUsername)
				req.Prior = &prior
			}

			result, diags := writeUser(context.Background(), newWriteUserTestClient(t, stub), req)

			assert.Equal(t, tt.wantGets, stub.gets)
			if tt.wantPut {
				require.False(t, diags.HasError(), "unexpected diagnostics: %v", diags)
				require.Len(t, stub.putBodies, 1)
				assert.Equal(t, tt.wantPassword, stub.putBodies[0]["password"])
				assert.Equal(t, testClusterUUID+"/"+testUsername, result.Model.ID.ValueString())
				return
			}
			assert.Empty(t, stub.putBodies)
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

// writeUserStub answers the cluster info, Get user and Put user requests,
// counts the lookups and records the bodies of the puts.
type writeUserStub struct {
	getStatus int
	getBody   map[string]any
	gets      int
	putBodies []map[string]any
}

func newWriteUserTestClient(t *testing.T, stub *writeUserStub) *clients.ElasticsearchScopedClient {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Elastic-Product", "Elasticsearch")
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"cluster_uuid": testClusterUUID,
				"version": map[string]any{
					"number":       "8.19.0",
					"build_flavor": "default",
				},
			})
			return
		}
		if r.URL.Path == "/_security/user/"+testUsername {
			switch r.Method {
			case http.MethodGet:
				stub.gets++
				w.WriteHeader(stub.getStatus)
				_ = json.NewEncoder(w).Encode(stub.getBody)
				return
			case http.MethodPut:
				body, _ := io.ReadAll(r.Body)
				var decoded map[string]any
				_ = json.Unmarshal(body, &decoded)
				stub.putBodies = append(stub.putBodies, decoded)
				_ = json.NewEncoder(w).Encode(map[string]any{"created": true})
				return
			}
		}
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "unexpected request: " + r.Method + " " + r.URL.Path})
	}))
	t.Cleanup(srv.Close)

	esClient, err := elasticsearch.NewTypedClient(elasticsearch.Config{Addresses: []string{srv.URL}})
	require.NoError(t, err)
	return clients.NewElasticsearchScopedClientForTest(esClient, []string{srv.URL})
}
