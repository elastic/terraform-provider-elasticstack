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
	"regexp"
	"strings"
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
				// The replacement is created disabled, so a server that honoured
				// enabled only on replace would fail here.
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("policy"),
				ConfigVariables:          variables(replacementID, name+"-updated", false),
				ConfigPlanChecks:         expectActionThenEmptyPlan(plancheck.ResourceActionDestroyBeforeCreate),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceAddr, "id", "default/"+replacementID),
					resource.TestCheckResourceAttr(resourceAddr, "action_policy_id", replacementID),
					resource.TestCheckResourceAttr(resourceAddr, "enabled", "false"),
					checkServerAbsent("default", policyID),
					checkServerEnabled("default", replacementID, false),
				),
			},
		},
	})
}

func TestAccResourceAlertingV2ActionPolicy_full(t *testing.T) {
	policyID := uuid.NewString()
	name := "tf-acc-" + uuid.NewString()[:8]
	const (
		primary   = "elasticstack_kibana_agentbuilder_workflow.primary"
		secondary = "elasticstack_kibana_agentbuilder_workflow.secondary"
	)
	fullVariables := func(name string, tags ...string) config.Variables {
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
	updated := config.Variables{
		"action_policy_id": config.StringVariable(policyID),
		"name":             config.StringVariable(name + "-updated"),
	}
	var updatedAt string

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheckWithWorkflowsEnabled(t, minAlertingV2ActionPolicySupport) },
		CheckDestroy: checkActionPolicyDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("full"),
				ConfigVariables:          fullVariables(name, "prod", "db"),
				ConfigPlanChecks:         emptyPlanAfterApply(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceAddr, "name", name),
					resource.TestCheckResourceAttr(resourceAddr, "description", "Routes production database alerts\nto the on-call workflow"),
					resource.TestCheckResourceAttr(resourceAddr, "enabled", "true"),
					resource.TestCheckResourceAttr(resourceAddr, "destinations.#", "2"),
					resource.TestCheckResourceAttrPair(resourceAddr, "destinations.0.id", primary, "workflow_id"),
					resource.TestCheckResourceAttrPair(resourceAddr, "destinations.1.id", secondary, "workflow_id"),
					resource.TestCheckResourceAttr(resourceAddr, "matcher.tags.#", "2"),
					resource.TestCheckResourceAttr(resourceAddr, "matcher.tags.0", "prod"),
					resource.TestCheckResourceAttr(resourceAddr, "matcher.tags.1", "db"),
					resource.TestCheckResourceAttr(resourceAddr, "matcher.expression", "data.host.name : web-*"),
					resource.TestCheckResourceAttr(resourceAddr, "grouping.mode", "per_field"),
					resource.TestCheckResourceAttr(resourceAddr, "grouping.fields.#", "2"),
					resource.TestCheckResourceAttr(resourceAddr, "grouping.fields.0", "data.host.name"),
					resource.TestCheckResourceAttr(resourceAddr, "grouping.fields.1", "data.service.name"),
					resource.TestCheckResourceAttr(resourceAddr, "throttle.strategy", "time_interval"),
					resource.TestCheckResourceAttr(resourceAddr, "throttle.interval", "15m"),
					rememberAttr(resourceAddr, "updated_at", &updatedAt),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("full"),
				ConfigVariables:          fullVariables(name+"-updated", "prod", "db", "cache"),
				ConfigPlanChecks:         expectActionThenEmptyPlan(plancheck.ResourceActionUpdate),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceAddr, "name", name+"-updated"),
					resource.TestCheckResourceAttr(resourceAddr, "matcher.tags.#", "3"),
					resource.TestCheckResourceAttr(resourceAddr, "matcher.tags.2", "cache"),
					checkAttrDiffers(resourceAddr, "updated_at", &updatedAt),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("full"),
				ConfigVariables:          fullVariables(name+"-updated", "prod", "db", "cache"),
				ResourceName:             resourceAddr,
				ImportState:              true,
				ImportStateId:            "default/" + policyID,
				ImportStateVerify:        true,
			},
			{
				// Snoozing is runtime state, not configuration: it must not drift. It
				// runs after the import because snoozing bumps the server-side
				// updated_at, which a plan-only step does not write back to state.
				ProtoV6ProviderFactories: acctest.Providers,
				PreConfig:                func() { snoozePolicy(t, "default", policyID) },
				ConfigDirectory:          acctest.NamedTestCaseDirectory("full"),
				ConfigVariables:          fullVariables(name+"-updated", "prod", "db", "cache"),
				PlanOnly:                 true,
			},
			{
				// Expression-only matcher, per_alert grouping, and an interval strategy.
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("per_alert"),
				ConfigVariables:          updated,
				ConfigPlanChecks:         expectActionThenEmptyPlan(plancheck.ResourceActionUpdate),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckNoResourceAttr(resourceAddr, "matcher.tags"),
					resource.TestCheckResourceAttr(resourceAddr, "matcher.expression", "severity : critical"),
					resource.TestCheckResourceAttr(resourceAddr, "grouping.mode", "per_alert"),
					resource.TestCheckNoResourceAttr(resourceAddr, "grouping.fields"),
					resource.TestCheckResourceAttr(resourceAddr, "throttle.strategy", "per_status_interval"),
					resource.TestCheckResourceAttr(resourceAddr, "throttle.interval", "5m"),
				),
			},
			{
				// Tags-only matcher, all grouping, and a strategy without an interval.
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("all"),
				ConfigVariables:          updated,
				ConfigPlanChecks:         expectActionThenEmptyPlan(plancheck.ResourceActionUpdate),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceAddr, "matcher.tags.#", "1"),
					resource.TestCheckNoResourceAttr(resourceAddr, "matcher.expression"),
					resource.TestCheckResourceAttr(resourceAddr, "grouping.mode", "all"),
					resource.TestCheckResourceAttr(resourceAddr, "throttle.strategy", "every_time"),
					resource.TestCheckNoResourceAttr(resourceAddr, "throttle.interval"),
				),
			},
			{
				// Removing every optional object and the description clears them server-side.
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("cleared"),
				ConfigVariables:          updated,
				ConfigPlanChecks:         expectActionThenEmptyPlan(plancheck.ResourceActionUpdate),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckNoResourceAttr(resourceAddr, "description"),
					resource.TestCheckNoResourceAttr(resourceAddr, "matcher"),
					resource.TestCheckNoResourceAttr(resourceAddr, "grouping"),
					resource.TestCheckNoResourceAttr(resourceAddr, "throttle"),
					resource.TestCheckResourceAttr(resourceAddr, "destinations.#", "2"),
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
		if policy.Description != nil || policy.Matcher != nil || policy.Grouping != nil || policy.Throttle != nil {
			return fmt.Errorf("action policy %s/%s still has description, matcher, grouping, or throttle after they were removed", spaceID, policyID)
		}
		return nil
	}
}

