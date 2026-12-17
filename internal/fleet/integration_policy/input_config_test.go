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

package integrationpolicy

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/elastic/terraform-provider-elasticstack/generated/kbapi"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/stretchr/testify/require"
)

// APM package policy as returned by the typed GET after Kibana's APM plugin has
// written its API keys into the input config.
const apmPolicyWithKeys = `{
  "id": "apm-pp", "name": "apm", "namespace": "default", "enabled": true,
  "revision": 2, "version": "WzEsMV0=",
  "created_at": "", "created_by": "", "updated_at": "", "updated_by": "",
  "package": {"name": "apm", "version": "9.4.2"},
  "inputs": [{
    "id": "apm-pp", "type": "apm", "policy_template": "apmserver", "enabled": true,
    "vars": {"host": {"type": "text", "value": "0.0.0.0:8200"}},
    "config": {"apm-server": {"value": {
      "rum": {"source_mapping": {"metadata": [], "elasticsearch": {"api_key": "sm-id:sm-secret"}}},
      "agent_config": [],
      "agent": {"config": {"elasticsearch": {"api_key": "ac-id:ac-secret"}}}
    }}},
    "streams": [],
    "compiled_input": {"apm-server": {"host": "0.0.0.0:8200"}}
  }]
}`

// The same policy after a simplified update: the input id changed, a var was
// updated, and the APM plugin rewrote the source map metadata but the API keys
// are gone.
const apmPolicyAfterSimplifiedUpdate = `{
  "id": "apm-pp", "name": "apm", "namespace": "default", "enabled": true,
  "revision": 3, "version": "WzIsMV0=",
  "created_at": "", "created_by": "", "updated_at": "", "updated_by": "",
  "package": {"name": "apm", "version": "9.4.2"},
  "inputs": [{
    "id": "apm-apmserver-apm-pp", "type": "apm", "policy_template": "apmserver", "enabled": true,
    "vars": {"host": {"type": "text", "value": "0.0.0.0:8201"}},
    "config": {"apm-server": {"value": {
      "rum": {"source_mapping": {"metadata": [{"service": {"name": "web"}}]}},
      "agent_config": []
    }}},
    "streams": [],
    "compiled_input": {"apm-server": {"host": "0.0.0.0:8201"}}
  }]
}`

func mustPolicy(t *testing.T, data string) *kbapi.PackagePolicy {
	t.Helper()
	var p kbapi.PackagePolicy
	require.NoError(t, json.Unmarshal([]byte(data), &p))
	return &p
}

func TestSnapshotInputConfig(t *testing.T) {
	t.Run("records input config by type and policy template", func(t *testing.T) {
		snapshot, err := snapshotInputConfig(mustPolicy(t, apmPolicyWithKeys))
		require.NoError(t, err)
		require.False(t, snapshot.isEmpty())
		require.Contains(t, snapshot.inputs, "apm\x00apmserver")
		require.Empty(t, snapshot.streams)
	})

	t.Run("empty when no input or stream has config", func(t *testing.T) {
		snapshot, err := snapshotInputConfig(mustPolicy(t, `{
			"id": "p", "name": "p", "enabled": true, "revision": 1,
			"created_at": "", "created_by": "", "updated_at": "", "updated_by": "",
			"inputs": [{"type": "tcp", "policy_template": "tcp", "enabled": true,
				"streams": [{"enabled": true, "data_stream": {"type": "logs", "dataset": "tcp.generic"}}]}]
		}`))
		require.NoError(t, err)
		require.True(t, snapshot.isEmpty())
	})

	t.Run("records stream config by dataset", func(t *testing.T) {
		snapshot, err := snapshotInputConfig(mustPolicy(t, `{
			"id": "p", "name": "p", "enabled": true, "revision": 1,
			"created_at": "", "created_by": "", "updated_at": "", "updated_by": "",
			"inputs": [{"type": "tcp", "policy_template": "tcp", "enabled": true,
				"streams": [{"enabled": true, "data_stream": {"type": "logs", "dataset": "tcp.generic"},
					"config": {"extra": {"value": 1}}}]}]
		}`))
		require.NoError(t, err)
		require.Empty(t, snapshot.inputs)
		require.Equal(t, map[string]any{"extra": map[string]any{"value": float64(1)}}, snapshot.streams["tcp\x00tcp\x00tcp.generic"])
	})

	t.Run("ambiguous identities are skipped", func(t *testing.T) {
		snapshot, err := snapshotInputConfig(mustPolicy(t, `{
			"id": "p", "name": "p", "enabled": true, "revision": 1,
			"created_at": "", "created_by": "", "updated_at": "", "updated_by": "",
			"inputs": [
				{"type": "x", "enabled": true, "streams": [], "config": {"a": {"value": 1}}},
				{"type": "x", "enabled": true, "streams": [], "config": {"b": {"value": 2}}},
				{"type": "x", "enabled": true, "streams": [], "config": {"c": {"value": 3}}}
			]
		}`))
		require.NoError(t, err)
		require.True(t, snapshot.isEmpty())
	})

	t.Run("nil policy", func(t *testing.T) {
		snapshot, err := snapshotInputConfig(nil)
		require.NoError(t, err)
		require.True(t, snapshot.isEmpty())
	})
}

func TestDeepFill(t *testing.T) {
	dst := map[string]any{
		"kept":      "new",
		"nested":    map[string]any{"b": "new-b"},
		"nulled":    nil,
		"both_null": nil,
		"list":      []any{"new"},
	}
	src := map[string]any{
		"kept":         "old",
		"missing":      "old-missing",
		"missing_null": nil,
		"nested":       map[string]any{"a": "old-a", "b": "old-b", "c": nil},
		"nulled":       "old-nulled",
		"both_null":    nil,
		"list":         []any{"old"},
	}
	require.True(t, deepFill(dst, src))
	require.Equal(t, map[string]any{
		"kept":         "new",
		"missing":      "old-missing",
		"missing_null": nil,
		"nested":       map[string]any{"a": "old-a", "b": "new-b", "c": nil},
		"nulled":       "old-nulled",
		"both_null":    nil,
		"list":         []any{"new"},
	}, dst)

	require.False(t, deepFill(dst, src), "a second fill must be a no-op")
}

