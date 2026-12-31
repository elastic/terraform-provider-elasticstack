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
	"encoding/json"
	"testing"

	"github.com/elastic/terraform-provider-elasticstack/generated/kbapi"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func decodePolicy(t *testing.T, body string) *kbapi.KibanaHTTPAPIsAlertingActionPolicyResponse {
	t.Helper()
	var policy kbapi.KibanaHTTPAPIsAlertingActionPolicyResponse
	require.NoError(t, json.Unmarshal([]byte(body), &policy))
	return &policy
}

func TestToAPIPutBody_minimalPolicyAlwaysSendsEnabled(t *testing.T) {
	t.Parallel()

	for name, enabled := range map[string]bool{"enabled": true, "disabled": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			m := Model{
				Name:         types.StringValue("On-call"),
				Description:  types.StringNull(),
				Enabled:      types.BoolValue(enabled),
				Destinations: []destinationModel{{Type: types.StringValue("workflow"), ID: types.StringValue("wf-notify")}},
			}

			body, diags := m.toAPIPutBody(context.Background())
			require.False(t, diags.HasError(), "unexpected diagnostics: %v", diags)

			raw, err := json.Marshal(body)
			require.NoError(t, err)
			enabledJSON, _ := json.Marshal(enabled)
			require.JSONEq(t, `{
				"name": "On-call",
				"enabled": `+string(enabledJSON)+`,
				"destinations": [{"type": "workflow", "id": "wf-notify"}]
			}`, string(raw), "a null description must be omitted, enabled always sent")
		})
	}
}

func TestToAPIPutBody_descriptionAndDestinationOrder(t *testing.T) {
	t.Parallel()

	m := Model{
		Name:        types.StringValue("On-call"),
		Description: types.StringValue("Pages the on-call engineer"),
		Enabled:     types.BoolValue(true),
		Destinations: []destinationModel{
			{Type: types.StringValue("workflow"), ID: types.StringValue("wf-b")},
			{Type: types.StringValue("workflow"), ID: types.StringValue("wf-a")},
		},
	}

	body, diags := m.toAPIPutBody(context.Background())
	require.False(t, diags.HasError(), "unexpected diagnostics: %v", diags)

	raw, err := json.Marshal(body)
	require.NoError(t, err)
	require.JSONEq(t, `{
		"name": "On-call",
		"description": "Pages the on-call engineer",
		"enabled": true,
		"destinations": [{"type": "workflow", "id": "wf-b"}, {"type": "workflow", "id": "wf-a"}]
	}`, string(raw))
}

func TestToAPIPutBody_unsupportedDestinationTypeIsAnAttributeError(t *testing.T) {
	t.Parallel()

	m := Model{
		Name:         types.StringValue("On-call"),
		Enabled:      types.BoolValue(true),
		Destinations: []destinationModel{{Type: types.StringValue("email"), ID: types.StringValue("x")}},
	}

	_, diags := m.toAPIPutBody(context.Background())

	require.True(t, diags.HasError())
	require.Contains(t, diags[0].Detail(), `"email"`)
}

func TestPopulateFromAPI_mapsEveryGroup5Field(t *testing.T) {
	t.Parallel()

	var m Model
	diags := m.populateFromAPI(context.Background(), decodePolicy(t, `{
		"id": "oncall",
		"name": "On-call",
		"description": "Pages the on-call engineer",
		"enabled": false,
		"snoozed_until": "2030-01-01T00:00:00.000Z",
		"created_at": "2026-01-02T03:04:05.000Z",
		"updated_at": "2026-01-03T03:04:05.123Z",
		"destinations": [{"type": "workflow", "id": "wf-b"}, {"type": "workflow", "id": "wf-a"}]
	}`))

	require.False(t, diags.HasError(), "unexpected diagnostics: %v", diags)
	require.Equal(t, "On-call", m.Name.ValueString())
	require.Equal(t, "Pages the on-call engineer", m.Description.ValueString())
	require.Equal(t, types.BoolValue(false), m.Enabled)
	require.Equal(t, []destinationModel{
		{Type: types.StringValue("workflow"), ID: types.StringValue("wf-b")},
		{Type: types.StringValue("workflow"), ID: types.StringValue("wf-a")},
	}, m.Destinations, "order must be kept as returned")
	require.Equal(t, "2026-01-02T03:04:05.000Z", m.CreatedAt.ValueString())
	require.Equal(t, "2026-01-03T03:04:05.123Z", m.UpdatedAt.ValueString())
}

func TestPopulateFromAPI_absentDescriptionIsNull(t *testing.T) {
	t.Parallel()

	m := Model{Description: types.StringValue("stale")}
	diags := m.populateFromAPI(context.Background(), decodePolicy(t, `{
		"id": "oncall", "name": "On-call", "enabled": true,
		"created_at": "2026-01-02T03:04:05.000Z", "updated_at": "2026-01-02T03:04:05.000Z",
		"destinations": [{"type": "workflow", "id": "wf"}]
	}`))

	require.False(t, diags.HasError(), "unexpected diagnostics: %v", diags)
	require.True(t, m.Description.IsNull())
}

func TestPopulateFromAPI_unknownDestinationTypeFails(t *testing.T) {
	t.Parallel()

	var m Model
	diags := m.populateFromAPI(context.Background(), decodePolicy(t, `{
		"id": "oncall", "name": "On-call", "enabled": true,
		"created_at": "2026-01-02T03:04:05.000Z", "updated_at": "2026-01-02T03:04:05.000Z",
		"destinations": [{"type": "pager", "id": "p1"}]
	}`))

	require.True(t, diags.HasError())
	require.Contains(t, diags[0].Detail(), `"pager"`)
	require.Contains(t, diags[0].Detail(), "Upgrade the provider")
}
