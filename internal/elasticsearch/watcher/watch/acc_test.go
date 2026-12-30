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

package watch_test

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"testing"

	"github.com/elastic/terraform-provider-elasticstack/internal/acctest"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients"
	esclient "github.com/elastic/terraform-provider-elasticstack/internal/clients/elasticsearch"
	"github.com/hashicorp/terraform-plugin-testing/config"
	sdkacctest "github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const (
	watchTriggerCreateExpected         = `{"schedule":{"cron":"0 0/1 * * * ?"}}`
	watchTriggerUpdateExpected         = `{"schedule":{"cron":"0 0/2 * * * ?"}}`
	watchTriggerIntervalExpected       = `{"schedule":{"interval":"10s"}}`
	watchTriggerIntervalUpdateExpected = `{"schedule":{"interval":"30s"}}`
	watchInputNoneExpected             = `{"none":{}}`
	watchConditionAlways               = `{"always":{}}`
	watchActionsEmpty                  = `{}`
	watchMetadataEmpty                 = `{}`
	watchInputSimpleExpected           = `{"simple":{"name":"example"}}`
	watchInputSecondExpected           = `{"simple":{"count":2,"environment":"staging"}}`
	watchConditionNever                = `{"never":{}}`
	watchConditionScriptExpected       = `{"script":{"lang":"painless","source":"return true"}}`
	watchActionsLogExpected            = `{"log":{"logging":{"level":"info","text":"example logging text"}}}`
	watchMetadataExample               = `{"example_key":"example_value"}`
	watchMetadataSecondExpected        = `{"env":"staging","priority":2}`
	watchTransformExpected             = `{"search":{"request":{"body":{"query":{"match_all":{}}},"indices":[],"rest_total_hits_as_int":true,` +
		`"search_type":"query_then_fetch"}}}`
	watchTransformScriptExpected = `{"script":{"lang":"painless","source":"return ctx.payload"}}`

	// Authored JSON for omitted Watcher-injected defaults. State must keep these
	// shapes (without rest_total_hits_as_int / search_type / indices / lang / level)
	// when semantic equality holds.
	watchSearchInputOmittingTypeAndTotalHits = `{"search":{"request":{"body":{"query":{"bool":{"must":[{"match":{"event.dataset":"elasticsearch.cluster.stats"}}]}}},"indices":[".monitoring-es-*"]}}}`
	watchSearchRequestOmittingDefaults       = `{"search":{"request":{"body":{"query":{"match_all":{}}}}}}`
	watchChainSearchOmittingDefaults         = `{"chain":{"inputs":[{"first":{"search":{"request":{"body":{"query":{"match_all":{}}},` +
		`"indices":[".monitoring-es-*"]}}}},{"second":{"search":{"request":{"body":{"query":{"match_all":{}}},` +
		`"indices":[".monitoring-logs-*"]}}}}]}}`
	watchActionsSearchTransformOmittingDefaults = `{"log":{"logging":{"text":"watch fired"},` +
		`"transform":{"search":{"request":{"body":{"query":{"match_all":{}}},"indices":[".monitoring-es-*"]}}}}}`
	watchConditionScriptOmittingLang    = `{"script":{"source":"return true"}}`
	watchSearchInputExplicitNonDefaults = `{"search":{"request":{"body":{"query":{"match_all":{}}},` +
		`"indices":[".monitoring-es-*"],"rest_total_hits_as_int":false,"search_type":"dfs_query_then_fetch"}}}`
	watchSearchInputExplicitNonDefaultsUpdate = `{"search":{"request":{"body":{"query":{"match_all":{}}},` +
		`"indices":[".monitoring-es-*",".monitoring-logs-*"],"rest_total_hits_as_int":false,"search_type":"query_then_fetch"}}}`

	watchResourceName = "elasticstack_elasticsearch_watch.test"
)

//go:embed testdata/TestAccResourceWatchFromSDK/upgrade/main.tf
var watchFromSDKCreateConfig string

// canonicalJSONBytes re-encodes JSON so semantically equivalent documents compare equal (key order, spacing).
func canonicalJSONBytes(raw string) ([]byte, error) {
	var v any
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		return nil, err
	}
	return json.Marshal(v)
}

