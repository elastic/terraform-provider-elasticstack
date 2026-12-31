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

package actionpolicy

import (
	"context"
	"maps"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"
)

// unknown marks a configuration value as unknown at plan time.
type unknown struct{}

// tfValue builds a tftypes.Value of ty from plain Go values: nil is null,
// unknown{} is unknown, maps are objects whose missing attributes are null,
// and slices are lists.
func tfValue(t *testing.T, ty tftypes.Type, value any) tftypes.Value {
	t.Helper()
	switch v := value.(type) {
	case nil:
		return tftypes.NewValue(ty, nil)
	case unknown:
		return tftypes.NewValue(ty, tftypes.UnknownValue)
	case map[string]any:
		objectType := ty.(tftypes.Object)
		attributes := make(map[string]tftypes.Value, len(objectType.AttributeTypes))
		for name, attrType := range objectType.AttributeTypes {
			attributes[name] = tfValue(t, attrType, v[name])
		}
		return tftypes.NewValue(ty, attributes)
	case []any:
		elements := make([]tftypes.Value, 0, len(v))
		for _, element := range v {
			elements = append(elements, tfValue(t, ty.(tftypes.List).ElementType, element))
		}
		return tftypes.NewValue(ty, elements)
	default:
		return tftypes.NewValue(ty, v)
	}
}

func validatePolicyConfig(t *testing.T, attributes map[string]any) resource.ValidateConfigResponse {
	t.Helper()
	ctx := context.Background()
	schema := getSchema(ctx)
	config := map[string]any{
		"name":         "On-call",
		"destinations": []any{map[string]any{"type": "workflow", "id": "wf"}},
	}
	maps.Copy(config, attributes)
	resp := resource.ValidateConfigResponse{}
	newResource().ValidateConfig(ctx, resource.ValidateConfigRequest{
		Config: tfsdk.Config{Schema: schema, Raw: tfValue(t, schema.Type().TerraformType(ctx), config)},
	}, &resp)
	return resp
}

func requireValidationError(t *testing.T, resp resource.ValidateConfigResponse, attributePath string, fragment string) {
	t.Helper()
	require.True(t, resp.Diagnostics.HasError(), "expected a validation error")
	var seen []string
	for _, d := range resp.Diagnostics {
		seen = append(seen, d.Detail())
		withPath, ok := d.(interface{ Path() path.Path })
		if ok && withPath.Path().String() == attributePath && strings.Contains(d.Detail(), fragment) {
			return
		}
	}
	t.Fatalf("no error at %s containing %q; got %v", attributePath, fragment, seen)
}

func TestValidateConfig_validConfigurationsProduceNoDiagnostics(t *testing.T) {
	t.Parallel()

	for name, attributes := range map[string]map[string]any{
		"catch-all":                      {},
		"matcher with tags only":         {"matcher": map[string]any{"tags": []any{"prod"}}},
		"matcher with expression only":   {"matcher": map[string]any{"expression": "severity : critical"}},
		"per_field with fields":          {"grouping": map[string]any{"mode": "per_field", "fields": []any{"data.host.name"}}},
		"default grouping, status":       {"throttle": map[string]any{"strategy": "on_status_change"}},
		"per_alert, per_status_interval": {"grouping": map[string]any{"mode": "per_alert"}, "throttle": map[string]any{"strategy": "per_status_interval", "interval": "5m"}},
		"all, time_interval":             {"grouping": map[string]any{"mode": "all"}, "throttle": map[string]any{"strategy": "time_interval", "interval": "15m"}},
		"per_field, every_time": {
			"grouping": map[string]any{"mode": "per_field", "fields": []any{"data.host.name"}},
			"throttle": map[string]any{"strategy": "every_time"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			resp := validatePolicyConfig(t, attributes)
			require.False(t, resp.Diagnostics.HasError(), "unexpected diagnostics: %v", resp.Diagnostics)
		})
	}
}

func TestValidateConfig_rejections(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		attributes map[string]any
		path       string
		fragment   string
	}{
		"empty matcher": {
			attributes: map[string]any{"matcher": map[string]any{}},
			path:       "matcher", fragment: "at least one of `tags` and `expression`",
		},
		"fields with a fieldless mode": {
			attributes: map[string]any{"grouping": map[string]any{"mode": "all", "fields": []any{"data.host.name"}}},
			path:       "grouping.fields", fragment: "only allowed with `mode = \"per_field\"`",
		},
		"per_field without fields": {
			attributes: map[string]any{"grouping": map[string]any{"mode": "per_field"}},
			path:       "grouping.fields", fragment: "required for `mode = \"per_field\"`",
		},
		"interval with a non-interval strategy": {
			attributes: map[string]any{"throttle": map[string]any{"strategy": "on_status_change", "interval": "5m"}},
			path:       "throttle.interval", fragment: "only allowed with `strategy` `per_status_interval` or `time_interval`",
		},
		"missing interval": {
			attributes: map[string]any{"throttle": map[string]any{"strategy": "time_interval"}},
			path:       "throttle.interval", fragment: "required for `strategy = \"time_interval\"`",
		},
		"strategy incompatible with all": {
			attributes: map[string]any{"grouping": map[string]any{"mode": "all"}, "throttle": map[string]any{"strategy": "on_status_change"}},
			path:       "throttle.strategy", fragment: "With `grouping.mode = \"all\"`, `throttle.strategy` must be one of: `time_interval`, `every_time`",
		},
		"time_interval with default grouping": {
			attributes: map[string]any{"throttle": map[string]any{"strategy": "time_interval", "interval": "5m"}},
			path:       "throttle.strategy", fragment: "`grouping` is omitted",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			requireValidationError(t, validatePolicyConfig(t, tc.attributes), tc.path, tc.fragment)
		})
	}
}

func TestValidateConfig_unknownInputsSuppressChecks(t *testing.T) {
	t.Parallel()

	for name, attributes := range map[string]map[string]any{
		"unknown matcher":         {"matcher": unknown{}},
		"unknown matcher tags":    {"matcher": map[string]any{"tags": unknown{}}},
		"unknown grouping mode":   {"grouping": map[string]any{"mode": unknown{}, "fields": []any{"data.host.name"}}, "throttle": map[string]any{"strategy": "on_status_change"}},
		"unknown grouping fields": {"grouping": map[string]any{"mode": "per_field", "fields": unknown{}}},
		"unknown grouping":        {"grouping": unknown{}, "throttle": map[string]any{"strategy": "on_status_change"}},
		"unknown strategy":        {"throttle": map[string]any{"strategy": unknown{}, "interval": "5m"}},
		"unknown interval":        {"throttle": map[string]any{"strategy": "on_status_change", "interval": unknown{}}},
		"unknown throttle":        {"grouping": map[string]any{"mode": "all"}, "throttle": unknown{}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			resp := validatePolicyConfig(t, attributes)
			require.False(t, resp.Diagnostics.HasError(), "unexpected diagnostics: %v", resp.Diagnostics)
		})
	}
}
