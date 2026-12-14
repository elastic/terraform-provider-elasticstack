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

package securityuser_test

import (
	"context"
	_ "embed"
	"fmt"
	"regexp"
	"testing"

	"github.com/elastic/terraform-provider-elasticstack/internal/acctest"
	"github.com/elastic/terraform-provider-elasticstack/internal/acctest/checks"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients"
	esclient "github.com/elastic/terraform-provider-elasticstack/internal/clients/elasticsearch"
	"github.com/hashicorp/terraform-plugin-testing/config"
	sdkacctest "github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"golang.org/x/crypto/bcrypt"
)

func TestAccResourceSecurityUser(t *testing.T) {
	// generate a random username
	username := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	const resourceName = "elasticstack_elasticsearch_security_user.test"
	const password = "qwerty123"
	const updatedPassword = "qwerty456!"

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceSecurityUserDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("coverage_create"),
				ConfigVariables: config.Variables{
					"username": config.StringVariable(username),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(resourceName, "id"),
					resource.TestCheckResourceAttr(resourceName, "username", username),
					resource.TestCheckResourceAttr(resourceName, "full_name", "Test User"),
					resource.TestCheckResourceAttr(resourceName, "email", ""),
					resource.TestCheckResourceAttr(resourceName, "enabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "roles.#", "2"),
					resource.TestCheckTypeSetElemAttr(resourceName, "roles.*", "kibana_admin"),
					resource.TestCheckTypeSetElemAttr(resourceName, "roles.*", "viewer"),
					resource.TestCheckResourceAttr(resourceName, "metadata", `{"env":"test","tier":"gold"}`),
					resource.TestCheckResourceAttr(resourceName, "password", password),
					resource.TestCheckNoResourceAttr(resourceName, "password_wo_version"),
					checks.CheckUserCanAuthenticate(username, password),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("coverage_update"),
				ConfigVariables: config.Variables{
					"username": config.StringVariable(username),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "full_name", "Updated Test User"),
					resource.TestCheckResourceAttr(resourceName, "email", "test@example.com"),
					resource.TestCheckResourceAttr(resourceName, "enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "roles.#", "2"),
					resource.TestCheckTypeSetElemAttr(resourceName, "roles.*", "kibana_user"),
					resource.TestCheckTypeSetElemAttr(resourceName, "roles.*", "monitoring_user"),
					resource.TestCheckResourceAttr(resourceName, "metadata", `{"env":"prod","owner":"platform","tier":"gold"}`),
					resource.TestCheckResourceAttr(resourceName, "password", updatedPassword),
					resource.TestCheckNoResourceAttr(resourceName, "password_wo_version"),
					checks.CheckUserCannotAuthenticate(username, updatedPassword),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("coverage_remove_optional"),
				ConfigVariables: config.Variables{
					"username": config.StringVariable(username),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "full_name", "Reset User"),
					resource.TestCheckResourceAttr(resourceName, "email", ""),
					resource.TestCheckResourceAttr(resourceName, "enabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "roles.#", "1"),
					resource.TestCheckTypeSetElemAttr(resourceName, "roles.*", "viewer"),
					resource.TestCheckResourceAttr(resourceName, "metadata", `{"env":"prod","owner":"platform","tier":"gold"}`),
					resource.TestCheckNoResourceAttr(resourceName, "password"),
					resource.TestCheckNoResourceAttr(resourceName, "password_wo_version"),
					checks.CheckUserCanAuthenticate(username, updatedPassword),
				),
			},
		},
	})
}

func TestAccResourceSecurityUserUsernameRequiresReplace(t *testing.T) {
	const resourceName = "elasticstack_elasticsearch_security_user.test"
	initialUsername := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	replacementUsername := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceSecurityUserDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"username": config.StringVariable(initialUsername),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "username", initialUsername),
					resource.TestCheckResourceAttr(resourceName, "full_name", ""),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"username": config.StringVariable(replacementUsername),
				},
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionDestroyBeforeCreate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "username", replacementUsername),
					resource.TestCheckResourceAttr(resourceName, "full_name", ""),
				),
			},
		},
	})
}