func TestDeepFill_NullOnlyChange(t *testing.T) {
	t.Run("a nested key with a null value removed under a kept parent is restored", func(t *testing.T) {
		dst := map[string]any{"parent": map[string]any{"kept": 1}}
		src := map[string]any{"parent": map[string]any{"kept": 1, "removed": nil}}
		require.True(t, deepFill(dst, src))
		require.Equal(t, map[string]any{"parent": map[string]any{"kept": 1, "removed": nil}}, dst)
	})

	t.Run("a key null on both sides is not a change", func(t *testing.T) {
		dst := map[string]any{"parent": map[string]any{"same": nil}}
		src := map[string]any{"parent": map[string]any{"same": nil}}
		require.False(t, deepFill(dst, src))
	})
}

func TestRestoreInputConfig(t *testing.T) {
	t.Run("restores APM API keys and keeps values written by the update", func(t *testing.T) {
		snapshot, err := snapshotInputConfig(mustPolicy(t, apmPolicyWithKeys))
		require.NoError(t, err)

		inputs, changed, err := restoreInputConfig(snapshot, mustPolicy(t, apmPolicyAfterSimplifiedUpdate))
		require.NoError(t, err)
		require.True(t, changed)
		require.Len(t, inputs, 1)

		raw := inputs[0]
		require.NotContains(t, raw, "compiled_input")
		require.Equal(t, "apm-apmserver-apm-pp", raw["id"])
		require.Equal(t, "0.0.0.0:8201", raw["vars"].(map[string]any)["host"].(map[string]any)["value"])

		value := raw["config"].(map[string]any)["apm-server"].(map[string]any)["value"].(map[string]any)
		sourceMapping := value["rum"].(map[string]any)["source_mapping"].(map[string]any)
		require.Equal(t, "sm-id:sm-secret", sourceMapping["elasticsearch"].(map[string]any)["api_key"])
		require.Equal(t, []any{map[string]any{"service": map[string]any{"name": "web"}}}, sourceMapping["metadata"])
		require.Equal(t, "ac-id:ac-secret", value["agent"].(map[string]any)["config"].(map[string]any)["elasticsearch"].(map[string]any)["api_key"])
	})

	t.Run("no change when config survived the update", func(t *testing.T) {
		snapshot, err := snapshotInputConfig(mustPolicy(t, apmPolicyWithKeys))
		require.NoError(t, err)

		inputs, changed, err := restoreInputConfig(snapshot, mustPolicy(t, apmPolicyWithKeys))
		require.NoError(t, err)
		require.False(t, changed)
		require.Nil(t, inputs)
	})

	t.Run("restores config removed entirely and stream config", func(t *testing.T) {
		before := `{
			"id": "p", "name": "p", "enabled": true, "revision": 1,
			"created_at": "", "created_by": "", "updated_at": "", "updated_by": "",
			"inputs": [{"id": "p", "type": "osquery", "enabled": true,
				"config": {"osquery": {"value": {"packs": {"pack-1": {"queries": {}}}}}},
				"streams": [{"id": "s", "enabled": true, "data_stream": {"type": "logs", "dataset": "osquery_manager.result"},
					"config": {"extra": {"value": true}}}]}]
		}`
		after := `{
			"id": "p", "name": "p", "enabled": true, "revision": 2,
			"created_at": "", "created_by": "", "updated_at": "", "updated_by": "",
			"inputs": [{"id": "osquery-p", "type": "osquery", "enabled": true,
				"streams": [{"id": "s2", "enabled": true, "data_stream": {"type": "logs", "dataset": "osquery_manager.result"},
					"compiled_stream": {"x": 1}}]}]
		}`
		snapshot, err := snapshotInputConfig(mustPolicy(t, before))
		require.NoError(t, err)

		inputs, changed, err := restoreInputConfig(snapshot, mustPolicy(t, after))
		require.NoError(t, err)
		require.True(t, changed)

		raw := inputs[0]
		require.Equal(t, map[string]any{"osquery": map[string]any{"value": map[string]any{"packs": map[string]any{"pack-1": map[string]any{"queries": map[string]any{}}}}}}, raw["config"])
		stream := raw["streams"].([]any)[0].(map[string]any)
		require.NotContains(t, stream, "compiled_stream")
		require.Equal(t, map[string]any{"extra": map[string]any{"value": true}}, stream["config"])
	})

	t.Run("restores nested keys with null values removed under a kept parent", func(t *testing.T) {
		before := `{
			"id": "p", "name": "p", "enabled": true, "revision": 1,
			"created_at": "", "created_by": "", "updated_at": "", "updated_by": "",
			"inputs": [{"type": "x", "policy_template": "x", "enabled": true,
				"config": {"settings": {"value": {"parent": {"kept": 1, "removed": null}}}},
				"streams": [{"enabled": true, "data_stream": {"type": "logs", "dataset": "x.log"},
					"config": {"settings": {"value": {"opt": null, "kept": true}}}}]}]
		}`
		after := `{
			"id": "p", "name": "p", "enabled": true, "revision": 2,
			"created_at": "", "created_by": "", "updated_at": "", "updated_by": "",
			"inputs": [{"type": "x", "policy_template": "x", "enabled": true,
				"config": {"settings": {"value": {"parent": {"kept": 1}}}},
				"streams": [{"enabled": true, "data_stream": {"type": "logs", "dataset": "x.log"},
					"config": {"settings": {"value": {"kept": true}}}}]}]
		}`
		snapshot, err := snapshotInputConfig(mustPolicy(t, before))
		require.NoError(t, err)

		inputs, changed, err := restoreInputConfig(snapshot, mustPolicy(t, after))
		require.NoError(t, err)
		require.True(t, changed)

		raw := inputs[0]
		parent := raw["config"].(map[string]any)["settings"].(map[string]any)["value"].(map[string]any)["parent"].(map[string]any)
		require.Equal(t, map[string]any{"kept": float64(1), "removed": nil}, parent)
		stream := raw["streams"].([]any)[0].(map[string]any)
		require.Equal(t, map[string]any{"opt": nil, "kept": true}, stream["config"].(map[string]any)["settings"].(map[string]any)["value"])
	})

	t.Run("restores a key that the update left null", func(t *testing.T) {
		before := `{
			"id": "p", "name": "p", "enabled": true, "revision": 1,
			"created_at": "", "created_by": "", "updated_at": "", "updated_by": "",
			"inputs": [{"type": "x", "policy_template": "x", "enabled": true, "streams": [],
				"config": {"settings": {"value": {"a": 1, "b": "kept"}}}}]
		}`
		after := `{
			"id": "p", "name": "p", "enabled": true, "revision": 2,
			"created_at": "", "created_by": "", "updated_at": "", "updated_by": "",
			"inputs": [{"type": "x", "policy_template": "x", "enabled": true, "streams": [],
				"config": {"settings": {"value": {"a": null, "b": "kept"}}}}]
		}`
		snapshot, err := snapshotInputConfig(mustPolicy(t, before))
		require.NoError(t, err)

		inputs, changed, err := restoreInputConfig(snapshot, mustPolicy(t, after))
		require.NoError(t, err)
		require.True(t, changed)
		raw := inputs[0]
		require.Equal(t, map[string]any{"a": float64(1), "b": "kept"}, raw["config"].(map[string]any)["settings"].(map[string]any)["value"])
	})

	t.Run("restores a null config entry value removed by the update", func(t *testing.T) {
		// The generated request type would omit a null `value`; the inputs are
		// sent as read, so the restored null is kept.
		before := `{
			"id": "p", "name": "p", "enabled": true, "revision": 1,
			"created_at": "", "created_by": "", "updated_at": "", "updated_by": "",
			"inputs": [{"type": "x", "policy_template": "x", "enabled": true, "streams": [],
				"config": {"settings": {"type": "text", "value": null}}}]
		}`
		after := `{
			"id": "p", "name": "p", "enabled": true, "revision": 2,
			"created_at": "", "created_by": "", "updated_at": "", "updated_by": "",
			"inputs": [{"type": "x", "policy_template": "x", "enabled": true, "streams": [],
				"config": {"settings": {"type": "text"}}}]
		}`
		snapshot, err := snapshotInputConfig(mustPolicy(t, before))
		require.NoError(t, err)

		inputs, changed, err := restoreInputConfig(snapshot, mustPolicy(t, after))
		require.NoError(t, err)
		require.True(t, changed)
		require.Equal(t, map[string]any{"settings": map[string]any{"type": "text", "value": nil}}, inputs[0]["config"])
	})

	t.Run("keeps fields the generated request types do not model", func(t *testing.T) {
		// A field Kibana added to inputs and streams after the client was
		// generated, and a config entry not shaped {value, type, frozen}.
		before := `{
			"id": "p", "name": "p", "enabled": true, "revision": 1,
			"created_at": "", "created_by": "", "updated_at": "", "updated_by": "",
			"inputs": [{"type": "x", "policy_template": "x", "enabled": true, "future_input_field": {"a": 1},
				"config": {"settings": {"value": {"k": "v"}, "future_entry_field": "e"}},
				"streams": [{"enabled": true, "future_stream_field": "s", "data_stream": {"type": "logs", "dataset": "x.log"},
					"config": {"extra": {"value": true}}}]}]
		}`
		after := `{
			"id": "p", "name": "p", "enabled": true, "revision": 2,
			"created_at": "", "created_by": "", "updated_at": "", "updated_by": "",
			"inputs": [{"type": "x", "policy_template": "x", "enabled": true, "future_input_field": {"a": 1},
				"compiled_input": {"x": 1},
				"streams": [{"enabled": true, "future_stream_field": "s", "data_stream": {"type": "logs", "dataset": "x.log"},
					"compiled_stream": {"x": 1}}]}]
		}`
		snapshot, err := snapshotInputConfig(mustPolicy(t, before))
		require.NoError(t, err)

		inputs, changed, err := restoreInputConfig(snapshot, mustPolicy(t, after))
		require.NoError(t, err)
		require.True(t, changed)

		input := inputs[0]
		require.NotContains(t, input, "compiled_input")
		require.Equal(t, map[string]any{"a": float64(1)}, input["future_input_field"])
		require.Equal(t, map[string]any{"settings": map[string]any{"value": map[string]any{"k": "v"}, "future_entry_field": "e"}}, input["config"])
		stream := input["streams"].([]any)[0].(map[string]any)
		require.NotContains(t, stream, "compiled_stream")
		require.Equal(t, "s", stream["future_stream_field"])
		require.Equal(t, map[string]any{"extra": map[string]any{"value": true}}, stream["config"])
	})

	t.Run("inputs that no longer exist are ignored", func(t *testing.T) {
		snapshot, err := snapshotInputConfig(mustPolicy(t, apmPolicyWithKeys))
		require.NoError(t, err)

		inputs, changed, err := restoreInputConfig(snapshot, mustPolicy(t, `{
			"id": "p", "name": "p", "enabled": true, "revision": 2,
			"created_at": "", "created_by": "", "updated_at": "", "updated_by": "",
			"inputs": [{"type": "other", "enabled": true, "streams": []}]
		}`))
		require.NoError(t, err)
		require.False(t, changed)
		require.Nil(t, inputs)
	})

	t.Run("empty snapshot never changes anything", func(t *testing.T) {
		inputs, changed, err := restoreInputConfig(inputConfigSnapshot{}, mustPolicy(t, apmPolicyAfterSimplifiedUpdate))
		require.NoError(t, err)
		require.False(t, changed)
		require.Nil(t, inputs)
	})
}

