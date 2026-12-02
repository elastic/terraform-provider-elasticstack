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
	"fmt"
	"maps"
	"os"
	"sort"
	"strconv"
	"strings"

	kibanaoapi "github.com/elastic/terraform-provider-elasticstack/internal/clients/kibanaoapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/utils/typeutils"
	fwdiags "github.com/hashicorp/terraform-plugin-framework/diag"
)

type kibanaOapiConfig kibanaoapi.Config

var reservedConnectionHeaderNames = map[string]struct{}{
	"authorization":     {},
	"content-length":    {},
	"host":              {},
	"kbn-xsrf":          {},
	"trailer":           {},
	"transfer-encoding": {},
}

func newKibanaOapiConfigFromFramework(ctx context.Context, cfg ProviderConfiguration, base baseConfig) (kibanaOapiConfig, fwdiags.Diagnostics) {
	config, diags := buildKibanaOapiConfigFromFramework(ctx, cfg, base)
	if diags.HasError() {
		return kibanaOapiConfig{}, diags
	}

	config = config.withEnvironmentOverrides()

	if authMethodCount(kibanaoapi.Config(config)) > 1 {
		addMultipleAuthWarning(&diags, "Kibana", "environment variables")
	}

	return config, diags
}

func newProviderKibanaOapiConfigFromFramework(ctx context.Context, cfg ProviderConfiguration, base baseConfig) (kibanaOapiConfig, fwdiags.Diagnostics) {
	config, diags := buildKibanaOapiConfigFromFramework(ctx, cfg, base)
	if diags.HasError() {
		return kibanaOapiConfig{}, diags
	}

	// Apply the URL env override before fleet fallback so a fleet-derived URL does
	// not suppress KIBANA_ENDPOINT when TF_ELASTICSTACK_PREFER_CONFIGURED_KIBANA_ENDPOINT is set.
	config = config.withURLEnvironmentOverride()

	config, diags = config.withFleetBlockFallback(ctx, cfg)
	if diags.HasError() {
		return kibanaOapiConfig{}, diags
	}

	config = config.withNonURLEnvironmentOverrides()

	if authMethodCount(kibanaoapi.Config(config)) > 1 {
		addMultipleAuthWarning(&diags, "Kibana", "environment variables")
	}

	return config, diags
}

func buildKibanaOapiConfigFromFramework(ctx context.Context, cfg ProviderConfiguration, base baseConfig) (kibanaOapiConfig, fwdiags.Diagnostics) {
	config := base.toKibanaOapiConfig()

	if len(cfg.Kibana) > 0 {
		kibConfig := cfg.Kibana[0]

		applyAuthOverride(
			(*kibanaoapi.Config)(&config),
			kibConfig.Username.ValueString(),
			kibConfig.Password.ValueString(),
			kibConfig.APIKey.ValueString(),
			kibConfig.BearerToken.ValueString(),
		)
		var endpoints []string
		diags := kibConfig.Endpoints.ElementsAs(ctx, &endpoints, true)

		var cas []string
		diags.Append(kibConfig.CACerts.ElementsAs(ctx, &cas, true)...)

		var headers map[string]string
		if typeutils.IsKnown(kibConfig.Headers) {
			diags.Append(kibConfig.Headers.ElementsAs(ctx, &headers, true)...)
		}
		trimmedHeaders, headerDiags := validateConnectionHeaders(headers, "Kibana")
		diags.Append(headerDiags...)
		if diags.HasError() {
			return kibanaOapiConfig{}, diags
		}

		if len(endpoints) > 0 {
			config.URL = endpoints[0]
		}

		if len(cas) > 0 {
			config.CACerts = cas
		}

		if len(trimmedHeaders) > 0 {
			config.Headers = trimmedHeaders
		}

		if typeutils.IsKnown(kibConfig.Insecure) {
			config.Insecure = kibConfig.Insecure.ValueBool()
		}
	}

	return config, nil
}