func testCheckWatchTransformSemanticallyEqual(t *testing.T, expected string) resource.TestCheckFunc {
	t.Helper()
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[watchResourceName]
		if !ok {
			return fmt.Errorf("%s not found in state", watchResourceName)
		}
		got, ok := rs.Primary.Attributes["transform"]
		if !ok {
			return fmt.Errorf("transform not found in state for %s", watchResourceName)
		}
		wantCanon, err := canonicalJSONBytes(expected)
		if err != nil {
			return fmt.Errorf("canonical expected transform: %w", err)
		}
		gotCanon, err := canonicalJSONBytes(got)
		if err != nil {
			return fmt.Errorf("canonical actual transform: %w", err)
		}
		if !bytes.Equal(wantCanon, gotCanon) {
			return fmt.Errorf("transform JSON mismatch (semantic)\nwant: %s\ngot:  %s", string(wantCanon), string(gotCanon))
		}
		return nil
	}
}

func testCheckWatchTransformCleared(t *testing.T) resource.TestCheckFunc {
	t.Helper()
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[watchResourceName]
		if !ok {
			return fmt.Errorf("%s not found in state", watchResourceName)
		}
		got, ok := rs.Primary.Attributes["transform"]
		if !ok || got == "" {
			return nil
		}
		return fmt.Errorf("transform should be cleared in state for %s, got %q", watchResourceName, got)
	}
}

// testCheckWatchAttrSemanticallyEqual checks that the named attribute in the
// watch resource state is semantically equal to the expected JSON string,
// ignoring key order and insignificant whitespace.
func testCheckWatchAttrSemanticallyEqual(t *testing.T, attr, expected string) resource.TestCheckFunc {
	t.Helper()
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[watchResourceName]
		if !ok {
			return fmt.Errorf("%s not found in state", watchResourceName)
		}
		got, ok := rs.Primary.Attributes[attr]
		if !ok {
			return fmt.Errorf("%s not found in state for %s", attr, watchResourceName)
		}
		wantCanon, err := canonicalJSONBytes(expected)
		if err != nil {
			return fmt.Errorf("canonical expected %s: %w", attr, err)
		}
		gotCanon, err := canonicalJSONBytes(got)
		if err != nil {
			return fmt.Errorf("canonical actual %s: %w", attr, err)
		}
		if !bytes.Equal(wantCanon, gotCanon) {
			return fmt.Errorf("%s JSON mismatch (semantic)\nwant: %s\ngot:  %s", attr, string(wantCanon), string(gotCanon))
		}
		return nil
	}
}

