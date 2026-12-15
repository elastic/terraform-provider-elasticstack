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
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

// TestNewFromFrameworkKibanaResource_usesKibanaConnectionOnly verifies that a
// resource-level kibana_connection is the sole source for the scoped client.
// Provider-level fleet blocks cannot reach this path; see also
// Test_newKibanaOapiConfigFromFramework_doesNotApplyFleetFallback.
func TestNewFromFrameworkKibanaResource_usesKibanaConnectionOnly(t *testing.T) {
	os.Unsetenv("KIBANA_ENDPOINT")
	os.Unsetenv("FLEET_ENDPOINT")

	kibanaConns := []KibanaConnection{
		{
			Endpoints: types.ListValueMust(types.StringType, []attr.Value{
				types.StringValue("https://override.example.com"),
			}),
			CACerts:  types.ListValueMust(types.StringType, []attr.Value{}),
			Insecure: types.BoolValue(false),
		},
	}

	client, diags := NewFromFrameworkKibanaResource(context.Background(), kibanaConns, "test")

	require.False(t, diags.HasError())
	require.NotNil(t, client)
	require.NotNil(t, client.KibanaOapi)
	require.Equal(t, "https://override.example.com", client.KibanaOapi.URL)
	require.Equal(t, "https://override.example.com", client.Fleet.URL)
}

func TestNewFromFrameworkKibanaResource_fleetInheritsKibanaConnectionHeaders(t *testing.T) {
	kibanaConns := []KibanaConnection{{
		Endpoints: types.ListValueMust(types.StringType, []attr.Value{types.StringValue("https://override.example.com")}),
		Headers:   types.MapValueMust(types.StringType, map[string]attr.Value{"X-Proxy-Token": types.StringValue("secret")}),
		CACerts:   types.ListValueMust(types.StringType, []attr.Value{}),
		Insecure:  types.BoolValue(false),
	}}

	t.Run("without FLEET_ENDPOINT", func(t *testing.T) {
		isolateConnectionEnv(t)
		client, diags := NewFromFrameworkKibanaResource(context.Background(), kibanaConns, "test")
		require.False(t, diags.HasError())
		require.Equal(t, map[string]string{"X-Proxy-Token": "secret"}, client.Fleet.Headers)
		require.Equal(t, map[string]string{"X-Proxy-Token": "secret"}, client.KibanaOapi.Headers)
	})

	t.Run("with FLEET_ENDPOINT", func(t *testing.T) {
		isolateConnectionEnv(t)
		t.Setenv("FLEET_ENDPOINT", "https://fleet.example.com")
		client, diags := NewFromFrameworkKibanaResource(context.Background(), kibanaConns, "test")
		require.False(t, diags.HasError())
		require.Nil(t, client.Fleet.Headers)
		require.Equal(t, map[string]string{"X-Proxy-Token": "secret"}, client.KibanaOapi.Headers)
	})
}

// TestNewFromFrameworkKibanaResource_envPrecedenceOverConnectionBlock pins that KIBANA_*
// environment variables override a configured kibana_connection block, except that
// KIBANA_ENDPOINT yields to a configured URL when
// TF_ELASTICSTACK_PREFER_CONFIGURED_KIBANA_ENDPOINT is true.
func TestNewFromFrameworkKibanaResource_envPrecedenceOverConnectionBlock(t *testing.T) {
	kibanaConns := []KibanaConnection{{
		Username:  types.StringValue("block-user"),
		Endpoints: types.ListValueMust(types.StringType, []attr.Value{types.StringValue("https://block.example.com")}),
		CACerts:   types.ListValueMust(types.StringType, []attr.Value{}),
		Insecure:  types.BoolValue(false),
	}}

	t.Run("KIBANA_ENDPOINT and KIBANA_USERNAME override the block", func(t *testing.T) {
		isolateConnectionEnv(t)
		t.Setenv("KIBANA_ENDPOINT", "https://env.example.com")
		t.Setenv("KIBANA_USERNAME", "env-user")
		client, diags := NewFromFrameworkKibanaResource(context.Background(), kibanaConns, "test")
		require.False(t, diags.HasError())
		require.Equal(t, "https://env.example.com", client.KibanaOapi.URL)
		require.Equal(t, "env-user", client.KibanaOapi.Username)
	})

	t.Run("prefer-configured keeps the block endpoint but credentials still override", func(t *testing.T) {
		isolateConnectionEnv(t)
		t.Setenv("KIBANA_ENDPOINT", "https://env.example.com")
		t.Setenv("KIBANA_USERNAME", "env-user")
		t.Setenv(PreferConfiguredKibanaEndpointEnvVar, "true")
		client, diags := NewFromFrameworkKibanaResource(context.Background(), kibanaConns, "test")
		require.False(t, diags.HasError())
		require.Equal(t, "https://block.example.com", client.KibanaOapi.URL)
		require.Equal(t, "env-user", client.KibanaOapi.Username)
	})
}
