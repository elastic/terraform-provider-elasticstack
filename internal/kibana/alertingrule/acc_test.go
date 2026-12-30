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

package alertingrule_test

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/elastic/terraform-provider-elasticstack/internal/acctest"
	"github.com/elastic/terraform-provider-elasticstack/internal/acctest/checks"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients"
	kibanaoapi "github.com/elastic/terraform-provider-elasticstack/internal/clients/kibanaoapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/versionutils"
	"github.com/google/uuid"
	"github.com/hashicorp/go-version"
	"github.com/hashicorp/terraform-plugin-testing/config"
	sdkacctest "github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

const (
	alertingRuleActionParamsDefault = `{"documents":[{"message":"{{context.message}}","rule_id":"{{rule.id}}","rule_name":"{{rule.name}}"}]}`
	alertingRuleActionParamsUpdated = `{"documents":[{"message":"{{context.message}} 3","rule_id":"{{rule.id}} 1","rule_name":"{{rule.name}} 2"}]}`
)

func TestMain(m *testing.M) {
	originalAPIKey, hadAPIKey := os.LookupEnv("KIBANA_API_KEY")
	if err := os.Setenv("KIBANA_API_KEY", ""); err != nil {
		panic(err)
	}

	exitCode := m.Run()

	if hadAPIKey {
		if err := os.Setenv("KIBANA_API_KEY", originalAPIKey); err != nil {
			panic(err)
		}
	} else if err := os.Unsetenv("KIBANA_API_KEY"); err != nil {
		panic(err)
	}

	os.Exit(exitCode)
}

