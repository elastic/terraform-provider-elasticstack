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

package provider_test

import (
	"context"
	"testing"

	"github.com/elastic/terraform-provider-elasticstack/provider"
	"github.com/hashicorp/terraform-plugin-framework/resource"
)

// discoverUpgraders lists every state upgrader of every resource registered
// with the provider, so a new upgrader is covered (and must be decided about)
// without touching the harness.
func discoverUpgraders(ctx context.Context) []registeredUpgrader {
	var out []registeredUpgrader
	// AccTestVersion includes experimental resources, as acceptance tests do.
	for _, newResource := range provider.NewFrameworkProvider(provider.AccTestVersion).Resources(ctx) {
		r := newResource()
		withUpgrade, ok := r.(resource.ResourceWithUpgradeState)
		if !ok {
			continue
		}
		var meta resource.MetadataResponse
		r.Metadata(ctx, resource.MetadataRequest{ProviderTypeName: provider.ProviderTypeName}, &meta)
		var sch resource.SchemaResponse
		r.Schema(ctx, resource.SchemaRequest{}, &sch)
		for version, up := range withUpgrade.UpgradeState(ctx) {
			out = append(out, registeredUpgrader{typeName: meta.TypeName, version: version, upgrader: up, schema: sch.Schema})
		}
	}
	return out
}

// TestStateUpgraderConformance guards the empty-string JSON state-upgrade bug
// class (#3914 templates, #4167 ILM, #4173 API keys, #4166 alerting): SDKv2
// stored unset JSON string attributes as "", which the Plugin Framework JSON
// types reject. Every registered upgrader needs an entry in
// stateUpgraderCases; the listed legacy JSON fields must go from "" to null.
func TestStateUpgraderConformance(t *testing.T) {
	ctx := context.Background()
	registry := discoverUpgraders(ctx)
	if len(registry) == 0 {
		t.Fatal("no state upgraders discovered: discovery is broken")
	}
	for _, problem := range checkUpgraders(ctx, registry, stateUpgraderCases, knownNonConformingUpgraders) {
		t.Error(problem)
	}
}

// knownNonConformingUpgraders tolerates upgraders that do not conform yet.
// Every entry needs a tracking issue; the test fails once the upgrader
// conforms so the entry gets removed. Currently empty.
var knownNonConformingUpgraders = []allowlistEntry{}

func same(path string) jsonField { return jsonField{in: path, out: path} }

