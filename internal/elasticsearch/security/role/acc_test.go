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

package role_test

import (
	"context"
	_ "embed"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/elastic/terraform-provider-elasticstack/internal/acctest"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients"
	"github.com/elastic/terraform-provider-elasticstack/internal/elasticsearch/security/role"
	"github.com/elastic/terraform-provider-elasticstack/internal/versionutils"
	"github.com/hashicorp/go-version"
	"github.com/hashicorp/terraform-plugin-testing/config"
	sdkacctest "github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

var minSupportedRoleGlobalRoleVersion = version.Must(version.NewVersion("8.16.0"))
var minSupportedRoleGlobalVersion = version.Must(version.NewVersion("8.2.0"))

func TestAccResourceSecurityRole(t *testing.T) {
	// generate a random username
	roleName := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	roleNameRemoteIndices := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	roleNameDescription := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	roleNameDescriptionEmpty := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceSecurityRoleDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("no_global_create"),
				ConfigVariables: config.Variables{
					"role_name": config.StringVariable(roleName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("elasticstack_elasticsearch_security_role.test", "id"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "name", roleName),
					resource.TestCheckNoResourceAttr("elasticstack_elasticsearch_security_role.test", "global"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "indices.0.allow_restricted_indices", "true"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "indices.0.query", `{"term":{"status":"active"}}`),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "indices.*.names.*", "index1"),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "indices.*.names.*", "index2"),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "cluster.*", "all"),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "run_as.*", "other_user"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "metadata", `{"version":1}`),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(minSupportedRoleGlobalVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"role_name": config.StringVariable(roleName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("elasticstack_elasticsearch_security_role.test", "id"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "name", roleName),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "global", `{"application":{},"profile":{"write":{"applications":["*"]}}}`),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "indices.0.allow_restricted_indices", "true"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "indices.0.query", `{"term":{"status":"active"}}`),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "indices.*.names.*", "index1"),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "indices.*.names.*", "index2"),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "cluster.*", "all"),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "run_as.*", "other_user"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "metadata", `{"version":1}`),
					resource.TestCheckTypeSetElemNestedAttrs("elasticstack_elasticsearch_security_role.test", "applications.*", map[string]string{
						"application": "myapp",
					}),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "applications.*.privileges.*", "admin"),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "applications.*.privileges.*", "read"),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "applications.*.resources.*", "*"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(minSupportedRoleGlobalRoleVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("global_role_create"),
				ConfigVariables: config.Variables{
					"role_name": config.StringVariable(roleName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("elasticstack_elasticsearch_security_role.test", "id"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "name", roleName),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "global", `{"application":{},"profile":{"write":{"applications":["*"]}},"role":{}}`),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "indices.0.allow_restricted_indices", "true"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "indices.0.query", `{"term":{"status":"active"}}`),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "indices.*.names.*", "index1"),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "indices.*.names.*", "index2"),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "cluster.*", "all"),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "run_as.*", "other_user"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "metadata", `{"version":1}`),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables: config.Variables{
					"role_name": config.StringVariable(roleName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "name", roleName),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "indices.*.names.*", "index1"),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "indices.*.names.*", "index2"),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "cluster.*", "all"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "run_as.#", "0"),
					resource.TestCheckNoResourceAttr("elasticstack_elasticsearch_security_role.test", "indices.0.query"),
					resource.TestCheckNoResourceAttr("elasticstack_elasticsearch_security_role.test", "global"),
					resource.TestCheckNoResourceAttr("elasticstack_elasticsearch_security_role.test", "applications.#"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "metadata", `{"version":1}`),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables: config.Variables{
					"role_name": config.StringVariable(roleName),
				},
				ResourceName: "elasticstack_elasticsearch_security_role.test",
				ImportState:  true,
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(role.MinSupportedRemoteIndicesVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("remote_indices_create"),
				ConfigVariables: config.Variables{
					"role_name": config.StringVariable(roleNameRemoteIndices),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("elasticstack_elasticsearch_security_role.test", "id"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "name", roleNameRemoteIndices),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "indices.0.allow_restricted_indices", "true"),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "indices.*.names.*", "index1"),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "indices.*.names.*", "index2"),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "cluster.*", "all"),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "run_as.*", "other_user"),
					resource.TestCheckNoResourceAttr("elasticstack_elasticsearch_security_role.test", "global"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "metadata", `{"version":1}`),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "remote_indices.*.clusters.*", "test-cluster"),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "remote_indices.*.names.*", "sample"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "remote_indices.0.allow_restricted_indices", "true"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "remote_indices.0.query", `{"match_all":{}}`),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "remote_indices.*.field_security.grant.*", "sample"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(role.MinSupportedRemoteIndicesVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("remote_indices_update"),
				ConfigVariables: config.Variables{
					"role_name": config.StringVariable(roleNameRemoteIndices),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "name", roleNameRemoteIndices),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "indices.*.names.*", "index1"),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "indices.*.names.*", "index2"),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "cluster.*", "all"),
					resource.TestCheckNoResourceAttr("elasticstack_elasticsearch_security_role.test", "run_as.#"),
					resource.TestCheckNoResourceAttr("elasticstack_elasticsearch_security_role.test", "global"),
					resource.TestCheckNoResourceAttr("elasticstack_elasticsearch_security_role.test", "applications.#"),
					resource.TestCheckNoResourceAttr("elasticstack_elasticsearch_security_role.test", "remote_indices.0.query"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "metadata", `{"version":1}`),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "remote_indices.*.clusters.*", "test-cluster2"),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "remote_indices.*.names.*", "sample2"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "remote_indices.0.allow_restricted_indices", "false"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(role.MinSupportedDescriptionVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("description_create"),
				ConfigVariables: config.Variables{
					"role_name": config.StringVariable(roleNameDescription),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "name", roleNameDescription),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "description", "test description"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(role.MinSupportedDescriptionVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("description_update"),
				ConfigVariables: config.Variables{
					"role_name": config.StringVariable(roleNameDescription),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "name", roleNameDescription),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "description", "updated test description"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(role.MinSupportedDescriptionVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("description_empty"),
				ConfigVariables: config.Variables{
					"role_name": config.StringVariable(roleNameDescriptionEmpty),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "name", roleNameDescriptionEmpty),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "description", ""),
				),
			},
		},
	})
}

