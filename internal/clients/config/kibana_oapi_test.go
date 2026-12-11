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
	"reflect"
	"testing"

	kibanaoapi "github.com/elastic/terraform-provider-elasticstack/internal/clients/kibanaoapi"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	fwdiags "github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func TestNewFromFramework_providerKibanaHeadersReachRequest(t *testing.T) {
	receivedHeaders := make(chan http.Header, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedHeaders <- r.Header.Clone()
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)
	t.Setenv(PreferConfiguredKibanaEndpointEnvVar, "true")

	providerConfig := ProviderConfiguration{
		Kibana: []KibanaConnection{
			{
				Headers: types.MapValueMust(types.StringType, map[string]attr.Value{
					" X-Proxy-Token ": types.StringValue(" secret "),
				}),
				Endpoints: types.ListValueMust(types.StringType, []attr.Value{
					types.StringValue(server.URL),
				}),
				CACerts: types.ListNull(types.StringType),
			},
		},
	}

	configuredClient, diags := NewFromFramework(context.Background(), providerConfig, "test")
	require.False(t, diags.HasError())
	kibanaClient, err := kibanaoapi.NewClient(*configuredClient.KibanaOapi)
	require.NoError(t, err)

	response, err := kibanaClient.HTTP.Get(kibanaClient.URL)
	require.NoError(t, err)
	t.Cleanup(func() { _ = response.Body.Close() })

	require.Equal(t, "secret", (<-receivedHeaders).Get("X-Proxy-Token"))
}

func TestKibanaConnection_headersUseSingleStringValues(t *testing.T) {
	headers, ok := reflect.TypeFor[KibanaConnection]().FieldByName("Headers")

	require.True(t, ok)
	require.Equal(t, reflect.TypeFor[types.Map](), headers.Type)
	require.Equal(t, "headers", headers.Tag.Get("tfsdk"))
}

func Test_newKibanaOapiConfigFromFramework_trimsHeaderWhitespace(t *testing.T) {
	providerConfig := ProviderConfiguration{
		Kibana: []KibanaConnection{
			{
				Headers: types.MapValueMust(types.StringType, map[string]attr.Value{
					" X-Proxy-Token ": types.StringValue(" secret "),
				}),
				Endpoints: types.ListNull(types.StringType),
				CACerts:   types.ListNull(types.StringType),
			},
		},
	}

	kibanaCfg, diags := newKibanaOapiConfigFromFramework(context.Background(), providerConfig, baseConfig{})

	require.False(t, diags.HasError())
	require.Equal(t, map[string]string{"X-Proxy-Token": "secret"}, kibanaCfg.Headers)
}

func Test_newKibanaOapiConfigFromFramework_rejectsReservedHeaderNamesCaseInsensitively(t *testing.T) {
	configuredNames := []string{
		"aUtHoRiZaTiOn",
		"AUTHORIZATION",
		"KbN-XsRf",
		"KBN-XSRF",
		"hOsT",
		"HOST",
		"cOnTeNt-LeNgTh",
		"CONTENT-LENGTH",
		"tRaNsFeR-EnCoDiNg",
		"TRANSFER-ENCODING",
		"tRaIlEr",
		"TRAILER",
	}

	for _, configuredName := range configuredNames {
		providerConfig := ProviderConfiguration{
			Kibana: []KibanaConnection{
				{
					Headers: types.MapValueMust(types.StringType, map[string]attr.Value{
						configuredName: types.StringValue("value"),
					}),
					Endpoints: types.ListNull(types.StringType),
					CACerts:   types.ListNull(types.StringType),
				},
			},
		}

		_, diags := newKibanaOapiConfigFromFramework(context.Background(), providerConfig, baseConfig{})

		require.Len(t, diags, 1)
		require.Contains(t, diags[0].Detail(), `"`+configuredName+`"`)
	}
}

func Test_newKibanaOapiConfigFromFramework_rejectsCaseInsensitiveDuplicateHeaderNames(t *testing.T) {
	const (
		firstConfiguredName  = "X-Proxy-Token"
		secondConfiguredName = "x-pRoXy-ToKeN"
	)
	providerConfig := ProviderConfiguration{
		Kibana: []KibanaConnection{
			{
				Headers: types.MapValueMust(types.StringType, map[string]attr.Value{
					firstConfiguredName:  types.StringValue("first"),
					secondConfiguredName: types.StringValue("second"),
				}),
				Endpoints: types.ListNull(types.StringType),
				CACerts:   types.ListNull(types.StringType),
			},
		},
	}

	_, diags := newKibanaOapiConfigFromFramework(context.Background(), providerConfig, baseConfig{})

	require.Len(t, diags, 1)
	require.Contains(t, diags[0].Detail(), `"`+firstConfiguredName+`"`)
	require.Contains(t, diags[0].Detail(), `"`+secondConfiguredName+`"`)
}