func TestResourceWatch(t *testing.T) {
	watchID := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceWatchDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables:          config.Variables{"watch_id": config.StringVariable(watchID)},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(watchResourceName, "id"),
					resource.TestCheckResourceAttr(watchResourceName, "watch_id", watchID),
					resource.TestCheckResourceAttr(watchResourceName, "active", "false"),
					resource.TestCheckResourceAttr(watchResourceName, "trigger", watchTriggerCreateExpected),
					resource.TestCheckResourceAttr(watchResourceName, "input", watchInputNoneExpected),
					resource.TestCheckResourceAttr(watchResourceName, "condition", watchConditionAlways),
					resource.TestCheckResourceAttr(watchResourceName, "actions", watchActionsEmpty),
					resource.TestCheckResourceAttr(watchResourceName, "metadata", watchMetadataEmpty),
					resource.TestCheckResourceAttr(watchResourceName, "throttle_period_in_millis", "5000"),
					resource.TestCheckNoResourceAttr(watchResourceName, "transform"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables:          config.Variables{"watch_id": config.StringVariable(watchID)},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(watchResourceName, "watch_id", watchID),
					resource.TestCheckResourceAttr(watchResourceName, "active", "true"),
					resource.TestCheckResourceAttr(watchResourceName, "trigger", watchTriggerUpdateExpected),
					resource.TestCheckResourceAttr(watchResourceName, "input", watchInputSimpleExpected),
					resource.TestCheckResourceAttr(watchResourceName, "condition", watchConditionNever),
					resource.TestCheckResourceAttr(watchResourceName, "actions", watchActionsLogExpected),
					resource.TestCheckResourceAttr(watchResourceName, "metadata", watchMetadataExample),
					testCheckWatchTransformSemanticallyEqual(t, watchTransformExpected),
					resource.TestCheckResourceAttr(watchResourceName, "throttle_period_in_millis", "10000"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables:          config.Variables{"watch_id": config.StringVariable(watchID)},
				ResourceName:             watchResourceName,
				ImportState:              true,
				ImportStateVerify:        true,
				ImportStateVerifyIgnore:  []string{"elasticsearch_connection"},
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("no_transform"),
				ConfigVariables:          config.Variables{"watch_id": config.StringVariable(watchID)},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(watchResourceName, "watch_id", watchID),
					resource.TestCheckResourceAttr(watchResourceName, "trigger", watchTriggerUpdateExpected),
					resource.TestCheckResourceAttr(watchResourceName, "input", watchInputSimpleExpected),
					resource.TestCheckResourceAttr(watchResourceName, "condition", watchConditionNever),
					resource.TestCheckResourceAttr(watchResourceName, "actions", watchActionsLogExpected),
					resource.TestCheckResourceAttr(watchResourceName, "metadata", watchMetadataExample),
					resource.TestCheckResourceAttr(watchResourceName, "throttle_period_in_millis", "10000"),
					testCheckWatchTransformCleared(t),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("no_transform"),
				ConfigVariables:          config.Variables{"watch_id": config.StringVariable(watchID)},
				ResourceName:             watchResourceName,
				ImportState:              true,
				ImportStateVerify:        true,
				ImportStateVerifyIgnore:  []string{"elasticsearch_connection"},
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables:          config.Variables{"watch_id": config.StringVariable(watchID)},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(watchResourceName, "watch_id", watchID),
					resource.TestCheckResourceAttr(watchResourceName, "active", "true"),
					resource.TestCheckResourceAttr(watchResourceName, "trigger", watchTriggerUpdateExpected),
					resource.TestCheckResourceAttr(watchResourceName, "input", watchInputSimpleExpected),
					resource.TestCheckResourceAttr(watchResourceName, "condition", watchConditionNever),
					resource.TestCheckResourceAttr(watchResourceName, "actions", watchActionsLogExpected),
					resource.TestCheckResourceAttr(watchResourceName, "metadata", watchMetadataExample),
					testCheckWatchTransformSemanticallyEqual(t, watchTransformExpected),
					resource.TestCheckResourceAttr(watchResourceName, "throttle_period_in_millis", "10000"),
				),
			},
			{
				// update2: verify a second distinct payload shape for input, condition, metadata, and transform.
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update2"),
				ConfigVariables:          config.Variables{"watch_id": config.StringVariable(watchID)},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(watchResourceName, "watch_id", watchID),
					resource.TestCheckResourceAttr(watchResourceName, "active", "true"),
					resource.TestCheckResourceAttr(watchResourceName, "trigger", watchTriggerUpdateExpected),
					testCheckWatchAttrSemanticallyEqual(t, "input", watchInputSecondExpected),
					testCheckWatchAttrSemanticallyEqual(t, "condition", watchConditionScriptExpected),
					resource.TestCheckResourceAttr(watchResourceName, "actions", watchActionsLogExpected),
					testCheckWatchAttrSemanticallyEqual(t, "metadata", watchMetadataSecondExpected),
					testCheckWatchAttrSemanticallyEqual(t, "transform", watchTransformScriptExpected),
					resource.TestCheckResourceAttr(watchResourceName, "throttle_period_in_millis", "15000"),
				),
			},
			{
				// defaults_reset: verify that all attributes return to defaults after a rich configuration.
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("defaults_reset"),
				ConfigVariables:          config.Variables{"watch_id": config.StringVariable(watchID)},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(watchResourceName, "watch_id", watchID),
					resource.TestCheckResourceAttr(watchResourceName, "active", "true"),
					resource.TestCheckResourceAttr(watchResourceName, "trigger", watchTriggerUpdateExpected),
					resource.TestCheckResourceAttr(watchResourceName, "input", watchInputNoneExpected),
					resource.TestCheckResourceAttr(watchResourceName, "condition", watchConditionAlways),
					resource.TestCheckResourceAttr(watchResourceName, "actions", watchActionsEmpty),
					resource.TestCheckResourceAttr(watchResourceName, "metadata", watchMetadataEmpty),
					testCheckWatchTransformCleared(t),
					resource.TestCheckResourceAttr(watchResourceName, "throttle_period_in_millis", "5000"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("defaults_reset"),
				ConfigVariables:          config.Variables{"watch_id": config.StringVariable(watchID)},
				ResourceName:             watchResourceName,
				ImportState:              true,
				ImportStateVerify:        true,
				ImportStateVerifyIgnore:  []string{"elasticsearch_connection"},
			},
		},
	})
}

