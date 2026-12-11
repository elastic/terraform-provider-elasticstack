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

package clients

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/elastic/terraform-provider-elasticstack/internal/clients/config"
	goversion "github.com/hashicorp/go-version"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newTestFactory constructs a *ProviderClientFactory backed by a minimal
// test APIClient for use in unit tests.
func newTestFactory(t *testing.T) *ProviderClientFactory {
	t.Helper()
	return NewProviderClientFactory(newTestAPIClient(t))
}

// --- ConvertProviderDataToFactory ---

func TestConvertProviderDataToFactory_Nil(t *testing.T) {
	t.Parallel()
	factory, diags := ConvertProviderDataToFactory(nil)
	require.False(t, diags.HasError())
	assert.Nil(t, factory)
}

func TestConvertProviderDataToFactory_WrongType(t *testing.T) {
	t.Parallel()
	_, diags := ConvertProviderDataToFactory("unexpected-string")
	assert.True(t, diags.HasError())
}

func TestConvertProviderDataToFactory_Valid(t *testing.T) {
	t.Parallel()
	f := newTestFactory(t)
	result, diags := ConvertProviderDataToFactory(f)
	require.False(t, diags.HasError())
	assert.Same(t, f, result)
}

// --- ProviderClientFactory.GetKibanaClient (Framework) ---

// TestGetKibanaClient_EmptyList verifies that when kibana_connection is absent
// the factory returns a typed client derived from provider-level defaults.
func TestGetKibanaClient_EmptyList(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	factory := newTestFactory(t)

	emptyList, diags := types.ListValueFrom(ctx,
		types.ObjectType{AttrTypes: kibanaConnectionAttrTypes()},
		[]config.KibanaConnection{},
	)
	require.False(t, diags.HasError())

	scoped, diags := factory.GetKibanaClient(ctx, emptyList)
	require.False(t, diags.HasError())
	require.NotNil(t, scoped)

	// The scoped client must expose both Kibana OpenAPI and Fleet clients.
	require.NotNil(t, scoped.GetKibanaOapiClient())
	require.NotNil(t, scoped.GetFleetClient())
}

// TestGetKibanaClient_NullList verifies that a null kibana_connection is treated
// the same as an empty list (provider defaults are returned).
func TestGetKibanaClient_NullList(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	factory := newTestFactory(t)

	nullList := types.ListNull(types.ObjectType{AttrTypes: kibanaConnectionAttrTypes()})

	scoped, diags := factory.GetKibanaClient(ctx, nullList)
	require.False(t, diags.HasError())
	require.NotNil(t, scoped)
}

// TestGetKibanaClient_WithConnection verifies that when a kibana_connection block
// is present the factory returns a new typed scoped client with rebuilt clients.
func TestGetKibanaClient_WithConnection(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	factory := newTestFactory(t)

	conn := config.KibanaConnection{
		Username:    types.StringValue("kibana-user"),
		Password:    types.StringValue("kibana-pass"),
		APIKey:      types.StringValue(""),
		BearerToken: types.StringValue(""),
		Endpoints: types.ListValueMust(types.StringType, []attr.Value{
			types.StringValue("http://kibana.example.com:5601"),
		}),
		Headers:  types.MapNull(types.StringType),
		CACerts:  types.ListValueMust(types.StringType, []attr.Value{}),
		Insecure: types.BoolValue(false),
	}

	list, diags := types.ListValueFrom(ctx,
		types.ObjectType{AttrTypes: kibanaConnectionAttrTypes()},
		[]config.KibanaConnection{conn},
	)
	require.False(t, diags.HasError())

	scoped, diags := factory.GetKibanaClient(ctx, list)
	require.False(t, diags.HasError())
	require.NotNil(t, scoped)

	// The scoped client must expose Kibana-derived surfaces.
	require.NotNil(t, scoped.GetKibanaOapiClient())
	require.NotNil(t, scoped.GetFleetClient())
}

