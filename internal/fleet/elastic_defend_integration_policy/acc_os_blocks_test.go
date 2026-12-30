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
	"maps"
	"testing"

	"github.com/elastic/terraform-provider-elasticstack/generated/kbapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/acctest"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients"
	fleetclient "github.com/elastic/terraform-provider-elasticstack/internal/clients/fleet"
	"github.com/elastic/terraform-provider-elasticstack/internal/fleet/policyshape"
	"github.com/elastic/terraform-provider-elasticstack/internal/versionutils"
	"github.com/hashicorp/go-version"
	"github.com/hashicorp/terraform-plugin-testing/config"
	sdkacctest "github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const (
	advancedURLLinux  = "linux.advanced.artifacts.global.base_url"
	advancedURLServer = "http://10.0.0.44"
)

// storedDefendPolicyData GETs the Defend policy behind resourceAddress straight
// from Fleet and returns its typed `policy` map, plus the endpoint input's
// whole config (needed to echo artifact_manifest on an out-of-band PUT).
func storedDefendPolicyData(s *terraform.State, resourceAddress string) (policyID string, policyData map[string]any, inputConfig map[string]policyshape.TypedVarEntry, err error) {
	rs, ok := s.RootModule().Resources[resourceAddress]
	if !ok {
		return "", nil, nil, fmt.Errorf("resource %q not found in state", resourceAddress)
	}
	policyID = rs.Primary.Attributes["policy_id"]

	apiClient, err := clients.NewAcceptanceTestingKibanaScopedClient()
	if err != nil {
		return "", nil, nil, err
	}
	policy, diags := fleetclient.GetDefendPackagePolicy(context.Background(), apiClient.GetFleetClient(), policyID, "")
	if diags.HasError() || policy == nil {
		return "", nil, nil, fmt.Errorf("error reading Defend policy %q: %v", policyID, diags)
	}
	inputs, err := policy.Inputs.AsPackagePolicyTypedInputs()
	if err != nil {
		return "", nil, nil, err
	}
	for _, in := range inputs {
		if in.Type != "endpoint" || in.Config == nil {
			continue
		}
		inputConfig = map[string]policyshape.TypedVarEntry{}
		maps.Copy(inputConfig, *in.Config)
		if entry, ok := inputConfig["policy"]; ok {
			policyData, _ = entry.Value.(map[string]any)
		}
	}
	if policyData == nil {
		return "", nil, nil, fmt.Errorf("Defend policy %q has no typed policy data", policyID)
	}
	return policyID, policyData, inputConfig, nil
}

// checkStoredDefendPolicy runs assertions against the policy data Fleet stores.
func checkStoredDefendPolicy(assert func(policyData map[string]any) error) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		_, data, _, err := storedDefendPolicyData(s, resourceName)
		if err != nil {
			return err
		}
		return assert(data)
	}
}

func osBlock(data map[string]any, os string) map[string]any {
	b, _ := data[os].(map[string]any)
	return b
}

// requireStoredOSBlocks asserts that every OS block is stored with the two
// objects Kibana requires.
func requireStoredOSBlocks(oses ...string) resource.TestCheckFunc {
	return checkStoredDefendPolicy(func(data map[string]any) error {
		for _, os := range oses {
			b := osBlock(data, os)
			if b == nil {
				return fmt.Errorf("stored policy has no %q block", os)
			}
			for _, key := range []string{"memory_protection", "behavior_protection"} {
				if _, ok := b[key].(map[string]any); !ok {
					return fmt.Errorf("stored policy.%s has no %s", os, key)
				}
			}
		}
		return nil
	})
}

func storedMalwareMode(data map[string]any, os string) string {
	m, _ := osBlock(data, os)["malware"].(map[string]any)
	mode, _ := m["mode"].(string)
	return mode
}

func requireStoredMalwareMode(os string) resource.TestCheckFunc {
	const want = "detect"
	return checkStoredDefendPolicy(func(data map[string]any) error {
		if got := storedMalwareMode(data, os); got != want {
			return fmt.Errorf("stored policy.%s.malware.mode = %q, want %q", os, got, want)
		}
		return nil
	})
}

