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

package elasticdefendintegrationpolicy_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/elastic/terraform-provider-elasticstack/internal/clients"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients/config"
	edip "github.com/elastic/terraform-provider-elasticstack/internal/fleet/elastic_defend_integration_policy"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"
)

// TestUpdate_PreFetchFailure drives the resource's Update against a Kibana stub
// whose pre-update policy fetch fails, and checks that Update reports an error,
// never sends a PUT, and leaves the state it was given untouched.
func TestUpdate_PreFetchFailure(t *testing.T) {
	ctx := context.Background()

	cases := map[string]struct {
		status int
		body   string
	}{
		"server error": {http.StatusInternalServerError, `{"message":"boom"}`},
		"not found":    {http.StatusNotFound, `{"message":"nf"}`},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var puts atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPut {
					puts.Add(1)
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			t.Cleanup(srv.Close)

			factory, diags := clients.NewProviderClientFactoryFromFramework(ctx, config.ProviderConfiguration{
				Kibana: []config.KibanaConnection{{
					Username:    types.StringNull(),
					Password:    types.StringNull(),
					APIKey:      types.StringNull(),
					BearerToken: types.StringNull(),
					Endpoints:   types.ListValueMust(types.StringType, []attr.Value{types.StringValue(srv.URL)}),
					Headers:     types.MapNull(types.StringType),
					Insecure:    types.BoolNull(),
					CACerts:     types.ListNull(types.StringType),
				}},
			}, "test")
			require.False(t, diags.HasError(), "%v", diags)

			res := edip.NewResource()
			var schemaResp resource.SchemaResponse
			res.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
			var cfgResp resource.ConfigureResponse
			res.(resource.ResourceWithConfigure).Configure(ctx, resource.ConfigureRequest{ProviderData: factory}, &cfgResp)
			require.False(t, cfgResp.Diagnostics.HasError(), "%v", cfgResp.Diagnostics)

			newValue := func(name string) tfsdk.State {
				v := tfsdk.State{Schema: schemaResp.Schema, Raw: tftypes.NewValue(schemaResp.Schema.Type().TerraformType(ctx), nil)}
				for p, val := range map[string]attr.Value{
					"id":          types.StringValue("pid"),
					"policy_id":   types.StringValue("pid"),
					"name":        types.StringValue(name),
					"namespace":   types.StringValue("default"),
					"description": types.StringValue("d"),
					"enabled":     types.BoolValue(true),
				} {
					require.False(t, v.SetAttribute(ctx, path.Root(p), val).HasError(), p)
				}
				return v
			}
			state := newValue("before")
			plan := newValue("after")

			req := resource.UpdateRequest{
				Plan:  tfsdk.Plan{Schema: plan.Schema, Raw: plan.Raw},
				State: state,
			}
			resp := resource.UpdateResponse{State: tfsdk.State{Schema: state.Schema, Raw: state.Raw.Copy()}}

			res.Update(ctx, req, &resp)

			require.True(t, resp.Diagnostics.HasError(), "expected an error diagnostic")
			require.Zero(t, puts.Load(), "no PUT may be sent when the pre-fetch fails")
			require.True(t, resp.State.Raw.Equal(state.Raw), "state must be retained")
		})
	}
}
