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

package config

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	fleetclient "github.com/elastic/terraform-provider-elasticstack/internal/clients/fleet"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

// isolateConnectionEnv removes every Kibana and Fleet connection environment variable so a test's
// outcome never depends on the developer's or CI's acceptance-test environment.
func isolateConnectionEnv(t *testing.T) {
	t.Helper()
	unsetEnvironmentVariables(t,
		"KIBANA_ENDPOINT", "KIBANA_USERNAME", "KIBANA_PASSWORD", "KIBANA_API_KEY", "KIBANA_BEARER_TOKEN",
		"KIBANA_CA_CERTS", "KIBANA_INSECURE", PreferConfiguredKibanaEndpointEnvVar,
		"FLEET_ENDPOINT", "FLEET_USERNAME", "FLEET_PASSWORD", "FLEET_API_KEY", "FLEET_BEARER_TOKEN", "FLEET_CA_CERTS",
	)
}

func TestNewFromFramework_invalidFleetHeadersFailBeforeClientIsBuilt(t *testing.T) {
	isolateConnectionEnv(t)

	for _, name := range []string{"Authorization", "KBN-XSRF", "Host", "Content-Length", "Transfer-Encoding", "Trailer"} {
		t.Run(name, func(t *testing.T) {
			providerConfig := ProviderConfiguration{
				Kibana: []KibanaConnection{fleetHeadersTestKibanaConnection()},
				Fleet: []FleetConnection{{
					Headers: types.MapValueMust(types.StringType, map[string]attr.Value{name: types.StringValue("x")}),
					CACerts: types.ListNull(types.StringType),
				}},
			}
			client, diags := NewFromFramework(context.Background(), providerConfig, "test")
			require.True(t, diags.HasError())
			require.Equal(t, "Invalid Fleet custom header", diags.Errors()[0].Summary())
			require.Contains(t, diags.Errors()[0].Detail(), `"`+name+`"`)
			require.Nil(t, client.Fleet)
		})
	}

	t.Run("case collision", func(t *testing.T) {
		providerConfig := ProviderConfiguration{
			Kibana: []KibanaConnection{fleetHeadersTestKibanaConnection()},
			Fleet: []FleetConnection{{
				Headers: types.MapValueMust(types.StringType, map[string]attr.Value{
					"X-Proxy-Token": types.StringValue("1"),
					"x-proxy-token": types.StringValue("2"),
				}),
				CACerts: types.ListNull(types.StringType),
			}},
		}
		client, diags := NewFromFramework(context.Background(), providerConfig, "test")
		require.True(t, diags.HasError())
		require.Equal(t, "Invalid Fleet custom headers", diags.Errors()[0].Summary())
		require.Nil(t, client.Fleet)
	})
}

func TestNewFromFramework_configuredFleetHeadersAreTheOnlyHeadersOnTheWire(t *testing.T) {
	isolateConnectionEnv(t)
	receivedHeaders := make(chan http.Header, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedHeaders <- r.Header.Clone()
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)

	kibana := fleetHeadersTestKibanaConnection()
	kibana.Endpoints = types.ListValueMust(types.StringType, []attr.Value{types.StringValue(server.URL)})
	providerConfig := ProviderConfiguration{
		Kibana: []KibanaConnection{kibana},
		Fleet: []FleetConnection{{
			Headers: types.MapValueMust(types.StringType, map[string]attr.Value{" X-Fleet ": types.StringValue(" f ")}),
			CACerts: types.ListNull(types.StringType),
		}},
	}
	configuredClient, diags := NewFromFramework(context.Background(), providerConfig, "test")
	require.False(t, diags.HasError())
	fleetClient, err := fleetclient.NewClient(*configuredClient.Fleet)
	require.NoError(t, err)

	response, err := fleetClient.HTTP.Get(fleetClient.URL)
	require.NoError(t, err)
	t.Cleanup(func() { _ = response.Body.Close() })

	got := <-receivedHeaders
	require.Equal(t, "f", got.Get("X-Fleet"))
	require.Empty(t, got.Get("X-Proxy-Token"))
}

func Test_validateConnectionHeaders_comparesTrimmedNames(t *testing.T) {
	_, diags := validateConnectionHeaders(map[string]string{" Authorization ": "x"}, "Fleet")
	require.Len(t, diags, 1)
	require.Equal(t, "Invalid Fleet custom header", diags[0].Summary())

	_, diags = validateConnectionHeaders(map[string]string{"\tX-A\t": "1", "x-a": "2"}, "Fleet")
	require.Len(t, diags, 1)
	require.Equal(t, "Invalid Fleet custom headers", diags[0].Summary())
}
