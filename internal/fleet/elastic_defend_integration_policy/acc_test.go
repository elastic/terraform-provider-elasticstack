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

package elasticdefendintegrationpolicy_test

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"testing"

	"github.com/elastic/terraform-provider-elasticstack/generated/kbapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/acctest"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients"
	fleetclient "github.com/elastic/terraform-provider-elasticstack/internal/clients/fleet"
	"github.com/elastic/terraform-provider-elasticstack/internal/versionutils"
	"github.com/hashicorp/go-version"
	"github.com/hashicorp/terraform-plugin-testing/config"
	sdkacctest "github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

var minVersionElasticDefend = version.Must(version.NewVersion("8.14.0"))
var minVersionElasticDefendPolicyIDs = version.Must(version.NewVersion("8.15.0"))
var minVersionElasticDefendAdditionalDatastreamsPermissions = version.Must(version.NewVersion("9.1.0"))
var minVersionElasticDefendSpaceIDs = version.Must(version.NewVersion("9.1.0"))

const (
	resourceName            = "elasticstack_fleet_elastic_defend_integration_policy.test"
	agentPolicyResourceName = "elasticstack_fleet_agent_policy.test"
)

// TestAccResourceElasticDefendIntegrationPolicy covers create, update, import,
// and description round-trip behavior for the Elastic Defend resource.
func TestAccResourceElasticDefendIntegrationPolicy(t *testing.T) {
	versionutils.SkipIfUnsupported(t, minVersionElasticDefend, versionutils.FlavorAny)

	policyName := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceElasticDefendPolicyDestroy,
		Steps: []resource.TestStep{
			// Step 1: Create with full policy settings including events, popups,
			// antivirus_registration, and attack_surface_reduction.
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"policy_name": config.StringVariable(policyName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", policyName),
					resource.TestCheckResourceAttr(resourceName, "namespace", "default"),
					resource.TestCheckResourceAttrPair(resourceName, "agent_policy_id", agentPolicyResourceName, "policy_id"),
					resource.TestCheckNoResourceAttr(resourceName, "agent_policy_ids"),
					resource.TestCheckResourceAttr(resourceName, "enabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "integration_version", "8.14.0"),
					resource.TestCheckResourceAttr(resourceName, "preset", "EDRComplete"),
					resource.TestCheckNoResourceAttr(resourceName, "description"),
					resource.TestCheckResourceAttrSet(resourceName, "policy_id"),
					resource.TestCheckResourceAttrSet(resourceName, "id"),
					testCheckSpaceIDsIfSupported(resourceName),
					// Windows events
					resource.TestCheckResourceAttr(resourceName, "policy.windows.events.process", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.events.network", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.events.file", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.events.dns", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.events.dll_and_driver_load", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.events.registry", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.events.security", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.events.authentication", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.events.credential_access", "true"),
					// Windows malware
					resource.TestCheckResourceAttr(resourceName, "policy.windows.malware.mode", "prevent"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.malware.blocklist", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.malware.notify_user", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.malware.on_write_scan", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.ransomware.mode", "prevent"),
					resource.TestCheckResourceAttrSet(resourceName, "policy.windows.ransomware.supported"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.memory_protection.mode", "detect"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.memory_protection.custom_yara_signatures", "true"),
					resource.TestCheckResourceAttrSet(resourceName, "policy.windows.memory_protection.supported"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.behavior_protection.mode", "prevent"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.behavior_protection.reputation_service", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.device_control.enabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.device_control.usb_storage", "deny_all"),
					resource.TestCheckResourceAttrSet(resourceName, "policy.windows.behavior_protection.supported"),
					// Windows popup
					resource.TestCheckResourceAttr(resourceName, "policy.windows.popup.malware.message", "Malware detected"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.popup.malware.enabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.popup.ransomware.message", ""),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.popup.ransomware.enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.popup.memory_protection.message", ""),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.popup.memory_protection.enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.popup.behavior_protection.message", ""),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.popup.behavior_protection.enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.popup.device_control.message", "Windows device blocked"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.popup.device_control.enabled", "true"),
					// Windows antivirus_registration
					resource.TestCheckResourceAttr(resourceName, "policy.windows.antivirus_registration.mode", "enabled"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.antivirus_registration.enabled", "true"),
					// Windows attack_surface_reduction
					resource.TestCheckResourceAttr(resourceName, "policy.windows.attack_surface_reduction.credential_hardening.enabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.logging.file", "info"),
					// Mac events
					resource.TestCheckResourceAttr(resourceName, "policy.mac.events.process", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.events.file", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.events.dns", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.events.security", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.malware.mode", "prevent"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.ransomware.mode", "prevent"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.ransomware.supported", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.malware.blocklist", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.malware.on_write_scan", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.malware.notify_user", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.memory_protection.mode", "prevent"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.memory_protection.custom_yara_signatures", "false"),
					resource.TestCheckResourceAttrSet(resourceName, "policy.mac.memory_protection.supported"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.behavior_protection.mode", "detect"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.behavior_protection.reputation_service", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.device_control.enabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.device_control.usb_storage", "read_only"),
					resource.TestCheckResourceAttrSet(resourceName, "policy.mac.behavior_protection.supported"),
					// Mac popup
					resource.TestCheckResourceAttr(resourceName, "policy.mac.popup.malware.message", "Mac malware alert"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.popup.malware.enabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.popup.memory_protection.message", ""),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.popup.memory_protection.enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.popup.behavior_protection.message", ""),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.popup.behavior_protection.enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.popup.ransomware.message", "Mac ransomware blocked"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.popup.ransomware.enabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.popup.device_control.message", ""),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.popup.device_control.enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.logging.file", "warning"),
					// Linux events
					resource.TestCheckResourceAttr(resourceName, "policy.linux.events.process", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.events.network", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.events.file", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.events.session_data", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.events.tty_io", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.events.dns", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.malware.mode", "detect"),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.malware.blocklist", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.malware.on_write_scan", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.memory_protection.mode", "prevent"),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.memory_protection.custom_yara_signatures", "true"),
					resource.TestCheckResourceAttrSet(resourceName, "policy.linux.memory_protection.supported"),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.behavior_protection.mode", "detect"),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.behavior_protection.reputation_service", "true"),
					resource.TestCheckResourceAttrSet(resourceName, "policy.linux.behavior_protection.supported"),
					// Linux popup
					resource.TestCheckResourceAttr(resourceName, "policy.linux.popup.malware.message", "Linux malware alert"),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.popup.malware.enabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.popup.memory_protection.message", ""),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.popup.memory_protection.enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.popup.behavior_protection.message", ""),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.popup.behavior_protection.enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.logging.file", "warning"),
				),
			},
			// Step 2: Update description and nested policy settings
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables: config.Variables{
					"policy_name": config.StringVariable(policyName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", policyName),
					resource.TestCheckResourceAttrPair(resourceName, "agent_policy_id", agentPolicyResourceName, "policy_id"),
					resource.TestCheckNoResourceAttr(resourceName, "agent_policy_ids"),
					resource.TestCheckResourceAttr(resourceName, "description", "Updated description"),
					resource.TestCheckResourceAttr(resourceName, "enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "integration_version", "8.14.0"),
					resource.TestCheckResourceAttr(resourceName, "preset", "EDRComplete"),
					testCheckSpaceIDsIfSupported(resourceName),
					// Windows events
					resource.TestCheckResourceAttr(resourceName, "policy.windows.events.process", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.events.network", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.events.file", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.events.dns", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.events.dll_and_driver_load", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.events.registry", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.events.security", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.events.authentication", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.events.credential_access", "false"),
					// Windows malware
					resource.TestCheckResourceAttr(resourceName, "policy.windows.malware.mode", "detect"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.malware.blocklist", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.malware.notify_user", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.malware.on_write_scan", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.ransomware.mode", "detect"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.memory_protection.mode", "prevent"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.memory_protection.custom_yara_signatures", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.behavior_protection.mode", "detect"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.behavior_protection.reputation_service", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.device_control.enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.device_control.usb_storage", "audit"),
					// Windows popup
					resource.TestCheckResourceAttr(resourceName, "policy.windows.popup.malware.message", ""),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.popup.malware.enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.popup.ransomware.message", "Ransomware blocked"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.popup.ransomware.enabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.popup.memory_protection.message", "Memory alert"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.popup.memory_protection.enabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.popup.behavior_protection.message", ""),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.popup.behavior_protection.enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.popup.device_control.message", ""),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.popup.device_control.enabled", "false"),
					// Windows antivirus_registration
					resource.TestCheckResourceAttr(resourceName, "policy.windows.antivirus_registration.mode", "sync_with_malware_prevent"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.antivirus_registration.enabled", "false"),
					// Windows attack_surface_reduction
					resource.TestCheckResourceAttr(resourceName, "policy.windows.attack_surface_reduction.credential_hardening.enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.logging.file", "error"),
					// Mac events
					resource.TestCheckResourceAttr(resourceName, "policy.mac.events.process", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.events.network", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.events.file", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.events.dns", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.events.security", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.malware.mode", "detect"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.ransomware.mode", "detect"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.ransomware.supported", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.memory_protection.mode", "detect"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.memory_protection.custom_yara_signatures", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.behavior_protection.mode", "prevent"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.behavior_protection.reputation_service", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.device_control.enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.device_control.usb_storage", "deny_all"),
					// Mac popup
					resource.TestCheckResourceAttr(resourceName, "policy.mac.popup.malware.message", ""),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.popup.malware.enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.popup.memory_protection.message", "Mac memory alert"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.popup.memory_protection.enabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.popup.behavior_protection.message", ""),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.popup.behavior_protection.enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.popup.ransomware.message", ""),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.popup.ransomware.enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.popup.device_control.message", "Mac device blocked"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.popup.device_control.enabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.logging.file", "error"),
					// Linux events
					resource.TestCheckResourceAttr(resourceName, "policy.linux.events.process", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.events.network", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.events.file", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.events.session_data", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.events.tty_io", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.events.dns", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.malware.mode", "prevent"),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.malware.blocklist", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.malware.on_write_scan", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.memory_protection.mode", "detect"),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.memory_protection.custom_yara_signatures", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.behavior_protection.mode", "prevent"),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.behavior_protection.reputation_service", "false"),
					// Linux popup
					resource.TestCheckResourceAttr(resourceName, "policy.linux.popup.malware.message", ""),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.popup.malware.enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.popup.memory_protection.message", "Linux memory alert"),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.popup.memory_protection.enabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.popup.behavior_protection.message", ""),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.popup.behavior_protection.enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.logging.file", "error"),
				),
			},
			// Step 3: Import
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables: config.Variables{
					"policy_name": config.StringVariable(policyName),
				},
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateIdFunc: testImportStateIDFunc(resourceName),
				ImportStateVerify: true,
				// description is Optional-only (unmanaged): import starts with a blank
				// model (all-null), so it stays null even when Kibana has a value.
				ImportStateVerifyIgnore: []string{"force", "description"},
			},
			// Step 4: Remove description and omit enabled to verify defaults are restored.
			// description is Optional-only (unmanaged): omitting it keeps null in state
			// regardless of the server value, matching the repo pattern for unmanaged fields.
			// Also exercises the force attribute.
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("description_removed"),
				ConfigVariables: config.Variables{
					"policy_name": config.StringVariable(policyName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckNoResourceAttr(resourceName, "description"),
					resource.TestCheckResourceAttr(resourceName, "enabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "force", "true"),
					testCheckSpaceIDsIfSupported(resourceName),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.popup.ransomware.message", "Ransomware blocked"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.popup.ransomware.enabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.antivirus_registration.mode", "sync_with_malware_prevent"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.attack_surface_reduction.credential_hardening.enabled", "false"),
				),
			},
		},
	})
}

