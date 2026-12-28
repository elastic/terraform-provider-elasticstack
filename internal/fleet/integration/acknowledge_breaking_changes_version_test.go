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

package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/elastic/terraform-provider-elasticstack/internal/clients"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients/config"
	providerschema "github.com/elastic/terraform-provider-elasticstack/internal/schema"
	"github.com/elastic/terraform-provider-elasticstack/internal/utils/typeutils"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestAcknowledgeBreakingChanges_versionBoundary runs Create and Update through
// the resource. The versions are literals, not MinVersionAcknowledgeBreakingChanges,
// so that a wrong minimum fails the test.
func TestAcknowledgeBreakingChanges_versionBoundary(t *testing.T) {
	values := []struct {
		name  string
		value types.Bool
	}{
		{name: "true", value: types.BoolValue(true)},
		{name: "false", value: types.BoolValue(false)},
		{name: "unset", value: types.BoolNull()},
	}

	for _, stackVersion := range []string{"9.5.6", "9.5.7"} {
		for _, operation := range []string{"create", "update"} {
			for _, tt := range values {
				t.Run(fmt.Sprintf("%s/%s/%s", stackVersion, operation, tt.name), func(t *testing.T) {
					kibana := newFakeKibana(t, stackVersion)
					diags := applyIntegration(t, kibana.URL, operation, tt.value)
					installs := kibana.installRequests()

					if stackVersion == "9.5.6" && !tt.value.IsNull() {
						require.True(t, diags.HasError())
						assert.Equal(t, "Unsupported server version", diags.Errors()[0].Summary())
						assert.Contains(t, diags.Errors()[0].Detail(), "'acknowledge_breaking_changes' parameter requires server version 9.5.7 or higher")
						assert.Empty(t, installs, "the install API must not be called")
						return
					}

					require.False(t, diags.HasError(), "%v", diags)
					require.Len(t, installs, 1)
					if tt.value.IsNull() {
						assert.NotContains(t, installs[0], "acknowledge_breaking_changes")
						return
					}
					assert.Equal(t, tt.value.ValueBool(), installs[0]["acknowledge_breaking_changes"])
				})
			}
		}
	}
}

func applyIntegration(t *testing.T, endpoint, operation string, acknowledge types.Bool) diag.Diagnostics {
	t.Helper()
	ctx := context.Background()

	res := newConfiguredResource(t, endpoint)
	schemaResp := resource.SchemaResponse{}
	res.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	require.False(t, schemaResp.Diagnostics.HasError(), "%v", schemaResp.Diagnostics)
	s := schemaResp.Schema

	null := tftypes.NewValue(s.Type().TerraformType(ctx), nil)
	timeoutsType := s.Attributes["timeouts"].GetType().(timeouts.Type)
	model := integrationModel{
		Timeouts:                   timeouts.Value{Object: types.ObjectNull(timeoutsType.AttrTypes)},
		KibanaConnection:           providerschema.KibanaConnectionNullList(),
		ID:                         types.StringUnknown(),
		Name:                       types.StringValue(testPackageName),
		Version:                    types.StringValue(testPackageVersion),
		SpaceID:                    types.StringValue("default"),
		AcknowledgeBreakingChanges: acknowledge,
	}

	plan := tfsdk.Plan{Schema: s, Raw: null}
	require.False(t, plan.Set(ctx, &model).HasError())

	if operation == "create" {
		resp := &resource.CreateResponse{State: tfsdk.State{Schema: s, Raw: null}}
		res.Create(ctx, resource.CreateRequest{Plan: plan, Config: tfsdk.Config(plan)}, resp)
		return resp.Diagnostics
	}

	const priorVersion = "0.9.0"
	prior := model
	prior.Version = types.StringValue(priorVersion)
	prior.ID = types.StringValue(typeutils.HashedPackageID(testPackageName, priorVersion))
	prior.AcknowledgeBreakingChanges = types.BoolNull()
	state := tfsdk.State{Schema: s, Raw: null}
	require.False(t, state.Set(ctx, &prior).HasError())

	resp := &resource.UpdateResponse{State: state}
	res.Update(ctx, resource.UpdateRequest{Plan: plan, State: state, Config: tfsdk.Config(plan)}, resp)
	return resp.Diagnostics
}

func newConfiguredResource(t *testing.T, endpoint string) resource.Resource {
	t.Helper()

	factory, diags := clients.NewProviderClientFactoryFromFramework(context.Background(), config.ProviderConfiguration{
		Kibana: []config.KibanaConnection{{
			Endpoints: types.ListValueMust(types.StringType, []attr.Value{types.StringValue(endpoint)}),
			Username:  types.StringValue("elastic"),
			Password:  types.StringValue("password"),
			CACerts:   types.ListNull(types.StringType),
		}},
	}, "test")
	require.False(t, diags.HasError(), "%v", diags)

	res := newIntegrationResource()
	resp := &resource.ConfigureResponse{}
	res.Configure(context.Background(), resource.ConfigureRequest{ProviderData: factory}, resp)
	require.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)
	return res
}

type fakeKibana struct {
	*httptest.Server
	mu       sync.Mutex
	installs []map[string]any
}

// newFakeKibana reports stackVersion, accepts installs and records their bodies.
func newFakeKibana(t *testing.T, stackVersion string) *fakeKibana {
	t.Helper()
	clearKibanaEnvOverrides(t)

	fake := &fakeKibana{}
	fake.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		packagePath := "/api/fleet/epm/packages/" + testPackageName + "/" + testPackageVersion
		switch {
		case r.URL.Path == "/api/status":
			fmt.Fprintf(w, `{"version":{"number":%q,"build_flavor":"traditional"}}`, stackVersion)
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, packagePath):
			var body map[string]any
			assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			fake.mu.Lock()
			fake.installs = append(fake.installs, body)
			fake.mu.Unlock()
			fmt.Fprint(w, `{"items":[]}`)
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, packagePath):
			fmt.Fprintf(w, `{"item":{"assets":{},"name":%[1]q,"title":"System","version":%[2]q,"status":"installed",`+
				`"installationInfo":{"name":%[1]q,"version":%[2]q,"type":"epm-packages","install_status":"installed","install_source":"registry",`+
				`"installed_es":[],"installed_kibana":[],"installed_kibana_space_id":"default","verification_status":"unknown"}}}`,
				testPackageName, testPackageVersion)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(fake.Close)
	return fake
}

func (f *fakeKibana) installRequests() []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.installs
}

// clearKibanaEnvOverrides stops connection variables exported for acceptance
// tests from redirecting these tests to a real Kibana.
func clearKibanaEnvOverrides(t *testing.T) {
	t.Helper()
	t.Setenv(config.PreferConfiguredKibanaEndpointEnvVar, "true")
	if orig, ok := os.LookupEnv("FLEET_ENDPOINT"); ok {
		require.NoError(t, os.Unsetenv("FLEET_ENDPOINT"))
		t.Cleanup(func() {
			require.NoError(t, os.Setenv("FLEET_ENDPOINT", orig)) //nolint:usetesting
		})
	}
	for _, key := range []string{
		"KIBANA_USERNAME", "KIBANA_PASSWORD", "KIBANA_API_KEY", "KIBANA_BEARER_TOKEN",
		"FLEET_USERNAME", "FLEET_PASSWORD", "FLEET_API_KEY", "FLEET_BEARER_TOKEN",
	} {
		t.Setenv(key, "")
	}
}