func TestAccResourceSecurityUserEmptyMetadata(t *testing.T) {
	// Regression test for https://github.com/elastic/terraform-provider-elasticstack/issues/3437.
	// `metadata = jsonencode({})` previously produced a "Provider produced
	// inconsistent result after apply" error because readUser overwrote the
	// "{}" plan value with null whenever the Elasticsearch API returned an
	// empty metadata object.
	username := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	const resourceName = "elasticstack_elasticsearch_security_user.test"

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceSecurityUserDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("empty"),
				ConfigVariables: config.Variables{
					"username": config.StringVariable(username),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "username", username),
					resource.TestCheckResourceAttr(resourceName, "metadata", "{}"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("empty"),
				ConfigVariables: config.Variables{
					"username": config.StringVariable(username),
				},
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func TestAccResourceSecurityUserWithPasswordHash(t *testing.T) {
	username := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	const resourceName = "elasticstack_elasticsearch_security_user.test"
	const password = "HashPass123!"
	passwordHashBytes, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("failed to generate bcrypt hash for acceptance test: %s", err)
	}
	passwordHash := string(passwordHashBytes)

	const updatedPassword = "HashPass456!"
	updatedPasswordHashBytes, err := bcrypt.GenerateFromPassword([]byte(updatedPassword), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("failed to generate bcrypt hash for acceptance test: %s", err)
	}
	updatedPasswordHash := string(updatedPasswordHashBytes)

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceSecurityUserDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create_password_hash"),
				ConfigVariables: config.Variables{
					"username":      config.StringVariable(username),
					"password_hash": config.StringVariable(passwordHash),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(resourceName, "id"),
					resource.TestCheckResourceAttr(resourceName, "username", username),
					resource.TestCheckResourceAttr(resourceName, "full_name", "Hashed Password User"),
					resource.TestCheckResourceAttr(resourceName, "roles.#", "1"),
					resource.TestCheckTypeSetElemAttr(resourceName, "roles.*", "kibana_user"),
					resource.TestCheckResourceAttr(resourceName, "password_hash", passwordHash),
					resource.TestCheckNoResourceAttr(resourceName, "password"),
					resource.TestCheckNoResourceAttr(resourceName, "password_wo_version"),
					checks.CheckUserCanAuthenticate(username, password),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create_password_hash"),
				ConfigVariables: config.Variables{
					"username":      config.StringVariable(username),
					"password_hash": config.StringVariable(updatedPasswordHash),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "password_hash", updatedPasswordHash),
					resource.TestCheckNoResourceAttr(resourceName, "password"),
					checks.CheckUserCanAuthenticate(username, updatedPassword),
				),
			},
		},
	})
}

func TestAccImportedUserDoesNotResetPassword(t *testing.T) {
	username := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	initialPassword := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	userUpdatedPassword := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceSecurityUserDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("no_password"),
				ConfigVariables: config.Variables{
					"username": config.StringVariable(username),
				},
				SkipFunc: func() (bool, error) {
					client, err := clients.NewAcceptanceTestingElasticsearchScopedClient()
					if err != nil {
						return false, err
					}
					typedClient := client.GetESClient()
					_, err = typedClient.Security.PutUser(username).
						Roles("kibana_admin").
						Password(initialPassword).
						Do(context.Background())
					if err != nil {
						return false, fmt.Errorf("failed to manually create import test user [%s]: %w", username, err)
					}
					return false, nil
				},
				ResourceName: "elasticstack_elasticsearch_security_user.test",
				ImportStateIdFunc: func(_ *terraform.State) (string, error) {
					client, err := clients.NewAcceptanceTestingElasticsearchScopedClient()
					if err != nil {
						return "", err
					}
					clusterID, diag := client.ClusterID(context.Background())
					if diag.HasError() {
						return "", fmt.Errorf("failed to get cluster uuid: %s", diag[0].Summary())
					}

					return fmt.Sprintf("%s/%s", *clusterID, username), nil
				},
				ImportState:        true,
				ImportStatePersist: true,
				ImportStateCheck: func(is []*terraform.InstanceState) error {
					importedUsername := is[0].Attributes["username"]
					if importedUsername != username {
						return fmt.Errorf("expected imported username [%s] to equal [%s]", importedUsername, username)
					}

					if _, ok := is[0].Attributes["password"]; ok {
						return fmt.Errorf("expected imported user to not have a password set - got [%s]", is[0].Attributes["password"])
					}

					return nil
				},
				Check: checks.CheckUserCanAuthenticate(username, initialPassword),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("no_password"),
				ConfigVariables: config.Variables{
					"username": config.StringVariable(username),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_user.test", "username", username),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_user.test", "roles.*", "kibana_admin"),
					resource.TestCheckNoResourceAttr("elasticstack_elasticsearch_security_user.test", "password"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_user.test", "full_name", "Test User"),
					checks.CheckUserCanAuthenticate(username, initialPassword),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables: config.Variables{
					"username": config.StringVariable(username),
					"role":     config.StringVariable("kibana_admin"),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_user.test", "email", "test@example.com"),
					resource.TestCheckResourceAttrSet("elasticstack_elasticsearch_security_user.test", "password"),
				),
			},
			{
				SkipFunc: func() (bool, error) {
					client, err := clients.NewAcceptanceTestingElasticsearchScopedClient()
					if err != nil {
						return false, err
					}
					typedClient := client.GetESClient()
					_, err = typedClient.Security.ChangePassword().
						Username(username).
						Password(userUpdatedPassword).
						Do(context.Background())
					if err != nil {
						return false, fmt.Errorf("failed to change password for user [%s]: %w", username, err)
					}
					return false, nil
				},
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables: config.Variables{
					"username": config.StringVariable(username),
					"role":     config.StringVariable("kibana_user"),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_user.test", "email", "test@example.com"),
					resource.TestCheckResourceAttrSet("elasticstack_elasticsearch_security_user.test", "password"),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_user.test", "roles.*", "kibana_user"),
					checks.CheckUserCanAuthenticate(username, userUpdatedPassword),
				),
			},
		},
	})
}

