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

package inferenceendpoint

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"

	estypes "github.com/elastic/go-elasticsearch/v8/typedapi/types"
	"github.com/elastic/terraform-provider-elasticstack/internal/entitycore"
	"github.com/elastic/terraform-provider-elasticstack/internal/utils/customtypes"
	"github.com/elastic/terraform-provider-elasticstack/internal/utils/typeutils"
	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type Data struct {
	entitycore.ResourceTimeoutsField
	entitycore.ElasticsearchConnectionField
	ID               types.String                                      `tfsdk:"id"`
	InferenceID      types.String                                      `tfsdk:"inference_id"`
	TaskType         types.String                                      `tfsdk:"task_type"`
	Service          types.String                                      `tfsdk:"service"`
	ServiceSettings  jsontypes.Normalized                              `tfsdk:"service_settings"`
	TaskSettings     jsontypes.Normalized                              `tfsdk:"task_settings"`
	ChunkingSettings customtypes.JSONWithDefaultsValue[map[string]any] `tfsdk:"chunking_settings"`
}

func (data Data) GetID() types.String         { return data.ID }
func (data Data) GetResourceID() types.String { return data.InferenceID }

func (data *Data) toAPIModel(_ context.Context) (*estypes.InferenceEndpoint, diag.Diagnostics) {
	var diags diag.Diagnostics

	endpoint := &estypes.InferenceEndpoint{
		Service: data.Service.ValueString(),
	}

	if typeutils.IsKnown(data.ServiceSettings) {
		var ss map[string]any
		if err := json.Unmarshal([]byte(data.ServiceSettings.ValueString()), &ss); err != nil {
			diags.AddError("Invalid service_settings JSON", fmt.Sprintf("Error parsing service_settings: %s", err))
			return nil, diags
		}
		if ss == nil {
			// JSON null decodes into a nil map without an error.
			diags.AddError("Invalid service_settings JSON", "service_settings must be a JSON object, got null")
			return nil, diags
		}
		b, err := json.Marshal(ss)
		if err != nil {
			diags.AddError("JSON Marshal Error", fmt.Sprintf("Error marshaling service_settings: %s", err))
			return nil, diags
		}
		endpoint.ServiceSettings = b
	}

	if typeutils.IsKnown(data.TaskSettings) {
		var ts map[string]any
		if err := json.Unmarshal([]byte(data.TaskSettings.ValueString()), &ts); err != nil {
			diags.AddError("Invalid task_settings JSON", fmt.Sprintf("Error parsing task_settings: %s", err))
			return nil, diags
		}
		b, err := json.Marshal(ts)
		if err != nil {
			diags.AddError("JSON Marshal Error", fmt.Sprintf("Error marshaling task_settings: %s", err))
			return nil, diags
		}
		endpoint.TaskSettings = b
	}

	if typeutils.IsKnown(data.ChunkingSettings) {
		var cs map[string]any
		if err := json.Unmarshal([]byte(data.ChunkingSettings.ValueString()), &cs); err != nil {
			diags.AddError("Invalid chunking_settings JSON", fmt.Sprintf("Error parsing chunking_settings: %s", err))
			return nil, diags
		}
		b, err := json.Marshal(cs)
		if err != nil {
			diags.AddError("JSON Marshal Error", fmt.Sprintf("Error marshaling chunking_settings: %s", err))
			return nil, diags
		}
		endpoint.ChunkingSettings = estypes.NewInferenceChunkingSettings()
		if err := json.Unmarshal(b, endpoint.ChunkingSettings); err != nil {
			diags.AddError("Invalid chunking_settings JSON", fmt.Sprintf("Error parsing chunking_settings into typed struct: %s", err))
			return nil, diags
		}
	}

	return endpoint, diags
}