func TestAccResourceAlertingRule(t *testing.T) {
	minSupportedFrequencyVersion := version.Must(version.NewSemver("8.7.0"))
	minSupportedAlertsFilterVersion := version.Must(version.NewSemver("8.9.0"))
	minSupportedAlertDelayVersion := version.Must(version.NewSemver("8.13.0"))

	ruleName := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)
	ruleIDMain := uuid.New().String()
	ruleIDLogs := uuid.New().String()
	ruleIDNoFreq := uuid.New().String()
	ruleIDDefaultGroup := uuid.New().String()

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceAlertingRuleDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"name":    config.StringVariable(ruleName),
					"rule_id": config.StringVariable(ruleIDMain),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "name", ruleName),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "rule_id", ruleIDMain),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "consumer", "alerts"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "notify_when", "onActiveAlert"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "rule_type_id", ".index-threshold"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "interval", "1m"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "enabled", "true"),
					resource.TestCheckResourceAttrSet("elasticstack_kibana_alerting_rule.test_rule", "scheduled_task_id"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "space_id", "default"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "id", "default/"+ruleIDMain),
				),
			},
			// ImportState testing
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ResourceName:             "elasticstack_kibana_alerting_rule.test_rule",
				ImportState:              true,
				ImportStateVerify:        true,
				// notify_when may not be returned by the API in newer versions where it's deprecated
				ImportStateVerifyIgnore: []string{"notify_when"},
				ConfigDirectory:         acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"name":    config.StringVariable(ruleName),
					"rule_id": config.StringVariable(ruleIDMain),
				},
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables: config.Variables{
					"name":    config.StringVariable(fmt.Sprintf("Updated %s", ruleName)),
					"rule_id": config.StringVariable(ruleIDMain),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "name", fmt.Sprintf("Updated %s", ruleName)),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "rule_id", ruleIDMain),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "consumer", "alerts"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "notify_when", "onActiveAlert"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "rule_type_id", ".index-threshold"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "interval", "1d"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "enabled", "false"),
					resource.TestCheckTypeSetElemAttr("elasticstack_kibana_alerting_rule.test_rule", "tags.*", "first"),
					resource.TestCheckTypeSetElemAttr("elasticstack_kibana_alerting_rule.test_rule", "tags.*", "second"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("remove_tags"),
				ConfigVariables: config.Variables{
					"name":    config.StringVariable(ruleName),
					"rule_id": config.StringVariable(ruleIDMain),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "tags.#", "0"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(minSupportedFrequencyVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("frequency_create"),
				ConfigVariables: config.Variables{
					"name":    config.StringVariable(ruleName),
					"rule_id": config.StringVariable(ruleIDMain),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "name", ruleName),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "rule_id", ruleIDMain),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "consumer", "alerts"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "rule_type_id", ".index-threshold"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "interval", "1m"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "enabled", "true"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.group", "threshold met"),
					resource.TestCheckResourceAttr(
						"elasticstack_kibana_alerting_rule.test_rule",
						"actions.0.params",
						alertingRuleActionParamsDefault,
					),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.frequency.summary", "true"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.frequency.notify_when", "onActionGroupChange"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.frequency.throttle", "10m"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(minSupportedFrequencyVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("frequency_update"),
				ConfigVariables: config.Variables{
					"name":    config.StringVariable(fmt.Sprintf("Updated %s", ruleName)),
					"rule_id": config.StringVariable(ruleIDMain),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "name", fmt.Sprintf("Updated %s", ruleName)),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "rule_id", ruleIDMain),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "consumer", "alerts"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "rule_type_id", ".index-threshold"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "interval", "10m"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "enabled", "false"),
					resource.TestCheckTypeSetElemAttr("elasticstack_kibana_alerting_rule.test_rule", "tags.*", "first"),
					resource.TestCheckTypeSetElemAttr("elasticstack_kibana_alerting_rule.test_rule", "tags.*", "second"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.group", "threshold met"),
					resource.TestCheckResourceAttr(
						"elasticstack_kibana_alerting_rule.test_rule",
						"actions.0.params",
						alertingRuleActionParamsUpdated,
					),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.frequency.summary", "false"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.frequency.notify_when", "onActiveAlert"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.frequency.throttle", "2h"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(minSupportedAlertsFilterVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("alerts_filter_create"),
				ConfigVariables: config.Variables{
					"name":    config.StringVariable(ruleName),
					"rule_id": config.StringVariable(ruleIDLogs),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "name", ruleName),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "rule_id", ruleIDLogs),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "consumer", "alerts"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "rule_type_id", "logs.alert.document.count"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "interval", "1m"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "enabled", "true"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.group", "logs.threshold.fired"),
					resource.TestCheckResourceAttr(
						"elasticstack_kibana_alerting_rule.test_rule",
						"actions.0.params",
						alertingRuleActionParamsDefault,
					),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.frequency.summary", "true"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.frequency.notify_when", "onActionGroupChange"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.frequency.throttle", "10m"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.alerts_filter.timeframe.days.0", "1"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.alerts_filter.timeframe.days.1", "2"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.alerts_filter.timeframe.days.2", "3"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.alerts_filter.timeframe.timezone", "Africa/Accra"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.alerts_filter.timeframe.hours_start", "01:00"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.alerts_filter.timeframe.hours_end", "07:00"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(minSupportedAlertsFilterVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("alerts_filter_update"),
				ConfigVariables: config.Variables{
					"name":    config.StringVariable(ruleName),
					"rule_id": config.StringVariable(ruleIDLogs),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "name", ruleName),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "rule_id", ruleIDLogs),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "consumer", "alerts"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "rule_type_id", "logs.alert.document.count"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "interval", "1m"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "enabled", "true"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.group", "logs.threshold.fired"),
					resource.TestCheckResourceAttr(
						"elasticstack_kibana_alerting_rule.test_rule",
						"actions.0.params",
						alertingRuleActionParamsDefault,
					),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.frequency.summary", "true"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.frequency.notify_when", "onActionGroupChange"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.frequency.throttle", "10m"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.alerts_filter.kql", `kibana.alert.action_group: "slo.burnRate.alert"`),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(minSupportedAlertsFilterVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("alerts_filter_kql_update"),
				ConfigVariables: config.Variables{
					"name":    config.StringVariable(ruleName),
					"rule_id": config.StringVariable(ruleIDLogs),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "name", ruleName),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "rule_id", ruleIDLogs),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.group", "logs.threshold.fired"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.alerts_filter.kql", `kibana.alert.action_group: "slo.burnRate.high"`),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(minSupportedAlertsFilterVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("alerts_filter_timeframe_update"),
				ConfigVariables: config.Variables{
					"name":    config.StringVariable(ruleName),
					"rule_id": config.StringVariable(ruleIDLogs),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "name", ruleName),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "rule_id", ruleIDLogs),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.group", "logs.threshold.fired"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.alerts_filter.timeframe.days.0", "1"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.alerts_filter.timeframe.timezone", "Africa/Accra"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.alerts_filter.timeframe.hours_start", "02:30"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.alerts_filter.timeframe.hours_end", "07:00"),
					resource.TestCheckNoResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.alerts_filter.kql"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(minSupportedAlertDelayVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("alert_delay_create"),
				ConfigVariables: config.Variables{
					"name":    config.StringVariable(ruleName),
					"rule_id": config.StringVariable(ruleIDLogs),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "name", ruleName),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "rule_id", ruleIDLogs),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "consumer", "alerts"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "rule_type_id", ".index-threshold"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "interval", "1m"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "enabled", "true"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.group", "threshold met"),
					resource.TestCheckResourceAttr(
						"elasticstack_kibana_alerting_rule.test_rule",
						"actions.0.params",
						alertingRuleActionParamsDefault,
					),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.frequency.summary", "true"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.frequency.notify_when", "onActionGroupChange"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.frequency.throttle", "10m"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "alert_delay", "4"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(minSupportedAlertDelayVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("alert_delay_update"),
				ConfigVariables: config.Variables{
					"name":    config.StringVariable(ruleName),
					"rule_id": config.StringVariable(ruleIDLogs),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "name", ruleName),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "rule_id", ruleIDLogs),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "consumer", "alerts"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "rule_type_id", ".index-threshold"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "interval", "1m"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "enabled", "true"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.group", "threshold met"),
					resource.TestCheckResourceAttr(
						"elasticstack_kibana_alerting_rule.test_rule",
						"actions.0.params",
						alertingRuleActionParamsDefault,
					),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.frequency.summary", "true"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.frequency.notify_when", "onActionGroupChange"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.frequency.throttle", "10m"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "alert_delay", "10"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("actions_no_frequency_create"),
				ConfigVariables: config.Variables{
					"name":    config.StringVariable(ruleName),
					"rule_id": config.StringVariable(ruleIDNoFreq),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "name", ruleName),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "rule_id", ruleIDNoFreq),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "consumer", "alerts"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "notify_when", "onActionGroupChange"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "rule_type_id", ".index-threshold"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "interval", "1m"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "enabled", "true"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.group", "threshold met"),
					resource.TestCheckResourceAttr(
						"elasticstack_kibana_alerting_rule.test_rule",
						"actions.0.params",
						alertingRuleActionParamsDefault,
					),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.1.group", "recovered"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.1.params", `{"documents":[{"message":"Recovered","rule_id":"{{rule.id}}","rule_name":"{{rule.name}}"}]}`),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(minSupportedFrequencyVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("actions_default_group"),
				ConfigVariables: config.Variables{
					"name":    config.StringVariable(ruleName),
					"rule_id": config.StringVariable(ruleIDDefaultGroup),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "rule_id", ruleIDDefaultGroup),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "enabled", "true"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.#", "1"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.group", "default"),
				),
			},
		},
	})
}

func TestAccResourceAlertingRuleInSpace(t *testing.T) {
	ruleName := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)
	ruleID := uuid.New().String()
	spaceID := "test-" + strings.ToLower(sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum))

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceAlertingRuleDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("in_space"),
				ConfigVariables: config.Variables{
					"name":     config.StringVariable(ruleName),
					"rule_id":  config.StringVariable(ruleID),
					"space_id": config.StringVariable(spaceID),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "name", ruleName),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "rule_id", ruleID),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "space_id", spaceID),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "id", spaceID+"/"+ruleID),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ResourceName:             "elasticstack_kibana_alerting_rule.test_rule",
				ImportState:              true,
				ImportStateVerify:        true,
				ImportStateVerifyIgnore:  []string{"notify_when"},
				ConfigDirectory:          acctest.NamedTestCaseDirectory("in_space"),
				ConfigVariables: config.Variables{
					"name":     config.StringVariable(ruleName),
					"rule_id":  config.StringVariable(ruleID),
					"space_id": config.StringVariable(spaceID),
				},
			},
		},
	})
}

