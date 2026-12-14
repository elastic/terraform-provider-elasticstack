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

package template_test

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/elastic/terraform-provider-elasticstack/internal/acctest"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients"
	esclient "github.com/elastic/terraform-provider-elasticstack/internal/clients/elasticsearch"
	"github.com/elastic/terraform-provider-elasticstack/internal/elasticsearch/index"
	"github.com/elastic/terraform-provider-elasticstack/internal/elasticsearch/index/datastreamlifecycle"
	"github.com/elastic/terraform-provider-elasticstack/internal/versionutils"
	"github.com/hashicorp/go-version"
	"github.com/hashicorp/terraform-plugin-testing/config"
	sdkacctest "github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

var minSupportedAllowCustomRoutingVersion = version.Must(version.NewVersion("8.0.0"))

const falseValue = "false"

func TestAccResourceIndexTemplate(t *testing.T) {
	// generate random template name
	templateName := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	templateNameComponent := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceIndexTemplateDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"template_name": config.StringVariable(templateName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestMatchResourceAttr("elasticstack_elasticsearch_index_template.test", "id", regexp.MustCompile(fmt.Sprintf(".+/%s$", templateName))),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "name", templateName),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "index_patterns.#", "1"),
					resource.TestCheckTypeSetElemAttr(
						"elasticstack_elasticsearch_index_template.test",
						"index_patterns.*",
						fmt.Sprintf("%s-logs-*", templateName),
					),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "priority", "100"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "version", "5"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "template.alias.#", "1"),
					resource.TestCheckTypeSetElemNestedAttrs(
						"elasticstack_elasticsearch_index_template.test",
						"template.alias.*",
						map[string]string{"name": "my_template_test"},
					),
					testAccCheckResourceAttrIndexSettingsSemantic("elasticstack_elasticsearch_index_template.test", `{"index":{"number_of_shards":"3"}}`),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test2", "name", fmt.Sprintf("%s-stream", templateName)),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test2", "data_stream.hidden", "true"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables: config.Variables{
					"template_name": config.StringVariable(templateName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "name", templateName),
					resource.TestCheckNoResourceAttr("elasticstack_elasticsearch_index_template.test", "priority"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "index_patterns.#", "3"),
					resource.TestCheckTypeSetElemAttr(
						"elasticstack_elasticsearch_index_template.test",
						"index_patterns.*",
						fmt.Sprintf("%s-logs-*", templateName),
					),
					resource.TestCheckTypeSetElemAttr(
						"elasticstack_elasticsearch_index_template.test",
						"index_patterns.*",
						fmt.Sprintf("%s-metrics-*", templateName),
					),
					resource.TestCheckTypeSetElemAttr(
						"elasticstack_elasticsearch_index_template.test",
						"index_patterns.*",
						fmt.Sprintf("%s-traces-*", templateName),
					),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "template.alias.#", "2"),
					resource.TestCheckTypeSetElemNestedAttrs(
						"elasticstack_elasticsearch_index_template.test",
						"template.alias.*",
						map[string]string{"name": "my_template_test"},
					),
					resource.TestCheckTypeSetElemNestedAttrs(
						"elasticstack_elasticsearch_index_template.test",
						"template.alias.*",
						map[string]string{"name": "alias2"},
					),
					testAccCheckResourceAttrIndexSettingsSemantic("elasticstack_elasticsearch_index_template.test", `{"index":{"number_of_replicas":"0","number_of_shards":"1"}}`),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test2", "name", fmt.Sprintf("%s-stream", templateName)),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test2", "data_stream.hidden", "false"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update_final"),
				ConfigVariables: config.Variables{
					"template_name": config.StringVariable(templateName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "name", templateName),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "index_patterns.#", "1"),
					resource.TestCheckTypeSetElemAttr(
						"elasticstack_elasticsearch_index_template.test",
						"index_patterns.*",
						fmt.Sprintf("%s-archive-*", templateName),
					),
					resource.TestCheckNoResourceAttr("elasticstack_elasticsearch_index_template.test", "priority"),
					testAccCheckResourceAttrIndexSettingsSemantic("elasticstack_elasticsearch_index_template.test", `{"index":{"number_of_replicas":"0","number_of_shards":"1"}}`),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update_final"),
				ConfigVariables: config.Variables{
					"template_name": config.StringVariable(templateName),
				},
				ResourceName:            "elasticstack_elasticsearch_index_template.test",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"template.settings"},
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(index.MinSupportedIgnoreMissingComponentTemplateVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create_ignore_component"),
				ConfigVariables: config.Variables{
					"template_name": config.StringVariable(templateNameComponent),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test_component", "name", templateNameComponent),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test_component", "composed_of.#", "3"),
					resource.TestCheckTypeSetElemAttr(
						"elasticstack_elasticsearch_index_template.test_component",
						"composed_of.*",
						fmt.Sprintf("%s-logscomponent-a@custom", templateNameComponent),
					),
					resource.TestCheckTypeSetElemAttr(
						"elasticstack_elasticsearch_index_template.test_component",
						"composed_of.*",
						fmt.Sprintf("%s-logscomponent-b@custom", templateNameComponent),
					),
					resource.TestCheckTypeSetElemAttr(
						"elasticstack_elasticsearch_index_template.test_component",
						"composed_of.*",
						fmt.Sprintf("%s-logscomponent-c@custom", templateNameComponent),
					),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test_component", "ignore_missing_component_templates.#", "2"),
					resource.TestCheckTypeSetElemAttr(
						"elasticstack_elasticsearch_index_template.test_component",
						"ignore_missing_component_templates.*",
						fmt.Sprintf("%s-logscomponent-b@custom", templateNameComponent),
					),
					resource.TestCheckTypeSetElemAttr(
						"elasticstack_elasticsearch_index_template.test_component",
						"ignore_missing_component_templates.*",
						fmt.Sprintf("%s-logscomponent-c@custom", templateNameComponent),
					),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(index.MinSupportedIgnoreMissingComponentTemplateVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update_ignore_component"),
				ConfigVariables: config.Variables{
					"template_name": config.StringVariable(templateNameComponent),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test_component", "name", templateNameComponent),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test_component", "composed_of.#", "2"),
					resource.TestCheckTypeSetElemAttr(
						"elasticstack_elasticsearch_index_template.test_component",
						"composed_of.*",
						fmt.Sprintf("%s-logscomponent-a@custom", templateNameComponent),
					),
					resource.TestCheckTypeSetElemAttr(
						"elasticstack_elasticsearch_index_template.test_component",
						"composed_of.*",
						fmt.Sprintf("%s-logscomponent-c@custom", templateNameComponent),
					),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test_component", "ignore_missing_component_templates.#", "1"),
					resource.TestCheckTypeSetElemAttr(
						"elasticstack_elasticsearch_index_template.test_component",
						"ignore_missing_component_templates.*",
						fmt.Sprintf("%s-logscomponent-c@custom", templateNameComponent),
					),
				),
			},
		},
	})
}