func TestResourceWatch_defaultsOmitted(t *testing.T) {
	watchID := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceWatchDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables:          config.Variables{"watch_id": config.StringVariable(watchID)},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(watchResourceName, "watch_id", watchID),
					resource.TestCheckResourceAttr(watchResourceName, "active", "true"),
					resource.TestCheckResourceAttr(watchResourceName, "throttle_period_in_millis", "5000"),
					resource.TestCheckResourceAttr(watchResourceName, "trigger", watchTriggerCreateExpected),
					resource.TestCheckResourceAttr(watchResourceName, "input", watchInputNoneExpected),
					resource.TestCheckResourceAttr(watchResourceName, "condition", watchConditionAlways),
					resource.TestCheckResourceAttr(watchResourceName, "actions", watchActionsEmpty),
					resource.TestCheckResourceAttr(watchResourceName, "metadata", watchMetadataEmpty),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables:          config.Variables{"watch_id": config.StringVariable(watchID)},
				ResourceName:             watchResourceName,
				ImportState:              true,
				ImportStateVerify:        true,
				ImportStateVerifyIgnore:  []string{"elasticsearch_connection"},
			},
		},
	})
}

// TestAccResourceWatchFromSDK verifies that state created by the last SDK-based
// provider release (v0.14.3) can be read and updated without recreation by the
// current Plugin Framework implementation.
func TestAccResourceWatch_redactedWebhookAuthPreserved(t *testing.T) {
	watchID := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceWatchDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables:          config.Variables{"watch_id": config.StringVariable(watchID)},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(watchResourceName, "watch_id", watchID),
					resource.TestMatchResourceAttr(watchResourceName, "actions", regexp.MustCompile(`acc-redacted-webhook-secret-9f2c`)),
					resource.TestMatchResourceAttr(watchResourceName, "actions", regexp.MustCompile(`127\.0\.0\.1`)),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update_throttle"),
				ConfigVariables:          config.Variables{"watch_id": config.StringVariable(watchID)},
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(watchResourceName, "throttle_period_in_millis", "12000"),
					resource.TestMatchResourceAttr(watchResourceName, "actions", regexp.MustCompile(`acc-redacted-webhook-secret-9f2c`)),
					resource.TestMatchResourceAttr(watchResourceName, "actions", regexp.MustCompile(`127\.0\.0\.1`)),
				),
			},
			{
				// Import after update: verify that non-redacted attributes round-trip correctly.
				// The actions attribute is excluded from import verification because Elasticsearch
				// redacts secret values on Get Watch; there is no prior state to restore from.
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update_throttle"),
				ConfigVariables:          config.Variables{"watch_id": config.StringVariable(watchID)},
				ResourceName:             watchResourceName,
				ImportState:              true,
				ImportStateVerify:        true,
				ImportStateVerifyIgnore:  []string{"elasticsearch_connection", "actions"},
			},
		},
	})
}

// TestAccResourceWatch_redactedScriptHeaderPreserved verifies the same
// drift-free behavior as TestAccResourceWatch_redactedWebhookAuthPreserved,
// but for the case where the prior known value at the redacted path is a
// non-string (an inline-script object Authorization header). Elasticsearch
// returns the redacted string sentinel at that path on Get Watch, and the
// provider must substitute the prior script object back so unrelated updates
// (here, throttle_period_in_millis) do not perpetually re-apply the actions.
func TestAccResourceWatch_redactedScriptHeaderPreserved(t *testing.T) {
	watchID := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceWatchDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables:          config.Variables{"watch_id": config.StringVariable(watchID)},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(watchResourceName, "watch_id", watchID),
					resource.TestMatchResourceAttr(watchResourceName, "actions", regexp.MustCompile(`acc-script-header-3a91`)),
					resource.TestMatchResourceAttr(watchResourceName, "actions", regexp.MustCompile(`"lang":"painless"`)),
					resource.TestMatchResourceAttr(watchResourceName, "actions", regexp.MustCompile(`"Content-Type":"application/json"`)),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update_throttle"),
				ConfigVariables:          config.Variables{"watch_id": config.StringVariable(watchID)},
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(watchResourceName, "throttle_period_in_millis", "12000"),
					resource.TestMatchResourceAttr(watchResourceName, "actions", regexp.MustCompile(`acc-script-header-3a91`)),
					resource.TestMatchResourceAttr(watchResourceName, "actions", regexp.MustCompile(`"lang":"painless"`)),
				),
			},
			{
				// Import after update: verify that non-redacted attributes round-trip correctly.
				// The actions attribute is excluded from import verification because Elasticsearch
				// redacts the Authorization header on Get Watch; there is no prior state to restore from.
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update_throttle"),
				ConfigVariables:          config.Variables{"watch_id": config.StringVariable(watchID)},
				ResourceName:             watchResourceName,
				ImportState:              true,
				ImportStateVerify:        true,
				ImportStateVerifyIgnore:  []string{"elasticsearch_connection", "actions"},
			},
		},
	})
}