func TestGetKibanaClient_EntityLocalEmptyHeaders(t *testing.T) {
	scoped := newScopedClientFromFactoryWithHeaders(t, "http://kibana.example.com:5601", map[string]string{})
	require.NotNil(t, scoped)
}

func TestGetKibanaClient_EntityLocalHeadersReachKibanaRequest(t *testing.T) {
	receivedHeaders := make(chan http.Header, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedHeaders <- r.Header.Clone()
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)

	scoped := newScopedClientFromFactoryWithHeaders(t, server.URL, map[string]string{"X-Proxy-Token": "secret"})

	response, err := scoped.GetKibanaOapiClient().HTTP.Get(server.URL)
	require.NoError(t, err)
	t.Cleanup(func() { _ = response.Body.Close() })

	require.Equal(t, "secret", (<-receivedHeaders).Get("X-Proxy-Token"))
}

func TestGetKibanaClient_EntityLocalHeadersDoNotRequireMinimumVersion(t *testing.T) {
	receivedHeaders := make(chan http.Header, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedHeaders <- r.Header.Clone()
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"version":{"number":"7.17.0","build_flavor":"default"}}`)
	}))
	t.Cleanup(server.Close)

	scoped := newScopedClientFromFactoryWithHeaders(t, server.URL, map[string]string{"X-Proxy-Token": "secret"})

	response, err := scoped.GetKibanaOapiClient().HTTP.Get(server.URL + kibanaStatusPath)
	require.NoError(t, err)
	t.Cleanup(func() { _ = response.Body.Close() })
	require.Equal(t, "secret", (<-receivedHeaders).Get("X-Proxy-Token"))
}

func TestGetKibanaClient_EntityLocalHeadersTrimWhitespace(t *testing.T) {
	receivedHeaders := make(chan http.Header, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedHeaders <- r.Header.Clone()
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)

	scoped := newScopedClientFromFactoryWithHeaders(t, server.URL, map[string]string{" X-Proxy-Token ": " secret "})

	response, err := scoped.GetKibanaOapiClient().HTTP.Get(server.URL)
	require.NoError(t, err)
	t.Cleanup(func() { _ = response.Body.Close() })

	require.Equal(t, "secret", (<-receivedHeaders).Get("X-Proxy-Token"))
}

func TestGetKibanaClient_EntityLocalHeadersReachFleetRequest(t *testing.T) {
	t.Setenv("FLEET_ENDPOINT", "")
	require.NoError(t, os.Unsetenv("FLEET_ENDPOINT"))
	receivedHeaders := make(chan http.Header, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedHeaders <- r.Header.Clone()
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)

	scoped := newScopedClientFromFactoryWithHeaders(t, server.URL, map[string]string{"X-Proxy-Token": "secret"})

	fleetClient := scoped.GetFleetClient()
	response, err := fleetClient.HTTP.Get(fleetClient.URL)
	require.NoError(t, err)
	t.Cleanup(func() { _ = response.Body.Close() })

	require.Equal(t, "secret", (<-receivedHeaders).Get("X-Proxy-Token"))
}

func TestGetKibanaClient_EntityLocalHeadersDoNotReachFleetRequestWithExplicitFleetEndpoint(t *testing.T) {
	receivedHeaders := make(chan http.Header, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedHeaders <- r.Header.Clone()
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)
	t.Setenv("FLEET_ENDPOINT", server.URL)

	scoped := newScopedClientFromFactoryWithHeaders(t, server.URL, map[string]string{"X-Proxy-Token": "secret"})

	fleetClient := scoped.GetFleetClient()
	response, err := fleetClient.HTTP.Get(fleetClient.URL)
	require.NoError(t, err)
	t.Cleanup(func() { _ = response.Body.Close() })

	require.Empty(t, (<-receivedHeaders).Get("X-Proxy-Token"))
}

// --- ElasticsearchScopedClient version / flavor routing ---

// TestElasticsearchScopedClient_IsServerless_ViaFactory_Stateful verifies that
// IsServerless on a scoped client obtained from the factory routes through the
// Elasticsearch Info API and returns false for a stateful cluster.
func TestElasticsearchScopedClient_IsServerless_ViaFactory_Stateful(t *testing.T) {
	const serverVersion = "8.19.0"
	srv := newMockElasticsearchServer(serverVersion)
	defer srv.Close()

	scoped := newScopedElasticsearchClientFromFactory(t, srv.URL)

	isServerless, diags := scoped.IsServerless(context.Background())
	require.False(t, diags.HasError())
	assert.False(t, isServerless, "default build flavor must not be treated as serverless")
}

// TestElasticsearchScopedClient_IsServerless_ViaFactory_Serverless verifies that
// IsServerless returns true for a serverless cluster obtained via the factory.
func TestElasticsearchScopedClient_IsServerless_ViaFactory_Serverless(t *testing.T) {
	srv := newMockElasticsearchServerWithFlavor("8.19.0", ServerlessFlavor)
	defer srv.Close()

	scoped := newScopedElasticsearchClientFromFactory(t, srv.URL)

	isServerless, diags := scoped.IsServerless(context.Background())
	require.False(t, diags.HasError())
	assert.True(t, isServerless)
}

// TestElasticsearchScopedClient_EnforceMinVersion_ViaFactory_Stateful verifies that
// EnforceMinVersion on a scoped client obtained from the factory routes through
// the Elasticsearch Info API and evaluates stateful version gates.
func TestElasticsearchScopedClient_EnforceMinVersion_ViaFactory_Stateful(t *testing.T) {
	const serverVersion = "8.19.0"
	srv := newMockElasticsearchServer(serverVersion)
	defer srv.Close()

	scoped := newScopedElasticsearchClientFromFactory(t, srv.URL)

	minBelow, err := goversion.NewVersion("8.0.0")
	require.NoError(t, err)
	ok, diags := scoped.EnforceMinVersion(context.Background(), minBelow)
	require.False(t, diags.HasError())
	assert.True(t, ok, "8.19.0 must satisfy min 8.0.0")

	minAbove, err := goversion.NewVersion("9.0.0")
	require.NoError(t, err)
	ok, diags = scoped.EnforceMinVersion(context.Background(), minAbove)
	require.False(t, diags.HasError())
	assert.False(t, ok, "8.19.0 must not satisfy min 9.0.0")
}

// TestElasticsearchScopedClient_EnforceMinVersion_ViaFactory_ServerlessShortCircuit verifies that
// EnforceMinVersion always returns true for serverless Elasticsearch obtained via the factory.
func TestElasticsearchScopedClient_EnforceMinVersion_ViaFactory_ServerlessShortCircuit(t *testing.T) {
	srv := newMockElasticsearchServerWithFlavor("8.19.0", ServerlessFlavor)
	defer srv.Close()

	scoped := newScopedElasticsearchClientFromFactory(t, srv.URL)

	require.NotNil(t, scoped)
	ver, _ := goversion.NewVersion("99.0.0")
	ok, diags := scoped.EnforceMinVersion(context.Background(), ver)
	require.False(t, diags.HasError())
	assert.True(t, ok, "serverless must always satisfy any version gate")
}

// --- KibanaScopedClient version / flavor routing ---

// newScopedClientFromFactory creates a *KibanaScopedClient via the factory
// pointing at the given endpoint. TF_ELASTICSTACK_PREFER_CONFIGURED_KIBANA_ENDPOINT
// is set so environment variables cannot override the URL.
func newScopedClientFromFactory(t *testing.T, endpoint string) *KibanaScopedClient {
	t.Helper()
	return newScopedClientFromFactoryWithHeaders(t, endpoint, nil)
}

func newScopedClientFromFactoryWithHeaders(t *testing.T, endpoint string, headers map[string]string) *KibanaScopedClient {
	t.Helper()
	t.Setenv(config.PreferConfiguredKibanaEndpointEnvVar, "true")

	headerValues := make(map[string]attr.Value, len(headers))
	for name, value := range headers {
		headerValues[name] = types.StringValue(value)
	}
	headersValue := types.MapNull(types.StringType)
	if headers != nil {
		headersValue = types.MapValueMust(types.StringType, headerValues)
	}

	ctx := context.Background()
	factory := newTestFactory(t)
	conn := config.KibanaConnection{
		Username:    types.StringValue("kibana-user"),
		Password:    types.StringValue("kibana-pass"),
		APIKey:      types.StringValue(""),
		BearerToken: types.StringValue(""),
		Endpoints: types.ListValueMust(types.StringType, []attr.Value{
			types.StringValue(endpoint),
		}),
		Headers:  headersValue,
		CACerts:  types.ListValueMust(types.StringType, []attr.Value{}),
		Insecure: types.BoolValue(false),
	}
	list, diags := types.ListValueFrom(ctx,
		types.ObjectType{AttrTypes: kibanaConnectionAttrTypes()},
		[]config.KibanaConnection{conn},
	)
	require.False(t, diags.HasError())

	scoped, diags := factory.GetKibanaClient(ctx, list)
	require.False(t, diags.HasError())
	return scoped
}

// TestKibanaScopedClient_EnforceMinVersion_ViaFactory_Stateful verifies that
// EnforceMinVersion on a scoped client obtained from the factory routes through
// the Kibana status API (not Elasticsearch) and evaluates stateful version gates.
func TestKibanaScopedClient_EnforceMinVersion_ViaFactory_Stateful(t *testing.T) {
	const serverVersion = "8.19.0"
	srv := newMockKibanaServer(serverVersion)
	defer srv.Close()

	scoped := newScopedClientFromFactory(t, srv.URL)

	minBelow, err := goversion.NewVersion("8.0.0")
	require.NoError(t, err)
	ok, diags := scoped.EnforceMinVersion(context.Background(), minBelow)
	require.False(t, diags.HasError())
	assert.True(t, ok, "8.19.0 must satisfy min 8.0.0")

	minAbove, err := goversion.NewVersion("9.0.0")
	require.NoError(t, err)
	ok, diags = scoped.EnforceMinVersion(context.Background(), minAbove)
	require.False(t, diags.HasError())
	assert.False(t, ok, "8.19.0 must not satisfy min 9.0.0")
}

// TestKibanaScopedClient_EnforceMinVersion_ViaFactory_ServerlessShortCircuit verifies that
// EnforceMinVersion always returns true for serverless Kibana obtained via the factory.
func TestKibanaScopedClient_EnforceMinVersion_ViaFactory_ServerlessShortCircuit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == kibanaStatusPath {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"version":{"number":"8.19.0","build_flavor":"serverless"}}`)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	t.Setenv(config.PreferConfiguredKibanaEndpointEnvVar, "true")
	scoped := newScopedClientFromFactory(t, srv.URL)

	require.NotNil(t, scoped)
	// Any version gate must pass for serverless.
	ver, _ := goversion.NewVersion("99.0.0")
	ok, diags := scoped.EnforceMinVersion(context.Background(), ver)
	require.False(t, diags.HasError())
	assert.True(t, ok, "serverless must always satisfy any version gate")
}

