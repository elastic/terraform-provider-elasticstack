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

package elasticdefendintegrationpolicy_test

import (
	"context"
	"maps"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/elastic/terraform-provider-elasticstack/generated/kbapi"
	fleetclient "github.com/elastic/terraform-provider-elasticstack/internal/clients/fleet"
	edip "github.com/elastic/terraform-provider-elasticstack/internal/fleet/elastic_defend_integration_policy"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func protectionBlocks() map[string]any {
	return map[string]any{
		"memory_protection":   map[string]any{"mode": "off", "supported": true},
		"behavior_protection": map[string]any{"mode": "off", "supported": true, "reputation_service": false},
	}
}

func osBlockWith(extra map[string]any) map[string]any {
	b := protectionBlocks()
	maps.Copy(b, extra)
	return b
}

func TestFillMissingOSBlocks(t *testing.T) {
	ctx := context.Background()

	t.Run("absent OS is copied from defaults", func(t *testing.T) {
		policy := map[string]any{"windows": osBlockWith(nil)}
		defaults := map[string]any{
			"mac":   osBlockWith(map[string]any{"malware": map[string]any{"mode": "prevent"}}),
			"linux": osBlockWith(nil),
		}
		require.False(t, edip.FillMissingOSBlocks(ctx, policy, defaults, true).HasError())
		require.Equal(t, defaults["mac"], policy["mac"])
		require.Equal(t, defaults["linux"], policy["linux"])
		// copy, not alias
		policy["mac"].(map[string]any)["malware"].(map[string]any)["mode"] = "off"
		require.Equal(t, "prevent", defaults["mac"].(map[string]any)["malware"].(map[string]any)["mode"])
	})

	t.Run("present OS is untouched even when defaults hold extra keys", func(t *testing.T) {
		win := osBlockWith(nil)
		policy := map[string]any{"windows": win, "mac": osBlockWith(nil), "linux": osBlockWith(nil)}
		defaults := map[string]any{"windows": osBlockWith(map[string]any{"device_control": map[string]any{"enabled": true}})}
		require.False(t, edip.FillMissingOSBlocks(ctx, policy, defaults, true).HasError())
		require.NotContains(t, policy["windows"], "device_control")
	})

	t.Run("present OS missing one object gains only that object", func(t *testing.T) {
		policy := map[string]any{
			"windows": map[string]any{"memory_protection": map[string]any{"mode": "prevent", "supported": true}, "malware": map[string]any{"mode": "prevent"}},
			"mac":     osBlockWith(nil), "linux": osBlockWith(nil),
		}
		require.False(t, edip.FillMissingOSBlocks(ctx, policy, nil, true).HasError())
		win := policy["windows"].(map[string]any)
		require.Equal(t, "prevent", win["memory_protection"].(map[string]any)["mode"])
		require.Equal(t, map[string]any{"mode": "prevent"}, win["malware"])
		require.Equal(t, "off", win["behavior_protection"].(map[string]any)["mode"])
		require.Len(t, win, 3)
	})

	t.Run("copied block missing one object gains it from the schema default", func(t *testing.T) {
		policy := map[string]any{"windows": osBlockWith(nil), "linux": osBlockWith(nil)}
		defaults := map[string]any{"mac": map[string]any{
			"memory_protection": map[string]any{"mode": "prevent", "supported": true},
			"malware":           map[string]any{"mode": "prevent"},
		}}
		require.False(t, edip.FillMissingOSBlocks(ctx, policy, defaults, true).HasError())
		mac := policy["mac"].(map[string]any)
		require.Equal(t, "prevent", mac["memory_protection"].(map[string]any)["mode"])
		require.Equal(t, "off", mac["behavior_protection"].(map[string]any)["mode"])
		require.Equal(t, map[string]any{"mode": "prevent"}, mac["malware"])
	})

	t.Run("nil defaults use the two-object fallback", func(t *testing.T) {
		policy := map[string]any{"windows": osBlockWith(nil)}
		require.False(t, edip.FillMissingOSBlocks(ctx, policy, nil, true).HasError())
		for _, os := range []string{"mac", "linux"} {
			require.Equal(t, map[string]any{
				"memory_protection":   map[string]any{"mode": "off", "supported": true},
				"behavior_protection": map[string]any{"mode": "off", "supported": true, "reputation_service": false},
			}, policy[os])
		}
	})

	t.Run("nil and empty policy do not panic", func(t *testing.T) {
		require.False(t, edip.FillMissingOSBlocks(ctx, nil, nil, true).HasError())
		policy := map[string]any{}
		require.False(t, edip.FillMissingOSBlocks(ctx, policy, nil, true).HasError())
		require.Len(t, policy, 3)
	})

	t.Run("advanced kept in copied block when advanced_settings is null", func(t *testing.T) {
		policy := map[string]any{"windows": osBlockWith(nil), "linux": osBlockWith(nil)}
		defaults := map[string]any{"mac": osBlockWith(map[string]any{"advanced": map[string]any{"x": "1"}})}
		require.False(t, edip.FillMissingOSBlocks(ctx, policy, defaults, true).HasError())
		require.Contains(t, policy["mac"], "advanced")
	})

	t.Run("advanced stripped from copied block when advanced_settings is non-null", func(t *testing.T) {
		policy := map[string]any{"linux": osBlockWith(nil)}
		defaults := map[string]any{"windows": osBlockWith(map[string]any{"advanced": map[string]any{"x": "1"}})}
		require.False(t, edip.FillMissingOSBlocks(ctx, policy, defaults, false).HasError())
		require.NotContains(t, policy["windows"], "advanced")
	})
}

func TestCarryStoredAdvancedSettings(t *testing.T) {
	adv := map[string]any{"artifacts": map[string]any{"global": map[string]any{"base_url": "https://x"}}}
	defaults := func() map[string]any {
		return map[string]any{
			"windows": osBlockWith(map[string]any{"advanced": adv}),
			"mac":     osBlockWith(map[string]any{"advanced": adv}),
			"linux":   osBlockWith(map[string]any{"advanced": adv}),
		}
	}

	t.Run("null carries advanced into every present block", func(t *testing.T) {
		policy := map[string]any{"windows": osBlockWith(nil), "mac": osBlockWith(nil), "linux": osBlockWith(nil)}
		edip.CarryStoredAdvancedSettings(policy, defaults(), true)
		for _, os := range []string{"windows", "mac", "linux"} {
			require.Equal(t, adv, policy[os].(map[string]any)["advanced"], os)
		}
	})

	t.Run("non-null (including empty map) carries nothing", func(t *testing.T) {
		policy := map[string]any{"windows": osBlockWith(nil)}
		edip.CarryStoredAdvancedSettings(policy, defaults(), false)
		require.NotContains(t, policy["windows"], "advanced")
	})

	t.Run("does not create blocks or overwrite existing advanced", func(t *testing.T) {
		policy := map[string]any{"windows": osBlockWith(map[string]any{"advanced": map[string]any{"own": "1"}})}
		edip.CarryStoredAdvancedSettings(policy, defaults(), true)
		require.Len(t, policy, 1)
		require.Equal(t, map[string]any{"own": "1"}, policy["windows"].(map[string]any)["advanced"])
	})

	t.Run("nil inputs", func(t *testing.T) {
		edip.CarryStoredAdvancedSettings(nil, nil, true)
		policy := map[string]any{"windows": osBlockWith(nil)}
		edip.CarryStoredAdvancedSettings(policy, nil, true)
		require.NotContains(t, policy["windows"], "advanced")
	})
}

// windowsOnlyModel builds a model whose configuration sets only policy.windows.
func windowsOnlyModel(ctx context.Context, t *testing.T) *edip.ElasticDefendIntegrationPolicyModel {
	t.Helper()
	full := fullyModeledPolicy()
	model := populateFromPolicyData(ctx, t, map[string]any{"windows": full["windows"]})
	require.False(t, model.Policy.IsNull())
	return model
}

func TestBuildPolicyPayloadFillsUnconfiguredOSBlocks(t *testing.T) {
	ctx := context.Background()
	full := fullyModeledPolicy()

	t.Run("full defaults", func(t *testing.T) {
		model := windowsOnlyModel(ctx, t)
		got, diags := edip.BuildPolicyPayload(ctx, model, nil, full)
		require.False(t, diags.HasError(), "%v", diags)
		require.Equal(t, full["windows"], got["windows"])
		require.Equal(t, full["mac"], got["mac"])
		require.Equal(t, full["linux"], got["linux"])
	})

	t.Run("truncated defaults use the fallback", func(t *testing.T) {
		model := windowsOnlyModel(ctx, t)
		got, diags := edip.BuildPolicyPayload(ctx, model, nil, map[string]any{"windows": full["windows"]})
		require.False(t, diags.HasError(), "%v", diags)
		for _, os := range []string{"mac", "linux"} {
			block, ok := got[os].(map[string]any)
			require.True(t, ok, os)
			require.Contains(t, block, "memory_protection")
			require.Contains(t, block, "behavior_protection")
		}
	})

	t.Run("configured block does not inherit keys it omits", func(t *testing.T) {
		win := fullyModeledPolicy()["windows"].(map[string]any)
		delete(win, "device_control")
		model := populateFromPolicyData(ctx, t, map[string]any{"windows": win})
		got, diags := edip.BuildPolicyPayload(ctx, model, nil, full)
		require.False(t, diags.HasError(), "%v", diags)
		require.NotContains(t, got["windows"], "device_control")
	})

	t.Run("stored advanced survives when advanced_settings is null", func(t *testing.T) {
		model := windowsOnlyModel(ctx, t)
		defaults := fullyModeledPolicy()
		defaults["windows"].(map[string]any)["advanced"] = map[string]any{"k": "v"}
		defaults["mac"].(map[string]any)["advanced"] = map[string]any{"k": "v"}
		got, diags := edip.BuildPolicyPayload(ctx, model, nil, defaults)
		require.False(t, diags.HasError(), "%v", diags)
		require.Equal(t, map[string]any{"k": "v"}, got["windows"].(map[string]any)["advanced"])
		require.Equal(t, map[string]any{"k": "v"}, got["mac"].(map[string]any)["advanced"])
	})

	t.Run("empty advanced_settings map owns every OS", func(t *testing.T) {
		model := windowsOnlyModel(ctx, t)
		model.AdvancedSettings = types.MapValueMust(types.StringType, nil)
		defaults := fullyModeledPolicy()
		defaults["windows"].(map[string]any)["advanced"] = map[string]any{"k": "v"}
		defaults["mac"].(map[string]any)["advanced"] = map[string]any{"k": "v"}
		got, diags := edip.BuildPolicyPayload(ctx, model, nil, defaults)
		require.False(t, diags.HasError(), "%v", diags)
		for _, os := range []string{"windows", "mac", "linux"} {
			require.NotContains(t, got[os], "advanced", os)
		}
	})
}

func TestMapPolicyFromAPIStickyNull(t *testing.T) {
	ctx := context.Background()
	full := fullyModeledPolicy()

	t.Run("unconfigured OS stays null while configured OS is mapped", func(t *testing.T) {
		prior := windowsOnlyModel(ctx, t).Policy
		obj, diags := edip.MapPolicyFromAPI(ctx, full, prior)
		require.False(t, diags.HasError(), "%v", diags)
		attrs := obj.Attributes()
		require.False(t, attrs["windows"].IsNull())
		require.True(t, attrs["mac"].IsNull())
		require.True(t, attrs["linux"].IsNull())
	})

	t.Run("null prior policy (import) maps every OS", func(t *testing.T) {
		model := &edip.ElasticDefendIntegrationPolicyModel{}
		obj, diags := edip.MapPolicyFromAPI(ctx, full, model.Policy)
		require.False(t, diags.HasError(), "%v", diags)
		for _, os := range []string{"windows", "mac", "linux"} {
			require.False(t, obj.Attributes()[os].IsNull(), os)
		}
	})

	t.Run("configured OS reflects the API leaf value", func(t *testing.T) {
		prior := windowsOnlyModel(ctx, t).Policy
		changed := fullyModeledPolicy()
		changed["windows"].(map[string]any)["malware"].(map[string]any)["mode"] = "detect"
		obj, diags := edip.MapPolicyFromAPI(ctx, changed, prior)
		require.False(t, diags.HasError(), "%v", diags)
		malware := obj.Attributes()["windows"].(types.Object).Attributes()["malware"].(types.Object)
		require.Equal(t, types.StringValue("detect"), malware.Attributes()["mode"])
	})
}

func TestFetchStoredPolicyData(t *testing.T) {
	ctx := context.Background()

	newClient := func(t *testing.T, status int, body string, puts *atomic.Int32) *fleetclient.Client {
		t.Helper()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPut {
				puts.Add(1)
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
		}))
		t.Cleanup(srv.Close)
		c, err := fleetclient.NewClient(fleetclient.Config{URL: srv.URL})
		require.NoError(t, err)
		return c
	}

	t.Run("server error is an error diagnostic and sends no PUT", func(t *testing.T) {
		var puts atomic.Int32
		c := newClient(t, http.StatusInternalServerError, `{"message":"boom"}`, &puts)
		data, diags := edip.FetchStoredPolicyData(ctx, c, "pid", "")
		require.True(t, diags.HasError())
		require.Nil(t, data)
		require.Zero(t, puts.Load())
	})

	t.Run("404 is an error diagnostic and sends no PUT", func(t *testing.T) {
		var puts atomic.Int32
		c := newClient(t, http.StatusNotFound, `{"message":"nf"}`, &puts)
		data, diags := edip.FetchStoredPolicyData(ctx, c, "pid", "")
		require.True(t, diags.HasError())
		require.Nil(t, data)
		require.Zero(t, puts.Load())
	})

	t.Run("success returns the typed policy data", func(t *testing.T) {
		var puts atomic.Int32
		body := `{"item":{"id":"pid","name":"n","enabled":true,"package":{"name":"endpoint","version":"9.6.0"},` +
			`"inputs":[{"type":"endpoint","enabled":true,"streams":[],"config":{"policy":{"value":{"mac":{"x":1}}}}}]}}`
		c := newClient(t, http.StatusOK, body, &puts)
		data, diags := edip.FetchStoredPolicyData(ctx, c, "pid", "")
		require.False(t, diags.HasError(), "%v", diags)
		require.Contains(t, data, "mac")
	})
}

