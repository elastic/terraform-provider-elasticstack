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

package alertingrule

import (
	"context"
	"testing"

	"github.com/elastic/terraform-provider-elasticstack/internal/kibana/kibanacustomtypes"
	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testActionsList(ctx context.Context, t *testing.T, withFrequency bool) types.List {
	t.Helper()

	var freq types.Object
	if withFrequency {
		fm := frequencyModel{
			Summary:    types.BoolValue(true),
			NotifyWhen: types.StringValue("onActionGroupChange"),
			Throttle:   kibanacustomtypes.NewAlertingDurationValue("10m"),
		}
		o, d := types.ObjectValueFrom(ctx, getFrequencyAttrTypes(), fm)
		require.Empty(t, d)
		freq = o
	} else {
		freq = types.ObjectNull(getFrequencyAttrTypes())
	}

	am := actionModel{
		Group:        types.StringValue("default"),
		ID:           types.StringValue("connector-id"),
		Params:       jsontypes.NewNormalizedValue(`{}`),
		Frequency:    freq,
		AlertsFilter: types.ObjectNull(getAlertsFilterAttrTypes()),
	}
	actionObj, d := types.ObjectValueFrom(ctx, getActionsAttrTypes(), am)
	require.Empty(t, d)

	list, d := types.ListValueFrom(ctx, types.ObjectType{AttrTypes: getActionsAttrTypes()}, []attr.Value{actionObj})
	require.Empty(t, d)
	return list
}

func TestPlanNotifyWhenForActionFrequency_unknownWithFrequencyBecomesNull(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	var diags diag.Diagnostics
	actions := testActionsList(ctx, t, true)
	out := planNotifyWhenForActionFrequency(ctx, types.StringUnknown(), actions, &diags)
	assert.False(t, diags.HasError())
	assert.True(t, out.IsNull())
}

func TestPlanNotifyWhenForActionFrequency_knownUnchanged(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	var diags diag.Diagnostics
	actions := testActionsList(ctx, t, true)
	out := planNotifyWhenForActionFrequency(ctx, types.StringValue("onActiveAlert"), actions, &diags)
	assert.False(t, diags.HasError())
	assert.Equal(t, "onActiveAlert", out.ValueString())
}

func TestPlanNotifyWhenForActionFrequency_unknownWithoutFrequencyUnchanged(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	var diags diag.Diagnostics
	actions := testActionsList(ctx, t, false)
	out := planNotifyWhenForActionFrequency(ctx, types.StringUnknown(), actions, &diags)
	assert.False(t, diags.HasError())
	assert.True(t, out.IsUnknown())
}

func TestActionFrequencyNewlyIntroduced_configHasFrequencyStateDoesNot(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	var diags diag.Diagnostics
	stateActions := testActionsList(ctx, t, false)
	configActions := testActionsList(ctx, t, true)
	assert.True(t, actionFrequencyNewlyIntroduced(ctx, stateActions, configActions, &diags))
	assert.False(t, diags.HasError())
}

func TestActionFrequencyNewlyIntroduced_stateAlreadyHasFrequency(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	var diags diag.Diagnostics
	stateActions := testActionsList(ctx, t, true)
	configActions := testActionsList(ctx, t, true)
	assert.False(t, actionFrequencyNewlyIntroduced(ctx, stateActions, configActions, &diags), "must be idempotent once already in frequency mode")
	assert.False(t, diags.HasError())
}

func TestActionFrequencyNewlyIntroduced_configWithoutFrequency(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	var diags diag.Diagnostics
	stateActions := testActionsList(ctx, t, false)
	configActions := testActionsList(ctx, t, false)
	assert.False(t, actionFrequencyNewlyIntroduced(ctx, stateActions, configActions, &diags))
	assert.False(t, diags.HasError())
}

func TestActionFrequencyNewlyIntroduced_nullActions(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	var diags diag.Diagnostics
	nullActions := types.ListNull(types.ObjectType{AttrTypes: getActionsAttrTypes()})
	assert.False(t, actionFrequencyNewlyIntroduced(ctx, nullActions, nullActions, &diags))
	assert.False(t, diags.HasError())
}

func TestThrottleSetUnknownIfActionsFrequencyConfigured_descriptions(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	m := throttleSetUnknownIfActionsFrequencyConfigured()
	assert.NotEmpty(t, m.Description(ctx))
	assert.NotEmpty(t, m.MarkdownDescription(ctx))
}

func TestEnabledChanged(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		plan, state  types.Bool
		wantResetted bool
	}{
		{"false to false", types.BoolValue(false), types.BoolValue(false), false},
		{"true to true", types.BoolValue(true), types.BoolValue(true), false},
		{"false to true", types.BoolValue(true), types.BoolValue(false), true},
		{"true to false", types.BoolValue(false), types.BoolValue(true), true},
		{"unknown plan", types.BoolUnknown(), types.BoolValue(true), true},
		{"unknown plan, unknown state", types.BoolUnknown(), types.BoolUnknown(), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.wantResetted, enabledChanged(tt.plan, tt.state))
		})
	}
}

