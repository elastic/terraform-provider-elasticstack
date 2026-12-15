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
	"strings"

	"github.com/elastic/terraform-provider-elasticstack/internal/clients/fleet"
	kibanaoapi "github.com/elastic/terraform-provider-elasticstack/internal/clients/kibanaoapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/utils/typeutils"
	fwdiags "github.com/hashicorp/terraform-plugin-framework/diag"
)

type fleetConfig fleet.Config

func newFleetConfigFromFramework(ctx context.Context, cfg ProviderConfiguration, kibanaCfg kibanaOapiConfig) (fleetConfig, fwdiags.Diagnostics) {
	var diags fwdiags.Diagnostics
	config := kibanaCfg.toFleetConfig()

	// Clear inherited headers before fleet.headers is applied so that an explicit
	// endpoint (configured or FLEET_ENDPOINT) never discards the Fleet block's own headers.
	configuredEndpoint := ""
	if len(cfg.Fleet) > 0 {
		configuredEndpoint = cfg.Fleet[0].Endpoint.ValueString()
	}
	config = config.clearHeadersForExplicitEndpoint(configuredEndpoint)

	if len(cfg.Fleet) > 0 {
		fleetCfg := cfg.Fleet[0]

		applyAuthOverride(
			(*kibanaoapi.Config)(&config),
			fleetCfg.Username.ValueString(),
			fleetCfg.Password.ValueString(),
			fleetCfg.APIKey.ValueString(),
			fleetCfg.BearerToken.ValueString(),
		)

		if fleetCfg.Endpoint.ValueString() != "" {
			config.URL = fleetCfg.Endpoint.ValueString()
		}

		if typeutils.IsKnown(fleetCfg.Insecure) {
			config.Insecure = fleetCfg.Insecure.ValueBool()
		}

		if fleetCfg.Headers.IsUnknown() {
			config.Headers = nil
		} else if !fleetCfg.Headers.IsNull() {
			var headers map[string]string
			diags.Append(fleetCfg.Headers.ElementsAs(ctx, &headers, true)...)
			if diags.HasError() {
				return fleetConfig{}, diags
			}
			trimmed, headerDiags := validateConnectionHeaders(headers, "Fleet")
			diags.Append(headerDiags...)
			if diags.HasError() {
				return fleetConfig{}, diags
			}
			if len(trimmed) == 0 {
				trimmed = nil
			}
			config.Headers = trimmed
		}

		var caCerts []string
		diags.Append(fleetCfg.CACerts.ElementsAs(ctx, &caCerts, true)...)
		if diags.HasError() {
			return fleetConfig{}, diags
		}

		if len(caCerts) > 0 {
			config.CACerts = caCerts
		}
	}

	config = config.withEnvironmentOverrides()

	if authMethodCount(kibanaoapi.Config(config)) > 1 {
		addMultipleAuthWarning(&diags, "Fleet", "Fleet environment variables")
	}

	return config, diags
}

func (c fleetConfig) withEnvironmentOverrides() fleetConfig {
	applyAuthEnvOverrides((*kibanaoapi.Config)(&c), "FLEET")

	if v, ok := os.LookupEnv("FLEET_ENDPOINT"); ok {
		c.URL = v
	}
	if v, ok := os.LookupEnv("FLEET_CA_CERTS"); ok {
		c.CACerts = strings.Split(v, ",")
	}

	return c
}

// clearHeadersForExplicitEndpoint drops inherited Kibana headers when a Fleet
// endpoint is explicitly configured (non-empty configuredEndpoint or
// FLEET_ENDPOINT). Presence only; endpoint values are never compared.
func (c fleetConfig) clearHeadersForExplicitEndpoint(configuredEndpoint string) fleetConfig {
	if configuredEndpoint != "" || os.Getenv("FLEET_ENDPOINT") != "" {
		c.Headers = nil
	}
	return c
}