func TestAccResourceElasticDefendIntegrationPolicy_multiAgentPolicy(t *testing.T) {
	versionutils.SkipIfUnsupported(t, minVersionElasticDefendPolicyIDs, versionutils.FlavorAny)

	policyName := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceElasticDefendPolicyDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"policy_name": config.StringVariable(policyName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", policyName),
					resource.TestCheckResourceAttr(resourceName, "agent_policy_ids.#", "2"),
					resource.TestCheckNoResourceAttr(resourceName, "agent_policy_id"),
					resource.TestCheckResourceAttrPair(resourceName, "agent_policy_ids.0", "elasticstack_fleet_agent_policy.one", "policy_id"),
					resource.TestCheckResourceAttrPair(resourceName, "agent_policy_ids.1", "elasticstack_fleet_agent_policy.two", "policy_id"),
					checkDefendPolicyAgentPolicyIDs(resourceName, []string{"elasticstack_fleet_agent_policy.one", "elasticstack_fleet_agent_policy.two"}),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables: config.Variables{
					"policy_name": config.StringVariable(policyName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "agent_policy_ids.#", "2"),
					resource.TestCheckNoResourceAttr(resourceName, "agent_policy_id"),
					resource.TestCheckResourceAttrPair(resourceName, "agent_policy_ids.0", "elasticstack_fleet_agent_policy.one", "policy_id"),
					resource.TestCheckResourceAttrPair(resourceName, "agent_policy_ids.1", "elasticstack_fleet_agent_policy.three", "policy_id"),
					checkDefendPolicyAgentPolicyIDs(resourceName, []string{"elasticstack_fleet_agent_policy.one", "elasticstack_fleet_agent_policy.three"}),
				),
			},
			// Import step to verify round-trip of agent_policy_ids
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables: config.Variables{
					"policy_name": config.StringVariable(policyName),
				},
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateIdFunc:       testImportStateIDFunc(resourceName),
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"force", "description"},
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables: config.Variables{
					"policy_name": config.StringVariable(policyName),
				},
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
		},
	})
}