func TestInputConfigAmbiguousIdentities(t *testing.T) {
	// Two inputs share type and policy template; only the first has config.
	before := `{
		"id": "p", "name": "p", "enabled": true, "revision": 1,
		"created_at": "", "created_by": "", "updated_at": "", "updated_by": "",
		"inputs": [
			{"id": "a", "type": "x", "policy_template": "t", "enabled": true, "streams": [], "config": {"keys": {"value": "secret"}}},
			{"id": "b", "type": "x", "policy_template": "t", "enabled": true, "streams": []}
		]
	}`

	t.Run("configured and unconfigured duplicates are not snapshotted", func(t *testing.T) {
		snapshot, err := snapshotInputConfig(mustPolicy(t, before))
		require.NoError(t, err)
		require.True(t, snapshot.isEmpty())
	})

	t.Run("configured and unconfigured duplicate streams are not snapshotted", func(t *testing.T) {
		snapshot, err := snapshotInputConfig(mustPolicy(t, `{
			"id": "p", "name": "p", "enabled": true, "revision": 1,
			"created_at": "", "created_by": "", "updated_at": "", "updated_by": "",
			"inputs": [{"type": "x", "enabled": true, "streams": [
				{"enabled": true, "data_stream": {"type": "logs", "dataset": "d"}, "config": {"k": {"value": 1}}},
				{"enabled": true, "data_stream": {"type": "logs", "dataset": "d"}}
			]}]
		}`))
		require.NoError(t, err)
		require.Empty(t, snapshot.streams)
	})

	t.Run("identity that becomes ambiguous after the update is not restored", func(t *testing.T) {
		snapshot, err := snapshotInputConfig(mustPolicy(t, `{
			"id": "p", "name": "p", "enabled": true, "revision": 1,
			"created_at": "", "created_by": "", "updated_at": "", "updated_by": "",
			"inputs": [{"id": "a", "type": "x", "policy_template": "t", "enabled": true, "streams": [], "config": {"keys": {"value": "secret"}}}]
		}`))
		require.NoError(t, err)
		require.False(t, snapshot.isEmpty())

		after := mustPolicy(t, `{
			"id": "p", "name": "p", "enabled": true, "revision": 2,
			"created_at": "", "created_by": "", "updated_at": "", "updated_by": "",
			"inputs": [
				{"id": "a2", "type": "x", "policy_template": "t", "enabled": true, "streams": []},
				{"id": "b2", "type": "x", "policy_template": "t", "enabled": true, "streams": []}
			]
		}`)
		inputs, changed, err := restoreInputConfig(snapshot, after)
		require.NoError(t, err)
		require.False(t, changed)
		require.Nil(t, inputs)
	})
}

