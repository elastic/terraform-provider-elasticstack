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
	"fmt"

	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// AttributeLifecycle describes the four configurations that exercise one
// string attribute through unset -> empty -> set -> removed.
//
// The calling resource's acceptance test owns the Terraform for each state, in
// testdata/<TestName>/{unset,empty,set,removed}/ referenced through
// NamedTestCaseDirectory; the helper does not generate HCL.
//
// Scope: the empty and removed steps are only meaningful for Optional-only
// attributes that accept "". An Optional+Computed attribute (for example
// s3.base_path on snapshot repositories) legitimately takes a server-provided
// value when unset or removed, so null-in-state and an empty plan after
// removal prove nothing for it. For such attributes use only the unset and set
// steps from the returned slice and assert the expected unset value yourself;
// do not treat the removed step as evidence of correctness.
type AttributeLifecycle struct {
	// ResourceAddress is the resource address, for example
	// "elasticstack_kibana_space.test_space".
	ResourceAddress string
	// AttributePath is the path of the string attribute under test.
	AttributePath tfjsonpath.Path
	// SetValue is the value the set step's configuration assigns.
	SetValue string

	Unset   config.TestStepConfigFunc
	Empty   config.TestStepConfigFunc
	Set     config.TestStepConfigFunc
	Removed config.TestStepConfigFunc

	// ConfigVariables and ProtoV6ProviderFactories are optional and are set on
	// every returned step.
	ConfigVariables          config.Variables
	ProtoV6ProviderFactories map[string]func() (tfprotov6.ProviderServer, error)
}

// AttributeLifecycleSteps returns four sequential test steps (unset, empty,
// set, removed). Each step asserts the attribute's value in state (null, "",
// SetValue, null) and keeps an empty plan after apply and after refresh.
// A failing state assertion names the step.
func AttributeLifecycleSteps(l AttributeLifecycle) []resource.TestStep {
	type stepSpec struct {
		name     string
		dir      config.TestStepConfigFunc
		expected knownvalue.Check
	}
	specs := []stepSpec{
		{"unset", l.Unset, knownvalue.Null()},
		{"empty", l.Empty, knownvalue.StringExact("")},
		{"set", l.Set, knownvalue.StringExact(l.SetValue)},
		{"removed", l.Removed, knownvalue.Null()},
	}

	steps := make([]resource.TestStep, 0, len(specs))
	for _, s := range specs {
		steps = append(steps, resource.TestStep{
			ProtoV6ProviderFactories: l.ProtoV6ProviderFactories,
			ConfigDirectory:          s.dir,
			ConfigVariables:          l.ConfigVariables,
			ConfigStateChecks: []statecheck.StateCheck{
				namedStateCheck{
					step:  s.name,
					inner: statecheck.ExpectKnownValue(l.ResourceAddress, l.AttributePath, s.expected),
				},
			},
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PostApplyPreRefresh:  []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
			},
		})
	}
	return steps
}

// namedStateCheck prefixes the lifecycle step name to any error from inner.
type namedStateCheck struct {
	step  string
	inner statecheck.StateCheck
}

func (c namedStateCheck) CheckState(ctx context.Context, req statecheck.CheckStateRequest, resp *statecheck.CheckStateResponse) {
	var inner statecheck.CheckStateResponse
	c.inner.CheckState(ctx, req, &inner)
	if inner.Error != nil {
		resp.Error = fmt.Errorf("attribute lifecycle step %q: %w", c.step, inner.Error)
	}
}