func TestAccResourceElasticDefendIntegrationPolicy_agentPolicyIDsVersionGate(t *testing.T) {
	versionutils.SkipIfUnsupported(t, minVersionElasticDefend, versionutils.FlavorAny)

	unsupported, err := versionutils.CheckIfVersionIsUnsupported(minVersionElasticDefendPolicyIDs)()
	if err != nil {
		t.Fatalf("failed to check stack version: %v", err)
	}
	if !unsupported {
		t.Skip("stack supports agent_policy_ids; skipping version gate test")
	}

	policyName := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceElasticDefendPolicyDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"policy_name": config.StringVariable(policyName),
				},
				ExpectError: regexp.MustCompile(`(?s)(Unsupported server version|8\.15\.0)`),
			},
		},
	})
}

// TestAccResourceElasticDefendIntegrationPolicyDisappears covers the
// refresh-after-out-of-band-delete scenario.
func TestAccResourceElasticDefendIntegrationPolicyDisappears(t *testing.T) {
	versionutils.SkipIfUnsupported(t, minVersionElasticDefend, versionutils.FlavorAny)

	policyName := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceElasticDefendPolicyDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"policy_name": config.StringVariable(policyName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", policyName),
					// Delete out of band to trigger refresh behavior
					deleteDefendPolicyOutOfBand(resourceName),
				),
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

// TestAccResourceElasticDefendIntegrationPolicyPopupDefaults verifies that the
// Windows popup block is populated with computed default values (message="",
// enabled=false) when not explicitly configured in the Terraform config, and
// that antivirus_registration and attack_surface_reduction also apply their
// schema defaults.
func TestAccResourceElasticDefendIntegrationPolicyPopupDefaults(t *testing.T) {
	versionutils.SkipIfUnsupported(t, minVersionElasticDefend, versionutils.FlavorAny)

	policyName := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceElasticDefendPolicyDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"policy_name": config.StringVariable(policyName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", policyName),
					// Windows popup is Computed+Default at the parent level; all sub-block
					// values default to message="" and enabled=false when not overridden.
					resource.TestCheckResourceAttr(resourceName, "policy.windows.popup.malware.message", ""),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.popup.malware.enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.popup.ransomware.message", ""),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.popup.ransomware.enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.popup.memory_protection.message", ""),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.popup.memory_protection.enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.popup.behavior_protection.message", ""),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.popup.behavior_protection.enabled", "false"),
					// Windows antivirus_registration defaults
					resource.TestCheckResourceAttr(resourceName, "policy.windows.antivirus_registration.mode", "disabled"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.antivirus_registration.enabled", "false"),
					// Windows attack_surface_reduction defaults
					resource.TestCheckResourceAttr(resourceName, "policy.windows.attack_surface_reduction.credential_hardening.enabled", "false"),
					// Mac popup defaults
					resource.TestCheckResourceAttr(resourceName, "policy.mac.popup.malware.message", ""),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.popup.malware.enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.popup.memory_protection.message", ""),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.popup.memory_protection.enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.popup.behavior_protection.message", ""),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.popup.behavior_protection.enabled", "false"),
					// Linux popup defaults
					resource.TestCheckResourceAttr(resourceName, "policy.linux.popup.malware.message", ""),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.popup.malware.enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.popup.memory_protection.message", ""),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.popup.memory_protection.enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.popup.behavior_protection.message", ""),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.popup.behavior_protection.enabled", "false"),
				),
			},
		},
	})
}

