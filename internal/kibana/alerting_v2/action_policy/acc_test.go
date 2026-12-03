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

package actionpolicy_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/elastic/terraform-provider-elasticstack/generated/kbapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/acctest"
	"github.com/elastic/terraform-provider-elasticstack/internal/acctest/checks"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients/kibanaoapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients/kibanautil"
	"github.com/elastic/terraform-provider-elasticstack/internal/diagutil"
	"github.com/google/uuid"
	"github.com/hashicorp/go-version"
	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const (
	resourceAddr = "elasticstack_kibana_alerting_v2_action_policy.test"
	workflowAddr = "elasticstack_kibana_agentbuilder_workflow.test"
)

// Action policy PUT accepts enabled from 9.7.0 (elastic/kibana#304516); the
// prerelease form lets 9.7.0-SNAPSHOT stacks run the suite.
var minAlertingV2ActionPolicySupport = version.Must(version.NewVersion("9.7.0-SNAPSHOT"))

func TestAccResourceAlertingV2ActionPolicy(t *testing.T) {
	policyID := uuid.NewString()
	replacementID := uuid.NewString()
	name := "tf-acc-" + uuid.NewString()[:8]
	variables := func(id, name string, enabled bool) config.Variables {
		return config.Variables{
			"action_policy_id": config.StringVariable(id),
			"name":             config.StringVariable(name),
			"enabled":          config.BoolVariable(enabled),
		}
	}
	var createdAt string

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheckWithWorkflowsEnabled(t, minAlertingV2ActionPolicySupport) },
		CheckDestroy: checkActionPolicyDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("policy"),
				ConfigVariables:          variables(policyID, name, true),
				ConfigPlanChecks:         emptyPlanAfterApply(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceAddr, "id", "default/"+policyID),
					resource.TestCheckResourceAttr(resourceAddr, "action_policy_id", policyID),
					resource.TestCheckResourceAttr(resourceAddr, "space_id", "default"),
					resource.TestCheckResourceAttr(resourceAddr, "name", name),
					resource.TestCheckNoResourceAttr(resourceAddr, "description"),
					resource.TestCheckResourceAttr(resourceAddr, "enabled", "true"),
					resource.TestCheckResourceAttr(resourceAddr, "destinations.#", "1"),
					resource.TestCheckResourceAttr(resourceAddr, "destinations.0.type", "workflow"),
					resource.TestCheckResourceAttrPair(resourceAddr, "destinations.0.id", workflowAddr, "workflow_id"),
					resource.TestCheckResourceAttrSet(resourceAddr, "created_at"),
					resource.TestCheckResourceAttrSet(resourceAddr, "updated_at"),
					rememberAttr(resourceAddr, "created_at", &createdAt),
				),
			},
			{
				// Rename and disable in one replace.
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("policy"),
				ConfigVariables:          variables(policyID, name+"-updated", false),
				ConfigPlanChecks:         expectActionThenEmptyPlan(plancheck.ResourceActionUpdate),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceAddr, "name", name+"-updated"),
					resource.TestCheckResourceAttr(resourceAddr, "enabled", "false"),
					resource.TestCheckResourceAttrPtr(resourceAddr, "created_at", &createdAt),
					checkServerEnabled("default", policyID, false),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("policy"),
				ConfigVariables:          variables(policyID, name+"-updated", true),
				ConfigPlanChecks:         expectActionThenEmptyPlan(plancheck.ResourceActionUpdate),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceAddr, "enabled", "true"),
					resource.TestCheckResourceAttrPtr(resourceAddr, "created_at", &createdAt),
					checkServerEnabled("default", policyID, true),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("policy"),
				ConfigVariables:          variables(policyID, name+"-updated", true),
				ResourceName:             resourceAddr,
				ImportState:              true,
				ImportStateId:            "default/" + policyID,
				ImportStateVerify:        true,
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("policy"),
				ConfigVariables:          variables(replacementID, name+"-updated", true),
				ConfigPlanChecks:         expectActionThenEmptyPlan(plancheck.ResourceActionDestroyBeforeCreate),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceAddr, "id", "default/"+replacementID),
					resource.TestCheckResourceAttr(resourceAddr, "action_policy_id", replacementID),
					checkServerAbsent("default", policyID),
				),
			},
		},
	})
}