func TestRestorePreservedInputConfig_PolicyNotFound(t *testing.T) {
	var methods []string
	client := newTestFleetClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		methods = append(methods, r.Method)
		w.WriteHeader(http.StatusNotFound)
	}))

	snapshot, err := snapshotInputConfig(mustPolicy(t, apmPolicyWithKeys))
	require.NoError(t, err)

	diags := restorePreservedInputConfig(context.Background(), client, "apm-pp", "", snapshot)
	require.True(t, diags.HasError(), "a policy deleted before the restoring read must be an error")
	require.Contains(t, diags.Errors()[0].Detail(), "apm-pp")
	require.Equal(t, []string{http.MethodGet}, methods, "only the restoring read may be sent when the policy is gone")
}

func TestRestorePreservedInputConfig_EmptySnapshotSendsNothing(t *testing.T) {
	client := newTestFleetClient(t, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
	}))
	require.False(t, restorePreservedInputConfig(context.Background(), client, "p", "", inputConfigSnapshot{}).HasError())
}

func TestRestorePreservedInputConfig_RequestBody(t *testing.T) {
	// The input carries a field the generated request types do not model.
	after := mustPolicy(t, strings.Replace(apmPolicyAfterSimplifiedUpdate, `"enabled": true,
    "vars"`, `"enabled": true, "future_input_field": "kept",
    "vars"`, 1))
	policyID := "agent-policy-1"
	after.PolicyId = &policyID
	after.PolicyIds = &[]string{policyID}
	// Kibana before 9.0.0 clears an omitted output_id.
	outputID := "custom-output"
	after.OutputId = &outputID
	readJSON, writtenJSON := readAndWriteResponses(t, after)

	var putBody map[string]any
	var putQuery, putContentType string
	client := newTestFleetClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPut {
			putQuery, putContentType = r.URL.RawQuery, r.Header.Get("Content-Type")
			if err := json.NewDecoder(r.Body).Decode(&putBody); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_, _ = w.Write(writtenJSON)
			return
		}
		_, _ = w.Write(readJSON)
	}))

	snapshot, err := snapshotInputConfig(mustPolicy(t, apmPolicyWithKeys))
	require.NoError(t, err)
	diags := restorePreservedInputConfig(context.Background(), client, "apm-pp", "", snapshot)
	require.Empty(t, diags)

	require.NotNil(t, putBody, "a restoring update must be sent")
	keys := make([]string, 0, len(putBody))
	for k := range putBody {
		keys = append(keys, k)
	}
	require.ElementsMatch(t, []string{"inputs", "policy_id", "policy_ids", "output_id", "version"}, keys, "the restoring update must carry only these fields")
	require.Equal(t, policyID, putBody["policy_id"])
	require.Equal(t, []any{policyID}, putBody["policy_ids"])
	require.Equal(t, outputID, putBody["output_id"])
	require.Equal(t, *after.Version, putBody["version"], "the restoring update must carry the version token of the restoring read")
	require.Empty(t, putQuery, "the restoring update must use the typed format")
	require.Equal(t, "application/json", putContentType)

	inputs := putBody["inputs"].([]any)
	require.Len(t, inputs, 1)
	input := inputs[0].(map[string]any)
	require.Equal(t, "kept", input["future_input_field"], "fields the generated request types do not model must be sent")
	require.NotContains(t, input, "compiled_input")
	value := input["config"].(map[string]any)["apm-server"].(map[string]any)["value"].(map[string]any)
	require.Equal(t, "ac-id:ac-secret", value["agent"].(map[string]any)["config"].(map[string]any)["elasticsearch"].(map[string]any)["api_key"])
}