// TestAccResourceElasticDefendIntegrationPolicyKibanaConnection verifies that
// the resource can be created when an entity-local kibana_connection block is
// supplied instead of relying on the provider-level Kibana configuration.
func TestAccResourceElasticDefendIntegrationPolicyKibanaConnection(t *testing.T) {
	versionutils.SkipIfUnsupported(t, minVersionElasticDefend, versionutils.FlavorAny)

	policyName := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			acctest.PreCheck(t)
			acctest.PreCheckWithExplicitKibanaEndpoint(t)
		},
		CheckDestroy: checkResourceElasticDefendPolicyDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: acctest.KibanaConnectionVariables(config.Variables{
					"policy_name": config.StringVariable(policyName),
				}),
				Check: resource.ComposeTestCheckFunc(
					append([]resource.TestCheckFunc{
						resource.TestCheckResourceAttr(resourceName, "name", policyName),
						resource.TestCheckResourceAttrSet(resourceName, "policy_id"),
						resource.TestCheckResourceAttr(resourceName, "kibana_connection.#", "1"),
						resource.TestCheckResourceAttr(resourceName, "kibana_connection.0.endpoints.#", "1"),
						resource.TestCheckResourceAttrSet(resourceName, "kibana_connection.0.endpoints.0"),
					}, acctest.KibanaConnectionAuthChecks(resourceName)...)...,
				),
			},
		},
	})
}

// TestAccResourceElasticDefendIntegrationPolicy_advancedSettings verifies that
// Elastic Defend advanced settings round-trip through create and update.
func TestAccResourceElasticDefendIntegrationPolicy_advancedSettings(t *testing.T) {
	versionutils.SkipIfUnsupported(t, minVersionElasticDefend, versionutils.FlavorAny)

	policyName := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceElasticDefendPolicyDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"policy_name": config.StringVariable(policyName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "advanced_settings.linux.advanced.artifacts.global.base_url", "http://10.0.0.33"),
					resource.TestCheckResourceAttr(resourceName, "advanced_settings.windows.advanced.artifacts.global.base_url", "http://10.0.0.33"),
					resource.TestCheckResourceAttr(resourceName, "advanced_settings.mac.advanced.artifacts.global.base_url", "http://10.0.0.33"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables: config.Variables{
					"policy_name": config.StringVariable(policyName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "advanced_settings.linux.advanced.artifacts.global.base_url", "http://10.0.0.44"),
					resource.TestCheckResourceAttr(resourceName, "advanced_settings.windows.advanced.artifacts.global.base_url", "http://10.0.0.44"),
					resource.TestCheckResourceAttr(resourceName, "advanced_settings.mac.advanced.artifacts.global.base_url", "http://10.0.0.44"),
				),
			},
		},
	})
}