func TestAccResourceAlertingRuleParamsLifecycle(t *testing.T) {

	ruleName := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)
	ruleID := uuid.New().String()

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceAlertingRuleDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create_explicit"),
				ConfigVariables: config.Variables{
					"name":    config.StringVariable(ruleName),
					"rule_id": config.StringVariable(ruleID),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "name", ruleName),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "rule_id", ruleID),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "rule_type_id", ".index-threshold"),
					testCheckAlertingRuleAPIParamStringEquals("elasticstack_kibana_alerting_rule.test_rule", "aggType", "avg"),
					testCheckAlertingRuleAPIParamStringEquals("elasticstack_kibana_alerting_rule.test_rule", "aggField", "version"),
					// Kibana injects groupBy="all" even when config omits it.
					testCheckAlertingRuleAPIParamStringEquals("elasticstack_kibana_alerting_rule.test_rule", "groupBy", "all"),
					testCheckAlertingRuleStateParamsMissingKeys("elasticstack_kibana_alerting_rule.test_rule", "groupBy"),
					testCheckAlertingRuleStateParamsHasKeys(
						"elasticstack_kibana_alerting_rule.test_rule",
						"aggType",
						"aggField",
						"timeWindowSize",
						"timeWindowUnit",
						"threshold",
						"thresholdComparator",
						"index",
						"timeField",
					),
					testCheckAlertingRuleStateParamsOnlyKeys(
						"elasticstack_kibana_alerting_rule.test_rule",
						"aggType",
						"aggField",
						"timeWindowSize",
						"timeWindowUnit",
						"threshold",
						"thresholdComparator",
						"index",
						"timeField",
					),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("remove_aggtype"),
				ConfigVariables: config.Variables{
					"name":    config.StringVariable(ruleName),
					"rule_id": config.StringVariable(ruleID),
				},
				Check: resource.ComposeTestCheckFunc(
					// When aggType/aggField are removed from config, Kibana should revert to its defaults.
					testCheckAlertingRuleAPIParamStringEquals("elasticstack_kibana_alerting_rule.test_rule", "aggType", "count"),
					testCheckAlertingRuleAPIParamAbsentOrEmpty("elasticstack_kibana_alerting_rule.test_rule", "aggField"),
					testCheckAlertingRuleAPIParamStringEquals("elasticstack_kibana_alerting_rule.test_rule", "groupBy", "all"),
					testCheckAlertingRuleStateParamsMissingKeys("elasticstack_kibana_alerting_rule.test_rule", "aggType", "aggField", "groupBy"),
					testCheckAlertingRuleStateParamsHasKeys(
						"elasticstack_kibana_alerting_rule.test_rule",
						"timeWindowSize",
						"timeWindowUnit",
						"threshold",
						"thresholdComparator",
						"index",
						"timeField",
					),
					testCheckAlertingRuleStateParamsOnlyKeys(
						"elasticstack_kibana_alerting_rule.test_rule",
						"timeWindowSize",
						"timeWindowUnit",
						"threshold",
						"thresholdComparator",
						"index",
						"timeField",
					),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("add_aggtype"),
				ConfigVariables: config.Variables{
					"name":    config.StringVariable(ruleName),
					"rule_id": config.StringVariable(ruleID),
				},
				Check: resource.ComposeTestCheckFunc(
					testCheckAlertingRuleAPIParamStringEquals("elasticstack_kibana_alerting_rule.test_rule", "aggType", "avg"),
					testCheckAlertingRuleAPIParamStringEquals("elasticstack_kibana_alerting_rule.test_rule", "aggField", "version"),
					testCheckAlertingRuleAPIParamStringEquals("elasticstack_kibana_alerting_rule.test_rule", "groupBy", "all"),
					testCheckAlertingRuleStateParamsMissingKeys("elasticstack_kibana_alerting_rule.test_rule", "groupBy"),
					testCheckAlertingRuleStateParamsHasKeys(
						"elasticstack_kibana_alerting_rule.test_rule",
						"aggType",
						"aggField",
						"timeWindowSize",
						"timeWindowUnit",
						"threshold",
						"thresholdComparator",
						"index",
						"timeField",
					),
					testCheckAlertingRuleStateParamsOnlyKeys(
						"elasticstack_kibana_alerting_rule.test_rule",
						"aggType",
						"aggField",
						"timeWindowSize",
						"timeWindowUnit",
						"threshold",
						"thresholdComparator",
						"index",
						"timeField",
					),
				),
			},
		},
	})
}

func TestAccResourceAlertingRuleEnabledFalseOnCreate(t *testing.T) {

	ruleName := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)
	ruleID := uuid.New().String()

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceAlertingRuleDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"name":    config.StringVariable(ruleName),
					"rule_id": config.StringVariable(ruleID),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule_disabled", "name", ruleName),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule_disabled", "rule_id", ruleID),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule_disabled", "consumer", "alerts"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule_disabled", "rule_type_id", ".index-threshold"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule_disabled", "interval", "1m"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule_disabled", "enabled", "false"),
				),
			},
		},
	})
}

// TestAccResourceAlertingRuleEnabledTransitions covers REQ-054: scheduled_task_id
// must plan as unknown when enabled changes, and must stay known when it does not.
func TestAccResourceAlertingRuleEnabledTransitions(t *testing.T) {
	vars := config.Variables{
		"name":    config.StringVariable(sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)),
		"rule_id": config.StringVariable(uuid.New().String()),
	}

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceAlertingRuleDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables:          vars,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule_disabled", "enabled", "false"),
					resource.TestCheckNoResourceAttr("elasticstack_kibana_alerting_rule.test_rule_disabled", "scheduled_task_id"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("enable"),
				ConfigVariables:          vars,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectUnknownValue("elasticstack_kibana_alerting_rule.test_rule_disabled", tfjsonpath.New("scheduled_task_id")),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule_disabled", "enabled", "true"),
					resource.TestCheckResourceAttrSet("elasticstack_kibana_alerting_rule.test_rule_disabled", "scheduled_task_id"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("enable_omitted"),
				ConfigVariables:          vars,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule_disabled", "enabled", "true"),
					resource.TestCheckResourceAttrSet("elasticstack_kibana_alerting_rule.test_rule_disabled", "scheduled_task_id"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("disable"),
				ConfigVariables:          vars,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectUnknownValue("elasticstack_kibana_alerting_rule.test_rule_disabled", tfjsonpath.New("scheduled_task_id")),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule_disabled", "enabled", "false"),
				),
			},
		},
	})
}

