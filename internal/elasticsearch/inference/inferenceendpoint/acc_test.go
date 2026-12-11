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

package inferenceendpoint_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"testing"

	estypes "github.com/elastic/go-elasticsearch/v8/typedapi/types"
	"github.com/elastic/terraform-provider-elasticstack/internal/acctest"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients"
	esclient "github.com/elastic/terraform-provider-elasticstack/internal/clients/elasticsearch"
	"github.com/elastic/terraform-provider-elasticstack/internal/elasticsearch/inference/inferenceendpoint"
	"github.com/elastic/terraform-provider-elasticstack/internal/versionutils"
	"github.com/hashicorp/terraform-plugin-testing/config"
	sdkacctest "github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

const (
	defaultInferenceEndpointAPIKey = "test-openai-api-key"
	inferenceEndpointAPIKeyEnvVar  = "TF_ELASTICSTACK_TEST_OPENAI_API_KEY"
)

func inferenceEndpointTestAPIKey() (string, bool) {
	apiKey, ok := os.LookupEnv(inferenceEndpointAPIKeyEnvVar)
	if ok && apiKey != "" {
		return apiKey, false
	}

	return defaultInferenceEndpointAPIKey, true
}

func inferenceEndpointConfigVariables(inferenceID, apiKey string) config.Variables {
	return config.Variables{
		"inference_id": config.StringVariable(inferenceID),
		"api_key":      config.StringVariable(apiKey),
	}
}

func skipWhenUsingFakeInferenceEndpointAPIKey(usingFakeAPIKey bool) func() (bool, error) {
	return func() (bool, error) {
		return usingFakeAPIKey, nil
	}
}

// skipValidateAndStart sets xpack.inference.skip_validate_and_start=true so
// inference endpoint tests can run without a reachable upstream service, and
// resets it at the end of the test via t.Cleanup.
func skipValidateAndStart(t *testing.T) {
	t.Helper()

	apiClient, err := clients.NewAcceptanceTestingElasticsearchScopedClient()
	if err != nil {
		t.Fatalf("failed to create acceptance testing client: %v", err)
	}

	ctx := context.Background()
	if diags := esclient.PutSettings(ctx, apiClient, map[string]any{
		"persistent": map[string]any{"xpack.inference.skip_validate_and_start": true},
	}); diags.HasError() {
		t.Fatalf("failed to set xpack.inference.skip_validate_and_start: %v", diags)
	}

	t.Cleanup(func() {
		if diags := esclient.PutSettings(ctx, apiClient, map[string]any{
			"persistent": map[string]any{"xpack.inference.skip_validate_and_start": nil},
		}); diags.HasError() {
			t.Errorf("failed to reset xpack.inference.skip_validate_and_start: %v", diags)
		}
	})
}

func TestAccResourceInferenceEndpoint(t *testing.T) {
	skipFunc := versionutils.CheckIfVersionIsUnsupported(inferenceendpoint.MinSupportedVersion)
	if skip, err := skipFunc(); err != nil {
		t.Fatalf("failed to check version: %v", err)
	} else if skip {
		t.Skipf("Test requires Elasticsearch v%s or higher", inferenceendpoint.MinSupportedVersion)
	}

	inferenceID := fmt.Sprintf("test-inference-%s", sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum))
	apiKey, usingFakeAPIKey := inferenceEndpointTestAPIKey()
	skipIfUsingFakeAPIKey := skipWhenUsingFakeInferenceEndpointAPIKey(usingFakeAPIKey)

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t); skipValidateAndStart(t) },
		CheckDestroy: checkInferenceEndpointDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables:          inferenceEndpointConfigVariables(inferenceID, apiKey),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_inference_endpoint.test", "inference_id", inferenceID),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_inference_endpoint.test", "task_type", "completion"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_inference_endpoint.test", "service", "openai"),
					resource.TestCheckResourceAttrSet("elasticstack_elasticsearch_inference_endpoint.test", "id"),
					resource.TestCheckResourceAttrSet("elasticstack_elasticsearch_inference_endpoint.test", "service_settings"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables:          inferenceEndpointConfigVariables(inferenceID, apiKey),
				SkipFunc:                 skipIfUsingFakeAPIKey,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_inference_endpoint.test", "inference_id", inferenceID),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_inference_endpoint.test", "task_type", "completion"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_inference_endpoint.test", "service", "openai"),
					resource.TestCheckResourceAttrSet("elasticstack_elasticsearch_inference_endpoint.test", "service_settings"),
					checkInferenceEndpointRateLimit(inferenceID, 100),
				),
			},
			// Re-apply with no change should produce no diff.
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables:          inferenceEndpointConfigVariables(inferenceID, apiKey),
				SkipFunc:                 skipIfUsingFakeAPIKey,
				PlanOnly:                 true,
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables:          inferenceEndpointConfigVariables(inferenceID, apiKey),
				SkipFunc:                 skipIfUsingFakeAPIKey,
				ResourceName:             "elasticstack_elasticsearch_inference_endpoint.test",
				ImportState:              true,
				ImportStateVerify:        true,
				ImportStateVerifyIgnore:  []string{"service_settings"},
			},
		},
	})
}

