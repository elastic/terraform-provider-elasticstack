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

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func stringList(values ...string) types.List {
	elements := make([]attr.Value, len(values))
	for i, v := range values {
		elements[i] = types.StringValue(v)
	}
	return types.ListValueMust(types.StringType, elements)
}

func basePlan() Model {
	return Model{
		Name:         types.StringValue("On-call"),
		Enabled:      types.BoolValue(true),
		Destinations: []destinationModel{{Type: types.StringValue("workflow"), ID: types.StringValue("wf")}},
	}
}

const baseResponse = `"id": "oncall", "name": "On-call", "enabled": true,
	"created_at": "2026-01-02T03:04:05.000Z", "updated_at": "2026-01-02T03:04:05.000Z",
	"destinations": [{"type": "workflow", "id": "wf"}]`

func putBodyJSON(t *testing.T, m Model) map[string]json.RawMessage {
	t.Helper()
	body, diags := m.toAPIPutBody(context.Background())
	require.False(t, diags.HasError(), "unexpected diagnostics: %v", diags)
	raw, err := json.Marshal(body)
	require.NoError(t, err)
	var fields map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(raw, &fields))
	return fields
}

func TestToAPIPutBody_omitsAbsentOptionalObjects(t *testing.T) {
	t.Parallel()

	fields := putBodyJSON(t, basePlan())

	for _, key := range []string{"matcher", "grouping", "throttle", "description"} {
		require.NotContains(t, fields, key, "a null %s must be omitted from the PUT body", key)
	}
}

func TestToAPIPutBody_matcher(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		matcher *matcherModel
		want    string
	}{
		"tags and expression": {
			matcher: &matcherModel{Tags: stringList("prod", "db"), Expression: types.StringValue("data.host.name : web-*")},
			want:    `{"tags": ["prod", "db"], "expression": "data.host.name : web-*"}`,
		},
		"tags only": {
			matcher: &matcherModel{Tags: stringList("prod"), Expression: types.StringNull()},
			want:    `{"tags": ["prod"]}`,
		},
		"expression only": {
			matcher: &matcherModel{Tags: types.ListNull(types.StringType), Expression: types.StringValue("severity : critical")},
			want:    `{"expression": "severity : critical"}`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			m := basePlan()
			m.Matcher = tc.matcher
			require.JSONEq(t, tc.want, string(putBodyJSON(t, m)["matcher"]))
		})
	}
}

func TestToAPIPutBody_groupingVariants(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		grouping *groupingModel
		want     string
	}{
		"per_alert": {grouping: &groupingModel{Mode: types.StringValue("per_alert"), Fields: types.ListNull(types.StringType)}, want: `{"mode": "per_alert"}`},
		"all":       {grouping: &groupingModel{Mode: types.StringValue("all"), Fields: types.ListNull(types.StringType)}, want: `{"mode": "all"}`},
		"per_field": {
			grouping: &groupingModel{Mode: types.StringValue("per_field"), Fields: stringList("data.host.name", "data.service.name")},
			want:     `{"mode": "per_field", "fields": ["data.host.name", "data.service.name"]}`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			m := basePlan()
			m.Grouping = tc.grouping
			require.JSONEq(t, tc.want, string(putBodyJSON(t, m)["grouping"]))
		})
	}
}

func TestToAPIPutBody_throttleVariants(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		throttle *throttleModel
		want     string
	}{
		"on_status_change": {throttle: &throttleModel{Strategy: types.StringValue("on_status_change"), Interval: types.StringNull()}, want: `{"strategy": "on_status_change"}`},
		"every_time":       {throttle: &throttleModel{Strategy: types.StringValue("every_time"), Interval: types.StringNull()}, want: `{"strategy": "every_time"}`},
		"per_status_interval": {
			throttle: &throttleModel{Strategy: types.StringValue("per_status_interval"), Interval: types.StringValue("5m")},
			want:     `{"strategy": "per_status_interval", "interval": "5m"}`,
		},
		"time_interval": {throttle: &throttleModel{Strategy: types.StringValue("time_interval"), Interval: types.StringValue("1h")}, want: `{"strategy": "time_interval", "interval": "1h"}`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			m := basePlan()
			m.Throttle = tc.throttle
			require.JSONEq(t, tc.want, string(putBodyJSON(t, m)["throttle"]))
		})
	}
}

