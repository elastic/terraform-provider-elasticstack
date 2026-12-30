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

package elasticdefendintegrationpolicy

import (
	"context"

	"github.com/elastic/terraform-provider-elasticstack/generated/kbapi"
	fleetclient "github.com/elastic/terraform-provider-elasticstack/internal/clients/fleet"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var policyOSKeys = []string{policyOSWindows, policyOSMac, policyOSLinux}

// extractPolicyDataFromResponse returns the typed `policy` map from the
// endpoint input of a package policy response, or nil when it is absent.
// The Fleet API wraps the policy in a {"value": {...}} envelope.
func extractPolicyDataFromResponse(policy *kbapi.PackagePolicy) map[string]any {
	if policy == nil {
		return nil
	}
	typedInputs, err := policy.Inputs.AsPackagePolicyTypedInputs()
	if err != nil {
		return nil
	}
	for _, input := range typedInputs {
		if input.Type != endpointInputType {
			continue
		}
		if input.Config == nil {
			return nil
		}
		if pEntry, ok := (*input.Config)["policy"]; ok {
			if valMap, ok := pEntry.Value.(map[string]any); ok {
				return valMap
			}
		}
		return nil
	}
	return nil
}

// fallbackProtectionBlocks returns the minimal memory_protection and
// behavior_protection objects Kibana requires for every OS block, serialized
// with the same helpers the per-OS payload builders use.
func fallbackProtectionBlocks(ctx context.Context) (map[string]any, diag.Diagnostics) {
	var diags diag.Diagnostics
	target := map[string]any{}
	buildCommonPolicyPayloadFields(ctx, target, commonPolicyPayloadFields{
		MemoryProtection:   memoryProtectionDefaultValue(),
		BehaviorProtection: behaviorProtectionDefaultValue(),
		Logging:            types.ObjectNull(loggingAttrTypes()),
	}, &diags)
	return target, diags
}

// deepCopyAny copies the JSON-shaped values (maps, slices, scalars) found in
// decoded API responses so the result never aliases the source.
func deepCopyAny(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, val := range t {
			out[k] = deepCopyAny(val)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, val := range t {
			out[i] = deepCopyAny(val)
		}
		return out
	default:
		return v
	}
}

// fillMissingOSBlocks makes sure policy contains a windows, mac and linux
// block, each with memory_protection and behavior_protection, because Kibana
// reads those keys unconditionally for every OS.
//
//   - An OS key absent from policy is taken from defaults[os] (copied), with a
//     missing memory_protection/behavior_protection object filled from the
//     schema defaults; when defaults has no such OS the two-object fallback is
//     used.
//   - An OS key already present in policy only gains a missing
//     memory_protection/behavior_protection object; no other key is copied in.
//   - `advanced` is stripped from copied blocks when advancedSettingsNull is
//     false, because a configured advanced_settings map owns every OS's
//     advanced settings. When it is true the stored `advanced` is kept.
func fillMissingOSBlocks(ctx context.Context, policy, defaults map[string]any, advancedSettingsNull bool) diag.Diagnostics {
	if policy == nil {
		return nil
	}
	fallback, diags := fallbackProtectionBlocks(ctx)
	if diags.HasError() {
		return diags
	}

	for _, os := range policyOSKeys {
		block, present := policy[os].(map[string]any)
		if !present || block == nil {
			block = map[string]any{}
			if src, ok := defaults[os].(map[string]any); ok {
				block = deepCopyAny(src).(map[string]any)
			}
			if !advancedSettingsNull {
				delete(block, attrAdvanced)
			}
			policy[os] = block
		}
		for _, key := range []string{attrMemoryProtection, attrBehaviorProtection} {
			if obj, ok := block[key].(map[string]any); !ok || obj == nil {
				block[key] = deepCopyAny(fallback[key])
			}
		}
	}
	return diags
}

// carryStoredAdvancedSettings copies defaults[os].advanced into every OS block
// of policy that lacks it, but only when advanced_settings is null in the
// plan: a null map leaves server-side advanced settings unmanaged (REQ-015),
// and the replace-style PUT would otherwise delete them.
func carryStoredAdvancedSettings(policy, defaults map[string]any, advancedSettingsNull bool) {
	if !advancedSettingsNull || policy == nil {
		return
	}
	for _, os := range policyOSKeys {
		block, ok := policy[os].(map[string]any)
		if !ok || block == nil {
			continue
		}
		if _, has := block[attrAdvanced]; has {
			continue
		}
		src, ok := defaults[os].(map[string]any)
		if !ok {
			continue
		}
		if adv, ok := src[attrAdvanced].(map[string]any); ok && adv != nil {
			block[attrAdvanced] = deepCopyAny(adv)
		}
	}
}

// fetchStoredPolicyData GETs the policy before an update and returns its typed
// policy data. Unlike Read, which drops a missing policy from state, a nil
// response is an error here: there is nothing to update, and the PUT must not
// be sent without Kibana's data to fill omitted OS blocks from.
func fetchStoredPolicyData(ctx context.Context, client *fleetclient.Client, policyID, spaceID string) (map[string]any, diag.Diagnostics) {
	current, diags := fleetclient.GetDefendPackagePolicy(ctx, client, policyID, spaceID)
	if diags.HasError() {
		return nil, diags
	}
	if current == nil {
		diags.AddError(
			"Defend policy not found before update",
			"The policy could not be retrieved (HTTP 404) before applying the update; it may have been deleted outside of Terraform.",
		)
		return nil, diags
	}
	return extractPolicyDataFromResponse(current), diags
}