func TestExtractPolicyDataFromResponse(t *testing.T) {
	require.Nil(t, edip.ExtractPolicyDataFromResponse(nil))

	build := func(inputs kbapi.PackagePolicyTypedInputs) *kbapi.PackagePolicy {
		return buildTestPackagePolicy("id", "n", "endpoint", "9.6.0", true, inputs)
	}
	require.Nil(t, edip.ExtractPolicyDataFromResponse(build(kbapi.PackagePolicyTypedInputs{})), "no endpoint input")
	require.Nil(t, edip.ExtractPolicyDataFromResponse(build(kbapi.PackagePolicyTypedInputs{{Type: "endpoint", Enabled: true}})), "nil config")

	badConfig := map[string]struct {
		Frozen *bool   `json:"frozen,omitempty"`
		Type   *string `json:"type,omitempty"`
		Value  any     `json:"value,omitempty"`
	}{"policy": buildConfigEntry("not-a-map")}
	require.Nil(t, edip.ExtractPolicyDataFromResponse(build(kbapi.PackagePolicyTypedInputs{{Type: "endpoint", Enabled: true, Config: &badConfig}})), "wrong value type")

	goodConfig := map[string]struct {
		Frozen *bool   `json:"frozen,omitempty"`
		Type   *string `json:"type,omitempty"`
		Value  any     `json:"value,omitempty"`
	}{"policy": buildConfigEntry(map[string]any{"mac": map[string]any{}})}
	got := edip.ExtractPolicyDataFromResponse(build(kbapi.PackagePolicyTypedInputs{{Type: "endpoint", Enabled: true, Config: &goodConfig}}))
	require.Contains(t, got, "mac")
}