func TestAccResourceInferenceEndpointRequiresReplace(t *testing.T) {
	skipFunc := versionutils.CheckIfVersionIsUnsupported(inferenceendpoint.MinSupportedVersion)
	if skip, err := skipFunc(); err != nil {
		t.Fatalf("failed to check version: %v", err)
	} else if skip {
		t.Skipf("Test requires Elasticsearch v%s or higher", inferenceendpoint.MinSupportedVersion)
	}

	inferenceID := fmt.Sprintf("test-inference-%s", sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum))
	apiKey, _ := inferenceEndpointTestAPIKey()

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t); skipValidateAndStart(t) },
		CheckDestroy: checkInferenceEndpointDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables:          inferenceEndpointConfigVariables(inferenceID, apiKey),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_inference_endpoint.test", "inference_id", inferenceID),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_inference_endpoint.test", "task_type", "completion"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_inference_endpoint.test", "service", "openai"),
				),
			},
			// Changing task_type must trigger a replacement, not an in-place update.
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("different_task_type"),
				ConfigVariables:          inferenceEndpointConfigVariables(inferenceID, apiKey),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(
							"elasticstack_elasticsearch_inference_endpoint.test",
							plancheck.ResourceActionReplace,
						),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_inference_endpoint.test", "inference_id", inferenceID),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_inference_endpoint.test", "task_type", "chat_completion"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_inference_endpoint.test", "service", "openai"),
				),
			},
		},
	})
}

// TestAccResourceInferenceEndpointTaskSettingsNoDrift verifies that server-applied
// defaults returned in task_settings do not cause perpetual plan drift.
func TestAccResourceInferenceEndpointTaskSettingsNoDrift(t *testing.T) {
	skipFunc := versionutils.CheckIfVersionIsUnsupported(inferenceendpoint.MinSupportedVersion)
	if skip, err := skipFunc(); err != nil {
		t.Fatalf("failed to check version: %v", err)
	} else if skip {
		t.Skipf("Test requires Elasticsearch v%s or higher", inferenceendpoint.MinSupportedVersion)
	}

	inferenceID := fmt.Sprintf("test-inference-%s", sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum))
	apiKey, usingFakeAPIKey := inferenceEndpointTestAPIKey()
	skipIfUsingFakeAPIKey := skipWhenUsingFakeInferenceEndpointAPIKey(usingFakeAPIKey)

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t); skipValidateAndStart(t) },
		CheckDestroy: checkInferenceEndpointDestroy,
		Steps: []resource.TestStep{
			// Create with task_settings containing a subset of keys.
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("with_task_settings"),
				ConfigVariables:          inferenceEndpointConfigVariables(inferenceID, apiKey),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_inference_endpoint.test", "inference_id", inferenceID),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_inference_endpoint.test", "task_type", "completion"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_inference_endpoint.test", "service", "openai"),
				),
			},
			// Re-plan with the same config must produce no diff — server-applied defaults
			// in the API response must not leak into state and cause perpetual drift.
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("with_task_settings"),
				ConfigVariables:          inferenceEndpointConfigVariables(inferenceID, apiKey),
				SkipFunc:                 skipIfUsingFakeAPIKey,
				PlanOnly:                 true,
				ExpectNonEmptyPlan:       false,
			},
			// Remove task_settings entirely. The Update API cannot remove task
			// settings, so this replaces the endpoint. It must not drift either.
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("without_task_settings"),
				ConfigVariables:          inferenceEndpointConfigVariables(inferenceID, apiKey),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("elasticstack_elasticsearch_inference_endpoint.test", plancheck.ResourceActionReplace),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckNoResourceAttr("elasticstack_elasticsearch_inference_endpoint.test", "task_settings"),
					checkInferenceEndpoint(inferenceID, func(endpoint inferenceEndpointSettings) error {
						if _, ok := endpoint.taskSettings["user"]; ok {
							return fmt.Errorf("the endpoint still has the removed task setting user: %v", endpoint.taskSettings)
						}
						return nil
					}),
				),
			},
			// Re-plan after removing task_settings — still no drift.
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("without_task_settings"),
				ConfigVariables:          inferenceEndpointConfigVariables(inferenceID, apiKey),
				SkipFunc:                 skipIfUsingFakeAPIKey,
				PlanOnly:                 true,
				ExpectNonEmptyPlan:       false,
			},
		},
	})
}