// requireStoredAdvanced asserts whether policy.<os>.advanced.artifacts.global.base_url is stored.
func requireStoredAdvanced(os string, want string) resource.TestCheckFunc {
	return checkStoredDefendPolicy(func(data map[string]any) error {
		var got string
		if adv, ok := osBlock(data, os)["advanced"].(map[string]any); ok {
			if art, ok := adv["artifacts"].(map[string]any); ok {
				if g, ok := art["global"].(map[string]any); ok {
					got, _ = g["base_url"].(string)
				}
			}
		}
		if got != want {
			return fmt.Errorf("stored policy.%s.advanced base_url = %q, want %q", os, got, want)
		}
		return nil
	})
}

// captureState records the state after a step so a later step's PreConfig can
// find the policy: PreConfig runs before the step's apply and plan, which is
// what keeps an out-of-band change from showing up as drift in the step that
// made it.
func captureState(dst **terraform.State) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		*dst = s
		return nil
	}
}

// putStoredDefendPolicy mutates the stored policy data and PUTs it back
// through the Fleet API, bypassing Terraform. The PUT carries the typed
// endpoint input with the echoed artifact_manifest Kibana requires and all
// three OS blocks as stored, so Kibana 9.6 accepts it.
func putStoredDefendPolicy(t *testing.T, prior **terraform.State, mutate func(policyData map[string]any)) func() {
	return func() {
		if err := putStoredDefendPolicyFromState(*prior, mutate); err != nil {
			t.Fatal(err)
		}
	}
}

func putStoredDefendPolicyFromState(s *terraform.State, mutate func(policyData map[string]any)) error {
	{
		policyID, data, inputConfig, err := storedDefendPolicyData(s, resourceName)
		if err != nil {
			return err
		}
		mutate(data)
		inputConfig["policy"] = policyshape.TypedVarEntry{Value: data}

		apiClient, err := clients.NewAcceptanceTestingKibanaScopedClient()
		if err != nil {
			return err
		}
		fleetClient := apiClient.GetFleetClient()
		policy, diags := fleetclient.GetDefendPackagePolicy(context.Background(), fleetClient, policyID, "")
		if diags.HasError() || policy == nil {
			return fmt.Errorf("error reading policy %q: %v", policyID, diags)
		}

		streams := []kbapi.PackagePolicyRequestTypedInputStream{}
		name := policy.Name
		req := kbapi.PackagePolicyUpdateRequestTypedInputs{
			Name:      &name,
			Namespace: policy.Namespace,
			PolicyId:  policy.PolicyId,
			Package:   &kbapi.PackagePolicyRequestPackage{Name: "endpoint", Version: policy.Package.Version},
			Inputs: &[]kbapi.PackagePolicyRequestTypedInput{{
				Type:    "endpoint",
				Enabled: true,
				Streams: &streams,
				Config:  &inputConfig,
			}},
		}
		if _, diags := fleetclient.UpdateDefendPackagePolicy(context.Background(), fleetClient, policyID, "", req); diags.HasError() {
			return fmt.Errorf("error updating policy %q out of band: %v", policyID, diags)
		}
		return nil
	}
}

func osBlocksVars(policyName string, extra config.Variables) config.Variables {
	vars := config.Variables{"policy_name": config.StringVariable(policyName)}
	maps.Copy(vars, extra)
	return vars
}

func osBlocksStep(name string, vars config.Variables, checks ...resource.TestCheckFunc) resource.TestStep {
	return resource.TestStep{
		ProtoV6ProviderFactories: acctest.Providers,
		ConfigDirectory:          acctest.NamedTestCaseDirectory(name),
		ConfigVariables:          vars,
		Check:                    resource.ComposeTestCheckFunc(checks...),
	}
}