// TestAccResourceAlertingRuleEnableViaOmission covers REQ-054 when the transition
// to enabled happens by dropping the enabled attribute so the default (true) applies.
func TestAccResourceAlertingRuleEnableViaOmission(t *testing.T) {
	vars := config.Variables{
		"name":    config.StringVariable(sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)),
		"rule_id": config.StringVariable(uuid.New().String()),
	}

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceAlertingRuleDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables:          vars,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule_disabled", "enabled", "false"),
					resource.TestCheckNoResourceAttr("elasticstack_kibana_alerting_rule.test_rule_disabled", "scheduled_task_id"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("enable_via_omission"),
				ConfigVariables:          vars,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectUnknownValue("elasticstack_kibana_alerting_rule.test_rule_disabled", tfjsonpath.New("scheduled_task_id")),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule_disabled", "enabled", "true"),
					resource.TestCheckResourceAttrSet("elasticstack_kibana_alerting_rule.test_rule_disabled", "scheduled_task_id"),
				),
			},
		},
	})
}

// TestAccResourceAlertingRuleCustomThreshold validates the default discriminator
// validation path end-to-end for observability.rules.custom_threshold (REQ-018,
// REQ-051). This is the primary motivating rule type from issue #940.
func TestAccResourceAlertingRuleCustomThreshold(t *testing.T) {
	minSupportedVersion := version.Must(version.NewSemver("8.15.0"))

	ruleName := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceAlertingRuleDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(minSupportedVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"name": config.StringVariable(ruleName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.custom_threshold", "name", ruleName),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.custom_threshold", "rule_type_id", "observability.rules.custom_threshold"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.custom_threshold", "consumer", "logs"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.custom_threshold", "interval", "1m"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.custom_threshold", "enabled", "false"),
				),
			},
		},
	})
}

func TestAccResourceAlertingRuleInconsistentParams(t *testing.T) {
	minSupportedVersion := version.Must(version.NewSemver("8.13.0"))

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceAlertingRuleDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(minSupportedVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("inconsistent_params"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.kafka_error_alert", "name", "[Motel Services] Kafka Error Rate"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.kafka_error_alert", "consumer", "infrastructure"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.kafka_error_alert", "rule_type_id", ".es-query"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.kafka_error_alert", "interval", "1m"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.kafka_error_alert", "enabled", "true"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.kafka_error_alert", "alert_delay", "2"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.kafka_error_alert", "actions.#", "2"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(minSupportedVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("inconsistent_params"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.kafka_error_alert", "actions.#", "2"),
				),
			},
		},
	})
}

//go:embed testdata/TestAccResourceAlertingRuleFromSDK/create/main.tf
var testAccResourceAlertingRuleFromSDKCreateConfig string

func TestAccResourceAlertingRuleFromSDK(t *testing.T) {

	ruleName := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)
	ruleID := uuid.New().String()

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceAlertingRuleDestroy,
		Steps: []resource.TestStep{
			{
				// Create the alerting rule with the last provider version where it was built on the SDK
				ExternalProviders: map[string]resource.ExternalProvider{
					"elasticstack": {
						Source:            "elastic/elasticstack",
						VersionConstraint: "0.13.1",
					},
				},
				Config: testAccResourceAlertingRuleFromSDKCreateConfig,
				ConfigVariables: config.Variables{
					"name":    config.StringVariable(ruleName),
					"rule_id": config.StringVariable(ruleID),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "name", ruleName),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "rule_id", ruleID),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "consumer", "alerts"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "rule_type_id", ".index-threshold"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "interval", "1m"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "enabled", "true"),
				),
			},
			{
				// Upgrade to current PFW provider
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"name":    config.StringVariable(ruleName),
					"rule_id": config.StringVariable(ruleID),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "name", ruleName),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "rule_id", ruleID),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "consumer", "alerts"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "rule_type_id", ".index-threshold"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "interval", "1m"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "enabled", "true"),
				),
			},
		},
	})
}

func TestAccResourceAlertingRuleAlertDelay(t *testing.T) {
	minSupportedVersion := version.Must(version.NewSemver("8.13.0"))

	ruleName := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceAlertingRuleDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(minSupportedVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"name": config.StringVariable(ruleName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.autoops_service_crashloopbackoff", "name", ruleName),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.autoops_service_crashloopbackoff", "consumer", "alerts"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.autoops_service_crashloopbackoff", "rule_type_id", ".es-query"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.autoops_service_crashloopbackoff", "interval", "1m"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.autoops_service_crashloopbackoff", "enabled", "true"),
					resource.TestCheckTypeSetElemAttr("elasticstack_kibana_alerting_rule.autoops_service_crashloopbackoff", "tags.*", "autoops"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.autoops_service_crashloopbackoff", "alert_delay", "1"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(minSupportedVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables: config.Variables{
					"name": config.StringVariable(ruleName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.autoops_service_crashloopbackoff", "name", ruleName),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.autoops_service_crashloopbackoff", "consumer", "alerts"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.autoops_service_crashloopbackoff", "rule_type_id", ".es-query"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.autoops_service_crashloopbackoff", "interval", "1m"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.autoops_service_crashloopbackoff", "enabled", "true"),
					resource.TestCheckTypeSetElemAttr("elasticstack_kibana_alerting_rule.autoops_service_crashloopbackoff", "tags.*", "autoops"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.autoops_service_crashloopbackoff", "alert_delay", "1"),
				),
			},
		},
	})
}