// TestAccResourceInferenceEndpointTaskSettingsDrift verifies two complementary behaviours:
//  1. When task_settings is omitted, server-applied defaults in the API response do not cause drift.
//  2. When task_settings is explicitly set to a value that differs from the server default,
//     Terraform correctly surfaces that as a real change.
func TestAccResourceInferenceEndpointTaskSettingsDrift(t *testing.T) {
	skipFunc := versionutils.CheckIfVersionIsUnsupported(inferenceendpoint.MinSupportedVersion)
	if skip, err := skipFunc(); err != nil {
		t.Fatalf("failed to check version: %v", err)
	} else if skip {
		t.Skipf("Test requires Elasticsearch v%s or higher", inferenceendpoint.MinSupportedVersion)
	}

	inferenceID := fmt.Sprintf("test-inference-%s", sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum))
	apiKey, usingFakeAPIKey := inferenceEndpointTestAPIKey()
	skipIfUsingFakeAPIKey := skipWhenUsingFakeInferenceEndpointAPIKey(usingFakeAPIKey)

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t); skipValidateAndStart(t) },
		CheckDestroy: checkInferenceEndpointDestroy,
		Steps: []resource.TestStep{
			// Create without task_settings. The azureaistudio service returns
			// {max_new_tokens: 64} by default — that must not cause drift.
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("no_task_settings"),
				ConfigVariables:          inferenceEndpointConfigVariables(inferenceID, apiKey),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_inference_endpoint.test", "service", "azureaistudio"),
					resource.TestCheckNoResourceAttr("elasticstack_elasticsearch_inference_endpoint.test", "task_settings"),
				),
			},
			// Re-plan with no task_settings — must be empty (server default not leaked into state).
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("no_task_settings"),
				ConfigVariables:          inferenceEndpointConfigVariables(inferenceID, apiKey),
				SkipFunc:                 skipIfUsingFakeAPIKey,
				PlanOnly:                 true,
				ExpectNonEmptyPlan:       false,
			},
			// Now explicitly set max_new_tokens to a non-default value.
			// This is a real user-driven change and must be applied.
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("with_task_settings"),
				ConfigVariables:          inferenceEndpointConfigVariables(inferenceID, apiKey),
				SkipFunc:                 skipIfUsingFakeAPIKey,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrWith(
						"elasticstack_elasticsearch_inference_endpoint.test",
						"task_settings",
						func(value string) error {
							var ts map[string]any
							if err := json.Unmarshal([]byte(value), &ts); err != nil {
								return err
							}
							if ts["max_new_tokens"] != float64(32) {
								return fmt.Errorf("expected max_new_tokens=32, got %v", ts["max_new_tokens"])
							}
							return nil
						},
					),
				),
			},
			// Re-plan after applying explicit task_settings — no drift.
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("with_task_settings"),
				ConfigVariables:          inferenceEndpointConfigVariables(inferenceID, apiKey),
				SkipFunc:                 skipIfUsingFakeAPIKey,
				PlanOnly:                 true,
				ExpectNonEmptyPlan:       false,
			},
		},
	})
}