// TestAccResourceElasticDefendIntegrationPolicy_versionUpgrade verifies that
// integration_version can be bumped in-place on an existing policy and that
// previously configured policy.* settings are preserved across the update.
func TestAccResourceElasticDefendIntegrationPolicy_versionUpgrade(t *testing.T) {
	versionutils.SkipIfUnsupported(t, minVersionElasticDefendPolicyIDs, versionutils.FlavorAny)

	policyName := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceElasticDefendPolicyDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"policy_name":         config.StringVariable(policyName),
					"integration_version": config.StringVariable("8.14.0"),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "integration_version", "8.14.0"),
					resource.TestCheckResourceAttr(resourceName, "policy.windows.malware.mode", "prevent"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.malware.mode", "prevent"),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.malware.mode", "detect"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"policy_name":         config.StringVariable(policyName),
					"integration_version": config.StringVariable("8.15.0"),
				},
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "integration_version", "8.15.0"),
					// Prior policy settings must survive the version bump.
					resource.TestCheckResourceAttr(resourceName, "policy.windows.malware.mode", "prevent"),
					resource.TestCheckResourceAttr(resourceName, "policy.mac.malware.mode", "prevent"),
					resource.TestCheckResourceAttr(resourceName, "policy.linux.malware.mode", "detect"),
				),
			},
		},
	})
}

// TestAccResourceElasticDefendIntegrationPolicy_spaceIDs verifies that
// space_ids can be explicitly configured on create and updated in-place to
// add an additional Kibana space, matching the agent policy's space_ids.
func TestAccResourceElasticDefendIntegrationPolicy_spaceIDs(t *testing.T) {
	versionutils.SkipIfUnsupported(t, minVersionElasticDefendSpaceIDs, versionutils.FlavorAny)

	policyName := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)
	// space_id must match elasticstack_kibana_space validation: ^[a-z0-9_-]+$
	spaceID := "space-test-" + sdkacctest.RandStringFromCharSet(8, "abcdefghijklmnopqrstuvwxyz0123456789")

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceElasticDefendPolicyDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"policy_name": config.StringVariable(policyName),
					"space_id":    config.StringVariable(spaceID),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "space_ids.#", "1"),
					resource.TestCheckTypeSetElemAttr(resourceName, "space_ids.*", "default"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables: config.Variables{
					"policy_name": config.StringVariable(policyName),
					"space_id":    config.StringVariable(spaceID),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "space_ids.#", "2"),
					resource.TestCheckTypeSetElemAttr(resourceName, "space_ids.*", "default"),
					resource.TestCheckTypeSetElemAttr(resourceName, "space_ids.*", spaceID),
				),
			},
		},
	})
}

// TestAccResourceElasticDefendIntegrationPolicy_agentPolicyValidators
// exercises the agent_policy_id/agent_policy_ids ConflictsWith validator and
// the agent_policy_ids SizeAtLeast(1) validator. Both fail at plan time.
func TestAccResourceElasticDefendIntegrationPolicy_agentPolicyValidators(t *testing.T) {
	versionutils.SkipIfUnsupported(t, minVersionElasticDefend, versionutils.FlavorAny)

	policyName := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)

	resource.Test(t, resource.TestCase{
		PreCheck: func() { acctest.PreCheck(t) },
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("conflict"),
				ConfigVariables: config.Variables{
					"policy_name": config.StringVariable(policyName),
				},
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`(?i)cannot be specified when`),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("empty_list"),
				ConfigVariables: config.Variables{
					"policy_name": config.StringVariable(policyName),
				},
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`(?i)at least 1`),
			},
		},
	})
}

// TestAccResourceElasticDefendIntegrationPolicy_preset verifies that preset
// accepts a documented value other than the EDRComplete used by the other tests.
func TestAccResourceElasticDefendIntegrationPolicy_preset(t *testing.T) {
	versionutils.SkipIfUnsupported(t, minVersionElasticDefend, versionutils.FlavorAny)

	policyName := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceElasticDefendPolicyDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"policy_name": config.StringVariable(policyName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "preset", "NGAV"),
				),
			},
		},
	})
}

// TestAccResourceElasticDefendIntegrationPolicy_policyIDReplace verifies that
// an empty policy_id is rejected at plan time, that an explicit policy_id is
// used as the package policy ID on create and can be imported, and that
// changing it triggers RequiresReplace (destroy-before-create) and removes the
// previous policy.
func TestAccResourceElasticDefendIntegrationPolicy_policyIDReplace(t *testing.T) {
	versionutils.SkipIfUnsupported(t, minVersionElasticDefend, versionutils.FlavorAny)

	policyName := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)
	explicitPolicyID := fmt.Sprintf("%s-policy-id", policyName)
	changedPolicyID := fmt.Sprintf("%s-policy-id-changed", policyName)
	var generatedPolicyID string

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceElasticDefendPolicyDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("explicit_policy_id"),
				ConfigVariables: config.Variables{
					"policy_name": config.StringVariable(policyName),
					"policy_id":   config.StringVariable(""),
				},
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`(?i)string length must be at least 1`),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"policy_name": config.StringVariable(policyName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(resourceName, "policy_id"),
					captureResourceAttr(resourceName, "policy_id", &generatedPolicyID),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("explicit_policy_id"),
				ConfigVariables: config.Variables{
					"policy_name": config.StringVariable(policyName),
					"policy_id":   config.StringVariable(explicitPolicyID),
				},
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionDestroyBeforeCreate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "policy_id", explicitPolicyID),
					resource.TestMatchResourceAttr(resourceName, "id", regexp.MustCompile(`^(default/)?`+regexp.QuoteMeta(explicitPolicyID)+`$`)),
					checkDefendPolicyDeleted(&generatedPolicyID),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("explicit_policy_id"),
				ConfigVariables: config.Variables{
					"policy_name": config.StringVariable(policyName),
					"policy_id":   config.StringVariable(explicitPolicyID),
				},
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateId:     explicitPolicyID,
				ImportStateVerify: true,
				// description is Optional-only (unmanaged): import starts with a blank
				// model (all-null), so it stays null even when Kibana has a value.
				//
				// The fixture only configures policy.windows. Kibana stores mac and
				// linux too, and import has no prior state to keep them null, so it
				// populates them (REQ-020); ImportStateCheck asserts that.
				ImportStateVerifyIgnore: []string{"force", "description", "policy.mac", "policy.linux"},
				ImportStateCheck: func(states []*terraform.InstanceState) error {
					if len(states) != 1 {
						return fmt.Errorf("expected 1 imported state, got %d", len(states))
					}
					for _, os := range []string{"mac", "linux"} {
						if states[0].Attributes["policy."+os+".malware.mode"] == "" {
							return fmt.Errorf("expected policy.%s to be populated after import", os)
						}
					}
					return nil
				},
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("explicit_policy_id"),
				ConfigVariables: config.Variables{
					"policy_name": config.StringVariable(policyName),
					"policy_id":   config.StringVariable(changedPolicyID),
				},
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionDestroyBeforeCreate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "policy_id", changedPolicyID),
					resource.TestMatchResourceAttr(resourceName, "id", regexp.MustCompile(`^(default/)?`+regexp.QuoteMeta(changedPolicyID)+`$`)),
					checkDefendPolicyDeleted(&explicitPolicyID),
				),
			},
		},
	})
}