func osBlocksPlanOnlyStep(name string, vars config.Variables) resource.TestStep {
	return resource.TestStep{
		ProtoV6ProviderFactories: acctest.Providers,
		ConfigDirectory:          acctest.NamedTestCaseDirectory(name),
		ConfigVariables:          vars,
		PlanOnly:                 true,
	}
}

// TestAccResourceElasticDefendIntegrationPolicy_osBlocks covers a windows-only
// configuration: Kibana stores mac and linux, Terraform keeps them null, and
// optional nested objects removed from configuration leave the server too.
func TestAccResourceElasticDefendIntegrationPolicy_osBlocks(t *testing.T) {
	versionutils.SkipIfUnsupported(t, minVersionElasticDefend, versionutils.FlavorAny)
	name := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)
	base := osBlocksVars(name, nil)
	updated := osBlocksVars(name, config.Variables{"windows_malware_mode": config.StringVariable("detect")})
	withDC := osBlocksVars(name, config.Variables{
		"windows_malware_mode":   config.StringVariable("detect"),
		"windows_device_control": config.BoolVariable(true),
	})
	const dir = "configurable"

	noDeviceControl := checkStoredDefendPolicy(func(data map[string]any) error {
		if _, ok := osBlock(data, "windows")["device_control"]; ok {
			return fmt.Errorf("stored policy.windows still has device_control")
		}
		return nil
	})

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceElasticDefendPolicyDestroy,
		Steps: []resource.TestStep{
			osBlocksStep(dir, base,
				resource.TestCheckResourceAttr(resourceName, "policy.windows.malware.mode", "prevent"),
				resource.TestCheckNoResourceAttr(resourceName, "policy.mac.malware.mode"),
				resource.TestCheckNoResourceAttr(resourceName, "policy.linux.malware.mode"),
				requireStoredOSBlocks("windows", "mac", "linux"),
			),
			osBlocksPlanOnlyStep(dir, base),
			osBlocksStep(dir, updated,
				resource.TestCheckResourceAttr(resourceName, "policy.windows.malware.mode", "detect"),
				resource.TestCheckNoResourceAttr(resourceName, "policy.mac.malware.mode"),
				requireStoredOSBlocks("windows", "mac", "linux"),
				requireStoredMalwareMode("windows"),
			),
			osBlocksStep(dir, withDC,
				resource.TestCheckResourceAttr(resourceName, "policy.windows.device_control.enabled", "true"),
			),
			osBlocksStep(dir, updated,
				resource.TestCheckNoResourceAttr(resourceName, "policy.windows.device_control.enabled"),
				noDeviceControl,
				requireStoredOSBlocks("windows", "mac", "linux"),
			),
			osBlocksPlanOnlyStep(dir, updated),
		},
	})
}

// TestAccResourceElasticDefendIntegrationPolicy_osBlocksWholeOSRemoval covers
// removing a whole configured OS: the stored block is left as it was.
func TestAccResourceElasticDefendIntegrationPolicy_osBlocksWholeOSRemoval(t *testing.T) {
	versionutils.SkipIfUnsupported(t, minVersionElasticDefend, versionutils.FlavorAny)
	name := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)
	withMac := osBlocksVars(name, config.Variables{"mac_malware_mode": config.StringVariable("detect")})
	withoutMac := osBlocksVars(name, nil)
	const dir = "configurable"

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceElasticDefendPolicyDestroy,
		Steps: []resource.TestStep{
			osBlocksStep(dir, withMac,
				resource.TestCheckResourceAttr(resourceName, "policy.mac.malware.mode", "detect"),
				requireStoredMalwareMode("mac"),
			),
			osBlocksStep(dir, withoutMac,
				resource.TestCheckNoResourceAttr(resourceName, "policy.mac.malware.mode"),
				requireStoredMalwareMode("mac"),
				requireStoredOSBlocks("windows", "mac", "linux"),
			),
			osBlocksPlanOnlyStep(dir, withoutMac),
		},
	})
}