// TestAccResourceInferenceEndpointChunkingSettings verifies that chunking_settings
// can be configured, does not drift after the server echoes defaults, is
// updated in place where Elasticsearch can do that, and is removed by replacing
// the endpoint.
func TestAccResourceInferenceEndpointChunkingSettings(t *testing.T) {
	skipFunc := versionutils.CheckIfVersionIsUnsupported(inferenceendpoint.MinSupportedVersion)
	if skip, err := skipFunc(); err != nil {
		t.Fatalf("failed to check version: %v", err)
	} else if skip {
		t.Skipf("Test requires Elasticsearch v%s or higher", inferenceendpoint.MinSupportedVersion)
	}

	inferenceID := fmt.Sprintf("test-inference-%s", sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum))
	apiKey, usingFakeAPIKey := inferenceEndpointTestAPIKey()
	skipIfUsingFakeAPIKey := skipWhenUsingFakeInferenceEndpointAPIKey(usingFakeAPIKey)

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t); skipValidateAndStart(t) },
		CheckDestroy: checkInferenceEndpointDestroy,
		Steps: []resource.TestStep{
			// Step 1: create with chunking_settings configured.
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("with_chunking"),
				ConfigVariables:          inferenceEndpointConfigVariables(inferenceID, apiKey),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_inference_endpoint.test", "inference_id", inferenceID),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_inference_endpoint.test", "task_type", "text_embedding"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_inference_endpoint.test", "service", "openai"),
					resource.TestCheckResourceAttrSet("elasticstack_elasticsearch_inference_endpoint.test", "chunking_settings"),
				),
			},
			// Step 2: re-plan — server-applied chunking defaults must not cause drift.
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("with_chunking"),
				ConfigVariables:          inferenceEndpointConfigVariables(inferenceID, apiKey),
				SkipFunc:                 skipIfUsingFakeAPIKey,
				PlanOnly:                 true,
				ExpectNonEmptyPlan:       false,
			},
			// Step 3: changed chunking_settings are planned as an update from
			// 9.5.0, and as a replacement before, where the Update API rejects
			// them.
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("changed_chunking"),
				ConfigVariables:          inferenceEndpointConfigVariables(inferenceID, apiKey),
				PlanOnly:                 true,
				ExpectNonEmptyPlan:       true,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPreRefresh: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("elasticstack_elasticsearch_inference_endpoint.test", updateFrom950(t)),
					},
				},
			},
			// Step 4: an update that leaves chunking_settings out keeps the
			// stored ones, so removing them replaces the endpoint.
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("without_chunking"),
				ConfigVariables:          inferenceEndpointConfigVariables(inferenceID, apiKey),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("elasticstack_elasticsearch_inference_endpoint.test", plancheck.ResourceActionReplace),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckNoResourceAttr("elasticstack_elasticsearch_inference_endpoint.test", "chunking_settings"),
					checkInferenceEndpoint(inferenceID, func(endpoint inferenceEndpointSettings) error {
						if endpoint.chunkingSettings["max_chunk_size"] == float64(100) {
							return fmt.Errorf("the endpoint still has the removed chunking settings: %v", endpoint.chunkingSettings)
						}
						return nil
					}),
				),
			},
		},
	})
}