func TestAccResourceIndexTemplateWithExplicitConnection(t *testing.T) {
	templateName := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	endpoints := indexTemplateESEndpoints()
	if len(endpoints) == 0 {
		t.Fatal("ELASTICSEARCH_ENDPOINTS must contain at least one endpoint")
	}

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceIndexTemplateDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("read"),
				ConfigVariables: func() config.Variables {
					endpointVars := make([]config.Variable, len(endpoints))
					for i, ep := range endpoints {
						endpointVars[i] = config.StringVariable(ep)
					}
					vars := config.Variables{
						"name":      config.StringVariable(templateName),
						"endpoints": config.ListVariable(endpointVars...),
						"api_key":   config.StringVariable(os.Getenv("ELASTICSEARCH_API_KEY")),
						"username":  config.StringVariable(os.Getenv("ELASTICSEARCH_USERNAME")),
						"password":  config.StringVariable(os.Getenv("ELASTICSEARCH_PASSWORD")),
					}
					return vars
				}(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestMatchResourceAttr("elasticstack_elasticsearch_index_template.test", "id", regexp.MustCompile(fmt.Sprintf(".+/%s$", templateName))),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "name", templateName),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "elasticsearch_connection.#", "1"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "elasticsearch_connection.0.endpoints.#", fmt.Sprintf("%d", len(endpoints))),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "elasticsearch_connection.0.endpoints.0", endpoints[0]),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "elasticsearch_connection.0.insecure", "true"),
				),
			},
		},
	})
}