// stateUpgraderCases is the explicit per-upgrader decision list. Inputs mimic
// the prior (usually SDKv2) state; fields are the legacy JSON string attributes.
var stateUpgraderCases = []upgraderCase{
	// Priority classes first: templates, ILM, API keys, alerting.
	{
		resource: "elasticstack_elasticsearch_index_template", version: 0,
		input: map[string]any{
			"id": "t", "name": "t", "metadata": "",
			"template": []any{map[string]any{
				"mappings": "", "settings": "",
				"alias": []any{map[string]any{"name": "a", "filter": ""}},
			}},
		},
		fields: []jsonField{
			same("metadata"),
			{in: "template.*.mappings", out: "template.mappings"},
			{in: "template.*.settings", out: "template.settings"},
			{in: "template.*.alias.*.filter", out: "template.alias.*.filter"},
		},
	},
	{
		resource: "elasticstack_elasticsearch_component_template", version: 0,
		input: map[string]any{
			"id": "t", "name": "t", "metadata": "",
			"template": []any{map[string]any{
				"mappings": "", "settings": "",
				"alias": []any{map[string]any{"name": "a", "filter": ""}},
			}},
		},
		fields: []jsonField{
			same("metadata"),
			{in: "template.*.mappings", out: "template.mappings"},
			{in: "template.*.settings", out: "template.settings"},
			{in: "template.*.alias.*.filter", out: "template.alias.*.filter"},
		},
	},
	{
		resource: "elasticstack_elasticsearch_index_lifecycle", version: 0,
		input: map[string]any{
			"id": "p", "name": "p", "metadata": "",
			"warm": []any{map[string]any{
				"min_age":  "1d",
				"allocate": []any{map[string]any{"include": "", "exclude": "", "require": ""}},
			}},
			"cold": []any{map[string]any{
				"min_age":  "7d",
				"allocate": []any{map[string]any{"include": "", "exclude": "", "require": ""}},
			}},
		},
		fields: []jsonField{
			same("metadata"),
			{in: "warm.*.allocate.*.include", out: "warm.allocate.include"},
			{in: "warm.*.allocate.*.exclude", out: "warm.allocate.exclude"},
			{in: "warm.*.allocate.*.require", out: "warm.allocate.require"},
			{in: "cold.*.allocate.*.include", out: "cold.allocate.include"},
			{in: "cold.*.allocate.*.exclude", out: "cold.allocate.exclude"},
			{in: "cold.*.allocate.*.require", out: "cold.allocate.require"},
		},
	},
	{
		resource: "elasticstack_elasticsearch_security_api_key", version: 0,
		input:  map[string]any{"id": "k", "name": "k", "metadata": "", "role_descriptors": "", "expiration": ""},
		fields: []jsonField{same("metadata"), same("role_descriptors")},
	},
	{
		resource: "elasticstack_elasticsearch_security_api_key", version: 1,
		input:  map[string]any{"id": "k", "name": "k", "metadata": "", "role_descriptors": ""},
		fields: []jsonField{same("metadata"), same("role_descriptors")},
	},
	{
		resource: "elasticstack_kibana_alerting_rule", version: 0,
		input: map[string]any{
			"id": "default/r", "name": "r", "params": "", "notify_when": "", "throttle": "",
			"actions": []any{map[string]any{"id": "c", "params": ""}},
		},
		fields: []jsonField{same("params"), same("actions.*.params")},
	},

	// Other SDKv2-era upgraders that already normalise legacy JSON strings.
	{
		resource: "elasticstack_elasticsearch_transform", version: 0,
		input: map[string]any{
			"id": "t", "name": "t", "metadata": "", "pivot": "", "latest": "",
			"source": []any{map[string]any{"indices": []any{"i"}, "query": "", "runtime_mappings": ""}},
		},
		fields: []jsonField{
			same("metadata"), same("pivot"), same("latest"),
			{in: "source.*.query", out: "source.query"},
			{in: "source.*.runtime_mappings", out: "source.runtime_mappings"},
		},
	},
	{
		resource: "elasticstack_elasticsearch_security_role", version: 0,
		input: map[string]any{
			"id": "r", "name": "r", "global": "", "metadata": "",
			"indices":        []any{map[string]any{"names": []any{"i"}, "query": ""}},
			"remote_indices": []any{map[string]any{"names": []any{"i"}, "query": ""}},
		},
		fields: []jsonField{
			same("global"), same("metadata"),
			same("indices.*.query"), same("remote_indices.*.query"),
		},
	},
	{
		resource: "elasticstack_kibana_security_role", version: 0,
		input: map[string]any{
			"id": "default/r", "name": "r", "description": "",
			"elasticsearch": []any{map[string]any{
				"indices":        []any{map[string]any{"names": []any{"i"}, "query": ""}},
				"remote_indices": []any{map[string]any{"clusters": []any{"c"}, "names": []any{"i"}, "query": ""}},
			}},
		},
		// NOT ASSERTED: `metadata`. Checked against the pre-migration SDKv2 resource: it was an
		// Optional+Computed JSON string validated with StringIsJSON (which rejects ""), and its
		// read only called d.Set when the API returned metadata. A legacy "" therefore cannot be
		// stored, so there is nothing for this upgrader to nullify.
		fields: []jsonField{
			{in: "elasticsearch.*.indices.*.query", out: "elasticsearch.indices.*.query"},
			{in: "elasticsearch.*.remote_indices.*.query", out: "elasticsearch.remote_indices.*.query"},
		},
	},
	{
		resource: "elasticstack_kibana_action_connector", version: 0,
		input:  map[string]any{"id": "default/c", "name": "c", "config": "", "secrets": ""},
		fields: []jsonField{same("config"), same("secrets")},
	},

	// Upgraders whose prior state has no legacy JSON string to normalise.
	{resource: "elasticstack_elasticsearch_cluster_settings", version: 0, input: map[string]any{"id": "x"}, noJSON: "schema has no JSON attributes"},
	{resource: "elasticstack_elasticsearch_snapshot_repository", version: 0, input: map[string]any{"id": "x"}, noJSON: "schema has no JSON attributes"},
	{resource: "elasticstack_fleet_output", version: 0, input: map[string]any{"id": "x"}, noJSON: "no JSON attributes (config_yaml is YAML); upgrader only collapses the ssl list"},
	{resource: "elasticstack_fleet_integration", version: 0, noJSON: "PriorSchema upgrader; schema has no JSON attributes"},
	{
		// The v0 prior schema models vars_json and streams_json as plain strings, so
		// the legacy "" is held in the typed prior state and must be normalised.
		resource: "elasticstack_fleet_integration_policy", version: 0,
		input: map[string]any{
			"id": "p", "name": "p", "namespace": "default", "agent_policy_id": "a",
			"integration_name": "i", "integration_version": "1.0.0", "vars_json": "",
			"input": []any{map[string]any{"input_id": "in", "enabled": true, "streams_json": "", "vars_json": ""}},
		},
		fields: []jsonField{
			same("vars_json"),
			{in: "input.*.vars_json", out: "inputs.*.vars"},
			{in: "input.*.streams_json", out: "inputs.*.streams"},
		},
	},
	{resource: "elasticstack_fleet_integration_policy", version: 1, noJSON: "PriorSchema upgrader; typed prior state is already Plugin Framework JSON types"},
	{resource: "elasticstack_fleet_integration_policy", version: 2, noJSON: "PriorSchema upgrader; typed prior state is already Plugin Framework JSON types"},
	{
		resource: "elasticstack_kibana_security_exception_item", version: 0, input: map[string]any{"id": "x"},
		noJSON: "prior state is already Plugin Framework; the upgrader only adds comment audit attributes",
	},
	{
		resource: "elasticstack_kibana_security_detection_rule", version: 0, input: map[string]any{"id": "x"},
		noJSON: "prior state is already Plugin Framework; the upgrader converts action params from a map, not from \"\"",
	},
	{resource: "elasticstack_kibana_security_detection_rule", version: 1, input: map[string]any{"id": "x"}, noJSON: "prior state is already Plugin Framework; the upgrader only drops alerts_filter"},
	{
		resource: "elasticstack_kibana_slo", version: 0, input: map[string]any{"id": "x"},
		noJSON: "not asserted: no legacy JSON-string attribute was identified in the v0 SDKv2 schema " +
			"(filter queries there are plain strings), but the v0 schema was not exhaustively diffed against the current one",
	},
	{resource: "elasticstack_kibana_slo", version: 1, input: map[string]any{"id": "x"}, noJSON: "prior state is already Plugin Framework"},
	{resource: "elasticstack_kibana_dashboard", version: 0, input: map[string]any{"id": "x"}, noJSON: "prior state is already Plugin Framework; the upgrader restructures control panels and query"},
	{resource: "elasticstack_kibana_dashboard", version: 1, input: map[string]any{"id": "x"}, noJSON: "prior state is already Plugin Framework; the upgrader only reshapes the root query"},
}