func TestGetElasticsearchClient_ProviderDefaultEndpointsWithoutTypedClient(t *testing.T) {
	ctx := context.Background()
	factory := NewProviderClientFactory(&apiClient{
		version:     "unit-testing",
		esEndpoints: []string{"http://localhost:9200"},
	})

	emptyList, diags := types.ListValueFrom(ctx,
		types.ObjectType{AttrTypes: elasticsearchConnectionAttrTypes()},
		[]config.ElasticsearchConnection{},
	)
	require.False(t, diags.HasError())

	scoped, diags := factory.GetElasticsearchClient(ctx, emptyList)
	require.True(t, diags.HasError(), "factory must fail when ES endpoint is set but typed client is nil")
	assert.Nil(t, scoped)
	assert.Equal(t, "Elasticsearch client not found", diags[0].Summary())
}

func TestGetKibanaClient_ProviderDefaultKibanaEndpointWithoutInnerClient(t *testing.T) {
	ctx := context.Background()
	factory := NewProviderClientFactory(&apiClient{
		version:        "unit-testing",
		kibanaEndpoint: "http://localhost:5601",
	})

	emptyList, diags := types.ListValueFrom(ctx,
		types.ObjectType{AttrTypes: kibanaConnectionAttrTypes()},
		[]config.KibanaConnection{},
	)
	require.False(t, diags.HasError())

	scoped, diags := factory.GetKibanaClient(ctx, emptyList)
	require.True(t, diags.HasError(), "factory must fail when Kibana endpoint is set but OpenAPI client is nil")
	assert.Nil(t, scoped)
	assert.Equal(t, "kibanaoapi client not found", diags[0].Summary())
}

