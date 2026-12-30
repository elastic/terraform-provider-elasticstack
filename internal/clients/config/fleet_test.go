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
	"os"
	"testing"

	fleetclient "github.com/elastic/terraform-provider-elasticstack/internal/clients/fleet"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	fwdiags "github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func TestNewFromFramework_kibanaHeadersDoNotReachFleetRequestWithExplicitEndpoint(t *testing.T) {
	receivedHeaders := make(chan http.Header, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedHeaders <- r.Header.Clone()
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)
	isolateConnectionEnv(t)
	t.Setenv(PreferConfiguredKibanaEndpointEnvVar, "true")

	providerConfig := ProviderConfiguration{
		Kibana: []KibanaConnection{
			{
				Headers: types.MapValueMust(types.StringType, map[string]attr.Value{
					"X-Proxy-Token": types.StringValue("secret"),
				}),
				Endpoints: types.ListValueMust(types.StringType, []attr.Value{
					types.StringValue("https://kibana.example.com"),
				}),
				CACerts: types.ListNull(types.StringType),
			},
		},
		Fleet: []FleetConnection{
			{
				Endpoint: types.StringValue(server.URL),
				APIKey:   types.StringValue("fleet-api-key"),
				Insecure: types.BoolValue(true),
				CACerts:  types.ListNull(types.StringType),
			},
		},
	}

	configuredClient, diags := NewFromFramework(context.Background(), providerConfig, "test")
	require.False(t, diags.HasError())
	fleetClient, err := fleetclient.NewClient(*configuredClient.Fleet)
	require.NoError(t, err)

	response, err := fleetClient.HTTP.Get(fleetClient.URL)
	require.NoError(t, err)
	t.Cleanup(func() { _ = response.Body.Close() })

	require.Empty(t, (<-receivedHeaders).Get("X-Proxy-Token"))
}

func TestNewFromFramework_kibanaHeadersReachFleetRequestWithoutExplicitEndpoint(t *testing.T) {
	isolateConnectionEnv(t)
	receivedHeaders := make(chan http.Header, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedHeaders <- r.Header.Clone()
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)

	providerConfig := ProviderConfiguration{
		Kibana: []KibanaConnection{{
			Headers:   types.MapValueMust(types.StringType, map[string]attr.Value{"X-Proxy-Token": types.StringValue("secret")}),
			Endpoints: types.ListValueMust(types.StringType, []attr.Value{types.StringValue(server.URL)}),
			CACerts:   types.ListNull(types.StringType),
		}},
	}

	configuredClient, diags := NewFromFramework(context.Background(), providerConfig, "test")
	require.False(t, diags.HasError())
	fleetClient, err := fleetclient.NewClient(*configuredClient.Fleet)
	require.NoError(t, err)

	response, err := fleetClient.HTTP.Get(fleetClient.URL)
	require.NoError(t, err)
	t.Cleanup(func() { _ = response.Body.Close() })

	require.Equal(t, "secret", (<-receivedHeaders).Get("X-Proxy-Token"))
}

