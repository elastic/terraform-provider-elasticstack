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
	"testing"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func TestKeepSemanticallyEqualPlannedValues(t *testing.T) {
	ctx := context.Background()

	newInputs := func(t *testing.T, vars string, defaults types.Object) InputsValue {
		t.Helper()
		inputs, diags := NewInputsValueFrom(ctx, getInputsElementType(), map[string]integrationPolicyInputsModel{
			"tcp-tcp": {
				Enabled:   types.BoolValue(true),
				Condition: types.StringNull(),
				Vars:      jsontypes.NewNormalizedValue(vars),
				Defaults:  defaults,
				Streams:   types.MapNull(getInputStreamType()),
			},
		})
		require.False(t, diags.HasError(), "%v", diags)
		return inputs
	}
	newVarsJSON := func(t *testing.T, value string) VarsJSONValue {
		t.Helper()
		v, diags := NewVarsJSONWithIntegration(value, "not-cached", "0.0.0")
		require.False(t, diags.HasError(), "%v", diags)
		return v
	}

	// The plan leaves the computed defaults null; the API read fills them in.
	noDefaults := types.ObjectNull(getInputDefaultsAttrTypes())
	readDefaults, diags := types.ObjectValueFrom(ctx, getInputDefaultsAttrTypes(), inputDefaultsModel{
		Vars: jsontypes.NewNormalizedValue(`{"listen_port":8080}`),
	})
	require.False(t, diags.HasError(), "%v", diags)

	t.Run("planned values semantically equal to the read ones are kept", func(t *testing.T) {
		plannedInputs := newInputs(t, `{"listen_port":8085}`, noDefaults)
		plannedVarsJSON := newVarsJSON(t, `{"a":1}`)
		model := integrationPolicyModel{
			Inputs:   newInputs(t, `{ "listen_port": 8085 }`, readDefaults),
			VarsJSON: newVarsJSON(t, `{ "a": 1 }`),
		}

		diags := keepSemanticallyEqualPlannedValues(ctx, &model, plannedInputs, plannedVarsJSON)
		require.False(t, diags.HasError(), "%v", diags)
		require.True(t, model.Inputs.Equal(plannedInputs))
		require.True(t, model.VarsJSON.Equal(plannedVarsJSON))
	})

	t.Run("read values that differ from the plan are kept", func(t *testing.T) {
		readInputs := newInputs(t, `{"listen_port":9000}`, readDefaults)
		readVarsJSON := newVarsJSON(t, `{"a":2}`)
		model := integrationPolicyModel{Inputs: readInputs, VarsJSON: readVarsJSON}

		diags := keepSemanticallyEqualPlannedValues(ctx, &model, newInputs(t, `{"listen_port":8085}`, noDefaults), newVarsJSON(t, `{"a":1}`))
		require.False(t, diags.HasError(), "%v", diags)
		require.True(t, model.Inputs.Equal(readInputs))
		require.True(t, model.VarsJSON.Equal(readVarsJSON))
	})

	t.Run("planned values that are not fully known are never used", func(t *testing.T) {
		// Semantically equal to the read inputs (unknown defaults compare as
		// the read ones), but state cannot hold unknown values.
		plannedInputs := newInputs(t, `{"listen_port":8085}`, types.ObjectUnknown(getInputDefaultsAttrTypes()))
		readInputs := newInputs(t, `{"listen_port":8085}`, readDefaults)
		readVarsJSON := newVarsJSON(t, `{"a":1}`)
		model := integrationPolicyModel{Inputs: readInputs, VarsJSON: readVarsJSON}

		diags := keepSemanticallyEqualPlannedValues(ctx, &model, plannedInputs, NewVarsJSONUnknown())
		require.False(t, diags.HasError(), "%v", diags)
		require.True(t, model.Inputs.Equal(readInputs))
		require.True(t, model.VarsJSON.Equal(readVarsJSON))
	})
}