func TestGetKibanaClient_ProviderDefaultFleetEndpointWithoutInnerClient(t *testing.T) {
	ctx := context.Background()
	factory := NewProviderClientFactory(&apiClient{
		version:       "unit-testing",
		fleetEndpoint: "http://localhost:5601",
	})

	emptyList, diags := types.ListValueFrom(ctx,
		types.ObjectType{AttrTypes: kibanaConnectionAttrTypes()},
		[]config.KibanaConnection{},
	)
	require.False(t, diags.HasError())

	scoped, diags := factory.GetKibanaClient(ctx, emptyList)
	require.True(t, diags.HasError(), "factory must fail when Fleet endpoint is set but Fleet client is nil")
	assert.Nil(t, scoped)
	assert.Equal(t, "Fleet client not found", diags[0].Summary())
}

// --- Resource-level path regression tests (Tasks 2.3 / 2.4) ---

func TestGetElasticsearchClient_MultipleConnectionBlocks(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	factory := newTestFactory(t)

	conn := config.ElasticsearchConnection{
		Username: types.StringValue("elastic"),
		Password: types.StringValue("changeme"),
		Endpoints: types.ListValueMust(types.StringType, []attr.Value{
			types.StringValue("http://elasticsearch.example.com:9200"),
		}),
		Headers:  types.MapValueMust(types.StringType, map[string]attr.Value{}),
		Insecure: types.BoolValue(false),
	}

	list, diags := types.ListValueFrom(ctx,
		types.ObjectType{AttrTypes: elasticsearchConnectionAttrTypes()},
		[]config.ElasticsearchConnection{conn, conn},
	)
	require.False(t, diags.HasError())

	scoped, diags := factory.GetElasticsearchClient(ctx, list)
	require.True(t, diags.HasError(), "factory must reject multiple elasticsearch_connection blocks")
	assert.Nil(t, scoped)
	assert.Equal(t, "Invalid elasticsearch_connection", diags[0].Summary())
	assert.Equal(t, "At most one elasticsearch_connection block is allowed.", diags[0].Detail())
}