func Test_newFleetConfigFromFramework_fleetHeaders(t *testing.T) {
	unsetEnvironmentVariables(t,
		"KIBANA_ENDPOINT", "KIBANA_USERNAME", "KIBANA_PASSWORD", "KIBANA_API_KEY", "KIBANA_BEARER_TOKEN",
		"KIBANA_CA_CERTS", "KIBANA_INSECURE", PreferConfiguredKibanaEndpointEnvVar,
		"FLEET_ENDPOINT", "FLEET_USERNAME", "FLEET_PASSWORD", "FLEET_API_KEY", "FLEET_BEARER_TOKEN", "FLEET_CA_CERTS",
	)

	headerMap := func(m map[string]string) types.Map {
		vals := make(map[string]attr.Value, len(m))
		for k, v := range m {
			vals[k] = types.StringValue(v)
		}
		return types.MapValueMust(types.StringType, vals)
	}
	kibanaHeaders := map[string]string{"X-Proxy-Token": "secret"}

	tests := []struct {
		name        string
		fleet       FleetConnection
		env         map[string]string
		wantHeaders map[string]string
		wantErr     string
	}{
		{name: "null inherits", fleet: FleetConnection{Headers: types.MapNull(types.StringType)}, wantHeaders: kibanaHeaders},
		{name: "configured replaces", fleet: FleetConnection{Headers: headerMap(map[string]string{" X-Fleet ": " v "})}, wantHeaders: map[string]string{"X-Fleet": "v"}},
		{name: "empty map sends none", fleet: FleetConnection{Headers: headerMap(map[string]string{})}},
		{name: "unknown sends none", fleet: FleetConnection{Headers: types.MapUnknown(types.StringType)}},
		{name: "explicit endpoint clears inherited", fleet: FleetConnection{Endpoint: types.StringValue("https://kibana.example.com"), Headers: types.MapNull(types.StringType)}},
		{
			name: "explicit endpoint keeps fleet headers",
			fleet: FleetConnection{
				Endpoint: types.StringValue("https://fleet.example.com"),
				Headers:  headerMap(map[string]string{"X-Fleet": "v"}),
			},
			wantHeaders: map[string]string{"X-Fleet": "v"},
		},
		{name: "unknown endpoint inherits", fleet: FleetConnection{Endpoint: types.StringUnknown(), Headers: types.MapNull(types.StringType)}, wantHeaders: kibanaHeaders},
		{name: "FLEET_ENDPOINT clears inherited", fleet: FleetConnection{Headers: types.MapNull(types.StringType)}, env: map[string]string{"FLEET_ENDPOINT": "https://fleet.example.com"}},
		{name: "empty fleet.endpoint inherits", fleet: FleetConnection{Endpoint: types.StringValue(""), Headers: types.MapNull(types.StringType)}, wantHeaders: kibanaHeaders},
		{
			name:        "FLEET_ENDPOINT keeps configured fleet.headers",
			fleet:       FleetConnection{Headers: headerMap(map[string]string{"X-Fleet": "v"})},
			env:         map[string]string{"FLEET_ENDPOINT": "https://fleet.example.com"},
			wantHeaders: map[string]string{"X-Fleet": "v"},
		},
		{name: "reserved header rejected", fleet: FleetConnection{Headers: headerMap(map[string]string{"Authorization": "x"})}, wantErr: "Invalid Fleet custom header"},
		{name: "case collision rejected", fleet: FleetConnection{Headers: headerMap(map[string]string{"X-A": "1", "x-a": "2"})}, wantErr: "Invalid Fleet custom headers"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			tt.fleet.CACerts = types.ListNull(types.StringType)
			providerConfig := ProviderConfiguration{
				Kibana: []KibanaConnection{{
					Headers:   headerMap(kibanaHeaders),
					Endpoints: types.ListValueMust(types.StringType, []attr.Value{types.StringValue("https://kibana.example.com")}),
					APIKey:    types.StringValue("kibana-key"),
					CACerts:   types.ListNull(types.StringType),
				}},
				Fleet: []FleetConnection{tt.fleet},
			}
			kibanaCfg, diags := newProviderKibanaOapiConfigFromFramework(context.Background(), providerConfig, baseConfig{})
			require.False(t, diags.HasError())
			fleetCfg, diags := newFleetConfigFromFramework(context.Background(), providerConfig, kibanaCfg)
			if tt.wantErr != "" {
				require.True(t, diags.HasError())
				require.Equal(t, tt.wantErr, diags.Errors()[0].Summary())
				return
			}
			require.False(t, diags.HasError())
			require.Equal(t, tt.wantHeaders, fleetCfg.Headers)
			require.Equal(t, "kibana-key", fleetCfg.APIKey, "credentials are still inherited")
			require.Equal(t, kibanaHeaders, kibanaCfg.Headers, "kibana headers unchanged")
		})
	}
}