func (k kibanaOapiConfig) withFleetBlockFallback(ctx context.Context, cfg ProviderConfiguration) (kibanaOapiConfig, fwdiags.Diagnostics) {
	if len(cfg.Fleet) == 0 {
		return k, nil
	}

	fleetCfg := cfg.Fleet[0]

	kibanaHasAuth := k.Username != "" || k.Password != "" || k.APIKey != "" || k.BearerToken != ""
	if !kibanaHasAuth {
		if user := fleetCfg.Username.ValueString(); user != "" {
			k.Username = user
		}
		if pass := fleetCfg.Password.ValueString(); pass != "" {
			k.Password = pass
		}
		if apiKey := fleetCfg.APIKey.ValueString(); apiKey != "" {
			k.APIKey = apiKey
		}
		if bearer := fleetCfg.BearerToken.ValueString(); bearer != "" {
			k.BearerToken = bearer
		}
	}
	if k.URL == "" && fleetCfg.Endpoint.ValueString() != "" {
		k.URL = fleetCfg.Endpoint.ValueString()
	}

	if len(k.CACerts) == 0 {
		var caCerts []string
		diags := fleetCfg.CACerts.ElementsAs(ctx, &caCerts, true)
		if diags.HasError() {
			return kibanaOapiConfig{}, diags
		}
		if len(caCerts) > 0 {
			k.CACerts = caCerts
		}
	}

	kibanaInsecureUnset := len(cfg.Kibana) == 0 || cfg.Kibana[0].Insecure.IsNull() || cfg.Kibana[0].Insecure.IsUnknown()
	if kibanaInsecureUnset && typeutils.IsKnown(fleetCfg.Insecure) {
		k.Insecure = fleetCfg.Insecure.ValueBool()
	}

	return k, nil
}

func (k kibanaOapiConfig) withURLEnvironmentOverride() kibanaOapiConfig {
	k.URL = withEnvironmentOverrideUnlessConfigured(k.URL, "KIBANA_ENDPOINT", PreferConfiguredKibanaEndpointEnvVar)
	return k
}

func (k kibanaOapiConfig) withEnvironmentOverrides() kibanaOapiConfig {
	k = k.withNonURLEnvironmentOverrides()
	k = k.withURLEnvironmentOverride()
	return k
}

func (k kibanaOapiConfig) withNonURLEnvironmentOverrides() kibanaOapiConfig {
	applyAuthEnvOverrides((*kibanaoapi.Config)(&k), "KIBANA")

	if caCerts, ok := os.LookupEnv("KIBANA_CA_CERTS"); ok {
		k.CACerts = strings.Split(caCerts, ",")
	}

	if insecure, ok := os.LookupEnv("KIBANA_INSECURE"); ok {
		if insecureValue, err := strconv.ParseBool(insecure); err == nil {
			k.Insecure = insecureValue
		}
	}

	return k
}

func (k kibanaOapiConfig) toFleetConfig() fleetConfig {
	config := fleetConfig(k)
	config.Headers = maps.Clone(k.Headers)
	return config
}

// validateConnectionHeaders rejects reserved and case-colliding header names and
// returns a copy of headers with names and values trimmed.
func validateConnectionHeaders(headers map[string]string, entityLabel string) (map[string]string, fwdiags.Diagnostics) {
	var diags fwdiags.Diagnostics
	configuredNames := make(map[string]string, len(headers))
	headerNames := make([]string, 0, len(headers))
	for name := range headers {
		headerNames = append(headerNames, name)
	}
	sort.Strings(headerNames)
	for _, name := range headerNames {
		normalizedName := strings.ToLower(strings.TrimSpace(name))
		if _, reserved := reservedConnectionHeaderNames[normalizedName]; reserved {
			diags.AddError(
				"Invalid "+entityLabel+" custom header",
				fmt.Sprintf("Header %q is a reserved header name and cannot be configured.", name),
			)
		}
		if configuredName, exists := configuredNames[normalizedName]; exists {
			diags.AddError(
				"Invalid "+entityLabel+" custom headers",
				fmt.Sprintf("Headers %q and %q differ only by case and cannot both be configured.", configuredName, name),
			)
		} else {
			configuredNames[normalizedName] = name
		}
	}
	if diags.HasError() {
		return nil, diags
	}
	trimmed := make(map[string]string, len(headers))
	for name, value := range headers {
		trimmed[strings.TrimSpace(name)] = strings.TrimSpace(value)
	}
	return trimmed, diags
}