// TestAccResourceInferenceEndpointUpdateWithoutSettingsChange verifies that an
// update which changes none of the endpoint's settings succeeds. From 9.5.0
// Elasticsearch rejects an update request that carries service settings it
// cannot update in place, so unchanged service settings must not be resent.
// No request reaches the inference service, so every step runs with the fake
// API key.
func TestAccResourceInferenceEndpointUpdateWithoutSettingsChange(t *testing.T) {
	skipFunc := versionutils.CheckIfVersionIsUnsupported(inferenceendpoint.MinVersionPartialServiceSettingsUpdate)
	if skip, err := skipFunc(); err != nil {
		t.Fatalf("failed to check version: %v", err)
	} else if skip {
		t.Skipf("Test requires Elasticsearch v%s or higher", inferenceendpoint.MinVersionPartialServiceSettingsUpdate)
	}

	inferenceID := fmt.Sprintf("test-inference-%s", sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum))
	apiKey, _ := inferenceEndpointTestAPIKey()

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t); skipValidateAndStart(t) },
		CheckDestroy: checkInferenceEndpointDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables:          inferenceEndpointConfigVariables(inferenceID, apiKey),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_inference_endpoint.test", "inference_id", inferenceID),
					resource.TestCheckNoResourceAttr("elasticstack_elasticsearch_inference_endpoint.test", "timeouts.update"),
				),
			},
			// Only the update timeout changes: an in-place update with nothing to send to Elasticsearch.
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("with_update_timeout"),
				ConfigVariables:          inferenceEndpointConfigVariables(inferenceID, apiKey),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(
							"elasticstack_elasticsearch_inference_endpoint.test",
							plancheck.ResourceActionUpdate,
						),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_inference_endpoint.test", "inference_id", inferenceID),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_inference_endpoint.test", "timeouts.update", "10m"),
				),
			},
			// Re-plan with the same config must produce no diff.
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("with_update_timeout"),
				ConfigVariables:          inferenceEndpointConfigVariables(inferenceID, apiKey),
				PlanOnly:                 true,
				ExpectNonEmptyPlan:       false,
			},
		},
	})
}

// TestAccResourceInferenceEndpointSettingsReplacement verifies which changes of
// service_settings and task_settings are planned as an update in place and
// which as a replacement of the endpoint, and that a replacement removes the
// settings the Update API cannot remove. The plan-only steps and the
// replacements need no real API key.
func TestAccResourceInferenceEndpointSettingsReplacement(t *testing.T) {
	skipFunc := versionutils.CheckIfVersionIsUnsupported(inferenceendpoint.MinSupportedVersion)
	if skip, err := skipFunc(); err != nil {
		t.Fatalf("failed to check version: %v", err)
	} else if skip {
		t.Skipf("Test requires Elasticsearch v%s or higher", inferenceendpoint.MinSupportedVersion)
	}

	inferenceID := fmt.Sprintf("test-inference-%s", sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum))
	const (
		created          = `{"api_key":"fake-key-1","model_id":"gpt-4o","rate_limit":{"requests_per_minute":100}}`
		rotatedKey       = `{"api_key":"fake-key-2","model_id":"gpt-4o","rate_limit":{"requests_per_minute":100}}`
		changedRateLimit = `{"api_key":"fake-key-1","model_id":"gpt-4o","rate_limit":{"requests_per_minute":200}}`
		changedModel     = `{"api_key":"fake-key-1","model_id":"gpt-4o-mini","rate_limit":{"requests_per_minute":100}}`
		withoutRateLimit = `{"api_key":"fake-key-1","model_id":"gpt-4o"}`
	)
	vars := func(serviceSettings, taskSettings string) config.Variables {
		return config.Variables{
			"inference_id":     config.StringVariable(inferenceID),
			"service_settings": config.StringVariable(serviceSettings),
			"task_settings":    config.StringVariable(taskSettings),
		}
	}
	planOnly := func(serviceSettings string, action plancheck.ResourceActionType) resource.TestStep {
		return resource.TestStep{
			ProtoV6ProviderFactories: acctest.Providers,
			ConfigDirectory:          acctest.NamedTestCaseDirectory("endpoint"),
			ConfigVariables:          vars(serviceSettings, `{"user":"a"}`),
			PlanOnly:                 true,
			ExpectNonEmptyPlan:       true,
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PostApplyPreRefresh: []plancheck.PlanCheck{plancheck.ExpectResourceAction("elasticstack_elasticsearch_inference_endpoint.test", action)},
			},
		}
	}
	replaced := resource.ConfigPlanChecks{
		PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction("elasticstack_elasticsearch_inference_endpoint.test", plancheck.ResourceActionReplace)},
	}

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t); skipValidateAndStart(t) },
		CheckDestroy: checkInferenceEndpointDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("endpoint"),
				ConfigVariables:          vars(created, `{"user":"a"}`),
				Check:                    checkInferenceEndpointRateLimit(inferenceID, 100),
			},
			// Credentials are updated in place on every version.
			planOnly(rotatedKey, plancheck.ResourceActionUpdate),
			// rate_limit is updated in place from 9.5.0 and ignored before.
			planOnly(changedRateLimit, updateFrom950(t)),
			// model_id is not updated in place on any version.
			planOnly(changedModel, plancheck.ResourceActionReplace),
			// The Update API merges the settings it is sent into the stored
			// ones, so a setting can only be removed by replacing the endpoint.
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("endpoint"),
				ConfigVariables:          vars(withoutRateLimit, `{"user":"a"}`),
				ConfigPlanChecks:         replaced,
				Check: checkInferenceEndpoint(inferenceID, func(endpoint inferenceEndpointSettings) error {
					if got := endpoint.requestsPerMinute(); got == float64(100) {
						return fmt.Errorf("the endpoint still has the removed rate_limit: %v", got)
					}
					return nil
				}),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("endpoint"),
				ConfigVariables:          vars(withoutRateLimit, `{}`),
				ConfigPlanChecks:         replaced,
				Check: checkInferenceEndpoint(inferenceID, func(endpoint inferenceEndpointSettings) error {
					if _, ok := endpoint.taskSettings["user"]; ok {
						return fmt.Errorf("the endpoint still has the removed task setting user: %v", endpoint.taskSettings)
					}
					return nil
				}),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("endpoint"),
				ConfigVariables:          vars(withoutRateLimit, `{}`),
				PlanOnly:                 true,
			},
		},
	})
}