// captureResourceAttr stores the named attribute's value in dst so a later
// step can refer to it.
func captureResourceAttr(resourceName, attr string, dst *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("resource %q not found", resourceName)
		}
		*dst = rs.Primary.Attributes[attr]
		return nil
	}
}

// checkDefendPolicyDeleted verifies that the Elastic Defend policy with the
// given ID no longer exists, e.g. after a replacement.
func checkDefendPolicyDeleted(policyID *string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		if *policyID == "" {
			return fmt.Errorf("no policy ID to check")
		}

		apiClient, err := clients.NewAcceptanceTestingKibanaScopedClient()
		if err != nil {
			return err
		}

		policy, diags := fleetclient.GetDefendPackagePolicy(context.Background(), apiClient.GetFleetClient(), *policyID, "")
		if diags.HasError() {
			return fmt.Errorf("error checking policy %q: %v", *policyID, diags)
		}
		if policy != nil {
			return fmt.Errorf("Elastic Defend policy %q still exists after replacement", *policyID)
		}
		return nil
	}
}

func testImportStateIDFunc(resourceName string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return "", fmt.Errorf("resource %q not found", resourceName)
		}
		return rs.Primary.Attributes["policy_id"], nil
	}
}

func deleteDefendPolicyOutOfBand(resourceName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("resource %q not found", resourceName)
		}
		policyID := rs.Primary.Attributes["policy_id"]

		apiClient, err := clients.NewAcceptanceTestingKibanaScopedClient()
		if err != nil {
			return err
		}

		fleetClient := apiClient.GetFleetClient()

		spaceID := rs.Primary.Attributes["space_ids.0"]
		diags := fleetclient.DeletePackagePolicy(context.Background(), fleetClient, policyID, spaceID, false)
		if diags.HasError() {
			return fmt.Errorf("error deleting Defend policy %q: %v", policyID, diags)
		}
		return nil
	}
}

func checkDefendPolicyAgentPolicyIDs(resourceAddress string, agentPolicyResourceNames []string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceAddress]
		if !ok {
			return fmt.Errorf("resource %q not found", resourceAddress)
		}
		policyID := rs.Primary.Attributes["policy_id"]

		apiClient, err := clients.NewAcceptanceTestingKibanaScopedClient()
		if err != nil {
			return err
		}
		fleetClient := apiClient.GetFleetClient()

		policy, diags := fleetclient.GetDefendPackagePolicy(context.Background(), fleetClient, policyID, "")
		if diags.HasError() {
			return fmt.Errorf("error getting Defend policy %q: %v", policyID, diags)
		}
		if policy == nil {
			return fmt.Errorf("Elastic Defend policy %q not found", policyID)
		}
		if policy.PolicyIds == nil {
			return fmt.Errorf("policy %q did not return policy_ids", policyID)
		}

		expected := make([]string, 0, len(agentPolicyResourceNames))
		for _, name := range agentPolicyResourceNames {
			ap, ok := s.RootModule().Resources[name]
			if !ok {
				return fmt.Errorf("agent policy resource %q not found", name)
			}
			expected = append(expected, ap.Primary.Attributes["policy_id"])
		}

		actual := append([]string(nil), (*policy.PolicyIds)...)
		sort.Strings(expected)
		sort.Strings(actual)
		if len(actual) != len(expected) {
			return fmt.Errorf("expected %d policy_ids, got %d (%v)", len(expected), len(actual), actual)
		}
		for i := range expected {
			if expected[i] != actual[i] {
				return fmt.Errorf("expected policy_ids %v, got %v", expected, actual)
			}
		}
		return nil
	}
}