func checkResourceIndexTemplateDestroy(s *terraform.State) error {
	client, err := clients.NewAcceptanceTestingElasticsearchScopedClient()
	if err != nil {
		return err
	}

	for _, rs := range s.RootModule().Resources {
		if rs.Type != "elasticstack_elasticsearch_index_template" {
			continue
		}
		compID, _ := clients.CompositeIDFromStr(rs.Primary.ID)

		typedClient := client.GetESClient()
		_, err = typedClient.Indices.GetIndexTemplate().Name(compID.ResourceID).Do(context.Background())
		if err != nil {
			if esclient.IsNotFoundElasticsearchError(err) {
				continue
			}
			return err
		}

		return fmt.Errorf("Index template (%s) still exists", compID.ResourceID)
	}
	return nil
}

func TestAccResourceIndexTemplateCreateFailsIfExists(t *testing.T) {
	templateName := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	const resourceName = "elasticstack_elasticsearch_index_template.test"

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceIndexTemplateDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				PreConfig: func() {
					putIndexTemplateOutOfBand(t, templateName, fmt.Sprintf(`{"index_patterns":["%s-*"],"priority":42}`, templateName))
					t.Cleanup(func() { deleteIndexTemplateOutOfBand(t, templateName) })
				},
				ConfigDirectory: acctest.NamedTestCaseDirectory("conflicting"),
				ConfigVariables: config.Variables{
					"template_name": config.StringVariable(templateName),
				},
				ExpectError: regexp.MustCompile(fmt.Sprintf(
					`(?s)Index\s+template\s+"%[1]s"\s+already\s+exists.*not\s+in\s+the\s+Terraform\s+state.*`+
						`terraform import elasticstack_elasticsearch_index_template\.<name> '[^'/]+/%[1]s'.*id = "[^"/]+/%[1]s"`,
					templateName,
				)),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("existing"),
				ConfigVariables: config.Variables{
					"template_name": config.StringVariable(templateName),
				},
				ResourceName:       resourceName,
				ImportState:        true,
				ImportStatePersist: true,
				ImportStateIdFunc:  indexTemplateImportID(templateName),
				ImportStateCheck: func(is []*terraform.InstanceState) error {
					if len(is) != 1 {
						return fmt.Errorf("expected 1 imported instance, got %d", len(is))
					}
					attrs := is[0].Attributes
					if attrs["priority"] != "42" || attrs["index_patterns.#"] != "1" || attrs["index_patterns.0"] != templateName+"-*" {
						return fmt.Errorf("the existing index template was modified by the failed create: %v", attrs)
					}
					return nil
				},
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("existing"),
				ConfigVariables: config.Variables{
					"template_name": config.StringVariable(templateName),
				},
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", templateName),
					resource.TestCheckResourceAttr(resourceName, "priority", "42"),
				),
			},
		},
	})
}

func putIndexTemplateOutOfBand(t *testing.T, name, body string) {
	t.Helper()
	client, err := clients.NewAcceptanceTestingElasticsearchScopedClient()
	if err != nil {
		t.Fatalf("failed to create acceptance testing client: %v", err)
	}
	_, err = client.GetESClient().Indices.PutIndexTemplate(name).Raw(strings.NewReader(body)).Do(t.Context())
	if err != nil {
		t.Fatalf("out-of-band PutIndexTemplate failed: %v", err)
	}
}

func deleteIndexTemplateOutOfBand(t *testing.T, name string) {
	t.Helper()
	client, err := clients.NewAcceptanceTestingElasticsearchScopedClient()
	if err != nil {
		t.Logf("cleanup: failed to create client: %v", err)
		return
	}
	_, err = client.GetESClient().Indices.DeleteIndexTemplate(name).Do(context.Background())
	if err != nil && !esclient.IsNotFoundElasticsearchError(err) {
		t.Logf("cleanup: delete index template %s: %v", name, err)
	}
}

