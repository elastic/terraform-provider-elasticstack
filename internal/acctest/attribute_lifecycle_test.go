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

package acctest

import (
	"context"
	"testing"

	tfjson "github.com/hashicorp/terraform-json"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const lifecycleAddr = "elasticstack_kibana_space.test_space"

func testLifecycleInput() AttributeLifecycle {
	dir := func(name string) config.TestStepConfigFunc {
		return func(config.TestStepConfigRequest) string { return "dir/" + name }
	}
	return AttributeLifecycle{
		ResourceAddress: lifecycleAddr,
		AttributePath:   tfjsonpath.New("description"),
		SetValue:        "a description",
		Unset:           dir("unset"),
		Empty:           dir("empty"),
		Set:             dir("set"),
		Removed:         dir("removed"),
		ConfigVariables: config.Variables{"space_id": config.StringVariable("abc")},
		ProtoV6ProviderFactories: map[string]func() (tfprotov6.ProviderServer, error){
			"elasticstack": nil,
		},
	}
}

func stateWithAttr(value any) *tfjson.State {
	return &tfjson.State{Values: &tfjson.StateValues{RootModule: &tfjson.StateModule{
		Resources: []*tfjson.StateResource{{
			Address:         lifecycleAddr,
			AttributeValues: map[string]any{"description": value},
		}},
	}}}
}

func runStepChecks(t *testing.T, checks []statecheck.StateCheck, state *tfjson.State) error {
	t.Helper()
	var resp statecheck.CheckStateResponse
	for _, c := range checks {
		c.CheckState(context.Background(), statecheck.CheckStateRequest{State: state}, &resp)
		if resp.Error != nil {
			return resp.Error
		}
	}
	return nil
}

func TestAttributeLifecycleSteps_Shape(t *testing.T) {
	steps := AttributeLifecycleSteps(testLifecycleInput())
	require.Len(t, steps, 4)

	for i, name := range []string{"unset", "empty", "set", "removed"} {
		step := steps[i]
		assert.Equal(t, "dir/"+name, step.ConfigDirectory(config.TestStepConfigRequest{}), name)
		assert.Contains(t, step.ConfigVariables, "space_id", name)
		assert.Contains(t, step.ProtoV6ProviderFactories, "elasticstack", name)
		assert.Len(t, step.ConfigStateChecks, 1, name)
		assert.Len(t, step.ConfigPlanChecks.PostApplyPreRefresh, 1, name)
		assert.Len(t, step.ConfigPlanChecks.PostApplyPostRefresh, 1, name)
	}
}

func TestAttributeLifecycleSteps_ExpectedValues(t *testing.T) {
	steps := AttributeLifecycleSteps(testLifecycleInput())

	cases := []struct {
		step    int
		name    string
		good    any
		wrong   []any
		wrongOK string
	}{
		{0, "unset", nil, []any{""}, "a description"},
		{1, "empty", "", []any{nil}, "a description"},
		{2, "set", "a description", []any{nil}, ""},
		{3, "removed", nil, []any{""}, "a description"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			require.NoError(t, runStepChecks(t, steps[tc.step].ConfigStateChecks, stateWithAttr(tc.good)))
			for _, bad := range append(tc.wrong, tc.wrongOK) {
				err := runStepChecks(t, steps[tc.step].ConfigStateChecks, stateWithAttr(bad))
				require.Error(t, err, "value %v must fail the %s step", bad, tc.name)
				assert.Contains(t, err.Error(), tc.name)
			}
		})
	}
}

// TestAttributeLifecycleSteps_UnsetStoredAsEmptyNamesStep reproduces the #2759
// shape: an unset attribute persisted as "" must fail the unset step and the
// message must identify it.
func TestAttributeLifecycleSteps_UnsetStoredAsEmptyNamesStep(t *testing.T) {
	steps := AttributeLifecycleSteps(testLifecycleInput())
	err := runStepChecks(t, steps[0].ConfigStateChecks, stateWithAttr(""))
	require.Error(t, err)
	assert.Contains(t, err.Error(), `"unset"`)
	assert.Contains(t, err.Error(), lifecycleAddr)
}