func TestGetKibanaClient_NilFactory(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	var f *ProviderClientFactory

	emptyList, diags := types.ListValueFrom(ctx,
		types.ObjectType{AttrTypes: kibanaConnectionAttrTypes()},
		[]config.KibanaConnection{},
	)
	require.False(t, diags.HasError())

	_, diags = f.GetKibanaClient(ctx, emptyList)
	assert.True(t, diags.HasError(), "GetKibanaClient on a nil factory must return an error diagnostic")
}

func TestGetKibanaClient_ResourceLevelBuildError(t *testing.T) {
	ctx := context.Background()
	factory := newTestFactory(t)

	conn := config.KibanaConnection{
		Username: types.StringValue("elastic"),
		Password: types.StringValue("changeme"),
		APIKey:   types.StringValue(""),
		Endpoints: types.ListValueMust(types.StringType, []attr.Value{
			types.StringValue("http://kibana.example.com:5601"),
		}),
		Headers: types.MapNull(types.StringType),
		CACerts: types.ListValueMust(types.StringType, []attr.Value{
			types.StringValue("/nonexistent/ca.pem"),
		}),
		Insecure: types.BoolValue(false),
	}

	list, diags := types.ListValueFrom(ctx,
		types.ObjectType{AttrTypes: kibanaConnectionAttrTypes()},
		[]config.KibanaConnection{conn},
	)
	require.False(t, diags.HasError())

	scoped, diags := factory.GetKibanaClient(ctx, list)
	require.True(t, diags.HasError(), "factory must surface kibana_connection build errors before endpoint validation")
	assert.Nil(t, scoped)
	assert.Equal(t, "Failed to build Kibana OpenAPI client", diags[0].Summary())
	assert.NotEqual(t, kibanaFleetClientNotConfiguredError, diags[0].Detail())
}