func TestScheduledTaskIDSetUnknownIfEnabledChanged_adapter(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	sch := schema.Schema{Attributes: map[string]schema.Attribute{
		attrEnabled:         schema.BoolAttribute{Optional: true, Computed: true},
		"scheduled_task_id": schema.StringAttribute{Computed: true},
	}}
	objType := tftypes.Object{AttributeTypes: map[string]tftypes.Type{
		attrEnabled: tftypes.Bool, "scheduled_task_id": tftypes.String,
	}}
	raw := func(enabled, taskID tftypes.Value) tftypes.Value {
		return tftypes.NewValue(objType, map[string]tftypes.Value{attrEnabled: enabled, "scheduled_task_id": taskID})
	}
	b := func(v bool) tftypes.Value { return tftypes.NewValue(tftypes.Bool, v) }
	nullB := tftypes.NewValue(tftypes.Bool, nil)
	unkB := tftypes.NewValue(tftypes.Bool, tftypes.UnknownValue)
	id := tftypes.NewValue(tftypes.String, "task-1")
	nullS := tftypes.NewValue(tftypes.String, nil)

	tests := []struct {
		name                string
		config, plan, state tftypes.Value
		planTaskID          types.String
		wantUnknown         bool
	}{
		{
			// Config omits enabled; plan and state are both true. A modifier that
			// read config instead of plan would see null != true and reset.
			name:       "config omitted, plan and state true stays known",
			config:     raw(nullB, nullS),
			plan:       raw(b(true), id),
			state:      raw(b(true), id),
			planTaskID: types.StringValue("task-1"),
		},
		{
			name:        "disabled to enabled becomes unknown",
			config:      raw(b(true), nullS),
			plan:        raw(b(true), nullS),
			state:       raw(b(false), nullS),
			planTaskID:  types.StringNull(),
			wantUnknown: true,
		},
		{
			name:        "enabled to disabled becomes unknown",
			config:      raw(b(false), nullS),
			plan:        raw(b(false), id),
			state:       raw(b(true), id),
			planTaskID:  types.StringValue("task-1"),
			wantUnknown: true,
		},
		{
			name:        "unknown planned enabled becomes unknown",
			config:      raw(unkB, nullS),
			plan:        raw(unkB, id),
			state:       raw(b(true), id),
			planTaskID:  types.StringValue("task-1"),
			wantUnknown: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			req := planmodifier.StringRequest{
				Path:      path.Root("scheduled_task_id"),
				Config:    tfsdk.Config{Schema: sch, Raw: tt.config},
				Plan:      tfsdk.Plan{Schema: sch, Raw: tt.plan},
				State:     tfsdk.State{Schema: sch, Raw: tt.state},
				PlanValue: tt.planTaskID,
			}
			resp := &planmodifier.StringResponse{PlanValue: tt.planTaskID}
			scheduledTaskIDSetUnknownIfEnabledChanged().PlanModifyString(ctx, req, resp)
			require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
			assert.Equal(t, tt.wantUnknown, resp.PlanValue.IsUnknown())
			if !tt.wantUnknown {
				assert.Equal(t, tt.planTaskID, resp.PlanValue)
			}
		})
	}
}

func TestScheduledTaskIDSetUnknownIfEnabledChanged_descriptions(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	m := scheduledTaskIDSetUnknownIfEnabledChanged()
	assert.NotEmpty(t, m.Description(ctx))
	assert.NotEmpty(t, m.MarkdownDescription(ctx))
}