// TestAccResourceElasticDefendIntegrationPolicy_osBlocksImportThenApply
// imports a policy whose mac block is populated into a windows-only
// configuration and applies: the server's mac block must be left unchanged.
func TestAccResourceElasticDefendIntegrationPolicy_osBlocksImportThenApply(t *testing.T) {
	versionutils.SkipIfUnsupported(t, minVersionElasticDefend, versionutils.FlavorAny)
	name := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)
	withMac := osBlocksVars(name, config.Variables{"mac_malware_mode": config.StringVariable("detect")})
	windowsOnly := osBlocksVars(name, nil)
	const dir = "configurable"
	var created *terraform.State

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceElasticDefendPolicyDestroy,
		Steps: []resource.TestStep{
			osBlocksStep(dir, withMac, requireStoredMalwareMode("mac"), captureState(&created)),
			// Forget the policy without deleting it, then import it below.
			osBlocksStep("forget", osBlocksVars(name, nil)),
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory(dir),
				ConfigVariables:          windowsOnly,
				ResourceName:             resourceName,
				ImportState:              true,
				ImportStatePersist:       true,
				ImportStateIdFunc: func(*terraform.State) (string, error) {
					return created.RootModule().Resources[resourceName].Primary.Attributes["policy_id"], nil
				},
			},
			osBlocksStep(dir, windowsOnly,
				resource.TestCheckNoResourceAttr(resourceName, "policy.mac.malware.mode"),
				requireStoredMalwareMode("mac"),
				requireStoredOSBlocks("windows", "mac", "linux"),
			),
			osBlocksPlanOnlyStep(dir, windowsOnly),
		},
	})
}

// TestAccResourceElasticDefendIntegrationPolicy_osBlocksLinuxOnly is the
// symmetric case: only linux configured, so windows and mac are the omitted OSes.
func TestAccResourceElasticDefendIntegrationPolicy_osBlocksLinuxOnly(t *testing.T) {
	versionutils.SkipIfUnsupported(t, minVersionElasticDefend, versionutils.FlavorAny)
	name := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)
	base := osBlocksVars(name, nil)
	updated := osBlocksVars(name, config.Variables{"linux_malware_mode": config.StringVariable("detect")})
	const dir = "linux_only"

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceElasticDefendPolicyDestroy,
		Steps: []resource.TestStep{
			osBlocksStep(dir, base,
				resource.TestCheckResourceAttr(resourceName, "policy.linux.malware.mode", "prevent"),
				resource.TestCheckNoResourceAttr(resourceName, "policy.windows.malware.mode"),
				resource.TestCheckNoResourceAttr(resourceName, "policy.mac.malware.mode"),
				requireStoredOSBlocks("windows", "mac", "linux"),
			),
			osBlocksPlanOnlyStep(dir, base),
			osBlocksStep(dir, updated,
				resource.TestCheckResourceAttr(resourceName, "policy.linux.malware.mode", "detect"),
				requireStoredOSBlocks("windows", "mac", "linux"),
				requireStoredMalwareMode("linux"),
			),
		},
	})
}