func TestAccResourceAlertingV2ActionPolicy_space(t *testing.T) {
	policyID := uuid.NewString()
	name := "tf-acc-" + uuid.NewString()[:8]
	spaceID := "tf-acc-" + uuid.NewString()[:8]
	newSpaceID := "tf-acc-" + uuid.NewString()[:8]
	variables := config.Variables{
		"action_policy_id": config.StringVariable(policyID),
		"name":             config.StringVariable(name),
		"space_id":         config.StringVariable(spaceID),
	}
	moved := config.Variables{
		"action_policy_id": config.StringVariable(policyID),
		"name":             config.StringVariable(name),
		"space_id":         config.StringVariable(spaceID),
		"new_space_id":     config.StringVariable(newSpaceID),
	}

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheckWithWorkflowsEnabled(t, minAlertingV2ActionPolicySupport) },
		CheckDestroy: checkActionPolicyDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables:          variables,
				ConfigPlanChecks:         emptyPlanAfterApply(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceAddr, "id", spaceID+"/"+policyID),
					resource.TestCheckResourceAttr(resourceAddr, "space_id", spaceID),
					checkServerPresent(spaceID, policyID),
					checkServerAbsent("default", policyID),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables:          variables,
				ResourceName:             resourceAddr,
				ImportState:              true,
				ImportStateId:            spaceID + "/" + policyID,
				ImportStateVerify:        true,
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("change_space"),
				ConfigVariables:          moved,
				ConfigPlanChecks:         expectActionThenEmptyPlan(plancheck.ResourceActionDestroyBeforeCreate),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceAddr, "id", newSpaceID+"/"+policyID),
					resource.TestCheckResourceAttr(resourceAddr, "space_id", newSpaceID),
					checkServerPresent(newSpaceID, policyID),
					checkServerAbsent(spaceID, policyID),
				),
			},
		},
	})
}