// toUpdateModel builds the Inference Update API request from the plan. When
// onlyChangedServiceSettings is set, service_settings carries only the
// top-level keys whose planned value differs from prior, and is left empty when
// none differ. Without prior service_settings to compare with, that request
// cannot be built, and it returns an error.
func (data *Data) toUpdateModel(ctx context.Context, prior *Data, onlyChangedServiceSettings bool) (*estypes.InferenceEndpoint, diag.Diagnostics) {
	endpoint, diags := data.toAPIModel(ctx)
	if diags.HasError() || !onlyChangedServiceSettings || !typeutils.IsKnown(data.ServiceSettings) {
		return endpoint, diags
	}
	if prior == nil || !typeutils.IsKnown(prior.ServiceSettings) {
		// The complete object would be rejected for the settings Elasticsearch
		// cannot update in place, with an error that does not say why.
		diags.AddError(
			"Unable to determine the changed service_settings",
			"The state of this inference endpoint holds no service_settings to compare the configuration with. "+
				"Elasticsearch 9.5.0 and later reject an update that carries service settings they cannot update in place, "+
				"so the provider sends only the settings that changed and needs the previous ones to find them. "+
				"Refresh the state, for example with `terraform apply -refresh-only`, so that it holds the endpoint's service_settings, or replace the resource.",
		)
		return nil, diags
	}

	changed, err := changedServiceSettings(prior.ServiceSettings.ValueString(), data.ServiceSettings.ValueString())
	if err != nil {
		diags.AddError("Invalid service_settings JSON", fmt.Sprintf("Error comparing service_settings with the prior state: %s", err))
		return nil, diags
	}
	endpoint.ServiceSettings = changed

	return endpoint, diags
}

// serviceSettingsUpdatedTogether lists the service settings that the Update API
// accepts only as a complete group. AWS credentials have to be rotated as a
// pair: an update carrying one of them without the other is rejected.
var serviceSettingsUpdatedTogether = [][]string{
	{"access_key", "secret_key"},
}

// changedServiceSettings returns the top-level keys of planned whose value
// differs from prior, as a JSON object. It returns nil when no key differs.
// A key that is null in planned and absent from prior is not a change: sending
// it would make Elasticsearch reject a key the service does not know. When one
// key of a serviceSettingsUpdatedTogether group differs, the planned values of
// the whole group are returned. Keys present only in prior are not returned:
// the Update API merges the request into the stored settings and cannot remove
// a key.
func changedServiceSettings(prior, planned string) (json.RawMessage, error) {
	var priorSettings, plannedSettings map[string]any
	if err := json.Unmarshal([]byte(prior), &priorSettings); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(planned), &plannedSettings); err != nil {
		return nil, err
	}

	changed := make(map[string]any)
	for key, plannedValue := range plannedSettings {
		priorValue, ok := priorSettings[key]
		if !ok && plannedValue == nil {
			continue
		}
		if !ok || !reflect.DeepEqual(priorValue, plannedValue) {
			changed[key] = plannedValue
		}
	}
	if len(changed) == 0 {
		return nil, nil
	}

	for _, group := range serviceSettingsUpdatedTogether {
		if !slices.ContainsFunc(group, func(key string) bool { _, ok := changed[key]; return ok }) {
			continue
		}
		for _, key := range group {
			if plannedValue, ok := plannedSettings[key]; ok {
				changed[key] = plannedValue
			}
		}
	}

	return json.Marshal(changed)
}

// removedSettingsWarning returns a warning when the plan drops settings that
// prior state has: top-level keys of service_settings or task_settings with a
// non-null value, or the whole chunking_settings (also when state holds it as
// `{}`, which the defaults-aware type keeps for an object of defaults). The
// Inference Update API
// merges an update into the stored settings, so the endpoint keeps them while
// state drops them, and later plans do not show the difference. A changed
// chunking_settings object replaces the stored one, so keys removed from it
// are not reported.
func removedSettingsWarning(prior *Data, plan Data) diag.Diagnostics {
	if prior == nil {
		return nil
	}

	var removed []string
	serviceKeys := removedKeys(prior.ServiceSettings, plan.ServiceSettings)
	if len(serviceKeys) > 0 {
		removed = append(removed, "service_settings keys "+quoteKeys(serviceKeys))
	}
	if taskKeys := removedKeys(prior.TaskSettings, plan.TaskSettings); len(taskKeys) > 0 {
		removed = append(removed, "task_settings keys "+quoteKeys(taskKeys))
	}
	if typeutils.IsKnown(prior.ChunkingSettings) && plan.ChunkingSettings.IsNull() {
		removed = append(removed, "chunking_settings")
	}
	if len(removed) == 0 {
		return nil
	}

	detail := fmt.Sprintf("The configuration no longer has %s, but the Inference Update API cannot remove settings: "+
		"it merges an update into the stored ones. The endpoint %q keeps them, and Terraform state records the configuration "+
		"without them, so later plans do not show the difference. Replace the resource to remove them.",
		strings.Join(removed, "; "), plan.InferenceID.ValueString())
	if len(serviceKeys) > 0 {
		detail += " If the endpoint was imported, the service_settings keys can be defaults that Elasticsearch added; " +
			"add them to the configuration to stop this warning."
	}

	var diags diag.Diagnostics
	diags.AddWarning("Removed settings are kept by the inference endpoint", detail)
	return diags
}