func TestAccResourceAlertingRuleFlapping(t *testing.T) {
	minSupportedFlappingVersion := version.Must(version.NewSemver("8.16.0"))

	ruleName := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)
	ruleID := uuid.New().String()

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceAlertingRuleDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(minSupportedFlappingVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"name":    config.StringVariable(ruleName),
					"rule_id": config.StringVariable(ruleID),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "name", ruleName),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "rule_type_id", ".index-threshold"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "flapping.look_back_window", "10"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "flapping.status_change_threshold", "3"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(minSupportedFlappingVersion),
				ResourceName:             "elasticstack_kibana_alerting_rule.test_rule",
				ImportState:              true,
				ImportStateVerify:        true,
				ImportStateVerifyIgnore:  []string{"notify_when"},
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"name":    config.StringVariable(ruleName),
					"rule_id": config.StringVariable(ruleID),
				},
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(minSupportedFlappingVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables: config.Variables{
					"name":    config.StringVariable(ruleName),
					"rule_id": config.StringVariable(ruleID),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "name", ruleName),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "flapping.look_back_window", "20"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "flapping.status_change_threshold", "5"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(minSupportedFlappingVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("no_flapping"),
				ConfigVariables: config.Variables{
					"name":    config.StringVariable(ruleName),
					"rule_id": config.StringVariable(ruleID),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "name", ruleName),
					// Omitting flapping on update does not clear it in Kibana; refresh repopulates state from the API.
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "flapping.look_back_window", "20"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "flapping.status_change_threshold", "5"),
				),
			},
		},
	})
}

func TestAccResourceAlertingRuleInvestigationGuide(t *testing.T) {
	minSupportedArtifactsVersion := version.Must(version.NewSemver("9.1.0"))
	// Kibana only returns artifacts from the GET API starting 9.5.0
	// (elastic/kibana#247279). Steps that assert an API round-trip (blob
	// normalisation, import) are gated at this version; write-side steps stay at
	// 9.1.0.
	minReadBackVersion := version.Must(version.NewSemver("9.5.0"))

	ruleName := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)
	ruleID := uuid.New().String()

	// Prepare a file used by the content_path step and mutate it between steps
	// to exercise checksum drift detection.
	guideFile := filepath.Join(t.TempDir(), "investigation_guide.md")
	guideBodyInitial := "# Investigation Guide\nInitial file content."
	guideBodyEdited := "# Investigation Guide\nEdited file content."
	sha256Hex := func(body string) string {
		sum := sha256.Sum256([]byte(body))
		return hex.EncodeToString(sum[:])
	}
	writeGuide := func(t *testing.T, body string) {
		t.Helper()
		if err := os.WriteFile(guideFile, []byte(body), 0o600); err != nil {
			t.Fatalf("failed to write guide file: %s", err)
		}
	}
	writeGuide(t, guideBodyInitial)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceAlertingRuleDestroy,
		Steps: []resource.TestStep{
			// Inline content: create.
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(minSupportedArtifactsVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("content_create"),
				ConfigVariables: config.Variables{
					"name":    config.StringVariable(ruleName),
					"rule_id": config.StringVariable(ruleID),
					"content": config.StringVariable("# Runbook\nInitial inline guide."),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "artifacts.investigation_guide.content", "# Runbook\nInitial inline guide."),
					resource.TestCheckNoResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "artifacts.investigation_guide.content_path"),
				),
			},
			// Blob-normalisation probe (Kibana 9.5.0+): confirms Kibana stores/returns
			// the investigation-guide blob verbatim. If this fails, normalise in the read
			// path (or treat the blob as opaque) to avoid perpetual drift for
			// inline-content users. Only meaningful where GET returns artifacts, so the
			// asserted round-trip actually exercises the stored value rather than state
			// preservation.
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(minReadBackVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("content_create"),
				ConfigVariables: config.Variables{
					"name":    config.StringVariable(ruleName),
					"rule_id": config.StringVariable(ruleID),
					"content": config.StringVariable("# Runbook\r\nStep 1.\n"),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "artifacts.investigation_guide.content", "# Runbook\r\nStep 1.\n"),
				),
			},
			// Inline content: update the text.
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(minSupportedArtifactsVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("content_create"),
				ConfigVariables: config.Variables{
					"name":    config.StringVariable(ruleName),
					"rule_id": config.StringVariable(ruleID),
					"content": config.StringVariable("# Runbook\nUpdated inline guide."),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "artifacts.investigation_guide.content", "# Runbook\nUpdated inline guide."),
				),
			},
			// Import (Kibana 9.5.0+, elastic/kibana#247279): import starts from an empty
			// model, so this is the flow that actually proves the GET round-trip for
			// inline content (the inline assertions above also pass on 9.1-9.4 from state
			// preservation). Placed after the inline steps so the prior state is inline
			// content (a content_path prior state would not match, since GET returns the
			// blob as content, not a path).
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(minReadBackVersion),
				ResourceName:             "elasticstack_kibana_alerting_rule.test_rule",
				ImportState:              true,
				ImportStateVerify:        true,
				ImportStateVerifyIgnore:  []string{"notify_when"},
				ConfigDirectory:          acctest.NamedTestCaseDirectory("content_create"),
				ConfigVariables: config.Variables{
					"name":    config.StringVariable(ruleName),
					"rule_id": config.StringVariable(ruleID),
					"content": config.StringVariable("# Runbook\nUpdated inline guide."),
				},
			},
			// File-based content: switch to content_path; checksum should match the file digest.
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(minSupportedArtifactsVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("content_path_create"),
				ConfigVariables: config.Variables{
					"name":         config.StringVariable(ruleName),
					"rule_id":      config.StringVariable(ruleID),
					"content_path": config.StringVariable(guideFile),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "artifacts.investigation_guide.content_path", guideFile),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "artifacts.investigation_guide.checksum", sha256Hex(guideBodyInitial)),
					resource.TestCheckNoResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "artifacts.investigation_guide.content"),
				),
			},
			// Mutate the file out-of-band, then assert a non-empty plan is produced
			// and the recorded checksum updates to the new digest.
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(minSupportedArtifactsVersion),
				PreConfig:                func() { writeGuide(t, guideBodyEdited) },
				ConfigDirectory:          acctest.NamedTestCaseDirectory("content_path_create"),
				ConfigVariables: config.Variables{
					"name":         config.StringVariable(ruleName),
					"rule_id":      config.StringVariable(ruleID),
					"content_path": config.StringVariable(guideFile),
				},
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("elasticstack_kibana_alerting_rule.test_rule", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "artifacts.investigation_guide.checksum", sha256Hex(guideBodyEdited)),
				),
			},
			// Omit artifacts (9.5.0+): Optional+Computed+UseStateForUnknown must retain
			// prior state so read-after-write does not produce an inconsistent result
			// when Kibana GET returns the preserved guide (elastic/kibana#247279).
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(minReadBackVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("no_artifacts"),
				ConfigVariables: config.Variables{
					"name":    config.StringVariable(ruleName),
					"rule_id": config.StringVariable(ruleID),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "name", ruleName),
					// Omitting artifacts on update does not clear them; Terraform retains
					// the previous content_path source and checksum.
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "artifacts.investigation_guide.content_path", guideFile),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "artifacts.investigation_guide.checksum", sha256Hex(guideBodyEdited)),
					resource.TestCheckNoResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "artifacts.investigation_guide.content"),
				),
			},
		},
	})
}