func TestRestorePreservedInputConfig_StaleSnapshot(t *testing.T) {
	// The policy was also written between the snapshot (revision 2) and the
	// restoring read, which shows revision 4 instead of 3.
	after := mustPolicy(t, apmPolicyAfterSimplifiedUpdate)
	after.Revision = 4
	readJSON, writtenJSON := readAndWriteResponses(t, after)

	var methods []string
	var putBody map[string]any
	client := newTestFleetClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		methods = append(methods, r.Method)
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPut {
			if err := json.NewDecoder(r.Body).Decode(&putBody); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_, _ = w.Write(writtenJSON)
			return
		}
		_, _ = w.Write(readJSON)
	}))

	snapshot, err := snapshotInputConfig(mustPolicy(t, apmPolicyWithKeys))
	require.NoError(t, err)
	diags := restorePreservedInputConfig(context.Background(), client, "apm-pp", "", snapshot)
	require.False(t, diags.HasError(), "an unexpected revision must not fail the update: %v", diags)
	requireModifiedDuringUpdateWarning(t, diags, "apm-pp", "revision 2 before the update, 4 after it, expected 3")
	require.Equal(t, []string{http.MethodGet, http.MethodPut}, methods, "the config must still be written back")
	require.Equal(t, *after.Version, putBody["version"], "the restoring update must carry the version token of the restoring read")
}

// readAndWriteResponses returns the response bodies of a typed read that
// returns policy and of a restoring write based on that read: the same policy
// one revision later.
func readAndWriteResponses(t *testing.T, policy *kbapi.PackagePolicy) (readJSON, writtenJSON []byte) {
	t.Helper()
	readJSON, err := json.Marshal(map[string]any{"item": policy})
	require.NoError(t, err)
	written := *policy
	written.Revision = policy.Revision + 1
	writtenJSON, err = json.Marshal(map[string]any{"item": written})
	require.NoError(t, err)
	return readJSON, writtenJSON
}

// requireModifiedDuringUpdateWarning asserts that diags hold exactly one
// warning, about the policy being written while it was updated, whose detail
// contains every given fragment.
func requireModifiedDuringUpdateWarning(t *testing.T, diags diag.Diagnostics, fragments ...string) {
	t.Helper()
	warnings := diags.Warnings()
	require.Len(t, warnings, 1, "%v", diags)
	require.Equal(t, "Integration policy modified during update", warnings[0].Summary())
	for _, fragment := range fragments {
		require.Contains(t, warnings[0].Detail(), fragment)
	}
}

// osqueryPolicy is a typed package policy with the given revision and packs in
// its input config. No packs means no input config.
func osqueryPolicy(t *testing.T, revision int, packs ...string) map[string]any {
	t.Helper()
	input := map[string]any{"id": "osquery-pp", "type": "osquery", "policy_template": "osquery_manager", "enabled": true, "streams": []any{}}
	if len(packs) > 0 {
		packConfig := map[string]any{}
		for _, pack := range packs {
			packConfig[pack] = map[string]any{"queries": map[string]any{}}
		}
		input["config"] = map[string]any{"osquery": map[string]any{"value": map[string]any{"packs": packConfig}}}
	}
	return map[string]any{
		"id": "osquery-pp", "name": "osquery", "namespace": "default", "enabled": true,
		"revision": revision, "version": fmt.Sprintf("v%d", revision),
		"created_at": "", "created_by": "", "updated_at": "", "updated_by": "",
		"package": map[string]any{"name": "osquery_manager", "version": "1.0.0"},
		"inputs":  []any{input},
	}
}

// fakeFleet serves a single package policy. A simplified PUT drops the input
// config, as Kibana does, and bumps the revision; a typed PUT replaces the
// inputs, and is answered with 409 when it carries a version token other than
// the policy's, as Kibana 9.6.0 does, unless ignoreVersion is set, as Kibana
// before 9.6.0. beforeSimplifiedPut and beforeTypedPut, when set, run once,
// before the next PUT of their kind, to model a concurrent write.
type fakeFleet struct {
	t                   *testing.T
	policy              map[string]any
	beforeSimplifiedPut func(f *fakeFleet)
	beforeTypedPut      func(f *fakeFleet)
	ignoreVersion       bool
	getStatus           int
	simplifiedPutStatus int
	typedPutStatus      int
	requests            []string
	typedPutBody        map[string]any
}

func (f *fakeFleet) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	simplified := r.URL.Query().Get("format") == "simplified"
	f.requests = append(f.requests, fmt.Sprintf("%s simplified=%t", r.Method, simplified))
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.Method == http.MethodGet && f.getStatus != 0:
		f.writeError(w, f.getStatus)
		return
	case r.Method == http.MethodPut && simplified && f.simplifiedPutStatus != 0:
		f.writeError(w, f.simplifiedPutStatus)
		return
	case r.Method == http.MethodPut && simplified:
		if hook := f.beforeSimplifiedPut; hook != nil {
			f.beforeSimplifiedPut = nil
			hook(f)
		}
		f.policy = osqueryPolicy(f.t, f.policy["revision"].(int)+1)
	case r.Method == http.MethodPut && f.typedPutStatus != 0:
		f.writeError(w, f.typedPutStatus)
		return
	case r.Method == http.MethodPut:
		if hook := f.beforeTypedPut; hook != nil {
			f.beforeTypedPut = nil
			hook(f)
		}
		if err := json.NewDecoder(r.Body).Decode(&f.typedPutBody); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if version, ok := f.typedPutBody["version"]; ok && version != f.policy["version"] && !f.ignoreVersion {
			f.writeError(w, http.StatusConflict)
			return
		}
		next := osqueryPolicy(f.t, f.policy["revision"].(int)+1)
		next["inputs"] = f.typedPutBody["inputs"]
		f.policy = next
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"item": f.policy})
}

