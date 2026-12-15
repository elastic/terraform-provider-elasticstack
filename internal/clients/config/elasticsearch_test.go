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
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	fwdiags "github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/stretchr/testify/require"
)

func Test_newElasticsearchConfigFromFramework(t *testing.T) {
	type args struct {
		providerConfig   ProviderConfiguration
		base             baseConfig
		env              map[string]string
		expectedESConfig *elasticsearchConfig
		expectedDiags    fwdiags.Diagnostics
	}
	tests := []struct {
		name string
		args func() args
	}{
		{
			name: "should return nil if no config is specified",
			args: func() args {
				return args{
					providerConfig: ProviderConfiguration{},
				}
			},
		},
		{
			name: "should use the options set in config",
			args: func() args {
				base := baseConfig{
					Username: "elastic",
					Password: "changeme",
				}

				config := base.toElasticsearchConfig()
				config.config.Addresses = []string{"localhost", "example.com"}
				tlsConfig := config.ensureTLSClientConfig()
				tlsConfig.InsecureSkipVerify = true

				return args{
					providerConfig: ProviderConfiguration{
						Elasticsearch: []ElasticsearchConnection{
							{
								Endpoints: basetypes.NewListValueMust(
									basetypes.StringType{},
									[]attr.Value{
										basetypes.NewStringValue("localhost"),
										basetypes.NewStringValue("example.com"),
									},
								),
								Insecure: basetypes.NewBoolPointerValue(new(true)),
							},
						},
					},
					base:             base,
					expectedESConfig: &config,
				}
			},
		},
		{
			name: "should prefer config defined in environment variables",
			args: func() args {
				base := baseConfig{
					Username: "elastic",
					Password: "changeme",
				}

				config := base.toElasticsearchConfig()
				config.config.Addresses = []string{"127.0.0.1", "example.com/elastic"}
				tlsConfig := config.ensureTLSClientConfig()
				tlsConfig.InsecureSkipVerify = false

				return args{
					providerConfig: ProviderConfiguration{
						Elasticsearch: []ElasticsearchConnection{
							{
								Endpoints: basetypes.NewListValueMust(
									basetypes.StringType{},
									[]attr.Value{
										basetypes.NewStringValue("localhost"),
										basetypes.NewStringValue("example.com"),
									},
								),
								Insecure: basetypes.NewBoolPointerValue(new(true)),
							},
						},
					},
					env: map[string]string{
						"ELASTICSEARCH_ENDPOINTS": "127.0.0.1,example.com/elastic",
						"ELASTICSEARCH_INSECURE":  "false",
					},
					base:             base,
					expectedESConfig: &config,
				}
			},
		},
		{
			name: "should wire ca_fingerprint to CertificateFingerprint",
			args: func() args {
				base := baseConfig{
					Username: "elastic",
					Password: "changeme",
				}

				config := base.toElasticsearchConfig()
				config.config.CertificateFingerprint = "aabbccddeeff00112233445566778899aabbccddeeff00112233445566778899"

				return args{
					providerConfig: ProviderConfiguration{
						Elasticsearch: []ElasticsearchConnection{
							{
								Endpoints: basetypes.NewListNull(basetypes.StringType{}),
								Headers:   basetypes.NewMapNull(basetypes.StringType{}),
								CAFingerprint: basetypes.NewStringValue(
									"aabbccddeeff00112233445566778899aabbccddeeff00112233445566778899",
								),
							},
						},
					},
					base:             base,
					expectedESConfig: &config,
				}
			},
		},
		{
			name: "should prefer ELASTICSEARCH_CA_FINGERPRINT from environment",
			args: func() args {
				base := baseConfig{
					Username: "elastic",
					Password: "changeme",
				}

				config := base.toElasticsearchConfig()
				config.config.CertificateFingerprint = "env-fingerprint-value"

				return args{
					providerConfig: ProviderConfiguration{
						Elasticsearch: []ElasticsearchConnection{
							{
								Endpoints:     basetypes.NewListNull(basetypes.StringType{}),
								Headers:       basetypes.NewMapNull(basetypes.StringType{}),
								CAFingerprint: basetypes.NewStringValue("config-fingerprint-value"),
							},
						},
					},
					env: map[string]string{
						"ELASTICSEARCH_CA_FINGERPRINT": "env-fingerprint-value",
					},
					base:             base,
					expectedESConfig: &config,
				}
			},
		},
		{
			name: "should clear CACert when ELASTICSEARCH_CA_FINGERPRINT overrides ca_data",
			args: func() args {
				base := baseConfig{
					Username: "elastic",
					Password: "changeme",
				}

				config := base.toElasticsearchConfig()
				config.config.CertificateFingerprint = "env-fingerprint-value"

				return args{
					providerConfig: ProviderConfiguration{
						Elasticsearch: []ElasticsearchConnection{
							{
								Endpoints: basetypes.NewListNull(basetypes.StringType{}),
								Headers:   basetypes.NewMapNull(basetypes.StringType{}),
								CAData:    basetypes.NewStringValue("-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----"),
							},
						},
					},
					env: map[string]string{
						"ELASTICSEARCH_CA_FINGERPRINT": "env-fingerprint-value",
					},
					base:             base,
					expectedESConfig: &config,
				}
			},
		},
		{
			name: "should apply ELASTICSEARCH_CA_FINGERPRINT when config omits ca_fingerprint",
			args: func() args {
				base := baseConfig{
					Username: "elastic",
					Password: "changeme",
				}

				config := base.toElasticsearchConfig()
				config.config.CertificateFingerprint = "env-only-fingerprint"

				return args{
					providerConfig: ProviderConfiguration{
						Elasticsearch: []ElasticsearchConnection{
							{
								Endpoints: basetypes.NewListNull(basetypes.StringType{}),
								Headers:   basetypes.NewMapNull(basetypes.StringType{}),
							},
						},
					},
					env: map[string]string{
						"ELASTICSEARCH_CA_FINGERPRINT": "env-only-fingerprint",
					},
					base:             base,
					expectedESConfig: &config,
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			os.Unsetenv("ELASTICSEARCH_ENDPOINTS")
			os.Unsetenv("ELASTICSEARCH_INSECURE")
			os.Unsetenv("ELASTICSEARCH_BEARER_TOKEN")
			os.Unsetenv("ELASTICSEARCH_ES_CLIENT_AUTHENTICATION")
			os.Unsetenv("ELASTICSEARCH_CA_FINGERPRINT")

			args := tt.args()

			for key, val := range args.env {
				t.Setenv(key, val)
			}

			esConfig, diags := newElasticsearchConfigFromFramework(context.Background(), args.providerConfig, args.base)

			require.Equal(t, args.expectedESConfig, esConfig)
			require.Equal(t, args.expectedDiags, diags)
		})
	}
}

// Test_newElasticsearchConfigFromFramework_envOverridesConnectionBlock pins that environment
// variables take precedence over a configured elasticsearch_connection block.
func Test_newElasticsearchConfigFromFramework_envOverridesConnectionBlock(t *testing.T) {
	conn := ElasticsearchConnection{
		Username:  basetypes.NewStringValue("block-user"),
		Password:  basetypes.NewStringValue("block-pass"),
		Endpoints: basetypes.NewListValueMust(basetypes.StringType{}, []attr.Value{basetypes.NewStringValue("https://block.example.com")}),
		Headers:   basetypes.NewMapNull(basetypes.StringType{}),
	}
	providerConfig := ProviderConfiguration{Elasticsearch: []ElasticsearchConnection{conn}}

	resolve := func(t *testing.T) (baseConfig, *elasticsearchConfig) {
		t.Helper()
		base := newBaseConfigFromFramework(providerConfig, "test")
		esCfg, diags := newElasticsearchConfigFromFramework(context.Background(), providerConfig, base)
		require.False(t, diags.HasError())
		require.NotNil(t, esCfg)
		return base, esCfg
	}

	t.Run("without environment variables the block is used", func(t *testing.T) {
		unsetEnvironmentVariables(t, "ELASTICSEARCH_ENDPOINTS", "ELASTICSEARCH_USERNAME", "ELASTICSEARCH_PASSWORD")
		base, esCfg := resolve(t)
		require.Equal(t, "block-user", base.Username)
		require.Equal(t, "block-pass", base.Password)
		require.Equal(t, []string{"https://block.example.com"}, esCfg.config.Addresses)
	})

	t.Run("environment variables override the block", func(t *testing.T) {
		t.Setenv("ELASTICSEARCH_ENDPOINTS", "https://env.example.com")
		t.Setenv("ELASTICSEARCH_USERNAME", "env-user")
		unsetEnvironmentVariables(t, "ELASTICSEARCH_PASSWORD")
		base, esCfg := resolve(t)
		require.Equal(t, "env-user", base.Username)
		require.Equal(t, "block-pass", base.Password)
		require.Equal(t, []string{"https://env.example.com"}, esCfg.config.Addresses)
	})
}

func Test_newElasticsearchConfigFromFramework_envEndpointsSatisfyConnectionBlockWithoutEndpoints(t *testing.T) {
	providerConfig := ProviderConfiguration{Elasticsearch: []ElasticsearchConnection{{
		Endpoints: basetypes.NewListValueMust(basetypes.StringType{}, []attr.Value{}),
		Headers:   basetypes.NewMapNull(basetypes.StringType{}),
	}}}
	t.Setenv("ELASTICSEARCH_ENDPOINTS", "https://env.example.com")

	base := newBaseConfigFromFramework(providerConfig, "test")
	esCfg, diags := newElasticsearchConfigFromFramework(context.Background(), providerConfig, base)
	require.False(t, diags.HasError())
	require.NotNil(t, esCfg)
	require.Equal(t, []string{"https://env.example.com"}, esCfg.config.Addresses)
}

func Test_newElasticsearchConfigFromFramework_emptyEnvBearerTokenKeepsConfiguredToken(t *testing.T) {
	providerConfig := ProviderConfiguration{Elasticsearch: []ElasticsearchConnection{{
		BearerToken: basetypes.NewStringValue("block-token"),
		Endpoints:   basetypes.NewListValueMust(basetypes.StringType{}, []attr.Value{basetypes.NewStringValue("https://block.example.com")}),
		Headers:     basetypes.NewMapNull(basetypes.StringType{}),
	}}}
	t.Setenv("ELASTICSEARCH_BEARER_TOKEN", "")

	base := newBaseConfigFromFramework(providerConfig, "test")
	esCfg, diags := newElasticsearchConfigFromFramework(context.Background(), providerConfig, base)
	require.False(t, diags.HasError())
	require.NotNil(t, esCfg)
	require.Equal(t, "block-token", esCfg.bearerToken)
}