func Test_newKibanaOapiConfigFromFramework_reportsCaseInsensitiveDuplicateHeaderNamesDeterministically(t *testing.T) {
	providerConfig := ProviderConfiguration{
		Kibana: []KibanaConnection{
			{
				Headers: types.MapValueMust(types.StringType, map[string]attr.Value{
					"X-PROXY-TOKEN": types.StringValue("first"),
					"X-Proxy-Token": types.StringValue("second"),
					"x-proxy-token": types.StringValue("third"),
				}),
				Endpoints: types.ListNull(types.StringType),
				CACerts:   types.ListNull(types.StringType),
			},
		},
	}

	_, diags := newKibanaOapiConfigFromFramework(context.Background(), providerConfig, baseConfig{})

	require.Len(t, diags, 2)
	require.Equal(t, `Headers "X-PROXY-TOKEN" and "X-Proxy-Token" differ only by case and cannot both be configured.`, diags[0].Detail())
	require.Equal(t, `Headers "X-PROXY-TOKEN" and "x-proxy-token" differ only by case and cannot both be configured.`, diags[1].Detail())
}

func Test_newKibanaOapiConfigFromFramework_preservesNilHeadersForOmittedNullAndEmptyMaps(t *testing.T) {
	tests := []struct {
		name           string
		providerConfig ProviderConfiguration
	}{
		{
			name: "omitted",
		},
		{
			name: "null",
			providerConfig: ProviderConfiguration{
				Kibana: []KibanaConnection{
					{
						Headers:   types.MapNull(types.StringType),
						Endpoints: types.ListNull(types.StringType),
						CACerts:   types.ListNull(types.StringType),
					},
				},
			},
		},
		{
			name: "empty",
			providerConfig: ProviderConfiguration{
				Kibana: []KibanaConnection{
					{
						Headers:   types.MapValueMust(types.StringType, map[string]attr.Value{}),
						Endpoints: types.ListNull(types.StringType),
						CACerts:   types.ListNull(types.StringType),
					},
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			kibanaCfg, diags := newKibanaOapiConfigFromFramework(context.Background(), tt.providerConfig, baseConfig{})

			require.False(t, diags.HasError())
			require.Nil(t, kibanaCfg.Headers)
		})
	}
}

func kibanaMultipleAuthWarningDiag() fwdiags.Diagnostics {
	var d fwdiags.Diagnostics
	addMultipleAuthWarning(&d, "Kibana", "environment variables")
	return d
}

func Test_newKibanaOapiConfigFromFramework(t *testing.T) {
	type args struct {
		baseCfg        baseConfig
		providerConfig ProviderConfiguration
		expectedConfig kibanaOapiConfig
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
				baseCfg := baseConfig{
					Username: "elastic",
					Password: "changeme",
				}

				return args{
					baseCfg:        baseCfg,
					providerConfig: ProviderConfiguration{},
					expectedConfig: baseCfg.toKibanaOapiConfig(),
				}
			},
		},
		{
			name: "should use the provided config options",
			args: func() args {
				baseCfg := baseConfig{
					Username: "elastic",
					Password: "changeme",
				}

				return args{
					baseCfg: baseCfg,
					providerConfig: ProviderConfiguration{
						Kibana: []KibanaConnection{
							{
								Username: types.StringValue("kibana"),
								Password: types.StringValue("baltic"),
								Endpoints: types.ListValueMust(types.StringType, []attr.Value{
									types.StringValue("example.com/kibana"),
								}),
								CACerts: types.ListValueMust(types.StringType, []attr.Value{
									types.StringValue("internal"),
									types.StringValue("lets_decrypt"),
								}),
								Insecure: types.BoolValue(false),
							},
						},
					},
					expectedConfig: kibanaOapiConfig{
						URL:      "example.com/kibana",
						Username: "kibana",
						Password: "baltic",
						CACerts:  []string{"internal", "lets_decrypt"},
						Insecure: false,
					},
				}
			},
		},
		{
			name: "should use api_key when provided in config options",
			args: func() args {
				baseCfg := baseConfig{
					APIKey: "test",
				}

				return args{
					baseCfg: baseCfg,
					providerConfig: ProviderConfiguration{
						Kibana: []KibanaConnection{
							{
								APIKey: types.StringValue("test"),
								Endpoints: types.ListValueMust(types.StringType, []attr.Value{
									types.StringValue("example.com/kibana"),
								}),
								CACerts:  types.ListValueMust(types.StringType, []attr.Value{}),
								Insecure: types.BoolValue(true),
							},
						},
					},
					expectedConfig: kibanaOapiConfig{
						URL:      "example.com/kibana",
						APIKey:   "test",
						Insecure: true,
					},
				}
			},
		},
		{
			name: "should prefer environment variables",
			args: func() args {
				baseCfg := baseConfig{
					Username: "elastic",
					Password: "changeme",
				}

				return args{
					baseCfg: baseCfg,
					providerConfig: ProviderConfiguration{
						Kibana: []KibanaConnection{
							{
								Username: types.StringValue("kibana"),
								Password: types.StringValue("baltic"),
								Endpoints: types.ListValueMust(types.StringType, []attr.Value{
									types.StringValue("example.com/kibana"),
								}),
								CACerts: types.ListValueMust(types.StringType, []attr.Value{
									types.StringValue("internal"),
									types.StringValue("lets_decrypt"),
								}),
								Insecure: types.BoolValue(true),
							},
						},
					},
					env: map[string]string{
						"KIBANA_ENDPOINT": "example.com/cabana",
						"KIBANA_USERNAME": "elastic",
						"KIBANA_PASSWORD": "thin-lines",
						"KIBANA_INSECURE": "false",
						"KIBANA_CA_CERTS": "black,sea",
					},
					expectedConfig: kibanaOapiConfig{
						URL:      "example.com/cabana",
						Username: "elastic",
						Password: "thin-lines",
						CACerts:  []string{"black", "sea"},
						Insecure: false,
					},
				}
			},
		},
		{
			name: "should keep configured endpoint when explicitly requested",
			args: func() args {
				baseCfg := baseConfig{
					Username: "elastic",
					Password: "changeme",
				}

				return args{
					baseCfg: baseCfg,
					providerConfig: ProviderConfiguration{
						Kibana: []KibanaConnection{
							{
								Endpoints: types.ListValueMust(types.StringType, []attr.Value{
									types.StringValue("example.com/kibana"),
								}),
								CACerts:  types.ListValueMust(types.StringType, []attr.Value{}),
								Insecure: types.BoolValue(false),
							},
						},
					},
					env: map[string]string{
						"KIBANA_ENDPOINT":                    "example.com/cabana",
						PreferConfiguredKibanaEndpointEnvVar: "true",
					},
					expectedConfig: kibanaOapiConfig{
						URL:      "example.com/kibana",
						Username: "elastic",
						Password: "changeme",
					},
				}
			},
		},
		{
			name: "ES APIKey + Kibana username/password clears inherited APIKey",
			args: func() args {
				return args{
					baseCfg: baseConfig{APIKey: "es-key"},
					providerConfig: ProviderConfiguration{
						Kibana: []KibanaConnection{
							{
								Username:  types.StringValue("kibana-user"),
								Password:  types.StringValue("kibana-pass"),
								Endpoints: types.ListValueMust(types.StringType, []attr.Value{}),
								CACerts:   types.ListValueMust(types.StringType, []attr.Value{}),
							},
						},
					},
					expectedConfig: kibanaOapiConfig{
						Username: "kibana-user",
						Password: "kibana-pass",
						APIKey:   "",
					},
				}
			},
		},
		{
			name: "ES APIKey + Kibana APIKey clears inherited BasicAuth",
			args: func() args {
				return args{
					baseCfg: baseConfig{
						Username: "elastic",
						Password: "changeme",
					},
					providerConfig: ProviderConfiguration{
						Kibana: []KibanaConnection{
							{
								APIKey:    types.StringValue("kibana-key"),
								Endpoints: types.ListValueMust(types.StringType, []attr.Value{}),
								CACerts:   types.ListValueMust(types.StringType, []attr.Value{}),
							},
						},
					},
					expectedConfig: kibanaOapiConfig{
						APIKey:   "kibana-key",
						Username: "",
						Password: "",
					},
				}
			},
		},
		{
			name: "ES APIKey with no Kibana block inherits APIKey unchanged",
			args: func() args {
				return args{
					baseCfg:        baseConfig{APIKey: "es-key"},
					providerConfig: ProviderConfiguration{},
					expectedConfig: kibanaOapiConfig{APIKey: "es-key"},
				}
			},
		},
		{
			name: "KIBANA_PASSWORD env + provider username preserves partial BasicAuth",
			args: func() args {
				return args{
					baseCfg: baseConfig{},
					providerConfig: ProviderConfiguration{
						Kibana: []KibanaConnection{
							{
								Username:  types.StringValue("provider-user"),
								Endpoints: types.ListValueMust(types.StringType, []attr.Value{}),
								CACerts:   types.ListValueMust(types.StringType, []attr.Value{}),
							},
						},
					},
					env: map[string]string{
						"KIBANA_PASSWORD": "env-pass",
					},
					expectedConfig: kibanaOapiConfig{
						Username: "provider-user",
						Password: "env-pass",
						APIKey:   "",
					},
				}
			},
		},
		{
			name: "KIBANA_API_KEY env overrides provider BasicAuth",
			args: func() args {
				return args{
					baseCfg: baseConfig{},
					providerConfig: ProviderConfiguration{
						Kibana: []KibanaConnection{
							{
								Username:  types.StringValue("provider-user"),
								Password:  types.StringValue("provider-pass"),
								Endpoints: types.ListValueMust(types.StringType, []attr.Value{}),
								CACerts:   types.ListValueMust(types.StringType, []attr.Value{}),
							},
						},
					},
					env: map[string]string{
						"KIBANA_API_KEY": "env-key",
					},
					expectedConfig: kibanaOapiConfig{
						APIKey:   "env-key",
						Username: "",
						Password: "",
					},
				}
			},
		},
		{
			name: "env-level conflict KIBANA_API_KEY + KIBANA_USERNAME emits warning",
			args: func() args {
				return args{
					baseCfg:        baseConfig{},
					providerConfig: ProviderConfiguration{},
					env: map[string]string{
						"KIBANA_API_KEY":  "env-key",
						"KIBANA_USERNAME": "env-user",
					},
					expectedConfig: kibanaOapiConfig{
						APIKey:   "env-key",
						Username: "env-user",
					},
					expectedDiags: kibanaMultipleAuthWarningDiag(),
				}
			},
		},
		{
			name: "exactly one auth method emits no warning",
			args: func() args {
				return args{
					baseCfg: baseConfig{
						Username: "elastic",
						Password: "changeme",
					},
					providerConfig: ProviderConfiguration{},
					expectedConfig: kibanaOapiConfig{
						Username: "elastic",
						Password: "changeme",
					},
				}
			},
		},
		{
			name: "KIBANA_BEARER_TOKEN env overrides provider BasicAuth",
			args: func() args {
				return args{
					baseCfg: baseConfig{},
					providerConfig: ProviderConfiguration{
						Kibana: []KibanaConnection{
							{
								Username:  types.StringValue("provider-user"),
								Password:  types.StringValue("provider-pass"),
								Endpoints: types.ListValueMust(types.StringType, []attr.Value{}),
								CACerts:   types.ListValueMust(types.StringType, []attr.Value{}),
							},
						},
					},
					env: map[string]string{
						"KIBANA_BEARER_TOKEN": "env-token",
					},
					expectedConfig: kibanaOapiConfig{
						BearerToken: "env-token",
						Username:    "",
						Password:    "",
					},
				}
			},
		},
		{
			name: "Kibana block with only username clears inherited APIKey",
			args: func() args {
				return args{
					baseCfg: baseConfig{APIKey: "es-key"},
					providerConfig: ProviderConfiguration{
						Kibana: []KibanaConnection{
							{
								Username:  types.StringValue("kibana-user"),
								Endpoints: types.ListValueMust(types.StringType, []attr.Value{}),
								CACerts:   types.ListValueMust(types.StringType, []attr.Value{}),
							},
						},
					},
					expectedConfig: kibanaOapiConfig{
						Username: "kibana-user",
						APIKey:   "",
						Password: "",
					},
				}
			},
		},
		// Kibana block sets only password (no username) → not a valid basic-auth
		// intent; inherited ES APIKey must NOT be wiped, otherwise the client ends up
		// with no working auth at all.
		{
			name: "Kibana block with only password preserves inherited APIKey",
			args: func() args {
				return args{
					baseCfg: baseConfig{APIKey: "es-key"},
					providerConfig: ProviderConfiguration{
						Kibana: []KibanaConnection{
							{
								Password:  types.StringValue("orphan-pass"),
								Endpoints: types.ListValueMust(types.StringType, []attr.Value{}),
								CACerts:   types.ListValueMust(types.StringType, []attr.Value{}),
							},
						},
					},
					expectedConfig: kibanaOapiConfig{
						APIKey:   "es-key",
						Password: "orphan-pass",
					},
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			os.Unsetenv("KIBANA_USERNAME")
			os.Unsetenv("KIBANA_PASSWORD")
			os.Unsetenv("KIBANA_API_KEY")
			os.Unsetenv("KIBANA_BEARER_TOKEN")
			os.Unsetenv("KIBANA_ENDPOINT")
			os.Unsetenv("KIBANA_CA_CERTS")
			os.Unsetenv("KIBANA_INSECURE")
			os.Unsetenv(PreferConfiguredKibanaEndpointEnvVar)

			args := tt.args()

			for key, val := range args.env {
				t.Setenv(key, val)
			}

			kibanaCfg, diags := newKibanaOapiConfigFromFramework(context.Background(), args.providerConfig, args.baseCfg)

			require.Equal(t, args.expectedConfig, kibanaCfg)
			require.Equal(t, args.expectedDiags, diags)
		})
	}
}

