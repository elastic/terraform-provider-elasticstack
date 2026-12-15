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

	"github.com/elastic/terraform-provider-elasticstack/internal/clients/config"
	fwdiags "github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const kibanaFleetClientNotConfiguredError = "kibana/fleet client is not configured: set kibana.endpoints, kibana_connection.endpoints, KIBANA_ENDPOINT, fleet.endpoint, or FLEET_ENDPOINT"

// kibanaFleetConnectionBlockNotConfiguredError is returned instead of
// kibanaFleetClientNotConfiguredError when a kibana_connection block is present
// but resolves no endpoint. The block replaces, rather than merges with, the
// provider-level kibana and fleet blocks, so provider-level endpoints are
// deliberately not suggested as a remediation.
const kibanaFleetConnectionBlockNotConfiguredError = "kibana/fleet client is not configured: " +
	"the kibana_connection block replaces the provider-level kibana and fleet settings for this resource " +
	"and must include its own endpoints; set kibana_connection.endpoints, KIBANA_ENDPOINT, or FLEET_ENDPOINT"

// ProviderClientFactory is the provider-scoped client-resolution surface
// injected into Plugin Framework ProviderData. Resources and data sources use
// the factory to obtain typed clients rather than consuming a broad *apiClient
// directly.
//
// The factory exposes typed resolution methods for all supported connection types:
//   - Typed Kibana/Fleet resolution methods returning *KibanaScopedClient
//   - Typed Elasticsearch resolution methods returning *ElasticsearchScopedClient
type ProviderClientFactory struct {
	// defaultClient holds provider-level clients built from the provider
	// configuration block. It is used as the fallback when an entity does not
	// configure a resource-local connection block.
	defaultClient *apiClient
}

// NewProviderClientFactory constructs a ProviderClientFactory wrapping the
// provided default client. This is called by the provider Configure method.
func NewProviderClientFactory(defaultClient *apiClient) *ProviderClientFactory {
	return &ProviderClientFactory{defaultClient: defaultClient}
}

// NewProviderClientFactoryFromFramework builds a ProviderClientFactory from the
// supplied framework configuration. It is the canonical entry point for
// external packages (e.g. xpprovider) that need to construct a factory without
// referencing the unexported apiClient type.
func NewProviderClientFactoryFromFramework(ctx context.Context, cfg config.ProviderConfiguration, version string) (*ProviderClientFactory, fwdiags.Diagnostics) {
	client, diags := newAPIClientFromFramework(ctx, cfg, version)
	if diags.HasError() {
		return nil, diags
	}
	return NewProviderClientFactory(client), diags
}

// --- Typed Kibana / Fleet resolution methods ---

// GetKibanaClient resolves the effective *KibanaScopedClient for a Plugin
// Framework Kibana or Fleet entity. When kibanaConnList is empty or null the
// factory returns a typed client built from provider-level defaults. When the
// list contains a connection block, the factory returns a new typed scoped
// client whose Kibana OpenAPI client and Fleet client are rebuilt from that
// scoped connection.
func (f *ProviderClientFactory) GetKibanaClient(ctx context.Context, kibanaConnList types.List) (*KibanaScopedClient, fwdiags.Diagnostics) {
	if f == nil || f.defaultClient == nil {
		return nil, fwdiags.Diagnostics{fwdiags.NewErrorDiagnostic(
			"Provider not configured",
			"Expected configured provider client factory. Please report this issue to the provider developers.",
		)}
	}

	var kibConns []config.KibanaConnection
	if diags := kibanaConnList.ElementsAs(ctx, &kibConns, true); diags.HasError() {
		return nil, diags
	}

	if len(kibConns) == 0 {
		return validateKibanaScopedClientEndpoints(kibanaScopedClientFromAPIClient(f.defaultClient), false)
	}

	cfg, diags := config.NewFromFrameworkKibanaResource(ctx, kibConns, f.defaultClient.version)
	if diags.HasError() {
		return nil, diags
	}

	scoped, diags := buildKibanaScopedClientFromConfig(*cfg, f.defaultClient.version)
	if diags.HasError() {
		return nil, diags
	}

	return validateKibanaScopedClientEndpoints(scoped, true)
}

