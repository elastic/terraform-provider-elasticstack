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
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"reflect"
	"slices"

	"github.com/elastic/terraform-provider-elasticstack/internal/clients"
	"github.com/elastic/terraform-provider-elasticstack/internal/entitycore"
	"github.com/elastic/terraform-provider-elasticstack/internal/utils/typeutils"
	"github.com/hashicorp/go-version"
	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	// MinVersionPartialServiceSettingsUpdate is the first Elasticsearch version
	// whose Inference Update API takes the changed service settings on their
	// own, rejects the ones it cannot update in place, updates rate_limit, and
	// accepts chunking_settings. Earlier versions need the service's
	// credentials whenever service_settings is sent, ignore the other service
	// settings of a service that has credentials, and reject chunking_settings.
	MinVersionPartialServiceSettingsUpdate = version.Must(version.NewVersion("9.5.0"))
	// minVersionPartialInClusterSettingsUpdate is the first Elasticsearch
	// version whose Inference Update API takes the changed service settings of
	// an in-cluster endpoint on their own, rejects num_threads, and updates
	// adaptive_allocations. Earlier versions update num_allocations only, and
	// need it in every update.
	minVersionPartialInClusterSettingsUpdate = version.Must(version.NewVersion("9.2.2"))
)

// importedSettingsPrivateStateKey holds a fingerprint of the service_settings
// that a read took from Elasticsearch because state had none, which is the
// case after an import. See postReadInferenceEndpoint.
const importedSettingsPrivateStateKey = "imported_service_settings"

const (
	settingRateLimit           = "rate_limit"
	settingNumAllocations      = "num_allocations"
	settingAdaptiveAllocations = "adaptive_allocations"
)

var (
	// credentialSettings hold a service's credentials. Every Elasticsearch
	// version this resource supports replaces them on update.
	credentialSettings = []string{
		"access_key", "api_key", "client_secret", "entra_id", "secret_key", "secret_parameters", "service_account_json",
	}

	// inClusterServices run the model in Elasticsearch. They have no
	// credentials, and their allocation settings are updated in place.
	inClusterServices = []string{"elasticsearch", "elser"}

	// rateLimitUpdatedInPlace lists the services whose rate_limit Elasticsearch
	// updates in place from 9.5.0. Checked against Elasticsearch 9.5.6 and
	// 9.6.0 for every task type of each service but amazonbedrock
	// text_embedding, which cannot be created without AWS and shares its
	// update code with the service's other task types.
	rateLimitUpdatedInPlace = []string{
		"ai21", "alibabacloud-ai-search", "amazonbedrock", "anthropic", "azureaistudio", "azureopenai", "cohere",
		"contextualai", "custom", "fireworksai", "googleaistudio", "googlevertexai", "groq", "hugging_face", "jinaai",
		"llama", "mistral", "nvidia", "openai", "openshift_ai", "voyageai", "watsonxai",
	}
)

// updateSupport says which Inference Update API the connected Elasticsearch
// has.
type updateSupport struct {
	// from950 is set on 9.5.0 and later, and on serverless. See
	// MinVersionPartialServiceSettingsUpdate.
	from950 bool
	// from922 is set on 9.2.2 and later, and on serverless. See
	// minVersionPartialInClusterSettingsUpdate.
	from922 bool
}

func readUpdateSupport(ctx context.Context, client *clients.ElasticsearchScopedClient) (updateSupport, diag.Diagnostics) {
	from950, diags := client.EnforceMinVersion(ctx, MinVersionPartialServiceSettingsUpdate)
	if diags.HasError() {
		return updateSupport{}, diags
	}
	from922, versionDiags := client.EnforceMinVersion(ctx, minVersionPartialInClusterSettingsUpdate)
	diags.Append(versionDiags...)
	return updateSupport{from950: from950, from922: from922}, diags
}

// changedServiceSettingsOnly reports whether the update request of the given
// service carries only the changed service settings, and not the complete
// service_settings.
func (s updateSupport) changedServiceSettingsOnly(service string) bool {
	return s.from950 || (s.from922 && slices.Contains(inClusterServices, service))
}

// updatesInPlace reports whether Elasticsearch applies a change of the given
// service setting to the endpoint.
func (s updateSupport) updatesInPlace(service, key string) bool {
	switch {
	case slices.Contains(credentialSettings, key):
		return true
	case slices.Contains(inClusterServices, service):
		return key == settingNumAllocations || (key == settingAdaptiveAllocations && s.from922)
	case key == settingRateLimit:
		return s.from950 && slices.Contains(rateLimitUpdatedInPlace, service)
	}
	return false
}

// ModifyPlan plans a replacement of the resource for a change of the
// endpoint's settings that the Inference Update API cannot apply. The API
// merges service_settings and task_settings into the stored ones, so it cannot
// remove a key, and it updates only some service settings: which ones depends
// on the service and the Elasticsearch version.
func (r *inferenceEndpointResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	r.modifyPlan(ctx, req, resp, func(state, plan Data) (*clients.ElasticsearchScopedClient, diag.Diagnostics) {
		return r.Client().GetElasticsearchClient(ctx, planningConnection(ctx, plan.ElasticsearchConnection, state.ElasticsearchConnection))
	})
}