func indexTemplateImportID(name string) resource.ImportStateIdFunc {
	return func(_ *terraform.State) (string, error) {
		client, err := clients.NewAcceptanceTestingElasticsearchScopedClient()
		if err != nil {
			return "", err
		}
		clusterID, diags := client.ClusterID(context.Background())
		if diags.HasError() {
			return "", fmt.Errorf("failed to get cluster uuid: %s", diags[0].Summary())
		}
		return fmt.Sprintf("%s/%s", *clusterID, name), nil
	}
}

func TestAccResourceIndexTemplateMetadataAndMappings(t *testing.T) {
	templateName := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	updatedMetadata := `{"description":"updated template","owner":"team-b"}`
	updatedMappings := `{"properties":{"log_level":{"type":"keyword"},"severity":{"type":"integer"}}}`

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceIndexTemplateDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"template_name":    config.StringVariable(templateName),
					"metadata":         config.StringVariable(`{"description":"initial template","owner":"team-a"}`),
					"mappings":         config.StringVariable(`{"properties":{"log_level":{"type":"keyword"}}}`),
					"template_version": config.IntegerVariable(1),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "name", templateName),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "version", "1"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "metadata", `{"description":"initial template","owner":"team-a"}`),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "template.mappings", `{"properties":{"log_level":{"type":"keyword"}}}`),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables: config.Variables{
					"template_name":    config.StringVariable(templateName),
					"metadata":         config.StringVariable(updatedMetadata),
					"mappings":         config.StringVariable(updatedMappings),
					"template_version": config.IntegerVariable(2),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "name", templateName),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "version", "2"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "metadata", updatedMetadata),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "template.mappings", updatedMappings),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("unset"),
				ConfigVariables: config.Variables{
					"template_name": config.StringVariable(templateName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "name", templateName),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "index_patterns.#", "2"),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_index_template.test", "index_patterns.*", fmt.Sprintf("%s-a-*", templateName)),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_index_template.test", "index_patterns.*", fmt.Sprintf("%s-b-*", templateName)),
					testCheckAttrEmptyOrAbsent("metadata"),
					resource.TestCheckNoResourceAttr("elasticstack_elasticsearch_index_template.test", "version"),
					testCheckAttrEmptyOrAbsent("template.mappings"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("unset"),
				ConfigVariables: config.Variables{
					"template_name": config.StringVariable(templateName + "unset"),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "name", templateName+"unset"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "index_patterns.#", "2"),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_index_template.test", "index_patterns.*", fmt.Sprintf("%sunset-a-*", templateName)),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_index_template.test", "index_patterns.*", fmt.Sprintf("%sunset-b-*", templateName)),
					resource.TestCheckNoResourceAttr("elasticstack_elasticsearch_index_template.test", "metadata"),
					resource.TestCheckNoResourceAttr("elasticstack_elasticsearch_index_template.test", "template.mappings"),
					testCheckAttrZeroOrAbsent("elasticstack_elasticsearch_index_template.test", "version"),
				),
			},
		},
	})
}

func TestAccResourceIndexTemplateLifecycle(t *testing.T) {
	templateName := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)

	versionutils.SkipIfUnsupported(t, datastreamlifecycle.MinVersion, versionutils.FlavorAny)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceIndexTemplateDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"template_name":  config.StringVariable(templateName),
					"data_retention": config.StringVariable("30d"),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "name", templateName),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "template.lifecycle.data_retention", "30d"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables: config.Variables{
					"template_name":  config.StringVariable(templateName),
					"data_retention": config.StringVariable("60d"),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "name", templateName),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "template.lifecycle.data_retention", "60d"),
				),
			},
		},
	})
}