func Test_toFleetConfig_copiesHeaders(t *testing.T) {
	k := kibanaOapiConfig{Headers: map[string]string{"X-A": "1"}}
	f := k.toFleetConfig()
	require.Equal(t, k.Headers, f.Headers)
	f.Headers["X-A"] = "changed"
	require.Equal(t, "1", k.Headers["X-A"])
}

func fleetMultipleAuthWarningDiag() fwdiags.Diagnostics {
	var d fwdiags.Diagnostics
	addMultipleAuthWarning(&d, "Fleet", "Fleet environment variables")
	return d
}

func Test_newFleetConfigFromFramework_inheritsProviderKibanaHeaders(t *testing.T) {
	unsetEnvironmentVariables(t,
		"KIBANA_ENDPOINT",
		"KIBANA_USERNAME",
		"KIBANA_PASSWORD",
		"KIBANA_API_KEY",
		"KIBANA_BEARER_TOKEN",
		"KIBANA_CA_CERTS",
		"KIBANA_INSECURE",
		PreferConfiguredKibanaEndpointEnvVar,
		"FLEET_ENDPOINT",
		"FLEET_USERNAME",
		"FLEET_PASSWORD",
		"FLEET_API_KEY",
		"FLEET_BEARER_TOKEN",
		"FLEET_CA_CERTS",
	)

	tests := []struct {
		name          string
		fleet         []FleetConnection
		expectedFleet fleetConfig
	}{
		{
			name: "without Fleet block",
			expectedFleet: fleetConfig{
				URL:     "https://kibana.example.com",
				Headers: map[string]string{"X-Proxy-Token": "secret"},
			},
		},
		{
			name: "with Fleet endpoint auth and TLS settings",
			fleet: []FleetConnection{
				{
					Endpoint: types.StringValue("https://fleet.example.com"),
					APIKey:   types.StringValue("fleet-api-key"),
					Insecure: types.BoolValue(true),
					CACerts: types.ListValueMust(types.StringType, []attr.Value{
						types.StringValue("fleet-ca.pem"),
					}),
				},
			},
			expectedFleet: fleetConfig{
				URL:      "https://fleet.example.com",
				APIKey:   "fleet-api-key",
				Insecure: true,
				CACerts:  []string{"fleet-ca.pem"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			providerConfig := ProviderConfiguration{
				Kibana: []KibanaConnection{
					{
						Headers: types.MapValueMust(types.StringType, map[string]attr.Value{
							"X-Proxy-Token": types.StringValue("secret"),
						}),
						Endpoints: types.ListValueMust(types.StringType, []attr.Value{
							types.StringValue("https://kibana.example.com"),
						}),
						CACerts: types.ListNull(types.StringType),
					},
				},
				Fleet: tt.fleet,
			}

			kibanaCfg, diags := newProviderKibanaOapiConfigFromFramework(context.Background(), providerConfig, baseConfig{})
			require.False(t, diags.HasError())
			fleetCfg, diags := newFleetConfigFromFramework(context.Background(), providerConfig, kibanaCfg)

			require.False(t, diags.HasError())
			require.Equal(t, tt.expectedFleet, fleetCfg)
		})
	}
}

func unsetEnvironmentVariables(t *testing.T, keys ...string) {
	t.Helper()

	for _, key := range keys {
		t.Setenv(key, "")
		require.NoError(t, os.Unsetenv(key))
	}
}

func Test_newFleetConfigFromFramework(t *testing.T) {
	type args struct {
		kibanaCfg      kibanaOapiConfig
		providerConfig ProviderConfiguration
		expectedConfig fleetConfig
		expectedDiags  fwdiags.Diagnostics
		env            map[string]string
	}
	tests := []struct {
		name string
		args func() args
	}{
		{
			name: "should return kibana config if no fleet config defined",
			args: func() args {
				kibanaCfg := kibanaOapiConfig{
					URL:      "example.com/kibana",
					Username: "elastic",
					Password: "changeme",
					Insecure: true,
				}

				return args{
					kibanaCfg:      kibanaCfg,
					providerConfig: ProviderConfiguration{},
					expectedConfig: kibanaCfg.toFleetConfig(),
				}
			},
		},
		{
			name: "should use the provided config options",
			args: func() args {
				kibanaCfg := kibanaOapiConfig{
					URL:      "example.com/kibana",
					Username: "elastic",
					Password: "changeme",
					Insecure: true,
				}

				return args{
					kibanaCfg: kibanaCfg,
					providerConfig: ProviderConfiguration{
						Fleet: []FleetConnection{
							{
								Username: types.StringValue("fleet"),
								Password: types.StringValue("baltic"),
								Endpoint: types.StringValue("example.com/fleet"),
								APIKey:   types.StringValue("leviosa"),
								CACerts: types.ListValueMust(types.StringType, []attr.Value{
									types.StringValue("internal"),
									types.StringValue("lets_decrypt"),
								}),
								Insecure: types.BoolValue(false),
							},
						},
					},
					expectedConfig: fleetConfig{
						URL:      "example.com/fleet",
						Username: "fleet",
						Password: "baltic",
						APIKey:   "leviosa",
						CACerts:  []string{"internal", "lets_decrypt"},
						Insecure: false,
					},
					expectedDiags: fleetMultipleAuthWarningDiag(),
				}
			},
		},
		{
			name: "should prefer environment variables",
			args: func() args {
				kibanaCfg := kibanaOapiConfig{
					URL:      "example.com/kibana",
					Username: "elastic",
					Password: "changeme",
					Insecure: true,
				}

				return args{
					kibanaCfg: kibanaCfg,
					providerConfig: ProviderConfiguration{
						Fleet: []FleetConnection{
							{
								Username: types.StringValue("fleet"),
								Password: types.StringValue("baltic"),
								Endpoint: types.StringValue("example.com/fleet"),
								APIKey:   types.StringValue("leviosa"),
								CACerts: types.ListValueMust(types.StringType, []attr.Value{
									types.StringValue("internal"),
									types.StringValue("lets_decrypt"),
								}),
								Insecure: types.BoolValue(false),
							},
						},
					},
					env: map[string]string{
						"FLEET_ENDPOINT": "example.com/black_sea_fleet",
						"FLEET_USERNAME": "black_sea",
						"FLEET_PASSWORD": "fleet",
						"FLEET_API_KEY":  "stupefy",
						"FLEET_CA_CERTS": "black,sea",
					},
					expectedConfig: fleetConfig{
						URL:      "example.com/black_sea_fleet",
						Username: "black_sea",
						Password: "fleet",
						APIKey:   "stupefy",
						CACerts:  []string{"black", "sea"},
						Insecure: false,
					},
					expectedDiags: fleetMultipleAuthWarningDiag(),
				}
			},
		},
		{
			name: "Kibana BasicAuth + Fleet APIKey clears inherited BasicAuth",
			args: func() args {
				kibanaCfg := kibanaOapiConfig{
					Username: "k",
					Password: "p",
				}
				return args{
					kibanaCfg: kibanaCfg,
					providerConfig: ProviderConfiguration{
						Fleet: []FleetConnection{
							{
								APIKey:  types.StringValue("fleet-key"),
								CACerts: types.ListValueMust(types.StringType, []attr.Value{}),
							},
						},
					},
					expectedConfig: fleetConfig{
						APIKey:   "fleet-key",
						Username: "",
						Password: "",
					},
				}
			},
		},
		{
			name: "Fleet env password + provider username overrides inherited Kibana APIKey",
			args: func() args {
				kibanaCfg := kibanaOapiConfig{APIKey: "kibana-key"}
				return args{
					kibanaCfg: kibanaCfg,
					providerConfig: ProviderConfiguration{
						Fleet: []FleetConnection{
							{
								Username: types.StringValue("fleet-user"),
								CACerts:  types.ListValueMust(types.StringType, []attr.Value{}),
							},
						},
					},
					env: map[string]string{
						"FLEET_PASSWORD": "env-pass",
					},
					expectedConfig: fleetConfig{
						Username: "fleet-user",
						Password: "env-pass",
						APIKey:   "",
					},
				}
			},
		},
		{
			name: "FLEET_API_KEY env overrides provider Fleet BasicAuth",
			args: func() args {
				kibanaCfg := kibanaOapiConfig{}
				return args{
					kibanaCfg: kibanaCfg,
					providerConfig: ProviderConfiguration{
						Fleet: []FleetConnection{
							{
								Username: types.StringValue("fleet-user"),
								Password: types.StringValue("fleet-pass"),
								CACerts:  types.ListValueMust(types.StringType, []attr.Value{}),
							},
						},
					},
					env: map[string]string{
						"FLEET_API_KEY": "env-key",
					},
					expectedConfig: fleetConfig{
						APIKey:   "env-key",
						Username: "",
						Password: "",
					},
				}
			},
		},
		{
			name: "env-level conflict FLEET_API_KEY + FLEET_USERNAME emits warning",
			args: func() args {
				kibanaCfg := kibanaOapiConfig{}
				return args{
					kibanaCfg:      kibanaCfg,
					providerConfig: ProviderConfiguration{},
					env: map[string]string{
						"FLEET_API_KEY":  "env-key",
						"FLEET_USERNAME": "env-user",
					},
					expectedConfig: fleetConfig{
						APIKey:   "env-key",
						Username: "env-user",
					},
					expectedDiags: fleetMultipleAuthWarningDiag(),
				}
			},
		},
		{
			name: "inherited Kibana config with multiple auth methods emits Fleet warning",
			args: func() args {
				kibanaCfg := kibanaOapiConfig{
					APIKey:   "bad-key",
					Username: "bad-user",
				}
				return args{
					kibanaCfg:      kibanaCfg,
					providerConfig: ProviderConfiguration{},
					expectedConfig: fleetConfig{
						APIKey:   "bad-key",
						Username: "bad-user",
					},
					expectedDiags: fleetMultipleAuthWarningDiag(),
				}
			},
		},
		{
			name: "FLEET_BEARER_TOKEN env overrides provider Fleet BasicAuth",
			args: func() args {
				kibanaCfg := kibanaOapiConfig{}
				return args{
					kibanaCfg: kibanaCfg,
					providerConfig: ProviderConfiguration{
						Fleet: []FleetConnection{
							{
								Username: types.StringValue("fleet-user"),
								Password: types.StringValue("fleet-pass"),
								CACerts:  types.ListValueMust(types.StringType, []attr.Value{}),
							},
						},
					},
					env: map[string]string{
						"FLEET_BEARER_TOKEN": "env-token",
					},
					expectedConfig: fleetConfig{
						BearerToken: "env-token",
						Username:    "",
						Password:    "",
					},
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			os.Unsetenv("FLEET_ENDPOINT")
			os.Unsetenv("FLEET_USERNAME")
			os.Unsetenv("FLEET_PASSWORD")
			os.Unsetenv("FLEET_API_KEY")
			os.Unsetenv("FLEET_BEARER_TOKEN")
			os.Unsetenv("FLEET_CA_CERTS")

			args := tt.args()

			for key, val := range args.env {
				t.Setenv(key, val)
			}

			fleetConfig, diags := newFleetConfigFromFramework(context.Background(), args.providerConfig, args.kibanaCfg)

			require.Equal(t, args.expectedConfig, fleetConfig)
			require.Equal(t, args.expectedDiags, diags)
		})
	}
}

func Test_newFleetConfigFromFramework_BearerToken(t *testing.T) {
	os.Unsetenv("FLEET_ENDPOINT")
	os.Unsetenv("FLEET_USERNAME")
	os.Unsetenv("FLEET_PASSWORD")
	os.Unsetenv("FLEET_API_KEY")
	os.Unsetenv("FLEET_BEARER_TOKEN")
	os.Unsetenv("FLEET_CA_CERTS")

	kibanaCfg := kibanaOapiConfig{}
	providerConfig := ProviderConfiguration{
		Fleet: []FleetConnection{
			{
				BearerToken: types.StringValue("my-jwt-token"),
				Endpoint:    types.StringValue("example.com/fleet"),
				CACerts:     types.ListValueMust(types.StringType, []attr.Value{}),
				Insecure:    types.BoolValue(true),
			},
		},
	}

	fleetCfg, diags := newFleetConfigFromFramework(context.Background(), providerConfig, kibanaCfg)

	require.False(t, diags.HasError())
	require.Equal(t, "my-jwt-token", fleetCfg.BearerToken)
	require.Equal(t, "example.com/fleet", fleetCfg.URL)
	require.True(t, fleetCfg.Insecure)
}

func Test_newFleetConfigFromFramework_BearerTokenEnvOverride(t *testing.T) {
	os.Unsetenv("FLEET_ENDPOINT")
	os.Unsetenv("FLEET_USERNAME")
	os.Unsetenv("FLEET_PASSWORD")
	os.Unsetenv("FLEET_API_KEY")
	os.Unsetenv("FLEET_BEARER_TOKEN")
	os.Unsetenv("FLEET_CA_CERTS")

	t.Setenv("FLEET_BEARER_TOKEN", "env-jwt-token")

	kibanaCfg := kibanaOapiConfig{}
	providerConfig := ProviderConfiguration{
		Fleet: []FleetConnection{
			{
				BearerToken: types.StringValue("config-jwt-token"),
				Endpoint:    types.StringValue("example.com/fleet"),
				CACerts:     types.ListValueMust(types.StringType, []attr.Value{}),
			},
		},
	}

	fleetCfg, diags := newFleetConfigFromFramework(context.Background(), providerConfig, kibanaCfg)

	require.False(t, diags.HasError())
	require.Equal(t, "env-jwt-token", fleetCfg.BearerToken)
}

func fleetHeadersTestKibanaConnection() KibanaConnection {
	return KibanaConnection{
		Headers: types.MapValueMust(types.StringType, map[string]attr.Value{
			"X-Proxy-Token": types.StringValue("secret"),
		}),
		Endpoints: types.ListValueMust(types.StringType, []attr.Value{types.StringValue("https://kibana.example.com")}),
		CACerts:   types.ListNull(types.StringType),
	}
}

func Test_newFleetConfigFromFramework_nullHeaderElementSendsEmptyHeader(t *testing.T) {
	isolateConnectionEnv(t)

	providerConfig := ProviderConfiguration{
		Kibana: []KibanaConnection{fleetHeadersTestKibanaConnection()},
		Fleet: []FleetConnection{{
			Headers: types.MapValueMust(types.StringType, map[string]attr.Value{"X-Null": types.StringNull()}),
			CACerts: types.ListNull(types.StringType),
		}},
	}
	kibanaCfg, diags := newProviderKibanaOapiConfigFromFramework(context.Background(), providerConfig, baseConfig{})
	require.False(t, diags.HasError())
	fleetCfg, diags := newFleetConfigFromFramework(context.Background(), providerConfig, kibanaCfg)
	require.False(t, diags.HasError())
	require.Equal(t, map[string]string{"X-Null": ""}, fleetCfg.Headers)
}

func Test_newFleetConfigFromFramework_unknownHeaderElementSendsEmptyValue(t *testing.T) {
	isolateConnectionEnv(t)

	providerConfig := ProviderConfiguration{
		Kibana: []KibanaConnection{fleetHeadersTestKibanaConnection()},
		Fleet: []FleetConnection{{
			Headers: types.MapValueMust(types.StringType, map[string]attr.Value{"X-Unknown": types.StringUnknown()}),
			CACerts: types.ListNull(types.StringType),
		}},
	}
	kibanaCfg, diags := newProviderKibanaOapiConfigFromFramework(context.Background(), providerConfig, baseConfig{})
	require.False(t, diags.HasError())
	fleetCfg, diags := newFleetConfigFromFramework(context.Background(), providerConfig, kibanaCfg)
	// Same behavior as the Kibana block: an unknown element decodes to an empty value, not an error.
	require.False(t, diags.HasError())
	require.Equal(t, map[string]string{"X-Unknown": ""}, fleetCfg.Headers)
}

func Test_newFleetConfigFromFramework_fleetHeadersNotAppliedToKibanaConfig(t *testing.T) {
	isolateConnectionEnv(t)

	// A fleet-only provider: Kibana inherits the Fleet endpoint but never the Fleet headers.
	providerConfig := ProviderConfiguration{
		Fleet: []FleetConnection{{
			Endpoint: types.StringValue("https://fleet.example.com"),
			Headers:  types.MapValueMust(types.StringType, map[string]attr.Value{"X-Fleet": types.StringValue("f")}),
			CACerts:  types.ListNull(types.StringType),
		}},
	}
	kibanaCfg, diags := newProviderKibanaOapiConfigFromFramework(context.Background(), providerConfig, baseConfig{})
	require.False(t, diags.HasError())
	require.Equal(t, "https://fleet.example.com", kibanaCfg.URL)
	require.Nil(t, kibanaCfg.Headers)

	fleetCfg, diags := newFleetConfigFromFramework(context.Background(), providerConfig, kibanaCfg)
	require.False(t, diags.HasError())
	require.Equal(t, map[string]string{"X-Fleet": "f"}, fleetCfg.Headers)
}

func Test_newFleetConfigFromFramework_explicitEndpointKeepsCredentialInheritance(t *testing.T) {
	isolateConnectionEnv(t)

	kibana := fleetHeadersTestKibanaConnection()
	kibana.APIKey = types.StringValue("kibana-key")
	kibana.Insecure = types.BoolValue(true)
	providerConfig := ProviderConfiguration{
		Kibana: []KibanaConnection{kibana},
		Fleet: []FleetConnection{{
			Endpoint: types.StringValue("https://fleet.example.com"),
			CACerts:  types.ListNull(types.StringType),
		}},
	}
	kibanaCfg, diags := newProviderKibanaOapiConfigFromFramework(context.Background(), providerConfig, baseConfig{})
	require.False(t, diags.HasError())
	fleetCfg, diags := newFleetConfigFromFramework(context.Background(), providerConfig, kibanaCfg)
	require.False(t, diags.HasError())
	require.Nil(t, fleetCfg.Headers)
	require.Equal(t, "kibana-key", fleetCfg.APIKey)
	require.True(t, fleetCfg.Insecure)
	require.Equal(t, "https://fleet.example.com", fleetCfg.URL)
}

func Test_newFleetConfigFromFramework_providerLevelFleetEndpointEnv(t *testing.T) {
	isolateConnectionEnv(t)
	kibanaHeaders := map[string]string{"X-Proxy-Token": "secret"}

	tests := []struct {
		name        string
		setEnv      bool
		envValue    string
		wantHeaders map[string]string
	}{
		{name: "FLEET_ENDPOINT non-empty without fleet block clears", setEnv: true, envValue: "https://fleet.example.com"},
		{name: "empty FLEET_ENDPOINT inherits", setEnv: true, envValue: "", wantHeaders: kibanaHeaders},
		{name: "absent FLEET_ENDPOINT inherits", wantHeaders: kibanaHeaders},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.setEnv {
				t.Setenv("FLEET_ENDPOINT", tt.envValue)
			}
			providerConfig := ProviderConfiguration{Kibana: []KibanaConnection{fleetHeadersTestKibanaConnection()}}
			kibanaCfg, diags := newProviderKibanaOapiConfigFromFramework(context.Background(), providerConfig, baseConfig{})
			require.False(t, diags.HasError())
			fleetCfg, diags := newFleetConfigFromFramework(context.Background(), providerConfig, kibanaCfg)
			require.False(t, diags.HasError())
			require.Equal(t, tt.wantHeaders, fleetCfg.Headers)
		})
	}
}