// TestAccResourceInferenceEndpointImportedSettings verifies that an imported
// endpoint is not replaced. After an import, state holds the service settings
// Elasticsearch reports, with the defaults it added and without the
// credentials, so the settings missing from the configuration were not removed
// from it.
func TestAccResourceInferenceEndpointImportedSettings(t *testing.T) {
	skipFunc := versionutils.CheckIfVersionIsUnsupported(inferenceendpoint.MinSupportedVersion)
	if skip, err := skipFunc(); err != nil {
		t.Fatalf("failed to check version: %v", err)
	} else if skip {
		t.Skipf("Test requires Elasticsearch v%s or higher", inferenceendpoint.MinSupportedVersion)
	}

	inferenceID := fmt.Sprintf("test-inference-%s", sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum))
	apiKey, _ := inferenceEndpointTestAPIKey()
	var importID string

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			acctest.PreCheck(t)
			skipValidateAndStart(t)
			importID = createInferenceEndpointOutOfBand(t, inferenceID, apiKey)
		},
		CheckDestroy: checkInferenceEndpointDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("endpoint"),
				ConfigVariables:          inferenceEndpointConfigVariables(inferenceID, apiKey),
				ResourceName:             "elasticstack_elasticsearch_inference_endpoint.test",
				ImportState:              true,
				ImportStatePersist:       true,
				ImportStateIdFunc:        func(*terraform.State) (string, error) { return importID, nil },
			},
			// The configuration adds the credentials to the imported settings:
			// an update in place.
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("endpoint"),
				ConfigVariables:          inferenceEndpointConfigVariables(inferenceID, apiKey),
				PlanOnly:                 true,
				ExpectNonEmptyPlan:       true,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPreRefresh: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("elasticstack_elasticsearch_inference_endpoint.test", plancheck.ResourceActionUpdate),
					},
				},
			},
		},
	})
}

// TestAccResourceInferenceEndpointUnknownSettings verifies that service_settings
// which are not known during planning plan a replacement. Terraform plans again
// once they are known, and rejects a plan that then turns an update into a
// replacement.
func TestAccResourceInferenceEndpointUnknownSettings(t *testing.T) {
	skipFunc := versionutils.CheckIfVersionIsUnsupported(inferenceendpoint.MinSupportedVersion)
	if skip, err := skipFunc(); err != nil {
		t.Fatalf("failed to check version: %v", err)
	} else if skip {
		t.Skipf("Test requires Elasticsearch v%s or higher", inferenceendpoint.MinSupportedVersion)
	}

	inferenceID := fmt.Sprintf("test-inference-%s", sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum))

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t); skipValidateAndStart(t) },
		CheckDestroy: checkInferenceEndpointDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("endpoint"),
				ConfigVariables:          inferenceEndpointConfigVariables(inferenceID, "fake-key-1"),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("endpoint"),
				ConfigVariables:          inferenceEndpointConfigVariables(inferenceID, "fake-key-2"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectUnknownValue("elasticstack_elasticsearch_inference_endpoint.test", tfjsonpath.New("service_settings")),
						plancheck.ExpectResourceAction("elasticstack_elasticsearch_inference_endpoint.test", plancheck.ResourceActionReplace),
					},
				},
			},
		},
	})
}