func TestAccResourceIndexTemplateDataStreamOptions(t *testing.T) {
	templateName := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)

	versionutils.SkipIfUnsupported(t, index.MinSupportedDataStreamOptionsVersion, versionutils.FlavorAny)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceIndexTemplateDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"template_name": config.StringVariable(templateName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "name", templateName),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "template.data_stream_options.failure_store.enabled", "true"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update_enabled"),
				ConfigVariables: config.Variables{
					"template_name": config.StringVariable(templateName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "template.data_stream_options.failure_store.enabled", "false"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update_lifecycle"),
				ConfigVariables: config.Variables{
					"template_name": config.StringVariable(templateName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "template.data_stream_options.failure_store.enabled", "true"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "template.data_stream_options.failure_store.lifecycle.data_retention", "14d"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update_lifecycle"),
				ConfigVariables: config.Variables{
					"template_name": config.StringVariable(templateName),
				},
				ImportState:       true,
				ImportStateVerify: true,
				ResourceName:      "elasticstack_elasticsearch_index_template.test",
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("remove_lifecycle"),
				ConfigVariables: config.Variables{
					"template_name": config.StringVariable(templateName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "template.data_stream_options.failure_store.enabled", "true"),
					resource.TestCheckNoResourceAttr("elasticstack_elasticsearch_index_template.test", "template.data_stream_options.failure_store.lifecycle.data_retention"),
				),
			},
		},
	})
}

func TestAccResourceIndexTemplateAliasFilter(t *testing.T) {
	templateName := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceIndexTemplateDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"template_name": config.StringVariable(templateName),
					"alias_name":    config.StringVariable("filtered_alias_v1"),
					"filter":        config.StringVariable(`{"term":{"status":"active"}}`),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "name", templateName),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "template.alias.#", "1"),
					resource.TestCheckTypeSetElemNestedAttrs(
						"elasticstack_elasticsearch_index_template.test",
						"template.alias.*",
						map[string]string{
							"name":   "filtered_alias_v1",
							"filter": `{"term":{"status":"active"}}`,
						},
					),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables: config.Variables{
					"template_name": config.StringVariable(templateName),
					"alias_name":    config.StringVariable("filtered_alias_v2"),
					"filter":        config.StringVariable(`{"bool":{"must":[{"term":{"service.name":"api"}},{"term":{"status":"active"}}]}}`),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "name", templateName),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "template.alias.#", "1"),
					resource.TestCheckTypeSetElemNestedAttrs(
						"elasticstack_elasticsearch_index_template.test",
						"template.alias.*",
						map[string]string{
							"name":   "filtered_alias_v2",
							"filter": `{"bool":{"must":[{"term":{"service.name":"api"}},{"term":{"status":"active"}}]}}`,
						},
					),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("remove"),
				ConfigVariables: config.Variables{
					"template_name": config.StringVariable(templateName),
					"alias_name":    config.StringVariable("filtered_alias_v3"),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "name", templateName),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "template.alias.#", "1"),
					resource.TestCheckTypeSetElemNestedAttrs(
						"elasticstack_elasticsearch_index_template.test",
						"template.alias.*",
						map[string]string{
							"name": "filtered_alias_v3",
						},
					),
					testCheckTemplateAliasAttrCleared("filtered_alias_v3", "filter"),
				),
			},
		},
	})
}

func TestAccResourceIndexTemplateAliasDetails(t *testing.T) {
	templateName := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceIndexTemplateDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"template_name": config.StringVariable(templateName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "name", templateName),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "template.alias.#", "1"),
					resource.TestCheckTypeSetElemNestedAttrs(
						"elasticstack_elasticsearch_index_template.test",
						"template.alias.*",
						map[string]string{
							"name":           "detailed_alias",
							"is_hidden":      "true",
							"is_write_index": "true",
							"routing":        "route_common_v1",
							"search_routing": "search_explicit_v1",
							"index_routing":  "index_explicit_v1",
						},
					),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables: config.Variables{
					"template_name": config.StringVariable(templateName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "name", templateName),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "template.alias.#", "1"),
					resource.TestCheckTypeSetElemNestedAttrs(
						"elasticstack_elasticsearch_index_template.test",
						"template.alias.*",
						map[string]string{
							"name":           "detailed_alias_v2",
							"is_hidden":      "true",
							"is_write_index": "true",
							"routing":        "route_common_v2",
							"search_routing": "search_explicit_v2",
							"index_routing":  "index_explicit_v2",
						},
					),
				),
			},
		},
	})
}