// TestAccResourceWatch_redactedInputBasicAuthPreserved verifies that an HTTP
// input with basic authentication whose password is redacted by Elasticsearch
// on Get Watch does not produce perpetual drift. After the initial apply, the
// concrete password is preserved from prior state on refresh; an unrelated
// update (throttle_period_in_millis) applies cleanly and the input still
// carries the concrete secret rather than the ::es_redacted:: sentinel.
func TestAccResourceWatch_redactedInputBasicAuthPreserved(t *testing.T) {
	watchID := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceWatchDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables:          config.Variables{"watch_id": config.StringVariable(watchID)},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(watchResourceName, "watch_id", watchID),
					resource.TestMatchResourceAttr(watchResourceName, "input", regexp.MustCompile(`acc-redacted-input-secret-4d7e`)),
					resource.TestMatchResourceAttr(watchResourceName, "input", regexp.MustCompile(`127\.0\.0\.1`)),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update_throttle"),
				ConfigVariables:          config.Variables{"watch_id": config.StringVariable(watchID)},
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(watchResourceName, "throttle_period_in_millis", "12000"),
					resource.TestMatchResourceAttr(watchResourceName, "input", regexp.MustCompile(`acc-redacted-input-secret-4d7e`)),
					resource.TestMatchResourceAttr(watchResourceName, "input", regexp.MustCompile(`127\.0\.0\.1`)),
				),
			},
			{
				// Re-running the same config must produce an empty plan. This is the core
				// regression check: if the provider stored the ::es_redacted:: sentinel from
				// the Get Watch response instead of preserving the prior concrete password,
				// the plan would show a perpetual diff on input.
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update_throttle"),
				ConfigVariables:          config.Variables{"watch_id": config.StringVariable(watchID)},
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			{
				// Import after update: verify that non-redacted attributes round-trip correctly.
				// The input attribute is excluded from import verification because Elasticsearch
				// redacts secret values on Get Watch; there is no prior state to restore from.
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update_throttle"),
				ConfigVariables:          config.Variables{"watch_id": config.StringVariable(watchID)},
				ResourceName:             watchResourceName,
				ImportState:              true,
				ImportStateVerify:        true,
				ImportStateVerifyIgnore:  []string{"elasticsearch_connection", "input"},
			},
		},
	})
}

// TestResourceWatch_watchIDReplace verifies that changing watch_id forces resource replacement.
func TestResourceWatch_watchIDReplace(t *testing.T) {
	watchID1 := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	watchID2 := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceWatchDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables:          config.Variables{"watch_id": config.StringVariable(watchID1)},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(watchResourceName, "id"),
					resource.TestCheckResourceAttr(watchResourceName, "watch_id", watchID1),
					resource.TestCheckResourceAttr(watchResourceName, "trigger", watchTriggerCreateExpected),
				),
			},
			{
				// Changing watch_id must trigger destroy-before-create (RequiresReplace).
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables:          config.Variables{"watch_id": config.StringVariable(watchID2)},
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(watchResourceName, plancheck.ResourceActionDestroyBeforeCreate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(watchResourceName, "watch_id", watchID2),
					resource.TestCheckResourceAttr(watchResourceName, "trigger", watchTriggerCreateExpected),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables:          config.Variables{"watch_id": config.StringVariable(watchID2)},
				ResourceName:             watchResourceName,
				ImportState:              true,
				ImportStateVerify:        true,
				ImportStateVerifyIgnore:  []string{"elasticsearch_connection"},
			},
		},
	})
}