func TestPopulateFromAPI_optionalObjects(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		extra    string
		matcher  *matcherModel
		grouping *groupingModel
		throttle *throttleModel
	}{
		"absent objects read back as null": {},
		"matcher with tags and expression": {
			extra:   `"matcher": {"tags": ["prod", "db"], "expression": "data.host.name : web-*"}`,
			matcher: &matcherModel{Tags: stringList("prod", "db"), Expression: types.StringValue("data.host.name : web-*")},
		},
		"matcher with expression only": {
			extra:   `"matcher": {"expression": "severity : critical"}`,
			matcher: &matcherModel{Tags: types.ListNull(types.StringType), Expression: types.StringValue("severity : critical")},
		},
		"per_alert grouping": {
			extra:    `"grouping": {"mode": "per_alert"}`,
			grouping: &groupingModel{Mode: types.StringValue("per_alert"), Fields: types.ListNull(types.StringType)},
		},
		"all grouping with interval throttle": {
			extra:    `"grouping": {"mode": "all"}, "throttle": {"strategy": "time_interval", "interval": "15m"}`,
			grouping: &groupingModel{Mode: types.StringValue("all"), Fields: types.ListNull(types.StringType)},
			throttle: &throttleModel{Strategy: types.StringValue("time_interval"), Interval: types.StringValue("15m")},
		},
		"per_field grouping": {
			extra:    `"grouping": {"mode": "per_field", "fields": ["data.host.name"]}`,
			grouping: &groupingModel{Mode: types.StringValue("per_field"), Fields: stringList("data.host.name")},
		},
		"on_status_change throttle": {
			extra:    `"throttle": {"strategy": "on_status_change"}`,
			throttle: &throttleModel{Strategy: types.StringValue("on_status_change"), Interval: types.StringNull()},
		},
		"per_status_interval throttle": {
			extra:    `"throttle": {"strategy": "per_status_interval", "interval": "5m"}`,
			throttle: &throttleModel{Strategy: types.StringValue("per_status_interval"), Interval: types.StringValue("5m")},
		},
		"every_time throttle": {
			extra:    `"throttle": {"strategy": "every_time"}`,
			throttle: &throttleModel{Strategy: types.StringValue("every_time"), Interval: types.StringNull()},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			body := `{` + baseResponse
			if tc.extra != "" {
				body += `, ` + tc.extra
			}
			body += `}`

			// Start from stale values so the test proves absent objects are cleared.
			m := Model{
				Matcher:  &matcherModel{Tags: stringList("stale")},
				Grouping: &groupingModel{Mode: types.StringValue("all")},
				Throttle: &throttleModel{Strategy: types.StringValue("every_time")},
			}
			diags := m.populateFromAPI(context.Background(), decodePolicy(t, body))

			require.False(t, diags.HasError(), "unexpected diagnostics: %v", diags)
			require.Equal(t, tc.matcher, m.Matcher)
			require.Equal(t, tc.grouping, m.Grouping)
			require.Equal(t, tc.throttle, m.Throttle)
		})
	}
}

func TestPopulateFromAPI_unknownDiscriminatorsFail(t *testing.T) {
	t.Parallel()

	for name, extra := range map[string]string{
		"grouping": `"grouping": {"mode": "per_tenant"}`,
		"throttle": `"throttle": {"strategy": "exponential"}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var m Model
			diags := m.populateFromAPI(context.Background(), decodePolicy(t, `{`+baseResponse+`, `+extra+`}`))

			require.True(t, diags.HasError())
			require.Contains(t, diags[0].Detail(), "Upgrade the provider")
		})
	}
}