// --- Entity-local elasticsearch_connection with missing endpoint ---
// GetElasticsearchClient must fail at factory resolution when the connection
// block has no endpoints, matching the provider-default missing-endpoint path.

func TestGetElasticsearchClient_EntityLocalMissingEndpoint(t *testing.T) {
	// Prevent ELASTICSEARCH_ENDPOINTS env var from supplying a fallback endpoint.
	t.Setenv("ELASTICSEARCH_ENDPOINTS", "")

	ctx := context.Background()
	factory := newTestFactory(t)

	conn := config.ElasticsearchConnection{
		Username:               types.StringValue("elastic"),
		Password:               types.StringValue("changeme"),
		APIKey:                 types.StringValue(""),
		BearerToken:            types.StringValue(""),
		ESClientAuthentication: types.StringValue(""),
		// Endpoints intentionally empty.
		Endpoints: types.ListValueMust(types.StringType, []attr.Value{}),
		Headers:   types.MapValueMust(types.StringType, map[string]attr.Value{}),
		Insecure:  types.BoolValue(false),
		CAFile:    types.StringValue(""),
		CAData:    types.StringValue(""),
		CertFile:  types.StringValue(""),
		KeyFile:   types.StringValue(""),
		CertData:  types.StringValue(""),
		KeyData:   types.StringValue(""),
	}

	list, diags := types.ListValueFrom(ctx,
		types.ObjectType{AttrTypes: elasticsearchConnectionAttrTypes()},
		[]config.ElasticsearchConnection{conn},
	)
	require.False(t, diags.HasError())

	scoped, diags := factory.GetElasticsearchClient(ctx, list)
	require.True(t, diags.HasError(), "factory must fail when elasticsearch_connection has no endpoints")
	assert.Nil(t, scoped)
	assert.Equal(t, elasticsearchConnectionBlockNotConfiguredError, diags[0].Detail())
	assert.NotEqual(t, elasticsearchClientNotConfiguredError, diags[0].Detail())
	assert.Contains(t, diags[0].Detail(), "replaces")
	assert.NotContains(t, diags[0].Detail(), "elasticsearch.endpoints")
}

// --- Entity-local kibana_connection with missing endpoint ---
// GetKibanaClient must fail at factory resolution when the connection block
// has no endpoints, matching the provider-default missing-endpoint path.