func (f *fakeFleet) writeError(w http.ResponseWriter, status int) {
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, `{"statusCode":%d,"error":"error","message":"boom"}`, status)
}

// requirePacks asserts the Osquery packs sent in the last restoring update.
func (f *fakeFleet) requirePacks(packs ...string) {
	f.t.Helper()
	require.NotNil(f.t, f.typedPutBody, "a restoring update must be sent")
	require.ElementsMatch(f.t, packs, packNames(f.typedPutBody), "packs sent in the restoring update")
}

// requireStoredPacks asserts the Osquery packs of the policy as stored.
func (f *fakeFleet) requireStoredPacks(packs ...string) {
	f.t.Helper()
	require.ElementsMatch(f.t, packs, packNames(f.policy), "packs stored in the policy")
}

// packNames returns the names of the Osquery packs in the config of the first
// input of a package policy or package policy request.
func packNames(policy map[string]any) []string {
	inputs, _ := policy["inputs"].([]any)
	if len(inputs) == 0 {
		return nil
	}
	input, _ := inputs[0].(map[string]any)
	config, _ := input["config"].(map[string]any)
	osquery, _ := config["osquery"].(map[string]any)
	value, _ := osquery["value"].(map[string]any)
	packs, _ := value["packs"].(map[string]any)
	names := make([]string, 0, len(packs))
	for name := range packs {
		names = append(names, name)
	}
	return names
}

// shortenRestoreBackoff makes the retries of the restore immediate for the
// duration of the test.
func shortenRestoreBackoff(t *testing.T) {
	t.Helper()
	saved := restoreBackoff
	restoreBackoff.Initial = time.Millisecond
	restoreBackoff.Max = time.Millisecond
	t.Cleanup(func() { restoreBackoff = saved })
}

func osqueryUpdateBody() kbapi.PackagePolicyRequestMappedInputs {
	return kbapi.PackagePolicyRequestMappedInputs{
		Name:    "osquery",
		Package: kbapi.PackagePolicyRequestPackage{Name: "osquery_manager", Version: "1.0.0"},
	}
}