func Test_newKibanaOapiConfigFromFramework_doesNotApplyFleetFallback(t *testing.T) {
	os.Unsetenv("KIBANA_ENDPOINT")

	cfg := ProviderConfiguration{
		Fleet: []FleetConnection{
			{
				Endpoint: types.StringValue("https://fleet.example.com"),
				APIKey:   types.StringValue("F-KEY"),
				CACerts:  types.ListValueMust(types.StringType, []attr.Value{}),
			},
		},
	}

	kibanaCfg, diags := newKibanaOapiConfigFromFramework(context.Background(), cfg, baseConfig{})

	require.False(t, diags.HasError())
	require.Empty(t, kibanaCfg.URL)
	require.Empty(t, kibanaCfg.APIKey)
}

func Test_newProviderKibanaOapiConfigFromFramework_fleetBlockFallback(t *testing.T) {
	type args struct {
		baseCfg        baseConfig
		providerConfig ProviderConfiguration
		expectedConfig kibanaOapiConfig
		env            map[string]string
	}

	tests := []struct {
		name string
		args func() args
	}{
		{
			name: "fleet endpoint only inherits into kibana_oapi URL",
			args: func() args {
				return args{
					providerConfig: ProviderConfiguration{
						Fleet: []FleetConnection{
							{
								Endpoint: types.StringValue("https://fleet.example.com"),
								CACerts:  types.ListValueMust(types.StringType, []attr.Value{}),
							},
						},
					},
					expectedConfig: kibanaOapiConfig{
						URL: "https://fleet.example.com",
					},
				}
			},
		},
		{
			name: "kibana endpoints with fleet api_key uses both blocks field-by-field",
			args: func() args {
				return args{
					providerConfig: ProviderConfiguration{
						Kibana: []KibanaConnection{
							{
								Endpoints: types.ListValueMust(types.StringType, []attr.Value{
									types.StringValue("https://kibana.example.com"),
								}),
								CACerts:  types.ListValueMust(types.StringType, []attr.Value{}),
								Insecure: types.BoolValue(false),
							},
						},
						Fleet: []FleetConnection{
							{
								APIKey:  types.StringValue("F-KEY"),
								CACerts: types.ListValueMust(types.StringType, []attr.Value{}),
							},
						},
					},
					expectedConfig: kibanaOapiConfig{
						URL:      "https://kibana.example.com",
						APIKey:   "F-KEY",
						Insecure: false,
					},
				}
			},
		},
		{
			name: "KIBANA_ENDPOINT env override wins over fleet-block URL fallback",
			args: func() args {
				return args{
					providerConfig: ProviderConfiguration{
						Fleet: []FleetConnection{
							{
								Endpoint: types.StringValue("https://fleet.example.com"),
								CACerts:  types.ListValueMust(types.StringType, []attr.Value{}),
							},
						},
					},
					env: map[string]string{
						"KIBANA_ENDPOINT": "https://env.example.com",
					},
					expectedConfig: kibanaOapiConfig{
						URL: "https://env.example.com",
					},
				}
			},
		},
		{
			name: "prefer configured kibana endpoint keeps kibana URL over env when both kibana and fleet blocks set URL sources",
			args: func() args {
				return args{
					providerConfig: ProviderConfiguration{
						Kibana: []KibanaConnection{
							{
								Endpoints: types.ListValueMust(types.StringType, []attr.Value{
									types.StringValue("https://kibana.example.com"),
								}),
								CACerts:  types.ListValueMust(types.StringType, []attr.Value{}),
								Insecure: types.BoolValue(false),
							},
						},
						Fleet: []FleetConnection{
							{
								Endpoint: types.StringValue("https://fleet.example.com"),
								CACerts:  types.ListValueMust(types.StringType, []attr.Value{}),
							},
						},
					},
					env: map[string]string{
						"KIBANA_ENDPOINT":                    "https://env.example.com",
						PreferConfiguredKibanaEndpointEnvVar: "true",
					},
					expectedConfig: kibanaOapiConfig{
						URL: "https://kibana.example.com",
					},
				}
			},
		},
		{
			name: "fleet-only URL with prefer configured and KIBANA_ENDPOINT env uses env URL",
			args: func() args {
				return args{
					providerConfig: ProviderConfiguration{
						Fleet: []FleetConnection{
							{
								Endpoint: types.StringValue("https://fleet.example.com"),
								CACerts:  types.ListValueMust(types.StringType, []attr.Value{}),
							},
						},
					},
					env: map[string]string{
						"KIBANA_ENDPOINT":                    "https://env.example.com",
						PreferConfiguredKibanaEndpointEnvVar: "true",
					},
					expectedConfig: kibanaOapiConfig{
						URL: "https://env.example.com",
					},
				}
			},
		},
		{
			name: "kibana insecure unset inherits fleet insecure true",
			args: func() args {
				return args{
					providerConfig: ProviderConfiguration{
						Kibana: []KibanaConnection{
							{
								Endpoints: types.ListValueMust(types.StringType, []attr.Value{
									types.StringValue("https://kibana.example.com"),
								}),
								CACerts:  types.ListValueMust(types.StringType, []attr.Value{}),
								Insecure: types.BoolNull(),
							},
						},
						Fleet: []FleetConnection{
							{
								Insecure: types.BoolValue(true),
								CACerts:  types.ListValueMust(types.StringType, []attr.Value{}),
							},
						},
					},
					expectedConfig: kibanaOapiConfig{
						URL:      "https://kibana.example.com",
						Insecure: true,
					},
				}
			},
		},
		{
			name: "kibana insecure false is not overridden by fleet insecure true",
			args: func() args {
				return args{
					providerConfig: ProviderConfiguration{
						Kibana: []KibanaConnection{
							{
								Endpoints: types.ListValueMust(types.StringType, []attr.Value{
									types.StringValue("https://kibana.example.com"),
								}),
								CACerts:  types.ListValueMust(types.StringType, []attr.Value{}),
								Insecure: types.BoolValue(false),
							},
						},
						Fleet: []FleetConnection{
							{
								Insecure: types.BoolValue(true),
								CACerts:  types.ListValueMust(types.StringType, []attr.Value{}),
							},
						},
					},
					expectedConfig: kibanaOapiConfig{
						URL:      "https://kibana.example.com",
						Insecure: false,
					},
				}
			},
		},
		{
			name: "fleet-only insecure true inherits into kibana_oapi",
			args: func() args {
				return args{
					providerConfig: ProviderConfiguration{
						Fleet: []FleetConnection{
							{
								Endpoint: types.StringValue("https://fleet.example.com"),
								Insecure: types.BoolValue(true),
								CACerts:  types.ListValueMust(types.StringType, []attr.Value{}),
							},
						},
					},
					expectedConfig: kibanaOapiConfig{
						URL:      "https://fleet.example.com",
						Insecure: true,
					},
				}
			},
		},
		{
			name: "fleet-only username and password inherit into kibana_oapi",
			args: func() args {
				return args{
					providerConfig: ProviderConfiguration{
						Fleet: []FleetConnection{
							{
								Username: types.StringValue("fleet-user"),
								Password: types.StringValue("fleet-pass"),
								Endpoint: types.StringValue("https://fleet.example.com"),
								CACerts:  types.ListValueMust(types.StringType, []attr.Value{}),
							},
						},
					},
					expectedConfig: kibanaOapiConfig{
						URL:      "https://fleet.example.com",
						Username: "fleet-user",
						Password: "fleet-pass",
					},
				}
			},
		},
		{
			name: "fleet-only bearer token inherits into kibana_oapi",
			args: func() args {
				return args{
					providerConfig: ProviderConfiguration{
						Fleet: []FleetConnection{
							{
								BearerToken: types.StringValue("fleet-jwt"),
								Endpoint:    types.StringValue("https://fleet.example.com"),
								CACerts:     types.ListValueMust(types.StringType, []attr.Value{}),
							},
						},
					},
					expectedConfig: kibanaOapiConfig{
						URL:         "https://fleet.example.com",
						BearerToken: "fleet-jwt",
					},
				}
			},
		},
		{
			name: "fleet-only ca_certs inherit into kibana_oapi",
			args: func() args {
				return args{
					providerConfig: ProviderConfiguration{
						Fleet: []FleetConnection{
							{
								Endpoint: types.StringValue("https://fleet.example.com"),
								CACerts: types.ListValueMust(types.StringType, []attr.Value{
									types.StringValue("fleet-ca-1"),
									types.StringValue("fleet-ca-2"),
								}),
							},
						},
					},
					expectedConfig: kibanaOapiConfig{
						URL:     "https://fleet.example.com",
						CACerts: []string{"fleet-ca-1", "fleet-ca-2"},
					},
				}
			},
		},
		{
			name: "kibana username with fleet password does not fill Password when Kibana has auth",
			args: func() args {
				return args{
					providerConfig: ProviderConfiguration{
						Kibana: []KibanaConnection{
							{
								Username: types.StringValue("kibana-user"),
								Endpoints: types.ListValueMust(types.StringType, []attr.Value{
									types.StringValue("https://kibana.example.com"),
								}),
								CACerts: types.ListValueMust(types.StringType, []attr.Value{}),
							},
						},
						Fleet: []FleetConnection{
							{
								Password: types.StringValue("fleet-pass"),
								CACerts:  types.ListValueMust(types.StringType, []attr.Value{}),
							},
						},
					},
					expectedConfig: kibanaOapiConfig{
						URL:      "https://kibana.example.com",
						Username: "kibana-user",
						Password: "",
					},
				}
			},
		},
		{
			name: "Kibana BasicAuth blocks Fleet APIKey fallback",
			args: func() args {
				return args{
					providerConfig: ProviderConfiguration{
						Kibana: []KibanaConnection{
							{
								Username:  types.StringValue("k"),
								Password:  types.StringValue("p"),
								Endpoints: types.ListValueMust(types.StringType, []attr.Value{}),
								CACerts:   types.ListValueMust(types.StringType, []attr.Value{}),
							},
						},
						Fleet: []FleetConnection{
							{
								APIKey:  types.StringValue("fleet-key"),
								CACerts: types.ListValueMust(types.StringType, []attr.Value{}),
							},
						},
					},
					expectedConfig: kibanaOapiConfig{
						Username: "k",
						Password: "p",
						APIKey:   "",
					},
				}
			},
		},
		{
			name: "Kibana APIKey blocks Fleet BasicAuth fallback",
			args: func() args {
				return args{
					baseCfg: baseConfig{APIKey: "es-key"},
					providerConfig: ProviderConfiguration{
						Fleet: []FleetConnection{
							{
								Username: types.StringValue("fleet-user"),
								Password: types.StringValue("fleet-pass"),
								CACerts:  types.ListValueMust(types.StringType, []attr.Value{}),
							},
						},
					},
					expectedConfig: kibanaOapiConfig{
						APIKey:   "es-key",
						Username: "",
						Password: "",
					},
				}
			},
		},
		{
			name: "Fleet BasicAuth fills Kibana when Kibana has no auth",
			args: func() args {
				return args{
					providerConfig: ProviderConfiguration{
						Fleet: []FleetConnection{
							{
								Username: types.StringValue("fleet-user"),
								Password: types.StringValue("fleet-pass"),
								CACerts:  types.ListValueMust(types.StringType, []attr.Value{}),
							},
						},
					},
					expectedConfig: kibanaOapiConfig{
						Username: "fleet-user",
						Password: "fleet-pass",
					},
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			os.Unsetenv("KIBANA_USERNAME")
			os.Unsetenv("KIBANA_PASSWORD")
			os.Unsetenv("KIBANA_API_KEY")
			os.Unsetenv("KIBANA_BEARER_TOKEN")
			os.Unsetenv("KIBANA_ENDPOINT")
			os.Unsetenv("KIBANA_CA_CERTS")
			os.Unsetenv("KIBANA_INSECURE")
			os.Unsetenv(PreferConfiguredKibanaEndpointEnvVar)

			args := tt.args()

			for key, val := range args.env {
				t.Setenv(key, val)
			}

			kibanaCfg, diags := newProviderKibanaOapiConfigFromFramework(context.Background(), args.providerConfig, args.baseCfg)

			require.False(t, diags.HasError())
			require.Equal(t, args.expectedConfig, kibanaCfg)
		})
	}
}

func TestFleetConnection_headersUseSingleStringValues(t *testing.T) {
	headers, ok := reflect.TypeFor[FleetConnection]().FieldByName("Headers")

	require.True(t, ok)
	require.Equal(t, reflect.TypeFor[types.Map](), headers.Type)
	require.Equal(t, "headers", headers.Tag.Get("tfsdk"))
}

func Test_validateConnectionHeaders_diagnosticSummaries(t *testing.T) {
	_, diags := validateConnectionHeaders(map[string]string{"Authorization": "x", "Host": "y"}, "Kibana")
	require.Len(t, diags, 2, "one diagnostic per reserved key")
	require.Equal(t, "Invalid Kibana custom header", diags[0].Summary())
	require.Equal(t, "Invalid Kibana custom header", diags[1].Summary())

	_, diags = validateConnectionHeaders(map[string]string{"X-A": "1", "x-a": "2", "X-a": "3"}, "Fleet")
	require.Len(t, diags, 2, "N-1 collision diagnostics")
	for _, d := range diags {
		require.Equal(t, "Invalid Fleet custom headers", d.Summary())
	}

	trimmed, diags := validateConnectionHeaders(map[string]string{" X-A ": " 1 "}, "Fleet")
	require.False(t, diags.HasError())
	require.Equal(t, map[string]string{"X-A": "1"}, trimmed)
}

func Test_newKibanaOapiConfigFromFramework_unknownHeaderElementSendsEmptyValue(t *testing.T) {
	providerConfig := ProviderConfiguration{
		Kibana: []KibanaConnection{{
			Headers:   types.MapValueMust(types.StringType, map[string]attr.Value{"X-Unknown": types.StringUnknown()}),
			Endpoints: types.ListNull(types.StringType),
			CACerts:   types.ListNull(types.StringType),
		}},
	}
	cfg, diags := newKibanaOapiConfigFromFramework(context.Background(), providerConfig, baseConfig{})
	require.False(t, diags.HasError())
	require.Equal(t, map[string]string{"X-Unknown": ""}, cfg.Headers)
}

func Test_newKibanaOapiConfigFromFramework_usesKibanaLabelAndSortedOrder(t *testing.T) {
	providerConfig := ProviderConfiguration{
		Kibana: []KibanaConnection{{
			Headers: types.MapValueMust(types.StringType, map[string]attr.Value{
				"Authorization": types.StringValue("x"),
				"X-PROXY-TOKEN": types.StringValue("1"),
				"X-Proxy-Token": types.StringValue("2"),
				"x-proxy-token": types.StringValue("3"),
			}),
			Endpoints: types.ListNull(types.StringType),
			CACerts:   types.ListNull(types.StringType),
		}},
	}
	_, diags := newKibanaOapiConfigFromFramework(context.Background(), providerConfig, baseConfig{})
	require.Len(t, diags, 3)
	require.Equal(t, "Invalid Kibana custom header", diags[0].Summary())
	require.Equal(t, "Invalid Kibana custom headers", diags[1].Summary())
	require.Equal(t, `Headers "X-PROXY-TOKEN" and "X-Proxy-Token" differ only by case and cannot both be configured.`, diags[1].Detail())
	require.Equal(t, "Invalid Kibana custom headers", diags[2].Summary())
	require.Equal(t, `Headers "X-PROXY-TOKEN" and "x-proxy-token" differ only by case and cannot both be configured.`, diags[2].Detail())
}