func TestGetKibanaClient_EntityLocalMissingEndpoint(t *testing.T) {
	// Prevent KIBANA_ENDPOINT / FLEET_ENDPOINT env vars from supplying a fallback endpoint.
	t.Setenv("KIBANA_ENDPOINT", "")
	t.Setenv("FLEET_ENDPOINT", "")

	ctx := context.Background()
	factory := newTestFactory(t)

	conn := config.KibanaConnection{
		Username:    types.StringValue("elastic"),
		Password:    types.StringValue("changeme"),
		APIKey:      types.StringValue(""),
		BearerToken: types.StringValue(""),
		// Endpoints intentionally empty.
		Endpoints: types.ListValueMust(types.StringType, []attr.Value{}),
		Headers:   types.MapNull(types.StringType),
		CACerts:   types.ListValueMust(types.StringType, []attr.Value{}),
		Insecure:  types.BoolValue(false),
	}

	list, diags := types.ListValueFrom(ctx,
		types.ObjectType{AttrTypes: kibanaConnectionAttrTypes()},
		[]config.KibanaConnection{conn},
	)
	require.False(t, diags.HasError())

	scoped, diags := factory.GetKibanaClient(ctx, list)
	require.True(t, diags.HasError(), "factory must fail when kibana_connection has no endpoints")
	assert.Nil(t, scoped)
	assert.Equal(t, kibanaFleetConnectionBlockNotConfiguredError, diags[0].Detail())
	assert.NotEqual(t, kibanaFleetClientNotConfiguredError, diags[0].Detail())
	assert.Contains(t, diags[0].Detail(), "replaces")
	assert.NotContains(t, diags[0].Detail(), "kibana.endpoints")
	assert.NotContains(t, diags[0].Detail(), "fleet.endpoint")
}

// --- Task 4.3: factory-level endpoint validation and accessor smoke tests ---

func TestGetElasticsearchClient_ProviderDefaultMissingEndpoint(t *testing.T) {
	t.Setenv("ELASTICSEARCH_ENDPOINTS", "")

	ctx := context.Background()
	factory := NewProviderClientFactory(&apiClient{
		version:     "unit-testing",
		esEndpoints: []string{},
	})

	emptyList, diags := types.ListValueFrom(ctx,
		types.ObjectType{AttrTypes: elasticsearchConnectionAttrTypes()},
		[]config.ElasticsearchConnection{},
	)
	require.False(t, diags.HasError())

	scoped, diags := factory.GetElasticsearchClient(ctx, emptyList)
	require.True(t, diags.HasError(), "factory must fail when no ES endpoint is configured")
	assert.Nil(t, scoped)
	assert.Equal(t, elasticsearchClientNotConfiguredError, diags[0].Detail())
}

func TestGetKibanaClient_ProviderDefaultMissingEndpoint(t *testing.T) {
	t.Setenv("KIBANA_ENDPOINT", "")
	t.Setenv("FLEET_ENDPOINT", "")

	ctx := context.Background()
	factory := NewProviderClientFactory(&apiClient{version: "unit-testing"})

	emptyList, diags := types.ListValueFrom(ctx,
		types.ObjectType{AttrTypes: kibanaConnectionAttrTypes()},
		[]config.KibanaConnection{},
	)
	require.False(t, diags.HasError())

	scoped, diags := factory.GetKibanaClient(ctx, emptyList)
	require.True(t, diags.HasError(), "factory must fail when neither Kibana nor Fleet endpoint is configured")
	assert.Nil(t, scoped)
	assert.Equal(t, kibanaFleetClientNotConfiguredError, diags[0].Detail())
}

func TestGetKibanaClient_ProviderFleetEndpointOnly(t *testing.T) {
	t.Setenv("KIBANA_ENDPOINT", "")
	t.Setenv("FLEET_ENDPOINT", "")

	const fleetURL = "https://fleet-only.example.com"
	ctx := context.Background()
	factory, diags := NewProviderClientFactoryFromFramework(ctx, config.ProviderConfiguration{
		Fleet: []config.FleetConnection{
			{
				Endpoint: types.StringValue(fleetURL),
				CACerts:  types.ListValueMust(types.StringType, []attr.Value{}),
				Insecure: types.BoolValue(false),
			},
		},
	}, "test-version")
	require.False(t, diags.HasError(), "factory construction must succeed with fleet-only config: %v", diags)

	emptyList, diags := types.ListValueFrom(ctx,
		types.ObjectType{AttrTypes: kibanaConnectionAttrTypes()},
		[]config.KibanaConnection{},
	)
	require.False(t, diags.HasError())

	scoped, diags := factory.GetKibanaClient(ctx, emptyList)
	require.False(t, diags.HasError(), "GetKibanaClient must succeed with fleet-only provider config: %v", diags)
	require.NotNil(t, scoped)

	oapi := scoped.GetKibanaOapiClient()
	require.NotNil(t, oapi)
	require.NotNil(t, scoped.GetFleetClient())
	assert.Equal(t, fleetURL, scoped.kibanaEndpoint)
}