// createInferenceEndpointOutOfBand creates the endpoint of the "endpoint" test
// configuration through the Elasticsearch API and returns its import ID.
func createInferenceEndpointOutOfBand(t *testing.T, inferenceID, apiKey string) string {
	t.Helper()

	client, err := clients.NewAcceptanceTestingElasticsearchScopedClient()
	if err != nil {
		t.Fatalf("failed to create acceptance testing client: %v", err)
	}
	ctx := context.Background()
	serviceSettings, err := json.Marshal(map[string]any{"api_key": apiKey, "model_id": "gpt-4o"})
	if err != nil {
		t.Fatalf("failed to encode service_settings: %v", err)
	}
	endpoint := &estypes.InferenceEndpoint{Service: "openai", ServiceSettings: serviceSettings}
	if diags := esclient.PutInferenceEndpoint(ctx, client, inferenceID, "completion", endpoint); diags.HasError() {
		t.Fatalf("failed to create inference endpoint %s: %v", inferenceID, diags)
	}
	t.Cleanup(func() {
		if diags := esclient.DeleteInferenceEndpoint(ctx, client, inferenceID); diags.HasError() {
			t.Errorf("failed to delete inference endpoint %s: %v", inferenceID, diags)
		}
	})

	id, diags := client.ID(ctx, inferenceID)
	if diags.HasError() {
		t.Fatalf("failed to build the import ID of %s: %v", inferenceID, diags)
	}
	return id.String()
}

// updateReachedServiceValidation matches the error Elasticsearch returns when
// it accepted an update request and the call that validates the endpoint
// against the inference service failed. An update rejected for carrying
// service settings that cannot be updated in place fails before that call,
// with an error about settings unknown to the service.
var updateReachedServiceValidation = regexp.MustCompile(`validation\s+call\s+to\s+service\s+threw\s+an\s+exception`)

// TestAccResourceInferenceEndpointUpdateReachesServiceValidation verifies the
// content of in-place update requests without a real API key. The endpoint's
// url points at a closed local port, so every update that Elasticsearch
// accepts fails at its validation call to the service with a connection error.
// From 9.5.0 an update that resends the unchanged service settings is rejected
// before that call, so the expected error shows that only the changed settings
// were sent.
func TestAccResourceInferenceEndpointUpdateReachesServiceValidation(t *testing.T) {
	skipFunc := versionutils.CheckIfVersionIsUnsupported(inferenceendpoint.MinVersionPartialServiceSettingsUpdate)
	if skip, err := skipFunc(); err != nil {
		t.Fatalf("failed to check version: %v", err)
	} else if skip {
		t.Skipf("Test requires Elasticsearch v%s or higher", inferenceendpoint.MinVersionPartialServiceSettingsUpdate)
	}

	inferenceID := fmt.Sprintf("test-inference-%s", sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum))
	vars := func(apiKey, user string) config.Variables {
		return config.Variables{
			"inference_id": config.StringVariable(inferenceID),
			"api_key":      config.StringVariable(apiKey),
			"user":         config.StringVariable(user),
		}
	}

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t); skipValidateAndStart(t) },
		CheckDestroy: checkInferenceEndpointDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("endpoint"),
				ConfigVariables:          vars("fake-key-1", "a"),
				Check:                    resource.TestCheckResourceAttr("elasticstack_elasticsearch_inference_endpoint.test", "inference_id", inferenceID),
			},
			// Rotating the API key sends only api_key.
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("endpoint"),
				ConfigVariables:          vars("fake-key-2", "a"),
				ExpectError:              updateReachedServiceValidation,
			},
			// The rejected update left the state as it was: the original
			// configuration plans no change, so the next diff is taken against
			// the settings the endpoint still has.
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("endpoint"),
				ConfigVariables:          vars("fake-key-1", "a"),
				PlanOnly:                 true,
			},
			// Unchanged service_settings with configured task_settings sends
			// only task_settings.
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("endpoint"),
				ConfigVariables:          vars("fake-key-1", "b"),
				ExpectError:              updateReachedServiceValidation,
			},
		},
	})
}