func TestAccResourceWatch_nullMetadata(t *testing.T) {
	watchID := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceWatchDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables:          config.Variables{"watch_id": config.StringVariable(watchID)},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(watchResourceName, "id"),
					resource.TestCheckResourceAttr(watchResourceName, "watch_id", watchID),
					resource.TestCheckResourceAttr(watchResourceName, "metadata", "null"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables:          config.Variables{"watch_id": config.StringVariable(watchID)},
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables:          config.Variables{"watch_id": config.StringVariable(watchID)},
				ResourceName:             watchResourceName,
				ImportState:              true,
				ImportStateVerify:        true,
				ImportStateVerifyIgnore:  []string{"elasticsearch_connection", "metadata"},
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables:          config.Variables{"watch_id": config.StringVariable(watchID)},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(watchResourceName, "watch_id", watchID),
					resource.TestCheckResourceAttr(watchResourceName, "metadata", `{"example_key":"example_value"}`),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables:          config.Variables{"watch_id": config.StringVariable(watchID)},
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func TestAccResourceWatchFromSDK(t *testing.T) {
	watchID := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceWatchDestroy,
		Steps: []resource.TestStep{
			{
				// Create the watch with the last provider version where the watch resource was built on the SDK.
				ExternalProviders: map[string]resource.ExternalProvider{
					"elasticstack": {
						Source: "elastic/elasticstack",
						// last SDK-backed release — do not bump without re-checking upgrade compatibility
						VersionConstraint: "<= 0.14.3",
					},
				},
				Config: watchFromSDKCreateConfig,
				ConfigVariables: config.Variables{
					"watch_id": config.StringVariable(watchID),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_watch.test", "watch_id", watchID),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_watch.test", "active", "false"),
				),
			},
			{
				// Read and verify with the current PF implementation — must not force recreation.
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("upgrade"),
				ConfigVariables:          config.Variables{"watch_id": config.StringVariable(watchID)},
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_watch.test", "watch_id", watchID),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_watch.test", "active", "false"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_watch.test", "trigger", watchTriggerCreateExpected),
				),
			},
		},
	})
}

func watchJSONDefaultsApplyStep(t *testing.T, watchID, step, attr, expected string) resource.TestStep {
	t.Helper()
	return resource.TestStep{
		ProtoV6ProviderFactories: acctest.Providers,
		ConfigDirectory:          acctest.NamedTestCaseDirectory(step),
		ConfigVariables:          config.Variables{"watch_id": config.StringVariable(watchID)},
		Check: resource.ComposeTestCheckFunc(
			resource.TestCheckResourceAttr(watchResourceName, "watch_id", watchID),
			testCheckWatchAttrSemanticallyEqual(t, attr, expected),
		),
	}
}

func watchJSONDefaultsEmptyPlanStep(watchID, step string) resource.TestStep {
	return resource.TestStep{
		ProtoV6ProviderFactories: acctest.Providers,
		ConfigDirectory:          acctest.NamedTestCaseDirectory(step),
		ConfigVariables:          config.Variables{"watch_id": config.StringVariable(watchID)},
		ConfigPlanChecks: resource.ConfigPlanChecks{
			PreApply: []plancheck.PlanCheck{
				plancheck.ExpectEmptyPlan(),
			},
		},
	}
}

func watchJSONDefaultsImportStep(watchID, step string, verifyIgnore ...string) resource.TestStep {
	return resource.TestStep{
		ProtoV6ProviderFactories: acctest.Providers,
		ConfigDirectory:          acctest.NamedTestCaseDirectory(step),
		ConfigVariables:          config.Variables{"watch_id": config.StringVariable(watchID)},
		ResourceName:             watchResourceName,
		ImportState:              true,
		ImportStateVerify:        true,
		ImportStateVerifyIgnore:  append([]string{"elasticsearch_connection"}, verifyIgnore...),
	}
}

// TestResourceWatch_searchRequestDefaultsOmitted reproduces issue #4522: a
// search input against .monitoring-es-* that omits rest_total_hits_as_int and
// search_type must apply cleanly and produce an empty subsequent plan.
func TestResourceWatch_searchRequestDefaultsOmitted(t *testing.T) {
	watchID := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceWatchDestroy,
		Steps: []resource.TestStep{
			watchJSONDefaultsApplyStep(t, watchID, "create", "input", watchSearchInputOmittingTypeAndTotalHits),
			watchJSONDefaultsEmptyPlanStep(watchID, "create"),
			watchJSONDefaultsImportStep(watchID, "create", "input"),
			watchJSONDefaultsEmptyPlanStep(watchID, "create"),
		},
	})
}