func TestGetElasticsearchClient_SuccessfulFactoryReturnsNonNilAccessor(t *testing.T) {
	srv := newMockElasticsearchServer("8.19.0")
	defer srv.Close()

	scoped := newScopedElasticsearchClientFromFactory(t, srv.URL)
	require.NotNil(t, scoped.GetESClient())
}

func TestGetKibanaClient_SuccessfulFactoryReturnsNonNilAccessors(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	factory := newTestFactory(t)

	emptyList, diags := types.ListValueFrom(ctx,
		types.ObjectType{AttrTypes: kibanaConnectionAttrTypes()},
		[]config.KibanaConnection{},
	)
	require.False(t, diags.HasError())

	scoped, diags := factory.GetKibanaClient(ctx, emptyList)
	require.False(t, diags.HasError())
	require.NotNil(t, scoped)
	require.NotNil(t, scoped.GetKibanaOapiClient())
	require.NotNil(t, scoped.GetFleetClient())
}

func TestGetKibanaClient_ScopedFleetUsesScopedHeadersNotProviderFleetHeaders(t *testing.T) {
	receivedHeaders := make(chan http.Header, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedHeaders <- r.Header.Clone()
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)
	t.Setenv(config.PreferConfiguredKibanaEndpointEnvVar, "true")
	t.Setenv("KIBANA_ENDPOINT", "")
	t.Setenv("FLEET_ENDPOINT", "")
	require.NoError(t, os.Unsetenv("KIBANA_ENDPOINT"))
	require.NoError(t, os.Unsetenv("FLEET_ENDPOINT"))

	ctx := context.Background()
	factory, diags := NewProviderClientFactoryFromFramework(ctx, config.ProviderConfiguration{
		Fleet: []config.FleetConnection{{
			Endpoint: types.StringValue("https://fleet.example.com"),
			Headers: types.MapValueMust(types.StringType, map[string]attr.Value{
				"X-Provider-Fleet": types.StringValue("provider"),
			}),
			CACerts:  types.ListValueMust(types.StringType, []attr.Value{}),
			Insecure: types.BoolValue(false),
		}},
	}, "test-version")
	require.False(t, diags.HasError())

	conn := config.KibanaConnection{
		Username:    types.StringValue("kibana-user"),
		Password:    types.StringValue("kibana-pass"),
		APIKey:      types.StringValue(""),
		BearerToken: types.StringValue(""),
		Endpoints:   types.ListValueMust(types.StringType, []attr.Value{types.StringValue(server.URL)}),
		Headers: types.MapValueMust(types.StringType, map[string]attr.Value{
			"X-Scoped": types.StringValue("scoped"),
		}),
		CACerts:  types.ListValueMust(types.StringType, []attr.Value{}),
		Insecure: types.BoolValue(false),
	}
	list, diags := types.ListValueFrom(ctx,
		types.ObjectType{AttrTypes: kibanaConnectionAttrTypes()},
		[]config.KibanaConnection{conn},
	)
	require.False(t, diags.HasError())
	scoped, diags := factory.GetKibanaClient(ctx, list)
	require.False(t, diags.HasError())

	fleetClient := scoped.GetFleetClient()
	response, err := fleetClient.HTTP.Get(fleetClient.URL)
	require.NoError(t, err)
	t.Cleanup(func() { _ = response.Body.Close() })

	got := <-receivedHeaders
	require.Equal(t, "scoped", got.Get("X-Scoped"))
	require.Empty(t, got.Get("X-Provider-Fleet"))
}