// TestAccResourceElasticDefendIntegrationPolicy_osBlocksAdvancedSettings
// covers server-side advanced settings that Terraform does not manage
// (advanced_settings null) surviving updates, and a configured map owning
// the advanced settings of every OS.
func TestAccResourceElasticDefendIntegrationPolicy_osBlocksAdvancedSettings(t *testing.T) {
	versionutils.SkipIfUnsupported(t, minVersionElasticDefend, versionutils.FlavorAny)
	name := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)
	const dir = "configurable"
	vars := func(mode string, advanced map[string]string) config.Variables {
		v := config.Variables{"windows_malware_mode": config.StringVariable(mode)}
		if advanced != nil {
			m := map[string]config.Variable{}
			for k, val := range advanced {
				m[k] = config.StringVariable(val)
			}
			v["advanced_settings"] = config.MapVariable(m)
		}
		return osBlocksVars(name, v)
	}
	var prior *terraform.State
	setWindowsAdvanced := putStoredDefendPolicy(t, &prior, func(data map[string]any) {
		osBlock(data, "windows")["advanced"] = map[string]any{"artifacts": map[string]any{"global": map[string]any{"base_url": advancedURLServer}}}
	})
	linuxOnlyMap := map[string]string{advancedURLLinux: "http://10.0.0.45"}
	withPreConfig := func(step resource.TestStep, f func()) resource.TestStep {
		step.PreConfig = f
		return step
	}

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceElasticDefendPolicyDestroy,
		Steps: []resource.TestStep{
			// Create with advanced_settings unset.
			osBlocksStep(dir, vars("prevent", nil), captureState(&prior)),
			// Set windows advanced out of band; an update with advanced_settings
			// still unset keeps the stored value.
			withPreConfig(osBlocksStep(dir, vars("detect", nil),
				requireStoredAdvanced("windows", advancedURLServer),
				resource.TestCheckNoResourceAttr(resourceName, "advanced_settings.%"),
			), setWindowsAdvanced),
			// An explicit empty map owns every OS: state equals plan, server value cleared.
			osBlocksStep(dir, vars("prevent", map[string]string{}),
				resource.TestCheckResourceAttr(resourceName, "advanced_settings.%", "0"),
				requireStoredAdvanced("windows", ""),
			),
			// Whole-map ownership: a linux-only map clears an out-of-band windows value.
			withPreConfig(osBlocksStep(dir, vars("prevent", linuxOnlyMap),
				resource.TestCheckResourceAttr(resourceName, "advanced_settings.%", "1"),
				requireStoredAdvanced("linux", "http://10.0.0.45"),
				requireStoredAdvanced("windows", ""),
			), setWindowsAdvanced),
			// Removing the attribute no longer clears server values.
			osBlocksStep(dir, vars("detect", nil),
				requireStoredAdvanced("linux", "http://10.0.0.45"),
				resource.TestCheckNoResourceAttr(resourceName, "advanced_settings.%"),
			),
			osBlocksPlanOnlyStep(dir, vars("detect", nil)),
		},
	})
}

// TestAccResourceElasticDefendIntegrationPolicy_osBlocksLegacyTruncated
// repairs a policy whose stored data is truncated (windows only), as older
// provider versions left them. Kibana 9.6+ rejects the truncating PUT, so
// the test only runs from the resource's minimum version (8.14.0) up to 9.6.0 on stateful clusters (serverless bypasses version constraints).
func TestAccResourceElasticDefendIntegrationPolicy_osBlocksLegacyTruncated(t *testing.T) {
	versionutils.SkipIfUnsupportedConstraints(t, version.MustConstraints(version.NewConstraint(">= 8.14.0, < 9.6.0")), versionutils.FlavorStateful)
	name := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)
	base := osBlocksVars(name, nil)
	updated := osBlocksVars(name, config.Variables{"windows_malware_mode": config.StringVariable("detect")})
	const dir = "configurable"

	var prior *terraform.State
	truncate := putStoredDefendPolicy(t, &prior, func(data map[string]any) {
		delete(data, "mac")
		delete(data, "linux")
	})
	requireTruncated := checkStoredDefendPolicy(func(data map[string]any) error {
		if osBlock(data, "mac") != nil || osBlock(data, "linux") != nil {
			return fmt.Errorf("expected a truncated stored policy, got %v", data)
		}
		return nil
	})

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceElasticDefendPolicyDestroy,
		Steps: []resource.TestStep{
			osBlocksStep(dir, base, captureState(&prior)),
			// Truncate the stored policy out of band. An empty plan sends nothing,
			// so it stays truncated.
			{
				PreConfig:                truncate,
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory(dir),
				ConfigVariables:          base,
				PlanOnly:                 true,
			},
			osBlocksStep(dir, base, requireTruncated),
			// The next real update repairs it.
			osBlocksStep(dir, updated,
				requireStoredOSBlocks("windows", "mac", "linux"),
				resource.TestCheckNoResourceAttr(resourceName, "policy.mac.malware.mode"),
			),
		},
	})
}