// TestResourceWatch_watcherJSONDefaultsOmitted covers omitted search-request
// defaults on input.indices, transform, chain sub-inputs, actions search
// transforms, omitted logging.level, and omitted script lang.
func TestResourceWatch_watcherJSONDefaultsOmitted(t *testing.T) {
	watchID := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceWatchDestroy,
		Steps: []resource.TestStep{
			watchJSONDefaultsApplyStep(t, watchID, "omit_indices", "input", watchSearchRequestOmittingDefaults),
			watchJSONDefaultsEmptyPlanStep(watchID, "omit_indices"),
			watchJSONDefaultsApplyStep(t, watchID, "transform", "transform", watchSearchRequestOmittingDefaults),
			watchJSONDefaultsEmptyPlanStep(watchID, "transform"),
			watchJSONDefaultsApplyStep(t, watchID, "chain", "input", watchChainSearchOmittingDefaults),
			watchJSONDefaultsEmptyPlanStep(watchID, "chain"),
			watchJSONDefaultsApplyStep(t, watchID, "actions_search_transform", "actions", watchActionsSearchTransformOmittingDefaults),
			watchJSONDefaultsEmptyPlanStep(watchID, "actions_search_transform"),
			watchJSONDefaultsApplyStep(t, watchID, "script_lang", "condition", watchConditionScriptOmittingLang),
			watchJSONDefaultsEmptyPlanStep(watchID, "script_lang"),
		},
	})
}

// TestResourceWatch_searchRequestExplicitNonDefaults asserts explicit
// non-default search-request values round-trip unchanged, and a genuine change
// still produces a non-empty plan.
func TestResourceWatch_searchRequestExplicitNonDefaults(t *testing.T) {
	watchID := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	vars := config.Variables{"watch_id": config.StringVariable(watchID)}
	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceWatchDestroy,
		Steps: []resource.TestStep{
			watchJSONDefaultsApplyStep(t, watchID, "create", "input", watchSearchInputExplicitNonDefaults),
			watchJSONDefaultsEmptyPlanStep(watchID, "create"),
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables:          vars,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					testCheckWatchAttrSemanticallyEqual(t, "input", watchSearchInputExplicitNonDefaultsUpdate),
				),
			},
		},
	})
}

// TestResourceWatch_triggerIntervalSchedule verifies that a non-cron
// schedule trigger (schedule.interval) is configured, stored, and updated
// correctly. Every other watch test in this suite exercises only
// schedule.cron triggers, so this closes that trigger-type diversity gap.
func TestResourceWatch_triggerIntervalSchedule(t *testing.T) {
	watchID := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceWatchDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables:          config.Variables{"watch_id": config.StringVariable(watchID)},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(watchResourceName, "watch_id", watchID),
					resource.TestCheckResourceAttr(watchResourceName, "trigger", watchTriggerIntervalExpected),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables:          config.Variables{"watch_id": config.StringVariable(watchID)},
				ResourceName:             watchResourceName,
				ImportState:              true,
				ImportStateVerify:        true,
				ImportStateVerifyIgnore:  []string{"elasticsearch_connection"},
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables:          config.Variables{"watch_id": config.StringVariable(watchID)},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(watchResourceName, "watch_id", watchID),
					resource.TestCheckResourceAttr(watchResourceName, "trigger", watchTriggerIntervalUpdateExpected),
				),
			},
		},
	})
}

// watchTriggerStep applies trigger to the watch. The testing framework plans
// again after every apply, so a step fails with "inconsistent result after
// apply" or a non-empty follow-up plan if the stored form of the trigger is
// not recognized as equal to the configured one. With expectUpdate the step
// also asserts that the change was planned as an update.
func watchTriggerStep(watchID, trigger string, expectUpdate bool) resource.TestStep {
	step := resource.TestStep{
		ProtoV6ProviderFactories: acctest.Providers,
		ConfigDirectory:          acctest.NamedTestCaseDirectory("schedule"),
		ConfigVariables: config.Variables{
			"watch_id": config.StringVariable(watchID),
			"trigger":  config.StringVariable(trigger),
		},
		Check: resource.ComposeTestCheckFunc(
			resource.TestCheckResourceAttr(watchResourceName, "watch_id", watchID),
			resource.TestCheckResourceAttr(watchResourceName, "trigger", trigger),
		),
	}
	if expectUpdate {
		step.ConfigPlanChecks = resource.ConfigPlanChecks{
			PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(watchResourceName, plancheck.ResourceActionUpdate),
			},
		}
	}
	return step
}