func TestAccResourceSecurityRoleEmptySets(t *testing.T) {
	// generate a random username
	roleName := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceSecurityRoleDestroy,
		Steps: []resource.TestStep{
			{
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(role.MinSupportedRemoteIndicesVersion),
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"role_name": config.StringVariable(roleName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "name", roleName),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "indices.0.allow_restricted_indices", "false"),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "indices.*.names.*", "index1"),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "indices.*.names.*", "index2"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "cluster.#", "0"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "run_as.#", "0"),
					resource.TestCheckNoResourceAttr("elasticstack_elasticsearch_security_role.test", "global"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "metadata", `{}`),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "indices.*.field_security.grant.*", "*"),
					resource.TestCheckTypeSetElemNestedAttrs("elasticstack_elasticsearch_security_role.test", "applications.*", map[string]string{
						"application": "myapp",
					}),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "applications.*.privileges.*", "admin"),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "applications.*.privileges.*", "read"),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "applications.*.resources.*", "*"),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "remote_indices.*.field_security.grant.*", "sample"),
				),
			},
		},
	})
}

//go:embed testdata/TestAccResourceSecurityRoleFromSDK/create/main.tf
var sdkCreateTestConfig string

func TestAccResourceSecurityRoleFromSDK(t *testing.T) {
	roleName := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	resource.ParallelTest(t, resource.TestCase{
		PreCheck: func() { acctest.PreCheck(t) },
		Steps: []resource.TestStep{
			{
				// Create the role with the last provider version where the role resource was built on the SDK
				ExternalProviders: map[string]resource.ExternalProvider{
					"elasticstack": {
						Source:            "elastic/elasticstack",
						VersionConstraint: "0.12.2",
					},
				},
				SkipFunc: versionutils.CheckIfVersionIsUnsupported(role.MinSupportedRemoteIndicesVersion),
				Config:   sdkCreateTestConfig,
				ConfigVariables: config.Variables{
					"role_name": config.StringVariable(roleName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "name", roleName),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "indices.0.allow_restricted_indices", "true"),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "indices.*.names.*", "index1"),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "indices.*.names.*", "index2"),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "cluster.*", "all"),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "run_as.*", "other_user"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"role_name": config.StringVariable(roleName),
				},
				SkipFunc: versionutils.CheckIfVersionIsUnsupported(role.MinSupportedRemoteIndicesVersion),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "name", roleName),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "indices.0.allow_restricted_indices", "true"),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "indices.*.names.*", "index1"),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "indices.*.names.*", "index2"),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "cluster.*", "all"),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_role.test", "run_as.*", "other_user"),
				),
			},
		},
	})
}