func TestAccResourceAlertingRuleArtifactsDashboards(t *testing.T) {
	minSupportedArtifactsVersion := version.Must(version.NewSemver("9.1.0"))
	// Kibana only returns artifacts from GET starting 9.5.0 (elastic/kibana#247279).
	minReadBackVersion := version.Must(version.NewSemver("9.5.0"))

	ruleName := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)
	ruleID := uuid.New().String()

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceAlertingRuleDestroy,
		Steps: []resource.TestStep{
			// Create with two linked dashboards.
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(minSupportedArtifactsVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"name":          config.StringVariable(ruleName),
					"rule_id":       config.StringVariable(ruleID),
					"dashboard_ids": config.ListVariable(config.StringVariable("dashboard-a"), config.StringVariable("dashboard-b")),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "artifacts.dashboards.#", "2"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "artifacts.dashboards.0.id", "dashboard-a"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "artifacts.dashboards.1.id", "dashboard-b"),
				),
			},
			// Update the linked dashboards list (round-trip add/remove).
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(minSupportedArtifactsVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"name":          config.StringVariable(ruleName),
					"rule_id":       config.StringVariable(ruleID),
					"dashboard_ids": config.ListVariable(config.StringVariable("dashboard-c")),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "artifacts.dashboards.#", "1"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "artifacts.dashboards.0.id", "dashboard-c"),
				),
			},
			// Import (Kibana 9.5.0+): proves the GET round-trip for dashboards, which
			// starts from an empty model (the write steps above also pass on 9.1-9.4
			// via state preservation).
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(minReadBackVersion),
				ResourceName:             "elasticstack_kibana_alerting_rule.test_rule",
				ImportState:              true,
				ImportStateVerify:        true,
				ImportStateVerifyIgnore:  []string{"notify_when"},
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"name":          config.StringVariable(ruleName),
					"rule_id":       config.StringVariable(ruleID),
					"dashboard_ids": config.ListVariable(config.StringVariable("dashboard-c")),
				},
			},
		},
	})
}

func TestAccResourceAlertingRuleFlappingEnabled(t *testing.T) {
	minSupportedFlappingEnabledVersion := version.Must(version.NewSemver("9.3.0"))

	ruleName := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)
	ruleID := uuid.New().String()

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceAlertingRuleDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(minSupportedFlappingEnabledVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"name":    config.StringVariable(ruleName),
					"rule_id": config.StringVariable(ruleID),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "name", ruleName),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "rule_type_id", ".index-threshold"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "flapping.look_back_window", "10"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "flapping.status_change_threshold", "3"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "flapping.enabled", "true"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(minSupportedFlappingEnabledVersion),
				ResourceName:             "elasticstack_kibana_alerting_rule.test_rule",
				ImportState:              true,
				ImportStateVerify:        true,
				ImportStateVerifyIgnore:  []string{"notify_when"},
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"name":    config.StringVariable(ruleName),
					"rule_id": config.StringVariable(ruleID),
				},
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(minSupportedFlappingEnabledVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables: config.Variables{
					"name":    config.StringVariable(ruleName),
					"rule_id": config.StringVariable(ruleID),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "name", ruleName),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "flapping.look_back_window", "20"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "flapping.status_change_threshold", "5"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "flapping.enabled", "false"),
				),
			},
		},
	})
}

// TestAccResourceAlertingRuleEsqlTermField verifies that the termField parameter
// is accepted for ESQL (.es-query with searchType=esqlQuery) alert rules and
// roundtrips cleanly without producing inconsistent state on re-apply.
func TestAccResourceAlertingRuleEsqlTermField(t *testing.T) {
	minSupportedVersion := version.Must(version.NewSemver("8.13.0"))

	ruleName := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceAlertingRuleDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(minSupportedVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"name": config.StringVariable(ruleName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.esql_term_field", "name", ruleName),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.esql_term_field", "rule_type_id", ".es-query"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.esql_term_field", "consumer", "alerts"),
					testCheckAlertingRuleAPIParamStringEquals("elasticstack_kibana_alerting_rule.esql_term_field", "termField", "rule.id"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(minSupportedVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"name": config.StringVariable(ruleName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.esql_term_field", "name", ruleName),
				),
			},
		},
	})
}

// TestAccResourceAlertingRuleFrequencyExclusivity asserts REQ-042: plan-time validation rejects
// combining rule-level notify_when or throttle with actions[*].frequency.
func TestAccResourceAlertingRuleFrequencyExclusivity(t *testing.T) {
	minSupportedFrequencyVersion := version.Must(version.NewSemver("8.7.0"))

	ruleName := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)
	ruleID := uuid.New().String()

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceAlertingRuleDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(minSupportedFrequencyVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("notify_when_with_frequency"),
				ConfigVariables: config.Variables{
					"name":    config.StringVariable(ruleName),
					"rule_id": config.StringVariable(ruleID),
				},
				ExpectError: regexp.MustCompile(`Cannot combine rule-level notify_when with actions\.frequency`),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(minSupportedFrequencyVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("throttle_with_frequency"),
				ConfigVariables: config.Variables{
					"name":    config.StringVariable(ruleName),
					"rule_id": config.StringVariable(ruleID),
				},
				ExpectError: regexp.MustCompile(`Cannot combine rule-level throttle with actions\.frequency`),
			},
		},
	})
}