func TestAccResourceIndexTemplateAliasLifecycleRemoval(t *testing.T) {
	templateName := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)

	versionutils.SkipIfUnsupported(t, datastreamlifecycle.MinVersion, versionutils.FlavorAny)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceIndexTemplateDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables:          config.Variables{"name": config.StringVariable(templateName)},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "name", templateName),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "template.alias.#", "1"),
					resource.TestCheckTypeSetElemNestedAttrs(
						"elasticstack_elasticsearch_index_template.test",
						"template.alias.*",
						map[string]string{
							"name":           "detailed_alias_initial",
							"is_hidden":      "true",
							"is_write_index": "true",
							"routing":        "shard_1",
							"search_routing": "shard_1",
							"index_routing":  "shard_1",
						},
					),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "template.lifecycle.data_retention", "30d"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables:          config.Variables{"name": config.StringVariable(templateName)},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "name", templateName),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "template.alias.#", "1"),
					resource.TestCheckTypeSetElemNestedAttrs(
						"elasticstack_elasticsearch_index_template.test",
						"template.alias.*",
						map[string]string{
							"name": "detailed_alias_reset",
						},
					),
					testCheckTemplateAliasBoolAttrFalseOrAbsent("detailed_alias_reset", "is_hidden"),
					testCheckTemplateAliasBoolAttrFalseOrAbsent("detailed_alias_reset", "is_write_index"),
					testCheckTemplateAliasAttrCleared("detailed_alias_reset", "routing"),
					testCheckTemplateAliasAttrCleared("detailed_alias_reset", "search_routing"),
					testCheckTemplateAliasAttrCleared("detailed_alias_reset", "index_routing"),
					testCheckTemplateLifecycleAttrCleared("data_retention"),
				),
			},
		},
	})
}

func TestAccResourceIndexTemplateAliasRoutingFromRoutingOnly(t *testing.T) {
	templateName := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceIndexTemplateDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"template_name": config.StringVariable(templateName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "name", templateName),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "template.alias.#", "1"),
					resource.TestCheckTypeSetElemNestedAttrs(
						"elasticstack_elasticsearch_index_template.test",
						"template.alias.*",
						map[string]string{
							"name":    "routing_only_alias",
							"routing": "shard_1",
						},
					),
				),
			},
		},
	})
}

func TestAccResourceIndexTemplateDataStreamCustomRouting(t *testing.T) {
	templateName := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)

	versionutils.SkipIfUnsupported(t, minSupportedAllowCustomRoutingVersion, versionutils.FlavorAny)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceIndexTemplateDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"template_name":        config.StringVariable(templateName),
					"allow_custom_routing": config.BoolVariable(true),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "name", templateName),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "data_stream.allow_custom_routing", "true"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables: config.Variables{
					"template_name":        config.StringVariable(templateName),
					"allow_custom_routing": config.BoolVariable(false),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "name", templateName),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "data_stream.allow_custom_routing", "false"),
				),
			},
		},
	})
}

func TestAccResourceIndexTemplateAllowAutoCreate(t *testing.T) {
	templateName := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceIndexTemplateDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"template_name":     config.StringVariable(templateName),
					"allow_auto_create": config.BoolVariable(true),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "name", templateName),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "allow_auto_create", "true"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables: config.Variables{
					"template_name":     config.StringVariable(templateName),
					"allow_auto_create": config.BoolVariable(false),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "name", templateName),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "allow_auto_create", "false"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables: config.Variables{
					"template_name":     config.StringVariable(templateName),
					"allow_auto_create": config.BoolVariable(false),
				},
				ResourceName:      "elasticstack_elasticsearch_index_template.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("unset"),
				ConfigVariables: config.Variables{
					"template_name": config.StringVariable(templateName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "name", templateName),
					resource.TestCheckNoResourceAttr("elasticstack_elasticsearch_index_template.test", "allow_auto_create"),
				),
			},
		},
	})
}