// removedKeys returns, sorted, the top-level keys that prior holds with a
// non-null value and planned does not have. A planned value that is null or not
// a JSON object has no keys.
func removedKeys(prior, planned jsontypes.Normalized) []string {
	plannedSettings := decodeSettings(planned)
	var keys []string
	for key, value := range decodeSettings(prior) {
		if _, ok := plannedSettings[key]; !ok && value != nil {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	return keys
}

// decodeSettings decodes a settings JSON object. It returns nil for a value
// that is null, unknown or not a JSON object; such values are reported by the
// request conversion, not here.
func decodeSettings(value jsontypes.Normalized) map[string]any {
	if !typeutils.IsKnown(value) {
		return nil
	}
	var settings map[string]any
	if err := json.Unmarshal([]byte(value.ValueString()), &settings); err != nil {
		return nil
	}
	return settings
}

func quoteKeys(keys []string) string {
	quoted := make([]string, len(keys))
	for i, key := range keys {
		quoted[i] = "`" + key + "`"
	}
	return strings.Join(quoted, ", ")
}

func (data *Data) fromAPIModel(_ context.Context, endpoint *estypes.InferenceEndpointInfo) diag.Diagnostics {
	var diags diag.Diagnostics

	data.InferenceID = types.StringValue(endpoint.InferenceId)
	data.TaskType = types.StringValue(endpoint.TaskType.String())
	data.Service = types.StringValue(endpoint.Service)

	// service_settings: preserve plan value since the API may omit sensitive fields (e.g. api_key)
	// We only update if the field was previously null/unknown (first read after import).
	if data.ServiceSettings.IsNull() || data.ServiceSettings.IsUnknown() {
		if len(endpoint.ServiceSettings) > 0 {
			data.ServiceSettings = jsontypes.NewNormalizedValue(string(endpoint.ServiceSettings))
		}
	}

	// task_settings: only keep keys the user explicitly configured. API-returned keys that
	// the user never set are dropped — those are server-applied defaults and should not
	// cause drift. If a key the user set disagrees with what the API returns, that is a
	// real drift and will surface on the next plan.
	if typeutils.IsKnown(data.TaskSettings) {
		var stateTS map[string]any
		if err := json.Unmarshal([]byte(data.TaskSettings.ValueString()), &stateTS); err != nil {
			diags.AddError("Invalid task_settings JSON", fmt.Sprintf("Error parsing task_settings: %s", err))
			return diags
		}

		if len(endpoint.TaskSettings) > 0 {
			var apiTS map[string]any
			if err := json.Unmarshal(endpoint.TaskSettings, &apiTS); err != nil {
				diags.AddError("Invalid task_settings JSON", fmt.Sprintf("Error parsing API task_settings: %s", err))
				return diags
			}
			filtered := intersectKeys(apiTS, stateTS)
			data.TaskSettings = typeutils.MarshalToNormalized(filtered, path.Root("task_settings"), &diags)
			if diags.HasError() {
				return diags
			}
		}
	}

	if typeutils.IsKnown(data.ChunkingSettings) {
		if endpoint.ChunkingSettings != nil {
			b, err := json.Marshal(endpoint.ChunkingSettings)
			if err != nil {
				diags.AddError("JSON Marshal Error", fmt.Sprintf("Error marshaling chunking_settings: %s", err))
				return diags
			}
			data.ChunkingSettings = customtypes.NewJSONWithDefaultsValue(string(b), populateChunkingSettingsDefaults)
		} else {
			data.ChunkingSettings = customtypes.NewJSONWithDefaultsNull(populateChunkingSettingsDefaults)
		}
	}

	return diags
}

// intersectKeys returns a copy of src containing only keys that exist in keys.
func intersectKeys(src, keys map[string]any) map[string]any {
	out := make(map[string]any, len(keys))
	for k := range keys {
		if v, ok := src[k]; ok {
			out[k] = v
		}
	}
	return out
}