// inferenceEndpointSettings are the settings Elasticsearch stores for an
// inference endpoint.
type inferenceEndpointSettings struct {
	serviceSettings  map[string]any
	taskSettings     map[string]any
	chunkingSettings map[string]any
}

// requestsPerMinute returns the stored rate limit, or nil when there is none.
func (e inferenceEndpointSettings) requestsPerMinute() any {
	rateLimit, _ := e.serviceSettings["rate_limit"].(map[string]any)
	return rateLimit["requests_per_minute"]
}

// checkInferenceEndpoint reads the inference endpoint from Elasticsearch and
// passes its settings to check.
func checkInferenceEndpoint(inferenceID string, check func(inferenceEndpointSettings) error) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		client, err := clients.NewAcceptanceTestingElasticsearchScopedClient()
		if err != nil {
			return err
		}
		res, err := client.GetESClient().Inference.Get().InferenceId(inferenceID).Do(context.Background())
		if err != nil {
			return err
		}
		if len(res.Endpoints) != 1 {
			return fmt.Errorf("expected one inference endpoint (%s), got %d", inferenceID, len(res.Endpoints))
		}

		var settings inferenceEndpointSettings
		if err := json.Unmarshal(res.Endpoints[0].ServiceSettings, &settings.serviceSettings); err != nil {
			return err
		}
		if len(res.Endpoints[0].TaskSettings) > 0 {
			if err := json.Unmarshal(res.Endpoints[0].TaskSettings, &settings.taskSettings); err != nil {
				return err
			}
		}
		if res.Endpoints[0].ChunkingSettings != nil {
			chunkingSettings, err := json.Marshal(res.Endpoints[0].ChunkingSettings)
			if err != nil {
				return err
			}
			if err := json.Unmarshal(chunkingSettings, &settings.chunkingSettings); err != nil {
				return err
			}
		}
		return check(settings)
	}
}

// checkInferenceEndpointRateLimit asserts the requests-per-minute rate limit
// stored on the endpoint.
func checkInferenceEndpointRateLimit(inferenceID string, want int) resource.TestCheckFunc {
	return checkInferenceEndpoint(inferenceID, func(endpoint inferenceEndpointSettings) error {
		if got := endpoint.requestsPerMinute(); got != float64(want) {
			return fmt.Errorf("expected rate_limit.requests_per_minute=%d, got %v", want, got)
		}
		return nil
	})
}

// updateFrom950 returns the plan action of a change that Elasticsearch applies
// in place from 9.5.0 and that needs a replacement before.
func updateFrom950(t *testing.T) plancheck.ResourceActionType {
	t.Helper()

	before950, err := versionutils.CheckIfVersionIsUnsupported(inferenceendpoint.MinVersionPartialServiceSettingsUpdate)()
	if err != nil {
		t.Fatalf("failed to check version: %v", err)
	}
	if before950 {
		return plancheck.ResourceActionReplace
	}
	return plancheck.ResourceActionUpdate
}

func checkInferenceEndpointDestroy(s *terraform.State) error {
	client, err := clients.NewAcceptanceTestingElasticsearchScopedClient()
	if err != nil {
		return err
	}

	for _, rs := range s.RootModule().Resources {
		if rs.Type != "elasticstack_elasticsearch_inference_endpoint" {
			continue
		}

		compID, _ := clients.CompositeIDFromStr(rs.Primary.ID)

		typedClient := client.GetESClient()

		res, err := typedClient.Inference.Get().InferenceId(compID.ResourceID).Do(context.Background())
		if err != nil {
			if esclient.IsNotFoundElasticsearchError(err) {
				continue
			}
			return err
		}

		if len(res.Endpoints) != 0 {
			return fmt.Errorf("inference endpoint (%s) still exists", compID.ResourceID)
		}
	}
	return nil
}
