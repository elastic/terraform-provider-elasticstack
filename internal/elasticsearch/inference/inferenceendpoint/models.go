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
// none differ.
func (data *Data) toUpdateModel(ctx context.Context, prior *Data, onlyChangedServiceSettings bool) (*estypes.InferenceEndpoint, diag.Diagnostics) {
	endpoint, diags := data.toAPIModel(ctx)
	if diags.HasError() || !onlyChangedServiceSettings {
		return endpoint, diags
	}
	if prior == nil || !typeutils.IsKnown(prior.ServiceSettings) || !typeutils.IsKnown(data.ServiceSettings) {
		return endpoint, diags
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
// When one key of a serviceSettingsUpdatedTogether group differs, the planned
// values of the whole group are returned. Keys present only in prior are not
// returned: the Update API merges the request into the stored settings and
// cannot remove a key.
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