// --- Typed Elasticsearch resolution methods ---

// GetElasticsearchClient resolves the effective *ElasticsearchScopedClient for
// a Plugin Framework Elasticsearch entity. When esConnList is empty or null the
// factory returns a typed client built from provider-level defaults. When the
// list contains a connection block, the factory returns a new typed scoped
// client whose Elasticsearch client is rebuilt from that scoped connection.
func (f *ProviderClientFactory) GetElasticsearchClient(ctx context.Context, esConnList types.List) (*ElasticsearchScopedClient, fwdiags.Diagnostics) {
	if f == nil || f.defaultClient == nil {
		return nil, fwdiags.Diagnostics{fwdiags.NewErrorDiagnostic(
			"Provider not configured",
			"Expected configured provider client factory. Please report this issue to the provider developers.",
		)}
	}

	var esConns []config.ElasticsearchConnection
	if diags := esConnList.ElementsAs(ctx, &esConns, true); diags.HasError() {
		return nil, diags
	}

	if len(esConns) == 0 {
		return validateElasticsearchScopedClientEndpoints(elasticsearchScopedClientFromAPIClient(f.defaultClient), false)
	}

	if len(esConns) > 1 {
		var diags fwdiags.Diagnostics
		diags.AddError(
			"Invalid elasticsearch_connection",
			"At most one elasticsearch_connection block is allowed.",
		)
		return nil, diags
	}

	cfg, diags := config.NewFromFramework(ctx, config.ProviderConfiguration{Elasticsearch: esConns}, f.defaultClient.version)
	if diags.HasError() {
		return nil, diags
	}

	esClient, err := buildEsClient(cfg)
	if err != nil {
		return nil, fwdiags.Diagnostics{fwdiags.NewErrorDiagnostic(err.Error(), err.Error())}
	}
	if esClient == nil {
		var diags fwdiags.Diagnostics
		diags.AddError(
			"Elasticsearch client not configured",
			"The elasticsearch_connection block did not produce a valid Elasticsearch client. "+
				"Ensure the connection block includes Elasticsearch endpoint configuration.",
		)
		return nil, diags
	}

	var esEndpoints []string
	if cfg.Elasticsearch != nil {
		esEndpoints = cfg.Elasticsearch.Addresses
	}

	return validateElasticsearchScopedClientEndpoints(&ElasticsearchScopedClient{
		typedClient: esClient,
		esEndpoints: esEndpoints,
	}, true)
}

// validateElasticsearchScopedClientEndpoints checks that scoped has an endpoint
// and a client. connectionBlockConfigured selects the diagnostic text only: it
// is true when the scoped client came from an elasticsearch_connection block.
func validateElasticsearchScopedClientEndpoints(scoped *ElasticsearchScopedClient, connectionBlockConfigured bool) (*ElasticsearchScopedClient, fwdiags.Diagnostics) {
	hasEndpoint := false
	for _, ep := range scoped.esEndpoints {
		if ep != "" {
			hasEndpoint = true
			break
		}
	}
	if !hasEndpoint {
		detail := elasticsearchClientNotConfiguredError
		if connectionBlockConfigured {
			detail = elasticsearchConnectionBlockNotConfiguredError
		}
		return nil, fwdiags.Diagnostics{fwdiags.NewErrorDiagnostic(
			"Elasticsearch client not configured",
			detail,
		)}
	}
	if scoped.typedClient == nil {
		return nil, fwdiags.Diagnostics{fwdiags.NewErrorDiagnostic(
			"Elasticsearch client not found",
			"elasticsearch client not found",
		)}
	}
	return scoped, nil
}