// TestAccResourceSecurityRoleDetectsOutOfBandDrift asserts that changes made
// to a role outside Terraform (e.g. via Kibana UI or a direct Elasticsearch
// API call) produce a non-empty plan after refresh, and that state is updated
// to reflect the drifted values.
//
// Regression coverage for https://github.com/elastic/terraform-provider-elasticstack/issues/1693:
// the Plugin Framework Read implementation previously wrote its result to
// req.State (discarded) instead of resp.State (persisted), silently hiding
// all drift on description, metadata, and other role attributes.
func TestAccResourceSecurityRoleDetectsOutOfBandDrift(t *testing.T) {
	// Skip the entire test on stacks that don't support the `description`
	// role attribute. The step-level SkipFuncs already cover the apply/plan
	// phases, but the out-of-band PreConfig PUT sends `description` in the
	// body and would fail with "unexpected field [description]" on older
	// stacks because PreConfig runs regardless of SkipFunc.
	notSupported, err := versionutils.CheckIfVersionIsUnsupported(role.MinSupportedDescriptionVersion)()
	if err != nil {
		t.Fatalf("could not determine server version: %v", err)
	}
	if notSupported {
		t.Skipf("skipping: TestAccResourceSecurityRoleDetectsOutOfBandDrift requires Elastic Stack >= %s (role description support)", role.MinSupportedDescriptionVersion)
	}

	roleName := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceSecurityRoleDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(role.MinSupportedDescriptionVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("initial"),
				ConfigVariables:          config.Variables{"role_name": config.StringVariable(roleName)},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "description", "initial description"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "metadata", `{"source":"terraform"}`),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(role.MinSupportedDescriptionVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("initial"),
				ConfigVariables:          config.Variables{"role_name": config.StringVariable(roleName)},
				PreConfig: func() {
					mutateRoleOutOfBand(t, roleName, `{
  "cluster": ["monitor"],
  "indices": [{"names":["logs-*"],"privileges":["read"]}],
  "applications": [],
  "run_as": [],
  "metadata": {"source":"console"},
  "description": "drifted description"
}`)
				},
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "description", "drifted description"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_role.test", "metadata", `{"source":"console"}`),
				),
			},
		},
	})
}

func TestAccResourceSecurityRoleAllowRestrictedIndicesAppend(t *testing.T) {
	roleName := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	resourceName := "elasticstack_elasticsearch_security_role.test"

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceSecurityRoleDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"role_name":   config.StringVariable(roleName),
					"index_names": config.ListVariable(config.StringVariable("logs-*")),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", roleName),
					resource.TestCheckResourceAttr(resourceName, "indices.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "indices.0.allow_restricted_indices", "false"),
					resource.TestCheckTypeSetElemAttr(resourceName, "indices.*.names.*", "logs-*"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"role_name": config.StringVariable(roleName),
					"index_names": config.ListVariable(
						config.StringVariable("logs-*"),
						config.StringVariable("metrics-*"),
					),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", roleName),
					resource.TestCheckResourceAttr(resourceName, "indices.#", "2"),
					resource.TestCheckResourceAttr(resourceName, "indices.0.allow_restricted_indices", "false"),
					resource.TestCheckResourceAttr(resourceName, "indices.1.allow_restricted_indices", "false"),
					resource.TestCheckTypeSetElemAttr(resourceName, "indices.*.names.*", "logs-*"),
					resource.TestCheckTypeSetElemAttr(resourceName, "indices.*.names.*", "metrics-*"),
				),
			},
		},
	})
}