func testCheckSpaceIDsIfSupported(resourceAddress string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		unsupported, err := versionutils.CheckIfVersionIsUnsupported(minVersionElasticDefendSpaceIDs)()
		if err != nil {
			return err
		}
		if unsupported {
			return nil
		}

		return resource.ComposeTestCheckFunc(
			resource.TestCheckResourceAttr(resourceAddress, "space_ids.#", "1"),
			resource.TestCheckTypeSetElemAttr(resourceAddress, "space_ids.*", "default"),
		)(state)
	}
}

func checkResourceElasticDefendPolicyDestroy(s *terraform.State) error {
	apiClient, err := clients.NewAcceptanceTestingKibanaScopedClient()
	if err != nil {
		return err
	}

	fleetClient := apiClient.GetFleetClient()

	for _, rs := range s.RootModule().Resources {
		if rs.Type != "elasticstack_fleet_elastic_defend_integration_policy" {
			continue
		}

		policyID := rs.Primary.Attributes["policy_id"]
		policy, diags := fleetclient.GetDefendPackagePolicy(context.Background(), fleetClient, policyID, "")
		if diags.HasError() {
			return fmt.Errorf("error checking policy %q: %v", policyID, diags)
		}
		if policy != nil {
			return fmt.Errorf("Elastic Defend policy %q still exists", policyID)
		}
	}
	return nil
}

// checkDefendAdditionalDatastreamsPermissions asserts what Fleet actually
// stored for the Defend policy rather than relying on Terraform state alone.
func checkDefendAdditionalDatastreamsPermissions(want ...string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("resource %q not found in state", resourceName)
		}

		apiClient, err := clients.NewAcceptanceTestingKibanaScopedClient()
		if err != nil {
			return err
		}

		policy, diags := fleetclient.GetDefendPackagePolicy(context.Background(), apiClient.GetFleetClient(), rs.Primary.Attributes["policy_id"], "")
		if diags.HasError() {
			return fmt.Errorf("error reading policy: %v", diags)
		}
		if policy == nil {
			return fmt.Errorf("Elastic Defend policy %q not found", rs.Primary.Attributes["policy_id"])
		}

		var got []string
		if policy.AdditionalDatastreamsPermissions != nil {
			got = *policy.AdditionalDatastreamsPermissions
		}
		if !slices.Equal(got, want) {
			return fmt.Errorf("additional_datastreams_permissions on the server = %v, want %v", got, want)
		}
		return nil
	}
}

// setDefendAdditionalDatastreamsPermissionsOutOfBand grants permissions on the
// Defend policy directly through the Fleet API.
func setDefendAdditionalDatastreamsPermissionsOutOfBand(resourceAddress string, permissions ...string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceAddress]
		if !ok {
			return fmt.Errorf("resource %q not found in state", resourceAddress)
		}

		apiClient, err := clients.NewAcceptanceTestingKibanaScopedClient()
		if err != nil {
			return err
		}
		fleetClient := apiClient.GetFleetClient()
		policyID := rs.Primary.Attributes["policy_id"]

		policy, diags := fleetclient.GetDefendPackagePolicy(context.Background(), fleetClient, policyID, "")
		if diags.HasError() || policy == nil {
			return fmt.Errorf("error reading policy %q: %v", policyID, diags)
		}

		name := policy.Name
		req := kbapi.PackagePolicyUpdateRequestTypedInputs{
			Name:                             &name,
			Namespace:                        policy.Namespace,
			PolicyId:                         policy.PolicyId,
			AdditionalDatastreamsPermissions: &permissions,
		}
		if _, diags := fleetclient.UpdateDefendPackagePolicy(context.Background(), fleetClient, policyID, "", req); diags.HasError() {
			return fmt.Errorf("error updating policy %q out of band: %v", policyID, diags)
		}
		return nil
	}
}

