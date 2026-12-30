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

package dataview

import (
	"context"
	"fmt"

	"github.com/elastic/terraform-provider-elasticstack/internal/clients"
	kibanaoapi "github.com/elastic/terraform-provider-elasticstack/internal/clients/kibanaoapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/entitycore"
	"github.com/elastic/terraform-provider-elasticstack/internal/utils/typeutils"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

func updateDataView(
	ctx context.Context,
	client *clients.KibanaScopedClient,
	req entitycore.KibanaWriteRequest[dataViewModel],
) (entitycore.KibanaWriteResult[dataViewModel], diag.Diagnostics) {
	planModel := req.Plan
	var diags diag.Diagnostics

	if req.Prior == nil {
		diags.AddError(
			"Internal error",
			"Update callback received nil prior state; cannot reconcile namespaces or field_attrs.",
		)
		return entitycore.KibanaWriteResult[dataViewModel]{}, diags
	}
	stateModel := *req.Prior

	oapiClient := client.GetKibanaOapiClient()

	body, bodyDiags := planModel.toAPIUpdateModel(ctx)
	diags.Append(bodyDiags...)
	if diags.HasError() {
		return entitycore.KibanaWriteResult[dataViewModel]{}, diags
	}

	viewID := req.WriteID
	spaceID := req.SpaceID
	_, updateDiags := kibanaoapi.UpdateDataView(ctx, oapiClient, spaceID, viewID, body)
	diags.Append(updateDiags...)
	if diags.HasError() {
		return entitycore.KibanaWriteResult[dataViewModel]{}, diags
	}

	// Update namespaces via spaces API
	var stateInner, planInner innerModel
	diags.Append(stateModel.DataView.As(ctx, &stateInner, basetypes.ObjectAsOptions{})...)
	diags.Append(planModel.DataView.As(ctx, &planInner, basetypes.ObjectAsOptions{})...)

	if !diags.HasError() {
		var oldNS, newNS []string
		if typeutils.IsKnown(stateInner.Namespaces) {
			diags.Append(stateInner.Namespaces.ElementsAs(ctx, &oldNS, false)...)
		}
		if typeutils.IsKnown(planInner.Namespaces) {
			diags.Append(planInner.Namespaces.ElementsAs(ctx, &newNS, false)...)
		}

		// A null namespaces list is semantically equal to "[spaceID]" (the resource's
		// own space; see populateFromAPI/handleNamespaces). Treat null the same here so
		// removing an explicit namespaces list does not orphan the data view by removing
		// it from every space (which would 404 every subsequent API call).
		if len(oldNS) == 0 {
			oldNS = []string{spaceID}
		}
		if len(newNS) == 0 {
			newNS = []string{spaceID}
		}

		if !diags.HasError() {
			diags.Append(
				kibanaoapi.UpdateDataViewNamespaces(ctx, oapiClient, spaceID, viewID, oldNS, newNS)...,
			)
		}
	}

	if diags.HasError() {
		return entitycore.KibanaWriteResult[dataViewModel]{}, diags
	}

	// Apply field_attrs delta via UpdateFieldMetadata (after main update and namespace reconciliation).
	if !planInner.FieldAttributes.IsUnknown() && !stateInner.FieldAttributes.IsUnknown() {
		planFA := map[string]fieldAttrModel{}
		stateFA := map[string]fieldAttrModel{}
		if !planInner.FieldAttributes.IsNull() {
			diags.Append(planInner.FieldAttributes.ElementsAs(ctx, &planFA, false)...)
		}
		if !stateInner.FieldAttributes.IsNull() {
			diags.Append(stateInner.FieldAttributes.ElementsAs(ctx, &stateFA, false)...)
		}
		if !diags.HasError() {
			delta := buildFieldAttrsMetadataDelta(planFA, stateFA)
			if typeutils.IsKnown(planInner.RuntimeFieldMap) {
				addRuntimeFieldAttrs(delta, planFA, planInner.RuntimeFieldMap.Elements())
			}
			if len(delta) > 0 {
				diags.Append(
					kibanaoapi.UpdateFieldMetadata(ctx, oapiClient, spaceID, viewID, delta)...,
				)
				if diags.HasError() {
					return entitycore.KibanaWriteResult[dataViewModel]{}, diags
				}
				refreshed, refreshDiags := kibanaoapi.GetDataView(ctx, oapiClient, spaceID, viewID)
				diags.Append(refreshDiags...)
				if diags.HasError() {
					return entitycore.KibanaWriteResult[dataViewModel]{}, diags
				}
				if refreshed == nil {
					diags.AddError(
						"Data view disappeared after field_attrs update",
						fmt.Sprintf("UpdateFieldMetadata succeeded for data view %q in space %q, but the subsequent GetDataView returned no data (likely 404). Refusing to write stale state.", viewID, spaceID),
					)
					return entitycore.KibanaWriteResult[dataViewModel]{}, diags
				}
			}
		}
	}

	if diags.HasError() {
		return entitycore.KibanaWriteResult[dataViewModel]{}, diags
	}

	compositeID := clients.CompositeID{
		ClusterID:  spaceID,
		ResourceID: viewID,
	}
	planModel.ID = types.StringValue(compositeID.String())

	return entitycore.KibanaWriteResult[dataViewModel]{Model: planModel}, diags
}

// addRuntimeFieldAttrs adds the planned field_attrs of every runtime field to delta, even when
// unchanged. The update body always re-sends runtime_field_map, and Kibana resets a runtime
// field's customLabel/count when it is re-sent, so unchanged attrs must be written again or the
// next read-back would drop them ("element ... has vanished").
func addRuntimeFieldAttrs(delta map[string]any, planFA map[string]fieldAttrModel, runtimeFields map[string]attr.Value) {
	for name := range runtimeFields {
		if _, already := delta[name]; already {
			continue
		}
		entry, ok := planFA[name]
		if !ok || (entry.CustomLabel.IsNull() && entry.Count.IsNull()) {
			continue
		}
		payload := map[string]any{}
		if !entry.CustomLabel.IsNull() {
			payload[apiKeyCustomLabel] = entry.CustomLabel.ValueString()
		}
		if !entry.Count.IsNull() {
			payload[attrCount] = entry.Count.ValueInt64()
		}
		delta[name] = payload
	}
}

// clearedFieldAttrMetadataPayload is sent for fields removed from the plan so Kibana resets
// customLabel/count; an empty JSON object is rejected with HTTP 400 on some stacks.
func clearedFieldAttrMetadataPayload() map[string]any {
	return map[string]any{apiKeyCustomLabel: nil, attrCount: nil}
}

// buildFieldAttrsMetadataDelta returns a JSON-shaped map for POST .../fields: keys are field names,
// values are objects with camelCase keys matching kbapi.DataViewsFieldattrs (`customLabel`, `count`).
//
// Two subtleties keep server-side semantics safe:
//
//   - An "all-null" plan entry (`field_attrs = { foo = {} }`) is skipped instead of emitting `{}`,
//     because the empty payload is otherwise indistinguishable from the explicit clearing payload.
//     A user who declares an entry with no attributes intends a no-op against Kibana's stored
//     metadata, not a wipe of any server-derived popularity count.
//   - State entries that exist only because Kibana injected a popularity count (custom_label is
//     null and the entry is absent from plan) are NOT cleared. MapSemanticEquals already hides
//     these from the read path; treating them as user-driven removals here would reset Discover
//     popularity counters the user never managed.
func buildFieldAttrsMetadataDelta(planFA, stateFA map[string]fieldAttrModel) map[string]any {
	delta := map[string]any{}

	for name, planEntry := range planFA {
		stateEntry, exists := stateFA[name]
		if exists && planEntry.CustomLabel.Equal(stateEntry.CustomLabel) && planEntry.Count.Equal(stateEntry.Count) {
			continue
		}
		if planEntry.CustomLabel.IsNull() && planEntry.Count.IsNull() {
			continue
		}
		payload := map[string]any{}
		if !planEntry.CustomLabel.IsNull() {
			payload[apiKeyCustomLabel] = planEntry.CustomLabel.ValueString()
		}
		if !planEntry.Count.IsNull() {
			payload[attrCount] = planEntry.Count.ValueInt64()
		}
		delta[name] = payload
	}
	for name, stateEntry := range stateFA {
		if _, stillInPlan := planFA[name]; stillInPlan {
			continue
		}
		if stateEntry.CustomLabel.IsNull() {
			continue
		}
		delta[name] = clearedFieldAttrMetadataPayload()
	}
	return delta
}