func TestAccResourceAlertingV2ActionPolicy_full(t *testing.T) {
	policyID := uuid.NewString()
	name := "tf-acc-" + uuid.NewString()[:8]
	variables := func(name string, tags ...string) config.Variables {
		tagValues := make([]config.Variable, len(tags))
		for i, tag := range tags {
			tagValues[i] = config.StringVariable(tag)
		}
		return config.Variables{
			"action_policy_id": config.StringVariable(policyID),
			"name":             config.StringVariable(name),
			"tags":             config.ListVariable(tagValues...),
		}
	}
	clearedVariables := config.Variables{
		"action_policy_id": config.StringVariable(policyID),
		"name":             config.StringVariable(name + "-updated"),
	}

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheckWithWorkflowsEnabled(t, minAlertingV2ActionPolicySupport) },
		CheckDestroy: checkActionPolicyDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("full"),
				ConfigVariables:          variables(name, "prod", "db"),
				ConfigPlanChecks:         emptyPlanAfterApply(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceAddr, "name", name),
					resource.TestCheckResourceAttr(resourceAddr, "description", "Routes production database alerts to the on-call workflow"),
					resource.TestCheckResourceAttr(resourceAddr, "enabled", "true"),
					resource.TestCheckResourceAttr(resourceAddr, "matcher.tags.#", "2"),
					resource.TestCheckResourceAttr(resourceAddr, "matcher.tags.0", "prod"),
					resource.TestCheckResourceAttr(resourceAddr, "matcher.tags.1", "db"),
					resource.TestCheckResourceAttr(resourceAddr, "matcher.expression", "data.host.name : web-*"),
					resource.TestCheckResourceAttr(resourceAddr, "grouping.mode", "per_field"),
					resource.TestCheckResourceAttr(resourceAddr, "grouping.fields.#", "2"),
					resource.TestCheckResourceAttr(resourceAddr, "grouping.fields.0", "host.name"),
					resource.TestCheckResourceAttr(resourceAddr, "grouping.fields.1", "service.name"),
					resource.TestCheckResourceAttr(resourceAddr, "throttle.strategy", "time_interval"),
					resource.TestCheckResourceAttr(resourceAddr, "throttle.interval", "15m"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("full"),
				ConfigVariables:          variables(name+"-updated", "prod", "db", "cache"),
				ConfigPlanChecks:         expectActionThenEmptyPlan(plancheck.ResourceActionUpdate),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceAddr, "name", name+"-updated"),
					resource.TestCheckResourceAttr(resourceAddr, "matcher.tags.#", "3"),
					resource.TestCheckResourceAttr(resourceAddr, "matcher.tags.2", "cache"),
				),
			},
			{
				// Snoozing is runtime state, not configuration: it must not drift.
				ProtoV6ProviderFactories: acctest.Providers,
				PreConfig:                func() { snoozePolicy(t, "default", policyID) },
				ConfigDirectory:          acctest.NamedTestCaseDirectory("full"),
				ConfigVariables:          variables(name+"-updated", "prod", "db", "cache"),
				PlanOnly:                 true,
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("full"),
				ConfigVariables:          variables(name+"-updated", "prod", "db", "cache"),
				ResourceName:             resourceAddr,
				ImportState:              true,
				ImportStateId:            "default/" + policyID,
				ImportStateVerify:        true,
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("cleared"),
				ConfigVariables:          clearedVariables,
				ConfigPlanChecks:         expectActionThenEmptyPlan(plancheck.ResourceActionUpdate),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckNoResourceAttr(resourceAddr, "matcher"),
					resource.TestCheckNoResourceAttr(resourceAddr, "grouping"),
					resource.TestCheckNoResourceAttr(resourceAddr, "throttle"),
					checkServerCleared("default", policyID),
				),
			},
		},
	})
}