// TestAccResourceElasticDefendIntegrationPolicyAdditionalDatastreamsPermissions
// covers setting, widening, retaining on removal from configuration, and
// clearing with an explicit empty list.
func TestAccResourceElasticDefendIntegrationPolicyAdditionalDatastreamsPermissions(t *testing.T) {
	versionutils.SkipIfUnsupported(t, minVersionElasticDefendAdditionalDatastreamsPermissions, versionutils.FlavorAny)

	policyName := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)
	varsOmitted := func() config.Variables {
		return config.Variables{"policy_name": config.StringVariable(policyName)}
	}
	varsWithPerms := func(perms ...config.Variable) config.Variables {
		v := varsOmitted()
		// ListVariable(nil...) serializes as null, so force a non-nil slice to
		// get an explicit empty list when no permissions are passed.
		if perms == nil {
			perms = []config.Variable{}
		}
		v["additional_datastreams_permissions"] = config.ListVariable(perms...)
		return v
	}

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceElasticDefendPolicyDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("permissions"),
				ConfigVariables:          varsWithPerms(config.StringVariable("logs-nginx-*")),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "additional_datastreams_permissions.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "additional_datastreams_permissions.0", "logs-nginx-*"),
					checkDefendAdditionalDatastreamsPermissions("logs-nginx-*"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("permissions"),
				ConfigVariables:          varsWithPerms(config.StringVariable("logs-nginx-*")),
				ResourceName:             resourceName,
				ImportState:              true,
				ImportStateVerify:        true,
				ImportStateIdFunc:        testImportStateIDFunc(resourceName),
				ImportStateVerifyIgnore:  []string{"force", "kibana_connection", "space_ids"},
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("permissions"),
				ConfigVariables:          varsWithPerms(config.StringVariable("logs-nginx-*"), config.StringVariable("metrics-redis-*")),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "additional_datastreams_permissions.#", "2"),
					resource.TestCheckResourceAttr(resourceName, "additional_datastreams_permissions.0", "logs-nginx-*"),
					resource.TestCheckResourceAttr(resourceName, "additional_datastreams_permissions.1", "metrics-redis-*"),
					checkDefendAdditionalDatastreamsPermissions("logs-nginx-*", "metrics-redis-*"),
				),
			},
			{
				// Removing the attribute from configuration retains the prior value.
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("permissions"),
				ConfigVariables:          varsOmitted(),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "additional_datastreams_permissions.#", "2"),
					resource.TestCheckResourceAttr(resourceName, "additional_datastreams_permissions.0", "logs-nginx-*"),
					resource.TestCheckResourceAttr(resourceName, "additional_datastreams_permissions.1", "metrics-redis-*"),
					checkDefendAdditionalDatastreamsPermissions("logs-nginx-*", "metrics-redis-*"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("permissions"),
				ConfigVariables:          varsWithPerms(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "additional_datastreams_permissions.#", "0"),
					checkDefendAdditionalDatastreamsPermissions(),
				),
			},
		},
	})
}

// TestAccResourceElasticDefendIntegrationPolicyAdditionalDatastreamsPermissionsEmptyList
// verifies that an explicit empty list on create stays an empty list, and that
// removing the attribute afterwards keeps it empty without a diff.
func TestAccResourceElasticDefendIntegrationPolicyAdditionalDatastreamsPermissionsEmptyList(t *testing.T) {
	versionutils.SkipIfUnsupported(t, minVersionElasticDefendAdditionalDatastreamsPermissions, versionutils.FlavorAny)

	policyName := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceElasticDefendPolicyDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("permissions"),
				ConfigVariables: config.Variables{
					"policy_name":                        config.StringVariable(policyName),
					"additional_datastreams_permissions": config.ListVariable(),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "additional_datastreams_permissions.#", "0"),
					checkDefendAdditionalDatastreamsPermissions(),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("permissions"),
				ConfigVariables:          config.Variables{"policy_name": config.StringVariable(policyName)},
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "additional_datastreams_permissions.#", "0"),
					checkDefendAdditionalDatastreamsPermissions(),
				),
			},
		},
	})
}

// TestAccResourceElasticDefendIntegrationPolicyAdditionalDatastreamsPermissionsOutOfBand
// verifies that permissions granted outside Terraform are adopted into state
// and are not revoked when the attribute is never configured.
func TestAccResourceElasticDefendIntegrationPolicyAdditionalDatastreamsPermissionsOutOfBand(t *testing.T) {
	versionutils.SkipIfUnsupported(t, minVersionElasticDefendAdditionalDatastreamsPermissions, versionutils.FlavorAny)

	policyName := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)
	vars := config.Variables{"policy_name": config.StringVariable(policyName)}

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceElasticDefendPolicyDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("permissions"),
				ConfigVariables:          vars,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckNoResourceAttr(resourceName, "additional_datastreams_permissions.#"),
					setDefendAdditionalDatastreamsPermissionsOutOfBand(resourceName, "logs-oob-*"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("permissions"),
				ConfigVariables:          vars,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "additional_datastreams_permissions.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "additional_datastreams_permissions.0", "logs-oob-*"),
					checkDefendAdditionalDatastreamsPermissions("logs-oob-*"),
				),
			},
		},
	})
}

// TestAccResourceElasticDefendIntegrationPolicy_additionalDatastreamsPermissionsVersionGate
// is best effort: it only runs on stacks older than 9.1.0.
func TestAccResourceElasticDefendIntegrationPolicy_additionalDatastreamsPermissionsVersionGate(t *testing.T) {
	versionutils.SkipIfUnsupported(t, minVersionElasticDefend, versionutils.FlavorAny)

	unsupported, err := versionutils.CheckIfVersionIsUnsupported(minVersionElasticDefendAdditionalDatastreamsPermissions)()
	if err != nil {
		t.Fatalf("failed to check stack version: %v", err)
	}
	if !unsupported {
		t.Skip("stack supports additional_datastreams_permissions; skipping version gate test")
	}

	policyName := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceElasticDefendPolicyDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("permissions"),
				ConfigVariables: config.Variables{
					"policy_name":                        config.StringVariable(policyName),
					"additional_datastreams_permissions": config.ListVariable(config.StringVariable("logs-nginx-*")),
				},
				ExpectError: regexp.MustCompile(`(?s)(Unsupported server version|9\.1\.0)`),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("permissions"),
				ConfigVariables:          config.Variables{"policy_name": config.StringVariable(policyName)},
				Check:                    resource.TestCheckNoResourceAttr(resourceName, "additional_datastreams_permissions.#"),
			},
		},
	})
}