//go:embed testdata/TestAccResourceSecurityUserFromSDK/create/main.tf
var sdkCreateConfig string

func TestAccResourceSecurityUserFromSDK(t *testing.T) {
	username := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)

	resource.Test(t, resource.TestCase{
		PreCheck: func() { acctest.PreCheck(t) },
		Steps: []resource.TestStep{
			{
				// Create the user with the last provider version where the user resource was built on the SDK
				ExternalProviders: map[string]resource.ExternalProvider{
					"elasticstack": {
						Source:            "elastic/elasticstack",
						VersionConstraint: "0.12.1",
					},
				},
				Config: sdkCreateConfig,
				ConfigVariables: config.Variables{
					"username": config.StringVariable(username),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_user.test", "username", username),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_user.test", "roles.*", "kibana_user"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"username": config.StringVariable(username),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_user.test", "username", username),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_user.test", "roles.*", "kibana_user"),
					resource.TestCheckNoResourceAttr("elasticstack_elasticsearch_security_user.test", "metadata"),
				),
			},
		},
	})
}

func TestAccResourceSecurityUserWithPasswordWo(t *testing.T) {
	username := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	password1 := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	password2 := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceSecurityUserDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"username":         config.StringVariable(username),
					"password":         config.StringVariable(password1),
					"password_version": config.StringVariable("v1"),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_user.test", "username", username),
					resource.TestCheckTypeSetElemAttr("elasticstack_elasticsearch_security_user.test", "roles.*", "kibana_user"),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_user.test", "password_wo_version", "v1"),
					resource.TestCheckNoResourceAttr("elasticstack_elasticsearch_security_user.test", "password"),
					checks.CheckUserCanAuthenticate(username, password1),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"username":         config.StringVariable(username),
					"password":         config.StringVariable(password2),
					"password_version": config.StringVariable("v2"),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_user.test", "username", username),
					resource.TestCheckResourceAttr("elasticstack_elasticsearch_security_user.test", "password_wo_version", "v2"),
					checks.CheckUserCanAuthenticate(username, password2),
				),
			},
		},
	})
}