// snoozePolicy snoozes the policy for an hour outside Terraform.
func snoozePolicy(t *testing.T, spaceID, policyID string) {
	t.Helper()
	client, err := clients.NewAcceptanceTestingKibanaScopedClient()
	if err != nil {
		t.Fatalf("create Kibana client: %v", err)
	}
	resp, err := client.GetKibanaOapiClient().API.PostAlertingV2ActionPoliciesIdSnoozeWithResponse(
		context.Background(), policyID,
		kbapi.KibanaHTTPAPIsAlertingSnoozeActionPolicyRequest{SnoozedUntil: time.Now().Add(time.Hour).UTC()},
		kibanautil.SpaceAwarePathRequestEditor(spaceID),
	)
	if err != nil {
		t.Fatalf("snooze action policy: %v", err)
	}
	if resp.StatusCode() != http.StatusOK {
		t.Fatalf("snooze action policy: HTTP %d: %s", resp.StatusCode(), resp.Body)
	}
}

// checkServerCleared asserts that removing matcher, grouping, and throttle
// from the configuration removed them server-side, not just from state.
func checkServerCleared(spaceID, policyID string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		client, err := clients.NewAcceptanceTestingKibanaScopedClient()
		if err != nil {
			return err
		}
		policy, diags := kibanaoapi.GetAlertingV2ActionPolicy(context.Background(), client.GetKibanaOapiClient(), spaceID, policyID)
		if diags.HasError() {
			return diagutil.FwDiagsAsError(diags)
		}
		if policy == nil {
			return fmt.Errorf("action policy %s/%s not found", spaceID, policyID)
		}
		if policy.Matcher != nil || policy.Grouping != nil || policy.Throttle != nil {
			return fmt.Errorf("action policy %s/%s still has matcher, grouping, or throttle after they were removed", spaceID, policyID)
		}
		return nil
	}
}

func emptyPlanAfterApply() resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{
		PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
	}
}

func expectActionThenEmptyPlan(action plancheck.ResourceActionType) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{
		PreApply:             []plancheck.PlanCheck{plancheck.ExpectResourceAction(resourceAddr, action)},
		PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
	}
}

func rememberAttr(addr, key string, into *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[addr]
		if !ok {
			return fmt.Errorf("resource %s not found in state", addr)
		}
		value, ok := rs.Primary.Attributes[key]
		if !ok {
			return fmt.Errorf("attribute %s not set on %s", key, addr)
		}
		*into = value
		return nil
	}
}

// lookupPolicy reads the policy through a direct space-routed GET outside the
// resource. A nil result means the server does not hold it in that space.
func lookupPolicy(spaceID, policyID string) (bool, bool, error) {
	client, err := clients.NewAcceptanceTestingKibanaScopedClient()
	if err != nil {
		return false, false, err
	}
	policy, diags := kibanaoapi.GetAlertingV2ActionPolicy(context.Background(), client.GetKibanaOapiClient(), spaceID, policyID)
	if diags.HasError() {
		return false, false, diagutil.FwDiagsAsError(diags)
	}
	if policy == nil {
		return false, false, nil
	}
	return true, policy.Enabled, nil
}

// checkServerEnabled asserts the server-side enabled state, so a state that
// merely echoes the plan cannot mask a PUT that ignored enabled.
func checkServerEnabled(spaceID, policyID string, want bool) resource.TestCheckFunc {
	return func(*terraform.State) error {
		found, enabled, err := lookupPolicy(spaceID, policyID)
		if err != nil {
			return err
		}
		if !found {
			return fmt.Errorf("action policy %s/%s not found", spaceID, policyID)
		}
		if enabled != want {
			return fmt.Errorf("action policy %s/%s: server enabled = %t, want %t", spaceID, policyID, enabled, want)
		}
		return nil
	}
}

func checkServerAbsent(spaceID, policyID string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		found, _, err := lookupPolicy(spaceID, policyID)
		if err != nil {
			return err
		}
		if found {
			return fmt.Errorf("action policy %s/%s still exists after replacement", spaceID, policyID)
		}
		return nil
	}
}

var checkActionPolicyDestroy = checks.KibanaResourceDestroyCheckCompositeID(
	"elasticstack_kibana_alerting_v2_action_policy",
	func(ctx context.Context, client *kibanaoapi.Client, spaceID, policyID string) (bool, error) {
		policy, diags := kibanaoapi.GetAlertingV2ActionPolicy(ctx, client, spaceID, policyID)
		if diags.HasError() {
			return false, diagutil.FwDiagsAsError(diags)
		}
		return policy != nil, nil
	},
)