func TestUpdatePackagePolicyPreservingInputConfig(t *testing.T) {
	for name, status := range map[string]int{"fails": http.StatusInternalServerError, "does not find the policy": http.StatusNotFound} {
		t.Run("a snapshot read that "+name+" prevents the simplified update", func(t *testing.T) {
			fake := &fakeFleet{t: t, policy: osqueryPolicy(t, 1, "pack-1"), getStatus: status}
			client := newTestFleetClient(t, fake)

			policy, restoreDiags, diags := updatePackagePolicyPreservingInputConfig(context.Background(), client, "osquery-pp", "", osqueryUpdateBody())
			require.True(t, diags.HasError(), "a snapshot read that %s must be an error", name)
			require.Nil(t, policy)
			require.Empty(t, restoreDiags)
			require.Equal(t, []string{"GET simplified=false"}, fake.requests, "no update may be sent without a snapshot")
		})
	}

	t.Run("a failed simplified update is an error and nothing is restored", func(t *testing.T) {
		fake := &fakeFleet{t: t, policy: osqueryPolicy(t, 1, "pack-1"), simplifiedPutStatus: http.StatusInternalServerError}
		client := newTestFleetClient(t, fake)

		policy, restoreDiags, diags := updatePackagePolicyPreservingInputConfig(context.Background(), client, "osquery-pp", "", osqueryUpdateBody())
		require.True(t, diags.HasError())
		require.Nil(t, policy)
		require.Empty(t, restoreDiags)
		require.Equal(t, []string{"GET simplified=false", "PUT simplified=true"}, fake.requests)
	})

	t.Run("config removed by the update is restored", func(t *testing.T) {
		fake := &fakeFleet{t: t, policy: osqueryPolicy(t, 1, "pack-1", "pack-2")}
		client := newTestFleetClient(t, fake)

		policy, restoreDiags, diags := updatePackagePolicyPreservingInputConfig(context.Background(), client, "osquery-pp", "", osqueryUpdateBody())
		require.Empty(t, diags)
		require.Empty(t, restoreDiags)
		require.NotNil(t, policy)
		require.Equal(t, []string{"GET simplified=false", "PUT simplified=true", "GET simplified=false", "PUT simplified=false"}, fake.requests)
		fake.requirePacks("pack-1", "pack-2")
		fake.requireStoredPacks("pack-1", "pack-2")
	})

	t.Run("a write between the snapshot and the update is a warning and the config is still restored", func(t *testing.T) {
		fake := &fakeFleet{
			t:      t,
			policy: osqueryPolicy(t, 1, "pack-1", "pack-2"),
			beforeSimplifiedPut: func(f *fakeFleet) {
				// Osquery deletes pack-2 after the snapshot was taken.
				f.policy = osqueryPolicy(f.t, f.policy["revision"].(int)+1, "pack-1")
			},
		}
		client := newTestFleetClient(t, fake)

		policy, restoreDiags, diags := updatePackagePolicyPreservingInputConfig(context.Background(), client, "osquery-pp", "", osqueryUpdateBody())
		require.Empty(t, diags)
		require.NotNil(t, policy)
		require.False(t, restoreDiags.HasError(), "an unexpected revision must not fail the update: %v", restoreDiags)
		requireModifiedDuringUpdateWarning(t, restoreDiags, "osquery-pp", "revision 1 before the update, 3 after it, expected 2")
		require.Equal(t, []string{"GET simplified=false", "PUT simplified=true", "GET simplified=false", "PUT simplified=false"}, fake.requests)
		// The snapshot is written back as it was read, so the pack removed in
		// the meantime comes back; the warning tells the user to check.
		fake.requirePacks("pack-1", "pack-2")
	})

	t.Run("a pack added between the restoring read and the restoring update is kept", func(t *testing.T) {
		shortenRestoreBackoff(t)
		fake := &fakeFleet{
			t:      t,
			policy: osqueryPolicy(t, 1, "pack-1"),
			beforeTypedPut: func(f *fakeFleet) {
				// Osquery assigns pack-3 after the restoring read, so the
				// version token of that read is outdated.
				f.policy = osqueryPolicy(f.t, f.policy["revision"].(int)+1, "pack-3")
			},
		}
		client := newTestFleetClient(t, fake)

		policy, restoreDiags, diags := updatePackagePolicyPreservingInputConfig(context.Background(), client, "osquery-pp", "", osqueryUpdateBody())
		require.Empty(t, diags)
		require.NotNil(t, policy)
		require.False(t, restoreDiags.HasError(), "%v", restoreDiags)
		// The other write came after the snapshot, so the snapshot may hold
		// config it removed on purpose.
		requireModifiedDuringUpdateWarning(t, restoreDiags, "osquery-pp", "revision 1 before the update, 3 after it, expected 2")
		require.Equal(t, []string{
			"GET simplified=false", "PUT simplified=true",
			"GET simplified=false", "PUT simplified=false",
			"GET simplified=false", "PUT simplified=false",
		}, fake.requests, "the rejected restoring update must be retried after reading the policy again")
		fake.requireStoredPacks("pack-1", "pack-3")
	})

	t.Run("a write that restores the config itself ends the retries", func(t *testing.T) {
		shortenRestoreBackoff(t)
		fake := &fakeFleet{
			t:      t,
			policy: osqueryPolicy(t, 1, "pack-1"),
			beforeTypedPut: func(f *fakeFleet) {
				f.policy = osqueryPolicy(f.t, f.policy["revision"].(int)+1, "pack-1")
			},
		}
		client := newTestFleetClient(t, fake)

		policy, restoreDiags, diags := updatePackagePolicyPreservingInputConfig(context.Background(), client, "osquery-pp", "", osqueryUpdateBody())
		require.Empty(t, diags)
		require.NotNil(t, policy)
		require.Empty(t, restoreDiags)
		require.Equal(t, []string{
			"GET simplified=false", "PUT simplified=true",
			"GET simplified=false", "PUT simplified=false",
			"GET simplified=false",
		}, fake.requests, "no restoring update may be sent when nothing is left to restore")
		fake.requireStoredPacks("pack-1")
	})

	t.Run("a write overwritten by a stack that accepts an outdated version token is an error", func(t *testing.T) {
		fake := &fakeFleet{
			t:             t,
			policy:        osqueryPolicy(t, 1, "pack-1"),
			ignoreVersion: true,
			beforeTypedPut: func(f *fakeFleet) {
				f.policy = osqueryPolicy(f.t, f.policy["revision"].(int)+1, "pack-3")
			},
		}
		client := newTestFleetClient(t, fake)

		policy, restoreDiags, diags := updatePackagePolicyPreservingInputConfig(context.Background(), client, "osquery-pp", "", osqueryUpdateBody())
		require.Empty(t, diags)
		require.NotNil(t, policy)
		require.Empty(t, restoreDiags.Warnings(), "the restoring read was not preceded by another write")
		errs := restoreDiags.Errors()
		require.Len(t, errs, 1, "only the overwrite error, the config itself was restored: %v", restoreDiags)
		require.Equal(t, "Integration policy write by another client overwritten", errs[0].Summary())
		require.Contains(t, errs[0].Detail(), `"osquery-pp"`)
		require.Contains(t, errs[0].Detail(), "revision 2 when read, 4 after the write, expected 3")
		require.Equal(t, []string{"GET simplified=false", "PUT simplified=true", "GET simplified=false", "PUT simplified=false"}, fake.requests)
		// The stack cannot be stopped from losing pack-3; the error reports it.
		fake.requireStoredPacks("pack-1")
	})
}

// requireConfigNotRestoredError asserts that the diagnostics tell the user the
// config removed by the update was not written back and that re-running apply
// does not bring it back.
func requireConfigNotRestoredError(t *testing.T, diags diag.Diagnostics) {
	t.Helper()
	for _, d := range diags.Errors() {
		if d.Summary() == "Integration policy input config not restored" {
			require.Contains(t, d.Detail(), "Re-running apply does not restore it")
			return
		}
	}
	require.Fail(t, "missing the input config not restored error", "%v", diags)
}