// TestResourceWatch_triggerScheduleShorthand covers schedule triggers written
// in the shorthand form (a single value or object) that Elasticsearch stores
// as arrays, for every schedule type, and checks that real schedule changes
// are still planned.
func TestResourceWatch_triggerScheduleShorthand(t *testing.T) {
	watchID := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceWatchDestroy,
		Steps: []resource.TestStep{
			watchTriggerStep(watchID, `{"schedule":{"daily":{"at":"00:30"}}}`, false),
			watchTriggerStep(watchID, `{"schedule":{"weekly":{"at":"17:00","on":"friday"}}}`, true),
			// A changed time and a changed day are real changes.
			watchTriggerStep(watchID, `{"schedule":{"weekly":{"at":"18:00","on":"friday"}}}`, true),
			watchTriggerStep(watchID, `{"schedule":{"weekly":{"at":"18:00","on":"monday"}}}`, true),
			watchTriggerStep(watchID, `{"schedule":{"weekly":{"at":["noon","12:00"],"on":"friday"}}}`, true),
			watchTriggerStep(watchID, `{"schedule":{"hourly":{"minute":30}}}`, true),
			watchTriggerStep(watchID, `{"schedule":{"monthly":{"at":"noon","on":"last_day"}}}`, true),
			watchTriggerStep(watchID, `{"schedule":{"yearly":{"at":"noon","in":"march","on":10}}}`, true),
			// Elasticsearch keeps daily times in the order written, so
			// reordering them is a real change.
			watchTriggerStep(watchID, `{"schedule":{"daily":{"at":["01:00","23:00"]}}}`, true),
			watchTriggerStep(watchID, `{"schedule":{"daily":{"at":["23:00","01:00"]}}}`, true),
		},
	})
}

// TestResourceWatch_triggerScheduleDefaults covers schedule fields left out
// or empty, which Elasticsearch fills with its defaults (midnight, minute 0,
// MON, day 1, JAN). Consecutive steps differ, so each one is applied.
func TestResourceWatch_triggerScheduleDefaults(t *testing.T) {
	watchID := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceWatchDestroy,
		Steps: []resource.TestStep{
			watchTriggerStep(watchID, `{"schedule":{"daily":{}}}`, false),
			watchTriggerStep(watchID, `{"schedule":{"hourly":{}}}`, true),
			watchTriggerStep(watchID, `{"schedule":{"daily":{"at":[]}}}`, true),
			watchTriggerStep(watchID, `{"schedule":{"weekly":{"on":"friday"}}}`, true),
			watchTriggerStep(watchID, `{"schedule":{"weekly":{"at":"17:00"}}}`, true),
			watchTriggerStep(watchID, `{"schedule":{"monthly":{"on":15}}}`, true),
			watchTriggerStep(watchID, `{"schedule":{"yearly":{}}}`, true),
			watchTriggerStep(watchID, `{"schedule":{"weekly":[]}}`, true),
			watchTriggerStep(watchID, `{"schedule":{"monthly":[]}}`, true),
			watchTriggerStep(watchID, `{"schedule":{"yearly":[]}}`, true),
		},
	})
}

func checkResourceWatchDestroy(s *terraform.State) error {
	client, err := clients.NewAcceptanceTestingElasticsearchScopedClient()
	if err != nil {
		return err
	}

	for _, rs := range s.RootModule().Resources {
		if rs.Type != "elasticstack_elasticsearch_watch" {
			continue
		}
		compID, idDiags := clients.CompositeIDFromStr(rs.Primary.ID)
		if idDiags.HasError() {
			return fmt.Errorf("failed to parse resource ID: %v", idDiags)
		}

		typedClient := client.GetESClient()

		_, err = typedClient.Watcher.GetWatch(compID.ResourceID).Do(context.Background())
		if err != nil {
			if esclient.IsNotFoundElasticsearchError(err) {
				continue
			}
			return err
		}
		return fmt.Errorf("watch (%s) still exists", compID.ResourceID)
	}
	return nil
}

// TestAccResourceWatch_webhookObjectBody reproduces #5576: Elasticsearch adds
// lang and options to an object webhook body, which must not cause a
// "inconsistent result after apply" error on actions.
func TestAccResourceWatch_webhookObjectBody(t *testing.T) {
	watchID := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceWatchDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables:          config.Variables{"watch_id": config.StringVariable(watchID)},
				Check: resource.ComposeTestCheckFunc(
					resource.TestMatchResourceAttr(watchResourceName, "actions", regexp.MustCompile(`acc-body-secret-1b2c`)),
				),
			},
		},
	})
}