// modifyPlan is ModifyPlan with the Elasticsearch client lookup passed in, so
// that a test can plan against a fake cluster.
func (r *inferenceEndpointResource) modifyPlan(
	ctx context.Context,
	req resource.ModifyPlanRequest,
	resp *resource.ModifyPlanResponse,
	getClient func(state, plan Data) (*clients.ElasticsearchScopedClient, diag.Diagnostics),
) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}

	var state, plan Data
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	imported, diags := importRecord(ctx, state, plan, resp.Private)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if plan.ServiceSettings.Equal(state.ServiceSettings) && plan.TaskSettings.Equal(state.TaskSettings) && plan.ChunkingSettings.Equal(state.ChunkingSettings) {
		return
	}

	// Create rejects these values too, but a replacement deletes the endpoint
	// before it calls create.
	resp.Diagnostics.Append(validatePlannedSettings(plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	client, diags := getClient(state, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	support, diags := readUpdateSupport(ctx, client)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	paths, diags := settingsRequiringReplace(ctx, state, plan, imported, support)
	resp.Diagnostics.Append(diags...)
	resp.RequiresReplace = append(resp.RequiresReplace, paths...)
}

// importRecord reports whether state holds the service_settings that an
// import took from Elasticsearch, as recorded by postReadInferenceEndpoint. It
// drops the record from the planned private state once state holds other
// settings, and once the configuration lists exactly the settings in state: a
// key the configuration removes later is then a removal, not a default that
// Elasticsearch added. Terraform keeps the planned private state when the plan
// is applied, also when the read after the update fails and state keeps its
// prior value.
func importRecord(ctx context.Context, state, plan Data, private entitycore.PrivateStateStorage) (bool, diag.Diagnostics) {
	fingerprint, diags := private.GetKey(ctx, importedSettingsPrivateStateKey)
	if diags.HasError() || len(fingerprint) == 0 {
		return false, diags
	}
	imported := string(fingerprint) == string(settingsFingerprint(state.ServiceSettings))
	if !imported || plan.ServiceSettings.Equal(state.ServiceSettings) {
		diags.Append(private.SetKey(ctx, importedSettingsPrivateStateKey, nil)...)
	}
	return imported, diags
}

// planningConnection returns the elasticsearch_connection to read the
// Elasticsearch version with during planning. A planned connection that is not
// fully known, such as a password that another resource replaced in the same
// apply creates, cannot be used yet; the one in state is the connection the
// refresh just used.
func planningConnection(ctx context.Context, planned, stored types.List) types.List {
	value, err := planned.ToTerraformValue(ctx)
	if err != nil || value.IsFullyKnown() {
		return planned
	}
	return stored
}

// settingsRequiringReplace returns the attributes whose planned change the
// Update API cannot apply to the endpoint. imported says that prior holds the
// service_settings Elasticsearch reports, not the configured ones.
//
// A planned value that is not known yet requires replacement when the known
// value could: Terraform plans again once it is known and rejects a plan that
// then turns an update into a replacement.
func settingsRequiringReplace(ctx context.Context, prior, plan Data, imported bool, support updateSupport) (path.Paths, diag.Diagnostics) {
	var paths path.Paths
	var diags diag.Diagnostics

	if serviceSettingsRequireReplace(prior, plan, imported, support) {
		paths = append(paths, path.Root("service_settings"))
	}
	if taskSettingsRequireReplace(prior, plan) {
		paths = append(paths, path.Root("task_settings"))
	}
	replace, chunkingDiags := chunkingSettingsRequireReplace(ctx, prior, plan, support)
	diags.Append(chunkingDiags...)
	if replace {
		paths = append(paths, path.Root("chunking_settings"))
	}

	return paths, diags
}

func serviceSettingsRequireReplace(prior, plan Data, imported bool, support updateSupport) bool {
	if plan.ServiceSettings.IsUnknown() {
		return true
	}
	planned, ok := decodeSettings(plan.ServiceSettings)
	if !ok {
		// Not a JSON object, which validatePlannedSettings reports.
		return false
	}
	stored, ok := decodeSettings(prior.ServiceSettings)
	if !ok {
		// Without stored settings a changed setting cannot be told from an
		// unchanged one.
		return true
	}

	// After an import the stored settings include the defaults Elasticsearch
	// added, which the configuration need not list.
	if !imported && len(removedSettings(stored, planned)) > 0 {
		return true
	}
	for key, plannedValue := range changedSettings(stored, planned) {
		if !support.updatesInPlace(plan.Service.ValueString(), key) || removesNestedSetting(stored[key], plannedValue) {
			return true
		}
	}
	return false
}

// removesNestedSetting reports whether planned, the value of a service
// setting, is an object without a key that the stored object has. An update
// keeps such a key: Elasticsearch merges adaptive_allocations field by field.
func removesNestedSetting(stored, planned any) bool {
	storedObject, storedIsObject := stored.(map[string]any)
	plannedObject, plannedIsObject := planned.(map[string]any)
	return storedIsObject && plannedIsObject && len(removedSettings(storedObject, plannedObject)) > 0
}

// taskSettingsRequireReplace reports whether the plan removes a task setting.
// A task setting that changed or was added is merged into the stored ones.
// task_settings that are JSON null hold no setting.
func taskSettingsRequireReplace(prior, plan Data) bool {
	stored, _ := decodeSettings(prior.TaskSettings)
	if plan.TaskSettings.IsUnknown() {
		return len(removedSettings(stored, nil)) > 0
	}
	planned, _ := decodeSettings(plan.TaskSettings)
	return len(removedSettings(stored, planned)) > 0
}

// chunkingSettingsRequireReplace reports whether the plan removes
// chunking_settings, which an update leaves as they are, or changes them on a
// version whose Update API rejects them. From 9.5.0 a changed object replaces
// the stored one. chunking_settings that are JSON null count as removed.
func chunkingSettingsRequireReplace(ctx context.Context, prior, plan Data, support updateSupport) (bool, diag.Diagnostics) {
	plannedNone := plan.ChunkingSettings.IsNull() || isJSONNull(plan.ChunkingSettings.Normalized)

	switch {
	case prior.ChunkingSettings.IsNull() || isJSONNull(prior.ChunkingSettings.Normalized):
		// Not configured, added, or not known yet.
		return !plannedNone && !support.from950, nil
	case plannedNone || plan.ChunkingSettings.IsUnknown():
		return true, nil
	case support.from950:
		return false, nil
	}
	unchanged, diags := plan.ChunkingSettings.StringSemanticEquals(ctx, prior.ChunkingSettings)
	return !unchanged, diags
}

// changedSettings returns the keys of planned whose value differs from prior,
// with their planned value. A null value is the same as no value:
// Elasticsearch ignores a null in an update.
func changedSettings(prior, planned map[string]any) map[string]any {
	changed := make(map[string]any)
	for key, plannedValue := range planned {
		if plannedValue != nil && !reflect.DeepEqual(prior[key], plannedValue) {
			changed[key] = plannedValue
		}
	}
	return changed
}

// removedSettings returns, sorted, the keys that prior holds with a value and
// planned holds without one or not at all.
func removedSettings(prior, planned map[string]any) []string {
	var keys []string
	for key, value := range prior {
		if value != nil && planned[key] == nil {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	return keys
}

// validatePlannedSettings reports a known settings value that is not a JSON
// object. task_settings and chunking_settings may also be JSON null, which
// create and update accept.
func validatePlannedSettings(plan Data) diag.Diagnostics {
	var diags diag.Diagnostics
	settings := []struct {
		name      string
		value     jsontypes.Normalized
		nullValid bool
	}{
		{name: "service_settings", value: plan.ServiceSettings},
		{name: "task_settings", value: plan.TaskSettings, nullValid: true},
		{name: "chunking_settings", value: plan.ChunkingSettings.Normalized, nullValid: true},
	}
	for _, s := range settings {
		if !typeutils.IsKnown(s.value) {
			continue
		}
		if _, ok := decodeSettings(s.value); ok || (s.nullValid && isJSONNull(s.value)) {
			continue
		}
		diags.AddAttributeError(path.Root(s.name), "Invalid "+s.name+" JSON", s.name+" must be a JSON object.")
	}
	return diags
}

// isJSONNull reports whether value is the JSON null, as jsonencode(null)
// gives it.
func isJSONNull(value jsontypes.Normalized) bool {
	var decoded any
	return typeutils.IsKnown(value) && json.Unmarshal([]byte(value.ValueString()), &decoded) == nil && decoded == nil
}

// decodeSettings decodes a settings JSON object. It reports false for a value
// that is null, unknown or not a JSON object.
func decodeSettings(value jsontypes.Normalized) (map[string]any, bool) {
	if !typeutils.IsKnown(value) {
		return nil, false
	}
	var settings map[string]any
	if err := json.Unmarshal([]byte(value.ValueString()), &settings); err != nil || settings == nil {
		return nil, false
	}
	return settings, true
}

// postReadInferenceEndpoint records when a read took service_settings from
// Elasticsearch because state had none, which is the case after an import.
// Those settings hold the defaults Elasticsearch added and no credentials, so
// planning must not take a key the configuration lacks for a removed one. The
// record is a fingerprint of the settings: it stops matching once state holds
// the configured settings.
func postReadInferenceEndpoint(ctx context.Context, req entitycore.ElasticsearchPostReadRequest[Data]) (Data, diag.Diagnostics) {
	if typeutils.IsKnown(req.Prior.ServiceSettings) || !typeutils.IsKnown(req.State.ServiceSettings) || req.Private == nil {
		return req.State, nil
	}
	return req.State, req.Private.SetKey(ctx, importedSettingsPrivateStateKey, settingsFingerprint(req.State.ServiceSettings))
}

// settingsFingerprint returns a digest of the settings as a JSON string, the
// form private state values must have.
func settingsFingerprint(settings jsontypes.Normalized) []byte {
	sum := sha256.Sum256([]byte(settings.ValueString()))
	return []byte(`"` + hex.EncodeToString(sum[:]) + `"`)
}