func TestAccResourceAlertingV2ActionPolicy_actionPolicyID(t *testing.T) {
	name := "tf-acc-" + uuid.NewString()[:8]
	suppliedID := "oncall_" + uuid.NewString()[:8]
	nameOnly := config.Variables{"name": config.StringVariable(name)}
	supplied := config.Variables{"name": config.StringVariable(name), "action_policy_id": config.StringVariable(suppliedID)}
	var generatedID string

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheckWithWorkflowsEnabled(t, minAlertingV2ActionPolicySupport) },
		CheckDestroy: checkActionPolicyDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("generated"),
				ConfigVariables:          nameOnly,
				ConfigPlanChecks:         emptyPlanAfterApply(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestMatchResourceAttr(resourceAddr, "action_policy_id", regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)),
					rememberAttr(resourceAddr, "action_policy_id", &generatedID),
				),
			},
			{
				// Re-applying the same configuration keeps the generated id.
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("generated"),
				ConfigVariables:          nameOnly,
				ConfigPlanChecks:         expectNoOpApply(),
				Check:                    resource.TestCheckResourceAttrPtr(resourceAddr, "action_policy_id", &generatedID),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("supplied"),
				ConfigVariables:          supplied,
				ConfigPlanChecks:         expectActionThenEmptyPlan(plancheck.ResourceActionDestroyBeforeCreate),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceAddr, "action_policy_id", suppliedID),
					resource.TestCheckResourceAttr(resourceAddr, "id", "default/"+suppliedID),
					checkServerPresent("default", suppliedID),
					func(s *terraform.State) error { return checkServerAbsent("default", generatedID)(s) },
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("supplied"),
				ConfigVariables:          supplied,
				ResourceName:             resourceAddr,
				ImportState:              true,
				ImportStateId:            "default/" + suppliedID,
				ImportStateVerify:        true,
			},
		},
	})
}

func TestAccResourceAlertingV2ActionPolicy_externalDelete(t *testing.T) {
	policyID := uuid.NewString()
	variables := config.Variables{
		"action_policy_id": config.StringVariable(policyID),
		"name":             config.StringVariable("tf-acc-" + uuid.NewString()[:8]),
	}
	var createdAt string

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheckWithWorkflowsEnabled(t, minAlertingV2ActionPolicySupport) },
		CheckDestroy: checkActionPolicyDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables:          variables,
				ConfigPlanChecks:         emptyPlanAfterApply(),
				Check:                    rememberAttr(resourceAddr, "created_at", &createdAt),
			},
			{
				// A policy deleted outside Terraform is dropped from state on refresh.
				PreConfig:                func() { deletePolicy(t, policyID) },
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigVariables:          variables,
				RefreshState:             true,
				ExpectNonEmptyPlan:       true,
				Check:                    checkResourceAbsent(resourceAddr),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables:          variables,
				ConfigPlanChecks:         expectActionThenEmptyPlan(plancheck.ResourceActionCreate),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceAddr, "id", "default/"+policyID),
					checkAttrDiffers(resourceAddr, "created_at", &createdAt),
				),
			},
			{
				// Destroy tolerates a policy that is already gone.
				PreConfig:                func() { deletePolicy(t, policyID) },
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables:          variables,
				Destroy:                  true,
			},
		},
	})
}

func TestAccResourceAlertingV2ActionPolicy_existingID(t *testing.T) {
	policyID := uuid.NewString()
	name := "tf-acc-" + uuid.NewString()[:8]
	variables := config.Variables{
		"action_policy_id": config.StringVariable(policyID),
		"name":             config.StringVariable(name),
	}
	unmanagedName := name + "-unmanaged"

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			acctest.PreCheckWithWorkflowsEnabled(t, minAlertingV2ActionPolicySupport)
			t.Cleanup(func() { deletePolicy(t, policyID) })
		},
		CheckDestroy: checkActionPolicyDestroy,
		Steps: []resource.TestStep{
			{
				PreConfig: func() {
					putPolicyJSON(t, "default", policyID, `{"name": "`+unmanagedName+`", "destinations": [{"type": "workflow", "id": "wf-unmanaged"}]}`)
				},
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables:          variables,
				ExpectError:              regexp.MustCompile(`(?s)action\s+policy\s+already\s+exists.*"default/` + policyID + `".*terraform\s+import`),
			},
			{
				PreConfig: func() {
					policy := getPolicy(t, "default", policyID)
					if policy == nil || policy.Name != unmanagedName {
						t.Fatalf("unmanaged policy %s was changed by the failed create: %+v", policyID, policy)
					}
					deletePolicy(t, policyID)
				},
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables:          variables,
				ConfigPlanChecks:         expectActionThenEmptyPlan(plancheck.ResourceActionCreate),
				Check:                    resource.TestCheckResourceAttr(resourceAddr, "name", name),
			},
		},
	})
}