// When writing the config back fails, the simplified update has still been
// applied: its response is returned so that the caller can save state from it,
// and the failure is reported separately in restoreDiags.
func TestUpdatePackagePolicyPreservingInputConfig_RestoreFailure(t *testing.T) {
	t.Run("restoring read fails", func(t *testing.T) {
		fake := &fakeFleet{t: t, policy: osqueryPolicy(t, 1, "pack-1")}
		fake.beforeSimplifiedPut = func(f *fakeFleet) { f.getStatus = http.StatusInternalServerError }
		client := newTestFleetClient(t, fake)

		policy, restoreDiags, diags := updatePackagePolicyPreservingInputConfig(context.Background(), client, "osquery-pp", "", osqueryUpdateBody())
		require.Empty(t, diags)
		require.NotNil(t, policy, "the simplified update's response must be returned")
		require.InDelta(t, 2, policy.Revision, 0, "the policy must be the simplified update's response")
		require.True(t, restoreDiags.HasError())
		requireConfigNotRestoredError(t, restoreDiags)
		require.Equal(t, []string{"GET simplified=false", "PUT simplified=true", "GET simplified=false"}, fake.requests)
	})

	t.Run("restoring update fails", func(t *testing.T) {
		fake := &fakeFleet{t: t, policy: osqueryPolicy(t, 1, "pack-1"), typedPutStatus: http.StatusInternalServerError}
		client := newTestFleetClient(t, fake)

		policy, restoreDiags, diags := updatePackagePolicyPreservingInputConfig(context.Background(), client, "osquery-pp", "", osqueryUpdateBody())
		require.Empty(t, diags)
		require.NotNil(t, policy, "the simplified update's response must be returned")
		require.InDelta(t, 2, policy.Revision, 0, "the policy must be the simplified update's response")
		require.Len(t, restoreDiags.Errors(), 2, "the restoring update error and the config not restored error: %v", restoreDiags)
		requireConfigNotRestoredError(t, restoreDiags)
		require.Equal(t, []string{"GET simplified=false", "PUT simplified=true", "GET simplified=false", "PUT simplified=false"}, fake.requests,
			"only a conflict is retried")
	})

	t.Run("restoring update rejected with a conflict on every attempt", func(t *testing.T) {
		shortenRestoreBackoff(t)
		fake := &fakeFleet{t: t, policy: osqueryPolicy(t, 1, "pack-1"), typedPutStatus: http.StatusConflict}
		client := newTestFleetClient(t, fake)

		policy, restoreDiags, diags := updatePackagePolicyPreservingInputConfig(context.Background(), client, "osquery-pp", "", osqueryUpdateBody())
		require.Empty(t, diags)
		require.NotNil(t, policy, "the simplified update's response must be returned")
		requireConfigNotRestoredError(t, restoreDiags)
		requireErrorSummaryDetail(t, restoreDiags, "Failed to restore integration policy input config", "Each of the 5 attempts")
		want := []string{"GET simplified=false", "PUT simplified=true"}
		for range restoreBackoff.MaxAttempts {
			want = append(want, "GET simplified=false", "PUT simplified=false")
		}
		require.Equal(t, want, fake.requests, "each attempt must read the policy again before it writes")
	})

	t.Run("restoring read fails after a conflict", func(t *testing.T) {
		shortenRestoreBackoff(t)
		fake := &fakeFleet{
			t:      t,
			policy: osqueryPolicy(t, 1, "pack-1"),
			beforeTypedPut: func(f *fakeFleet) {
				f.policy = osqueryPolicy(f.t, f.policy["revision"].(int)+1, "pack-3")
				f.getStatus = http.StatusInternalServerError
			},
		}
		client := newTestFleetClient(t, fake)

		policy, restoreDiags, diags := updatePackagePolicyPreservingInputConfig(context.Background(), client, "osquery-pp", "", osqueryUpdateBody())
		require.Empty(t, diags)
		require.NotNil(t, policy, "the simplified update's response must be returned")
		requireConfigNotRestoredError(t, restoreDiags)
		require.Equal(t, []string{
			"GET simplified=false", "PUT simplified=true",
			"GET simplified=false", "PUT simplified=false",
			"GET simplified=false",
		}, fake.requests)
		fake.requireStoredPacks("pack-3")
	})

	t.Run("restoring update fails after a conflict", func(t *testing.T) {
		shortenRestoreBackoff(t)
		fake := &fakeFleet{
			t:      t,
			policy: osqueryPolicy(t, 1, "pack-1"),
			beforeTypedPut: func(f *fakeFleet) {
				// The first restoring update is rejected with 409, the next one
				// with 500.
				f.policy = osqueryPolicy(f.t, f.policy["revision"].(int)+1, "pack-3")
				f.typedPutStatus = http.StatusInternalServerError
			},
		}
		client := newTestFleetClient(t, fake)

		policy, restoreDiags, diags := updatePackagePolicyPreservingInputConfig(context.Background(), client, "osquery-pp", "", osqueryUpdateBody())
		require.Empty(t, diags)
		require.NotNil(t, policy, "the simplified update's response must be returned")
		require.Len(t, restoreDiags.Errors(), 2, "the restoring update error and the config not restored error: %v", restoreDiags)
		requireConfigNotRestoredError(t, restoreDiags)
		require.Equal(t, []string{
			"GET simplified=false", "PUT simplified=true",
			"GET simplified=false", "PUT simplified=false",
			"GET simplified=false", "PUT simplified=false",
		}, fake.requests, "only a conflict is retried")
		fake.requireStoredPacks("pack-3")
	})

	t.Run("context cancelled while waiting to retry", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		fake := &fakeFleet{
			t:      t,
			policy: osqueryPolicy(t, 1, "pack-1"),
			beforeTypedPut: func(f *fakeFleet) {
				f.policy = osqueryPolicy(f.t, f.policy["revision"].(int)+1, "pack-3")
				cancel()
			},
		}
		client := newTestFleetClient(t, fake)

		policy, restoreDiags, diags := updatePackagePolicyPreservingInputConfig(ctx, client, "osquery-pp", "", osqueryUpdateBody())
		require.Empty(t, diags)
		require.NotNil(t, policy, "the simplified update's response must be returned")
		requireConfigNotRestoredError(t, restoreDiags)
		// The cancellation either aborts the rejected update or ends the wait
		// before the retry; either way an error reports it.
		cancelled := false
		for _, d := range restoreDiags.Errors() {
			cancelled = cancelled || strings.Contains(d.Summary()+" "+d.Detail(), context.Canceled.Error())
		}
		require.True(t, cancelled, "an error must report the cancellation: %v", restoreDiags)
		require.Equal(t, []string{
			"GET simplified=false", "PUT simplified=true",
			"GET simplified=false", "PUT simplified=false",
		}, fake.requests, "no request may follow the cancellation")
	})
}

// requireErrorSummaryDetail asserts that diags hold an error with the given
// summary whose detail contains fragment.
func requireErrorSummaryDetail(t *testing.T, diags diag.Diagnostics, summary, fragment string) {
	t.Helper()
	for _, d := range diags.Errors() {
		if d.Summary() == summary && strings.Contains(d.Detail(), fragment) {
			return
		}
	}
	require.Fail(t, "missing error", "%q with %q in %v", summary, fragment, diags)
}