func TestAccResourceIndexTemplateEmptyTemplateBlock(t *testing.T) {
	templateName := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceIndexTemplateDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"template_name": config.StringVariable(templateName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "name", templateName),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "template.alias.#", "1"),
					testAccCheckResourceAttrIndexSettingsSemantic("elasticstack_elasticsearch_index_template.test", `{"index":{"number_of_shards":"2"}}`),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables: config.Variables{
					"template_name": config.StringVariable(templateName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "name", templateName),
					testCheckAttrEmptyOrAbsent("template.mappings"),
					testCheckAttrEmptyOrAbsent("template.settings"),
					testCheckNoTemplateAliases("elasticstack_elasticsearch_index_template.test"),
				),
			},
		},
	})
}

func TestAccResourceIndexTemplateDataStreamEmptyObject(t *testing.T) {
	templateName := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)

	versionutils.SkipIfUnsupported(t, minSupportedAllowCustomRoutingVersion, versionutils.FlavorAny)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceIndexTemplateDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"template_name":        config.StringVariable(templateName),
					"hidden":               config.BoolVariable(true),
					"allow_custom_routing": config.BoolVariable(true),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "name", templateName),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "data_stream.hidden", "true"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "data_stream.allow_custom_routing", "true"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables: config.Variables{
					"template_name": config.StringVariable(templateName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "name", templateName),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "data_stream.hidden", "false"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "data_stream.allow_custom_routing", "false"),
				),
			},
		},
	})
}

func TestAccResourceIndexTemplateEmptyCollections(t *testing.T) {
	templateName := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)

	versionutils.SkipIfUnsupported(t, index.MinSupportedIgnoreMissingComponentTemplateVersion, versionutils.FlavorAny)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceIndexTemplateDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"template_name":  config.StringVariable(templateName),
					"component_name": config.StringVariable(templateName + "-comp@custom"),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "name", templateName),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_index_template.test", "composed_of.*", templateName+"-comp@custom"),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_index_template.test", "ignore_missing_component_templates.*", templateName+"-comp@custom"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables: config.Variables{
					"template_name": config.StringVariable(templateName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "name", templateName),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "composed_of.#", "0"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "ignore_missing_component_templates.#", "0"),
				),
			},
		},
	})
}

func TestAccResourceIndexTemplateCollectionGrowth(t *testing.T) {
	templateName := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)

	versionutils.SkipIfUnsupported(t, index.MinSupportedIgnoreMissingComponentTemplateVersion, versionutils.FlavorAny)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceIndexTemplateDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"template_name": config.StringVariable(templateName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "name", templateName),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "composed_of.#", "0"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "ignore_missing_component_templates.#", "0"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables: config.Variables{
					"template_name": config.StringVariable(templateName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "name", templateName),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "composed_of.#", "1"),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_index_template.test", "composed_of.*", fmt.Sprintf("%s-comp-a@custom", templateName)),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "ignore_missing_component_templates.#", "1"),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_index_template.test", "ignore_missing_component_templates.*", fmt.Sprintf("%s-comp-b@custom", templateName)),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("expand"),
				ConfigVariables: config.Variables{
					"template_name": config.StringVariable(templateName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "name", templateName),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "composed_of.#", "2"),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_index_template.test", "composed_of.*", fmt.Sprintf("%s-comp-a@custom", templateName)),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_index_template.test", "composed_of.*", fmt.Sprintf("%s-comp-b@custom", templateName)),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "ignore_missing_component_templates.#", "2"),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_index_template.test", "ignore_missing_component_templates.*", fmt.Sprintf("%s-comp-b@custom", templateName)),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_index_template.test", "ignore_missing_component_templates.*", fmt.Sprintf("%s-comp-c@custom", templateName)),
				),
			},
		},
	})
}

func TestAccResourceIndexTemplatePriorityZeroBoundary(t *testing.T) {
	templateName := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceIndexTemplateDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"template_name": config.StringVariable(templateName),
					"priority":      config.IntegerVariable(0),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "name", templateName),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_index_template.test", "priority", "0"),
				),
			},
		},
	})
}