// A resource-level kibana_connection must be the client every lifecycle
// operation goes through: the policy is created through the real endpoint and
// an unreachable endpoint in the block fails the apply.
func TestAccResourceAlertingV2ActionPolicy_kibanaConnection(t *testing.T) {
	policyID := uuid.NewString()
	variables := config.Variables{
		"action_policy_id": config.StringVariable(policyID),
		"name":             config.StringVariable("tf-acc-" + uuid.NewString()[:8]),
	}

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			acctest.PreCheckWithExplicitKibanaEndpoint(t)
			acctest.PreCheckWithWorkflowsEnabled(t, minAlertingV2ActionPolicySupport)
		},
		CheckDestroy: checkActionPolicyDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables:          acctest.KibanaConnectionVariables(variables),
				ConfigPlanChecks:         emptyPlanAfterApply(),
				Check: resource.ComposeTestCheckFunc(
					append(
						acctest.KibanaConnectionAuthChecks(resourceAddr),
						resource.TestCheckResourceAttr(resourceAddr, "kibana_connection.#", "1"),
						resource.TestCheckResourceAttr(resourceAddr, "kibana_connection.0.endpoints.0", acctest.KibanaConnectionEndpoint()),
						resource.TestCheckResourceAttr(resourceAddr, "id", "default/"+policyID),
						checkServerPresent("default", policyID),
					)...,
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: acctest.KibanaConnectionVariables(variables, config.Variables{
					"kibana_endpoints": config.ListVariable(config.StringVariable("http://127.0.0.1:1")),
				}),
				ExpectError: regexp.MustCompile(`(?is)connection refused|dial|unable|failed`),
			},
		},
	})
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

func expectNoOpApply() resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{
		PreApply:             []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
		PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
	}
}

func checkServerPresent(spaceID, policyID string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		found, _, err := lookupPolicy(spaceID, policyID)
		if err != nil {
			return err
		}
		if !found {
			return fmt.Errorf("action policy %s/%s not found", spaceID, policyID)
		}
		return nil
	}
}

func checkResourceAbsent(addr string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if _, ok := s.RootModule().Resources[addr]; ok {
			return fmt.Errorf("expected %s to be removed from state", addr)
		}
		return nil
	}
}

func checkAttrDiffers(addr, key string, previous *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		var current string
		if err := rememberAttr(addr, key, &current)(s); err != nil {
			return err
		}
		if current == *previous {
			return fmt.Errorf("expected %s on %s to change from %q", key, addr, *previous)
		}
		return nil
	}
}

func acceptanceClient(t *testing.T) *kibanaoapi.Client {
	t.Helper()
	client, err := clients.NewAcceptanceTestingKibanaScopedClient()
	if err != nil {
		t.Fatalf("create Kibana client: %v", err)
	}
	return client.GetKibanaOapiClient()
}

func getPolicy(t *testing.T, spaceID, policyID string) *kbapi.KibanaHTTPAPIsAlertingActionPolicyResponse {
	t.Helper()
	policy, diags := kibanaoapi.GetAlertingV2ActionPolicy(context.Background(), acceptanceClient(t), spaceID, policyID)
	if diags.HasError() {
		t.Fatalf("get action policy: %v", diags)
	}
	return policy
}

// deletePolicy deletes a policy in the default space outside Terraform.
func deletePolicy(t *testing.T, policyID string) {
	t.Helper()
	if diags := kibanaoapi.DeleteAlertingV2ActionPolicy(context.Background(), acceptanceClient(t), "default", policyID); diags.HasError() {
		t.Fatalf("delete action policy: %v", diags)
	}
}

// putPolicyJSON creates or replaces a policy outside Terraform.
func putPolicyJSON(t *testing.T, spaceID, policyID, bodyJSON string) {
	t.Helper()
	resp, err := acceptanceClient(t).API.PutAlertingV2ActionPoliciesIdWithBodyWithResponse(
		context.Background(), policyID, "application/json", strings.NewReader(bodyJSON),
		kibanautil.SpaceAwarePathRequestEditor(spaceID),
	)
	if err != nil {
		t.Fatalf("put action policy: %v", err)
	}
	if resp.StatusCode() != http.StatusCreated && resp.StatusCode() != http.StatusOK {
		t.Fatalf("put action policy: HTTP %d: %s", resp.StatusCode(), resp.Body)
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