func TestAccResourceAlertingRuleAutoRuleID(t *testing.T) {
	ruleName := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceAlertingRuleDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create_no_rule_id"),
				ConfigVariables: config.Variables{
					"name": config.StringVariable(ruleName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("elasticstack_kibana_alerting_rule.test_rule", "rule_id"),
					resource.TestCheckResourceAttrSet("elasticstack_kibana_alerting_rule.test_rule", "scheduled_task_id"),
				),
			},
		},
	})
}

func TestAccResourceAlertingRuleThrottle(t *testing.T) {
	// Step 3 introduces actions[*].frequency; per-action frequency is unsupported
	// below Kibana 8.6 (the provider rejects it with "notify_when is required
	// until v8.6"), and Kibana 8.6.x additionally enforces "rule-level notifyWhen
	// and throttle must both be defined or both be undefined" on PUT, which is
	// incompatible with the deprecated rule-level throttle that Kibana preserves
	// from the prior steps. The repo's other actions.frequency tests therefore
	// gate on 8.7+ (TestAccResourceAlertingRule frequency_* steps and
	// TestAccResourceAlertingRuleFrequencyExclusivity); apply the same floor to
	// step 3 here.
	minSupportedFrequencyVersion := version.Must(version.NewSemver("8.7.0"))

	ruleName := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)
	ruleID := uuid.New().String()

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceAlertingRuleDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("throttle_create"),
				ConfigVariables: config.Variables{
					"name":    config.StringVariable(ruleName),
					"rule_id": config.StringVariable(ruleID),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "throttle", "5m"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "notify_when", "onThrottleInterval"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("throttle_remove"),
				ConfigVariables: config.Variables{
					"name":    config.StringVariable(ruleName),
					"rule_id": config.StringVariable(ruleID),
				},
				Check: resource.ComposeTestCheckFunc(
					// Kibana preserves deprecated rule-level throttle on PUT even when
					// removed from config; it cannot be cleared via the API.
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "throttle", "5m"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "notify_when", "onActiveAlert"),
				),
			},
			{
				// Adding actions[*].frequency to a rule that previously had a
				// Kibana-preserved rule-level throttle must not surface a provider
				// inconsistency error or trip REQ-042's exclusivity validator on the
				// stale state value. The shared planmodifiers.StringSetUnknownIf
				// (driven by throttleShouldResetForActionFrequency) resets the
				// planned throttle back to unknown so it is not sent alongside
				// per-action frequency, and state resolves to whatever Kibana
				// returns. Gated on 8.7+ for the reasons documented above the
				// minSupportedFrequencyVersion declaration.
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(minSupportedFrequencyVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("throttle_then_action_frequency"),
				ConfigVariables: config.Variables{
					"name":    config.StringVariable(ruleName),
					"rule_id": config.StringVariable(ruleID),
				},
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectUnknownValue(
							"elasticstack_kibana_alerting_rule.test_rule",
							tfjsonpath.New("throttle"),
						),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.#", "1"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.frequency.notify_when", "onActionGroupChange"),
					resource.TestCheckResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "actions.0.frequency.throttle", "10m"),
				),
			},
		},
	})
}

func TestAccResourceAlertingRulePlanAfterExecution(t *testing.T) {
	ruleName := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)
	ruleID := uuid.New().String()
	configVars := config.Variables{
		"name":    config.StringVariable(ruleName),
		"rule_id": config.StringVariable(ruleID),
	}

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceAlertingRuleDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables:          configVars,
			},
			{
				PreConfig: func() {
					executeAlertingRuleSinceApply(t, clients.DefaultSpaceID, ruleID)
				},
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables:          configVars,
				PlanOnly:                 true,
			},
		},
	})
}

func executeAlertingRuleSinceApply(t *testing.T, spaceID, ruleID string) {
	t.Helper()

	client, err := clients.NewAcceptanceTestingKibanaScopedClient()
	if err != nil {
		t.Fatalf("kibana client: %v", err)
	}
	oapi := client.GetKibanaOapiClient()
	ctx := context.Background()

	before, diags := kibanaoapi.GetAlertingRule(ctx, oapi, spaceID, ruleID)
	if diags.HasError() || before == nil {
		t.Fatalf("get rule before execution: %v", diags)
	}
	var beforeExecution time.Time
	if before.ExecutionStatus.LastExecutionDate != nil {
		beforeExecution = *before.ExecutionStatus.LastExecutionDate
	}

	deadline := time.Now().Add(3 * time.Minute)
	for time.Now().Before(deadline) {
		rule, diags := kibanaoapi.GetAlertingRule(ctx, oapi, spaceID, ruleID)
		if diags.HasError() || rule == nil {
			t.Fatalf("get rule after execution: %v", diags)
		}
		executedAt := rule.ExecutionStatus.LastExecutionDate
		if executedAt != nil && executedAt.After(beforeExecution) {
			return
		}
		time.Sleep(2 * time.Second)
	}
	t.Fatal("Kibana did not execute the rule after the apply")
}

func TestAccResourceAlertingRulePriorStateDropsRemovedExecutionAttributes(t *testing.T) {
	ruleName := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)
	ruleID := uuid.New().String()
	workingDir := t.TempDir()
	configVars := config.Variables{
		"name":    config.StringVariable(ruleName),
		"rule_id": config.StringVariable(ruleID),
	}

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceAlertingRuleDestroy,
		WorkingDir:   workingDir,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables:          configVars,
			},
			{
				PreConfig: func() {
					injectPriorExecutionAttributes(t, workingDir)
				},
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables:          configVars,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckNoResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "last_execution_status"),
					resource.TestCheckNoResourceAttr("elasticstack_kibana_alerting_rule.test_rule", "last_execution_date"),
				),
			},
		},
	})
}