func testCheckTemplateAliasAttrCleared(aliasName, attrName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		const resourceName = "elasticstack_elasticsearch_index_template.test"
		aliasPrefix, err := templateAliasPrefix(s, resourceName, aliasName)
		if err != nil {
			return err
		}

		value, ok := s.RootModule().Resources[resourceName].Primary.Attributes[aliasPrefix+"."+attrName]
		if ok && value != "" {
			return fmt.Errorf("expected %s.%s to be cleared, got %q", aliasPrefix, attrName, value)
		}
		return nil
	}
}

func testCheckTemplateAliasBoolAttrFalseOrAbsent(aliasName, attrName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		const resourceName = "elasticstack_elasticsearch_index_template.test"
		aliasPrefix, err := templateAliasPrefix(s, resourceName, aliasName)
		if err != nil {
			return err
		}

		value, ok := s.RootModule().Resources[resourceName].Primary.Attributes[aliasPrefix+"."+attrName]
		if ok && value != "" && value != falseValue {
			return fmt.Errorf("expected %s.%s to be false or absent, got %q", aliasPrefix, attrName, value)
		}
		return nil
	}
}

func testCheckTemplateLifecycleAttrCleared(attrName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		const resourceName = "elasticstack_elasticsearch_index_template.test"
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("resource not found in state: %s", resourceName)
		}

		for key, value := range rs.Primary.Attributes {
			if strings.HasPrefix(key, "template.lifecycle.") && strings.HasSuffix(key, "."+attrName) && value != "" {
				return fmt.Errorf("expected lifecycle attribute %s to be cleared, got %q", key, value)
			}
		}
		return nil
	}
}

func testCheckNoTemplateAliases(resourceName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("resource not found in state: %s", resourceName)
		}

		for key, value := range rs.Primary.Attributes {
			if strings.HasPrefix(key, "template.alias.") && strings.HasSuffix(key, ".name") && value != "" {
				return fmt.Errorf("expected no template aliases for %s, found %s=%q", resourceName, key, value)
			}
		}
		return nil
	}
}

func testCheckDataStreamAttrFalseOrAbsent(resourceName, attrName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("resource not found in state: %s", resourceName)
		}

		value, ok := rs.Primary.Attributes["data_stream."+attrName]
		if ok && value != falseValue && value != "" {
			return fmt.Errorf("expected data_stream.%s to be false or absent, got %q", attrName, value)
		}
		return nil
	}
}

func testCheckAttrEmptyOrAbsent(attrName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		const resourceName = "elasticstack_elasticsearch_index_template.test"
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("resource not found in state: %s", resourceName)
		}

		value, ok := rs.Primary.Attributes[attrName]
		if ok && value != "" {
			return fmt.Errorf("expected %s to be empty or absent, got %q", attrName, value)
		}
		return nil
	}
}

func testCheckAttrZeroOrAbsent(resourceName, attrName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("resource not found in state: %s", resourceName)
		}

		value, ok := rs.Primary.Attributes[attrName]
		if ok && value != "" && value != "0" {
			return fmt.Errorf("expected %s to be zero or absent, got %q", attrName, value)
		}
		return nil
	}
}

func templateAliasPrefix(s *terraform.State, resourceName, aliasName string) (string, error) {
	rs, ok := s.RootModule().Resources[resourceName]
	if !ok {
		return "", fmt.Errorf("resource not found in state: %s", resourceName)
	}

	for key, value := range rs.Primary.Attributes {
		if strings.HasPrefix(key, "template.alias.") && strings.HasSuffix(key, ".name") && value == aliasName {
			return strings.TrimSuffix(key, ".name"), nil
		}
	}

	return "", fmt.Errorf("alias %q not found for %s", aliasName, resourceName)
}

func indexTemplateESEndpoints() []string {
	rawEndpoints := os.Getenv("ELASTICSEARCH_ENDPOINTS")
	parts := strings.Split(rawEndpoints, ",")
	endpoints := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			endpoints = append(endpoints, part)
		}
	}
	return endpoints
}