func TestAccResourceSecurityRoleRemoteAllowRestrictedIndicesAppend(t *testing.T) {
	roleName := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	resourceName := "elasticstack_elasticsearch_security_role.test"

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceSecurityRoleDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(role.MinSupportedRemoteIndicesVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"role_name":   config.StringVariable(roleName),
					"index_names": config.ListVariable(config.StringVariable("logs-*")),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", roleName),
					resource.TestCheckResourceAttr(resourceName, "remote_indices.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "remote_indices.0.allow_restricted_indices", "false"),
					resource.TestCheckTypeSetElemAttr(resourceName, "remote_indices.*.names.*", "logs-*"),
					resource.TestCheckTypeSetElemAttr(resourceName, "remote_indices.*.clusters.*", "test-cluster"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				SkipFunc:                 versionutils.CheckIfVersionIsUnsupported(role.MinSupportedRemoteIndicesVersion),
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"role_name": config.StringVariable(roleName),
					"index_names": config.ListVariable(
						config.StringVariable("logs-*"),
						config.StringVariable("metrics-*"),
					),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", roleName),
					resource.TestCheckResourceAttr(resourceName, "remote_indices.#", "2"),
					resource.TestCheckResourceAttr(resourceName, "remote_indices.0.allow_restricted_indices", "false"),
					resource.TestCheckResourceAttr(resourceName, "remote_indices.1.allow_restricted_indices", "false"),
					resource.TestCheckTypeSetElemAttr(resourceName, "remote_indices.*.names.*", "logs-*"),
					resource.TestCheckTypeSetElemAttr(resourceName, "remote_indices.*.names.*", "metrics-*"),
				),
			},
		},
	})
}

func TestAccResourceSecurityRoleApplicationsUpdate(t *testing.T) {
	roleName := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	resourceName := "elasticstack_elasticsearch_security_role.test"

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceSecurityRoleDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("apps_initial"),
				ConfigVariables:          config.Variables{"role_name": config.StringVariable(roleName)},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckTypeSetElemNestedAttrs(resourceName, "applications.*", map[string]string{
						"application": "myapp",
					}),
					resource.TestCheckTypeSetElemAttr(resourceName, "applications.*.privileges.*", "read"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("apps_updated"),
				ConfigVariables:          config.Variables{"role_name": config.StringVariable(roleName)},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckTypeSetElemNestedAttrs(resourceName, "applications.*", map[string]string{
						"application": "myapp",
					}),
					resource.TestCheckTypeSetElemAttr(resourceName, "applications.*.privileges.*", "admin"),
					resource.TestCheckTypeSetElemAttr(resourceName, "applications.*.privileges.*", "write"),
				),
			},
		},
	})
}

func TestAccResourceSecurityRolePreservesStaleCompositeIDOnUpdate(t *testing.T) {
	roleName := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	staleID := "00000000-0000-0000-0000-000000000000/" + roleName
	resourceName := "elasticstack_elasticsearch_security_role.test"

	resource.ParallelTest(t, resource.TestCase{
		PreCheck: func() {
			acctest.PreCheck(t)
			mutateRoleOutOfBand(t, roleName, `{
  "cluster": ["all"],
  "metadata": {"version": 1}
}`)
			t.Cleanup(func() { deleteRoleOutOfBand(t, roleName) })
		},
		CheckDestroy: checkResourceSecurityRoleDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"role_name": config.StringVariable(roleName),
				},
				ResourceName:       resourceName,
				ImportState:        true,
				ImportStatePersist: true,
				ImportStateId:      staleID,
				ImportStateCheck: func(is []*terraform.InstanceState) error {
					if len(is) != 1 {
						return fmt.Errorf("expected 1 imported instance, got %d", len(is))
					}
					if is[0].ID != staleID {
						return fmt.Errorf("imported id = %q, want %q", is[0].ID, staleID)
					}
					return nil
				},
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables: config.Variables{
					"role_name": config.StringVariable(roleName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "id", staleID),
					resource.TestCheckResourceAttr(resourceName, "name", roleName),
					resource.TestCheckTypeSetElemAttr(resourceName, "cluster.*", "monitor"),
					resource.TestCheckResourceAttr(resourceName, "metadata", `{"version":2}`),
				),
			},
		},
	})
}