func TestAccResourceSecurityUserCreateFailsIfExists(t *testing.T) {
	username := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	initialPassword := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	conflictingPassword := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	const resourceName = "elasticstack_elasticsearch_security_user.test"

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceSecurityUserDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				PreConfig: func() {
					putUserOutOfBand(t, username, initialPassword)
					t.Cleanup(func() { deleteUserOutOfBand(t, username) })
				},
				ConfigDirectory: acctest.NamedTestCaseDirectory("conflicting"),
				ConfigVariables: config.Variables{
					"username": config.StringVariable(username),
					"password": config.StringVariable(conflictingPassword),
				},
				ExpectError: regexp.MustCompile(fmt.Sprintf(
					`(?s)Security\s+user\s+"%[1]s"\s+already\s+exists.*not\s+in\s+the\s+Terraform\s+state.*`+
						`terraform import elasticstack_elasticsearch_security_user\.<name> '[^'/]+/%[1]s'.*id = "[^"/]+/%[1]s"`,
					username,
				)),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("existing"),
				ConfigVariables: config.Variables{
					"username": config.StringVariable(username),
				},
				ResourceName:       resourceName,
				ImportState:        true,
				ImportStatePersist: true,
				ImportStateIdFunc:  userImportID(username),
				ImportStateCheck: func(is []*terraform.InstanceState) error {
					if len(is) != 1 {
						return fmt.Errorf("expected 1 imported instance, got %d", len(is))
					}
					attrs := is[0].Attributes
					if attrs["full_name"] != "Test User" || attrs["roles.#"] != "1" || attrs["roles.0"] != "kibana_admin" {
						return fmt.Errorf("the existing user was modified by the failed create: %v", attrs)
					}
					return nil
				},
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("existing"),
				ConfigVariables: config.Variables{
					"username": config.StringVariable(username),
				},
				ConfigPlanChecks: resource.ConfigPlanChecks{
					// Importing a user created without an email can leave a cosmetic
					// in-place update (email null vs ""), so only assert that nothing
					// is created or replaced.
					PreApply: []plancheck.PlanCheck{expectNoCreateOrReplace{resourceName}},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "username", username),
					checks.CheckUserCanAuthenticate(username, initialPassword),
				),
			},
		},
	})
}

func putUserOutOfBand(t *testing.T, username, password string) {
	t.Helper()
	client, err := clients.NewAcceptanceTestingElasticsearchScopedClient()
	if err != nil {
		t.Fatalf("failed to create acceptance testing client: %v", err)
	}
	_, err = client.GetESClient().Security.PutUser(username).
		Roles("kibana_admin").
		FullName("Test User").
		Password(password).
		Do(t.Context())
	if err != nil {
		t.Fatalf("out-of-band PutUser failed: %v", err)
	}
}

func deleteUserOutOfBand(t *testing.T, username string) {
	t.Helper()
	client, err := clients.NewAcceptanceTestingElasticsearchScopedClient()
	if err != nil {
		t.Logf("cleanup: failed to create client: %v", err)
		return
	}
	_, err = client.GetESClient().Security.DeleteUser(username).Do(context.Background())
	if err != nil && !esclient.IsNotFoundElasticsearchError(err) {
		t.Logf("cleanup: delete user %s: %v", username, err)
	}
}

func userImportID(username string) resource.ImportStateIdFunc {
	return func(_ *terraform.State) (string, error) {
		client, err := clients.NewAcceptanceTestingElasticsearchScopedClient()
		if err != nil {
			return "", err
		}
		clusterID, diags := client.ClusterID(context.Background())
		if diags.HasError() {
			return "", fmt.Errorf("failed to get cluster uuid: %s", diags[0].Summary())
		}
		return fmt.Sprintf("%s/%s", *clusterID, username), nil
	}
}

func checkResourceSecurityUserDestroy(s *terraform.State) error {
	client, err := clients.NewAcceptanceTestingElasticsearchScopedClient()
	if err != nil {
		return err
	}

	for _, rs := range s.RootModule().Resources {
		if rs.Type != "elasticstack_elasticsearch_security_user" {
			continue
		}
		compID, _ := clients.CompositeIDFromStr(rs.Primary.ID)

		typedClient := client.GetESClient()
		_, err = typedClient.Security.GetUser().Username(compID.ResourceID).Do(context.Background())
		if err != nil {
			if esclient.IsNotFoundElasticsearchError(err) {
				continue
			}
			return err
		}

		return fmt.Errorf("User (%s) still exists", compID.ResourceID)
	}
	return nil
}

// expectNoCreateOrReplace asserts that the plan neither creates nor replaces the
// resource: after an import, the existing object is managed in place.
type expectNoCreateOrReplace struct{ address string }

func (e expectNoCreateOrReplace) CheckPlan(_ context.Context, req plancheck.CheckPlanRequest, resp *plancheck.CheckPlanResponse) {
	for _, rc := range req.Plan.ResourceChanges {
		if rc.Address != e.address {
			continue
		}
		if rc.Change.Actions.Create() || rc.Change.Actions.Replace() || rc.Change.Actions.Delete() {
			resp.Error = fmt.Errorf("expected %s to be managed in place after import, got actions %v", e.address, rc.Change.Actions)
		}
		return
	}
}