func injectPriorExecutionAttributes(t *testing.T, workingDir string) {
	t.Helper()

	matches, err := filepath.Glob(filepath.Join(workingDir, "work*", "terraform.tfstate"))
	if err != nil {
		t.Fatalf("find state: %v", err)
	}
	if len(matches) != 1 {
		t.Fatalf("expected one terraform.tfstate under %s, found %v", workingDir, matches)
	}

	raw, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatalf("read state: %v", err)
	}

	var state map[string]any
	if err := json.Unmarshal(raw, &state); err != nil {
		t.Fatalf("decode state: %v", err)
	}

	resources, ok := state["resources"].([]any)
	if !ok {
		t.Fatal("state has no resources")
	}

	injected := false
	for _, resourceAny := range resources {
		resource, ok := resourceAny.(map[string]any)
		if !ok || resource["type"] != "elasticstack_kibana_alerting_rule" {
			continue
		}
		instances, ok := resource["instances"].([]any)
		if !ok || len(instances) != 1 {
			t.Fatal("alerting rule state instance missing")
		}
		instance, ok := instances[0].(map[string]any)
		if !ok {
			t.Fatal("alerting rule state instance is not an object")
		}
		schemaVersion, ok := instance["schema_version"].(float64)
		if !ok || schemaVersion != 1 {
			t.Fatalf("schema_version = %v, want 1", instance["schema_version"])
		}
		attributes, ok := instance["attributes"].(map[string]any)
		if !ok {
			t.Fatal("alerting rule state attributes missing")
		}
		attributes["last_execution_status"] = "ok"
		attributes["last_execution_date"] = "2024-01-02 03:04:05.000 +0000 UTC"
		injected = true
	}
	if !injected {
		t.Fatal("alerting rule not found in state")
	}

	updated, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		t.Fatalf("encode state: %v", err)
	}
	if err := os.WriteFile(matches[0], append(updated, '\n'), 0o644); err != nil {
		t.Fatalf("write state: %v", err)
	}
}

func TestAccResourceAlertingRuleRemovedExecutionAttribute(t *testing.T) {
	ruleName := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)
	ruleID := uuid.New().String()

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceAlertingRuleDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("reference_status"),
				ConfigVariables: config.Variables{
					"name":    config.StringVariable(ruleName),
					"rule_id": config.StringVariable(ruleID),
				},
				PlanOnly: true,
				ExpectError: regexp.MustCompile(
					`(?s)This object has no argument, nested block, or exported attribute named\s+"last_execution_status"`,
				),
			},
		},
	})
}

var checkResourceAlertingRuleDestroy = checks.KibanaResourceDestroyCheckCompositeID(
	"elasticstack_kibana_alerting_rule",
	func(ctx context.Context, client *kibanaoapi.Client, spaceID, ruleID string) (bool, error) {
		rule, diags := kibanaoapi.GetAlertingRule(ctx, client, spaceID, ruleID)
		if diags.HasError() {
			return false, fmt.Errorf("Failed to get alerting rule: %v", diags)
		}
		return rule != nil, nil
	},
)

func testCheckAlertingRuleAPIParams(resourceName string, check func(params map[string]any) error) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("resource %q not found in state", resourceName)
		}

		compID, _ := clients.CompositeIDFromStr(rs.Primary.ID)

		client, err := clients.NewAcceptanceTestingKibanaScopedClient()
		if err != nil {
			return err
		}

		oapiClient := client.GetKibanaOapiClient()

		rule, diags := kibanaoapi.GetAlertingRule(context.Background(), oapiClient, compID.ClusterID, compID.ResourceID)
		if diags.HasError() {
			return fmt.Errorf("failed to get alerting rule: %v", diags)
		}
		if rule == nil {
			return fmt.Errorf("alerting rule (%s) not found", compID.ResourceID)
		}

		params := rule.Params
		if params == nil {
			params = map[string]any{}
		}
		return check(params)
	}
}

func testCheckAlertingRuleAPIParamStringEquals(resourceName, key, expected string) resource.TestCheckFunc {
	return testCheckAlertingRuleAPIParams(resourceName, func(params map[string]any) error {
		v, ok := params[key]
		if !ok {
			return fmt.Errorf("expected Kibana params to contain %q, but it was absent (params=%v)", key, params)
		}
		s, ok := v.(string)
		if !ok {
			return fmt.Errorf("expected Kibana params %q to be a string, got %T (%v)", key, v, v)
		}
		if s != expected {
			return fmt.Errorf("expected Kibana params %q to equal %q, got %q", key, expected, s)
		}
		return nil
	})
}

func testCheckAlertingRuleAPIParamAbsentOrEmpty(resourceName, key string) resource.TestCheckFunc {
	return testCheckAlertingRuleAPIParams(resourceName, func(params map[string]any) error {
		v, ok := params[key]
		if !ok {
			return nil
		}
		if s, ok := v.(string); ok && s == "" {
			return nil
		}
		return fmt.Errorf("expected Kibana params %q to be absent (or empty string), got %T (%v)", key, v, v)
	})
}

func testCheckAlertingRuleStateParamsMissingKeys(resourceName string, keys ...string) resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(resourceName, "params", func(value string) error {
		var params map[string]any
		if err := json.Unmarshal([]byte(value), &params); err != nil {
			return fmt.Errorf("failed to unmarshal Terraform state params: %w", err)
		}
		for _, key := range keys {
			if _, exists := params[key]; exists {
				return fmt.Errorf("expected Terraform state params to omit key %q (API-injected default), but it was present (params=%v)", key, params)
			}
		}
		return nil
	})
}

func testCheckAlertingRuleStateParamsHasKeys(resourceName string, keys ...string) resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(resourceName, "params", func(value string) error {
		var params map[string]any
		if err := json.Unmarshal([]byte(value), &params); err != nil {
			return fmt.Errorf("failed to unmarshal Terraform state params: %w", err)
		}
		for _, key := range keys {
			if _, exists := params[key]; !exists {
				return fmt.Errorf("expected Terraform state params to contain key %q, but it was absent (params=%v)", key, params)
			}
		}
		return nil
	})
}

func testCheckAlertingRuleStateParamsOnlyKeys(resourceName string, allowedKeys ...string) resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(resourceName, "params", func(value string) error {
		var params map[string]any
		if err := json.Unmarshal([]byte(value), &params); err != nil {
			return fmt.Errorf("failed to unmarshal Terraform state params: %w", err)
		}

		allowed := make(map[string]struct{}, len(allowedKeys))
		for _, k := range allowedKeys {
			allowed[k] = struct{}{}
		}

		for k := range params {
			if _, ok := allowed[k]; !ok {
				return fmt.Errorf("expected Terraform state params to contain only keys %v, but found unexpected key %q (params=%v)", allowedKeys, k, params)
			}
		}
		return nil
	})
}