func TestAccResourceSecurityRoleCreateFailsIfExists(t *testing.T) {
	roleName := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	resourceName := "elasticstack_elasticsearch_security_role.test"

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceSecurityRoleDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				PreConfig: func() {
					mutateRoleOutOfBand(t, roleName, `{
  "cluster": ["all"],
  "metadata": {"version": 1}
}`)
					t.Cleanup(func() { deleteRoleOutOfBand(t, roleName) })
				},
				ConfigDirectory: acctest.NamedTestCaseDirectory("conflicting"),
				ConfigVariables: config.Variables{
					"role_name": config.StringVariable(roleName),
				},
				ExpectError: regexp.MustCompile(fmt.Sprintf(
					`(?s)Security\s+role\s+"%[1]s"\s+already\s+exists.*not\s+in\s+the\s+Terraform\s+state.*`+
						`terraform import elasticstack_elasticsearch_security_role\.<name> '[^'/]+/%[1]s'.*id = "[^"/]+/%[1]s"`,
					roleName,
				)),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("existing"),
				ConfigVariables: config.Variables{
					"role_name": config.StringVariable(roleName),
				},
				ResourceName:       resourceName,
				ImportState:        true,
				ImportStatePersist: true,
				ImportStateIdFunc:  roleImportID(roleName),
				ImportStateCheck: func(is []*terraform.InstanceState) error {
					if len(is) != 1 {
						return fmt.Errorf("expected 1 imported instance, got %d", len(is))
					}
					attrs := is[0].Attributes
					if attrs["cluster.#"] != "1" || attrs["cluster.0"] != "all" {
						return fmt.Errorf("the existing role was modified by the failed create: %v", attrs)
					}
					return nil
				},
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("existing"),
				ConfigVariables: config.Variables{
					"role_name": config.StringVariable(roleName),
				},
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", roleName),
					resource.TestCheckTypeSetElemAttr(resourceName, "cluster.*", "all"),
				),
			},
		},
	})
}

func roleImportID(roleName string) resource.ImportStateIdFunc {
	return func(_ *terraform.State) (string, error) {
		client, err := clients.NewAcceptanceTestingElasticsearchScopedClient()
		if err != nil {
			return "", err
		}
		clusterID, diags := client.ClusterID(context.Background())
		if diags.HasError() {
			return "", fmt.Errorf("failed to get cluster uuid: %s", diags[0].Summary())
		}
		return fmt.Sprintf("%s/%s", *clusterID, roleName), nil
	}
}

func mutateRoleOutOfBand(t *testing.T, roleName, body string) {
	t.Helper()
	client, err := clients.NewAcceptanceTestingElasticsearchScopedClient()
	if err != nil {
		t.Fatalf("failed to create acceptance testing client: %v", err)
	}
	typedClient := client.GetESClient()
	_, err = typedClient.Security.PutRole(roleName).Raw(strings.NewReader(body)).Do(t.Context())
	if err != nil {
		t.Fatalf("out-of-band PutRole failed: %v", err)
	}
}

func deleteRoleOutOfBand(t *testing.T, roleName string) {
	t.Helper()
	client, err := clients.NewAcceptanceTestingElasticsearchScopedClient()
	if err != nil {
		t.Logf("cleanup: failed to create client: %v", err)
		return
	}
	_, err = client.GetESClient().Security.DeleteRole(roleName).Do(context.Background())
	if err != nil {
		t.Logf("cleanup: delete role %s: %v", roleName, err)
	}
}

func checkResourceSecurityRoleDestroy(s *terraform.State) error {
	client, err := clients.NewAcceptanceTestingElasticsearchScopedClient()
	if err != nil {
		return err
	}

	for _, rs := range s.RootModule().Resources {
		if rs.Type != "elasticstack_elasticsearch_security_role" {
			continue
		}
		compID, _ := clients.CompositeIDFromStr(rs.Primary.ID)

		exists, err := client.GetESClient().Security.GetRole().Name(compID.ResourceID).IsSuccess(context.Background())
		if err != nil {
			return err
		}
		if exists {
			return fmt.Errorf("role (%s) still exists", compID.ResourceID)
		}
	}
	return nil
}