// validateKibanaScopedClientEndpoints checks that scoped has a Kibana or Fleet
// endpoint and the matching clients. connectionBlockConfigured selects the
// diagnostic text only: it is true when the scoped client came from a
// kibana_connection block.
func validateKibanaScopedClientEndpoints(scoped *KibanaScopedClient, connectionBlockConfigured bool) (*KibanaScopedClient, fwdiags.Diagnostics) {
	if scoped.kibanaEndpoint == "" && scoped.fleetEndpoint == "" {
		detail := kibanaFleetClientNotConfiguredError
		if connectionBlockConfigured {
			detail = kibanaFleetConnectionBlockNotConfiguredError
		}
		return nil, fwdiags.Diagnostics{fwdiags.NewErrorDiagnostic(
			"Kibana client not configured",
			detail,
		)}
	}
	if scoped.kibanaEndpoint != "" && scoped.kibanaOapi == nil {
		return nil, fwdiags.Diagnostics{fwdiags.NewErrorDiagnostic(
			"kibanaoapi client not found",
			"kibana OpenAPI client was not built despite a configured Kibana endpoint",
		)}
	}
	if scoped.fleetEndpoint != "" && scoped.fleet == nil {
		return nil, fwdiags.Diagnostics{fwdiags.NewErrorDiagnostic(
			"Fleet client not found",
			"Fleet client was not built despite a configured Fleet endpoint",
		)}
	}
	return scoped, nil
}

// --- Helper constructors ---

// buildKibanaScopedClientFromConfig builds a *KibanaScopedClient from a
// config.Client that has already been populated from a scoped kibana_connection.
func buildKibanaScopedClientFromConfig(cfg config.Client, version string) (*KibanaScopedClient, fwdiags.Diagnostics) {
	if cfg.KibanaOapi == nil {
		return nil, fwdiags.Diagnostics{fwdiags.NewErrorDiagnostic(
			"Missing Kibana config",
			"kibana_connection is required but the Kibana configuration was not set",
		)}
	}

	kibanaOapiClient, err := buildKibanaOapiClient(cfg)
	if err != nil {
		return nil, fwdiags.Diagnostics{fwdiags.NewErrorDiagnostic("Failed to build Kibana OpenAPI client", err.Error())}
	}

	fleetClient, err := buildFleetClient(cfg)
	if err != nil {
		return nil, fwdiags.Diagnostics{fwdiags.NewErrorDiagnostic("Failed to build Fleet client", err.Error())}
	}

	var kibanaEndpoint string
	if cfg.KibanaOapi != nil {
		kibanaEndpoint = cfg.KibanaOapi.URL
	}

	var fleetEndpoint string
	if cfg.Fleet != nil {
		fleetEndpoint = cfg.Fleet.URL
	}

	return &KibanaScopedClient{
		kibanaOapi:     kibanaOapiClient,
		fleet:          fleetClient,
		version:        version,
		kibanaEndpoint: kibanaEndpoint,
		fleetEndpoint:  fleetEndpoint,
	}, nil
}

// ConvertProviderDataToFactory converts the providerData value injected by
// Framework into a *ProviderClientFactory. It returns an error diagnostic when
// providerData is set but is not the expected type.
func ConvertProviderDataToFactory(providerData any) (*ProviderClientFactory, fwdiags.Diagnostics) {
	var diags fwdiags.Diagnostics

	if providerData == nil {
		return nil, diags
	}

	factory, ok := providerData.(*ProviderClientFactory)
	if !ok {
		diags.AddError(
			"Unexpected Provider Data",
			fmt.Sprintf("Expected *ProviderClientFactory, got: %T. Please report this issue to the provider developers.", providerData),
		)
		return nil, diags
	}
	if factory == nil {
		diags.AddError(
			"Unconfigured Client Factory",
			"Expected configured client factory. Please report this issue to the provider developers.",
		)
	}
	return factory, diags
}
