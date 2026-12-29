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

package spaces_test

import (
	"context"
	_ "embed"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/elastic/terraform-provider-elasticstack/internal/acctest"
	"github.com/elastic/terraform-provider-elasticstack/internal/acctest/checks"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients/kibanaoapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/versionutils"
	"github.com/hashicorp/go-version"
	"github.com/hashicorp/terraform-plugin-testing/config"
	sdkacctest "github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

var minSelfManagedVersionForSpaceSolution = version.Must(version.NewVersion("8.18.0"))

// testCheckSolutionIfSupported asserts that solution is set on stack
// versions that support the field, and is skipped entirely on versions that
// don't. It's deliberately a set-only check: this helper runs against a
// resource whose state may have carried a prior step's explicit solution
// value forward (via the solution attribute's UseStateForUnknown plan
// modifier), so it cannot assert one single exact default value.
func testCheckSolutionIfSupported(resourceName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		unsupported, err := versionutils.CheckIfVersionIsUnsupported(minSelfManagedVersionForSpaceSolution)()
		if err != nil {
			return err
		}
		if unsupported {
			return nil
		}
		return resource.TestCheckResourceAttrSet(resourceName, "solution")(s)
	}
}

// testCheckSolutionDefaultIfSupported asserts the true default for solution
// on a resource that was freshly created with solution omitted from config,
// on stack versions that support the field (skipped entirely otherwise).
// Although Kibana's UI presents an omitted solution as "classic", that
// value is derived for display rather than persisted: the single-space GET
// used by this resource's Read returns no solution at all for a space that
// never had one explicitly set, so the attribute is absent from state.
func testCheckSolutionDefaultIfSupported(resourceName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		unsupported, err := versionutils.CheckIfVersionIsUnsupported(minSelfManagedVersionForSpaceSolution)()
		if err != nil {
			return err
		}
		if unsupported {
			return nil
		}
		return resource.TestCheckNoResourceAttr(resourceName, "solution")(s)
	}
}

func TestAccResourceSpace(t *testing.T) {
	spaceID := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceSpaceDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"space_id": config.StringVariable(spaceID),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_space.test_space", "space_id", spaceID),
					resource.TestCheckResourceAttr("elasticstack_kibana_space.test_space", "name", fmt.Sprintf("Name %s", spaceID)),
					resource.TestCheckResourceAttr("elasticstack_kibana_space.test_space", "description", "Test Space"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables: config.Variables{
					"space_id": config.StringVariable(spaceID),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_space.test_space", "space_id", spaceID),
					resource.TestCheckResourceAttr("elasticstack_kibana_space.test_space", "name", fmt.Sprintf("Updated %s", spaceID)),
					resource.TestCheckResourceAttr("elasticstack_kibana_space.test_space", "description", "Updated space description"),
					resource.TestCheckResourceAttr("elasticstack_kibana_space.test_space", "disabled_features.#", "2"),
					resource.TestCheckTypeSetElemAttr("elasticstack_kibana_space.test_space", "disabled_features.*", "ingestManager"),
					resource.TestCheckTypeSetElemAttr("elasticstack_kibana_space.test_space", "disabled_features.*", "enterpriseSearch"),
					resource.TestCheckResourceAttr("elasticstack_kibana_space.test_space", "initials", "AB"),
					resource.TestCheckResourceAttr("elasticstack_kibana_space.test_space", "color", "#FFFFFF"),
					resource.TestCheckResourceAttrWith("elasticstack_kibana_space.test_space", "image_url", func(v string) error {
						if !strings.HasPrefix(v, "data:image/png;base64,") {
							return fmt.Errorf("expected image_url to start with data:image/png;base64,, got %q", v)
						}
						return nil
					}),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("with_single_initials"),
				ConfigVariables: config.Variables{
					"space_id": config.StringVariable(spaceID),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_space.test_space", "initials", "Z"),
					resource.TestCheckResourceAttr("elasticstack_kibana_space.test_space", "disabled_features.#", "0"),
					resource.TestCheckNoResourceAttr("elasticstack_kibana_space.test_space", "image_url"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("with_solution"),
				ConfigVariables: config.Variables{
					"space_id": config.StringVariable(spaceID),
				},
				SkipFunc: versionutils.CheckIfVersionIsUnsupported(minSelfManagedVersionForSpaceSolution),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_space.test_space", "space_id", spaceID),
					resource.TestCheckResourceAttr("elasticstack_kibana_space.test_space", "name", fmt.Sprintf("Solution %s", spaceID)),
					resource.TestCheckResourceAttr("elasticstack_kibana_space.test_space", "description", "Test Space with Solution"),
					resource.TestCheckResourceAttr("elasticstack_kibana_space.test_space", "solution", "security"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("with_solution_oblt"),
				ConfigVariables: config.Variables{
					"space_id": config.StringVariable(spaceID),
				},
				SkipFunc: versionutils.CheckIfVersionIsUnsupported(minSelfManagedVersionForSpaceSolution),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_space.test_space", "space_id", spaceID),
					resource.TestCheckResourceAttr("elasticstack_kibana_space.test_space", "name", fmt.Sprintf("Oblt %s", spaceID)),
					resource.TestCheckResourceAttr("elasticstack_kibana_space.test_space", "description", "Test Space with Oblt Solution"),
					resource.TestCheckResourceAttr("elasticstack_kibana_space.test_space", "solution", "oblt"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"space_id": config.StringVariable(spaceID),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_space.test_space", "space_id", spaceID),
					resource.TestCheckResourceAttr("elasticstack_kibana_space.test_space", "name", fmt.Sprintf("Name %s", spaceID)),
					resource.TestCheckResourceAttr("elasticstack_kibana_space.test_space", "description", "Test Space"),
					resource.TestCheckResourceAttr("elasticstack_kibana_space.test_space", "color", "#FFFFFF"),
					resource.TestCheckNoResourceAttr("elasticstack_kibana_space.test_space", "image_url"),
					testCheckSolutionIfSupported("elasticstack_kibana_space.test_space"),
				),
			},
		},
	})
}

// TestAccResourceSpace_ComputedDefaults verifies the computed defaults on a
// truly fresh create where description, disabled_features, initials, color,
// image_url, and solution are all omitted from config (as opposed to being
// carried over from a previous step's state, or explicitly set to an empty
// value). Kibana's single-space GET only returns initials/color when they
// were explicitly stored; the avatar values shown in the Kibana UI (and
// returned by the spaces list API) are derived on the fly from the space
// name rather than persisted, so a fresh, unmodified space has neither
// attribute set.
func TestAccResourceSpace_ComputedDefaults(t *testing.T) {
	spaceID := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceSpaceDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("fresh_defaults"),
				ConfigVariables: config.Variables{
					"space_id": config.StringVariable(spaceID),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_space.test_space", "space_id", spaceID),
					resource.TestCheckResourceAttr("elasticstack_kibana_space.test_space", "name", "Test Coverage Space"),
					resource.TestCheckNoResourceAttr("elasticstack_kibana_space.test_space", "description"),
					resource.TestCheckResourceAttr("elasticstack_kibana_space.test_space", "disabled_features.#", "0"),
					resource.TestCheckNoResourceAttr("elasticstack_kibana_space.test_space", "initials"),
					resource.TestCheckNoResourceAttr("elasticstack_kibana_space.test_space", "color"),
					resource.TestCheckNoResourceAttr("elasticstack_kibana_space.test_space", "image_url"),
					testCheckSolutionDefaultIfSupported("elasticstack_kibana_space.test_space"),
				),
			},
		},
	})
}

// TestAccResourceSpace_validation exercises the failure path of the
// space_id and image_url regex validators, which are otherwise only ever
// exercised with valid input elsewhere in this package.
func TestAccResourceSpace_validation(t *testing.T) {
	spaceID := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)

	resource.Test(t, resource.TestCase{
		PreCheck: func() { acctest.PreCheck(t) },
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("invalid_space_id"),
				PlanOnly:                 true,
				ExpectError:              regexp.MustCompile(`(?s)must only contain lowercase letters, numbers, hyphens,.*underscores`),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("invalid_image_url"),
				ConfigVariables: config.Variables{
					"space_id": config.StringVariable(spaceID),
				},
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`(?s)must be a valid data-URL encoded image`),
			},
		},
	})
}

func TestAccResourceSpace_disabledFeaturesSolutionValidation(t *testing.T) {
	spaceID := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)
	baseVars := config.Variables{
		"space_id": config.StringVariable(spaceID),
	}

	resource.Test(t, resource.TestCase{
		PreCheck: func() { acctest.PreCheck(t) },
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("omitted_solution"),
				ConfigVariables:          baseVars,
				PlanOnly:                 true,
				ExpectNonEmptyPlan:       true,
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("classic_solution"),
				ConfigVariables:          baseVars,
				PlanOnly:                 true,
				ExpectNonEmptyPlan:       true,
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("security_solution"),
				ConfigVariables:          baseVars,
				PlanOnly:                 true,
				ExpectError: regexp.MustCompile(
					`Attribute disabled_features can only be set when solution equals "classic"`,
				),
			},
		},
	})
}

func TestAccResourceSpace_DefaultSpace(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck: func() { acctest.PreCheck(t) },
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("default_space"),
				ResourceName:             "elasticstack_kibana_space.default",
				ImportState:              true,
				ImportStatePersist:       true,
				ImportStateId:            "default",
				ImportStateVerify:        false,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_space.default", "space_id", "default"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("default_space"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_space.default", "space_id", "default"),
					resource.TestCheckResourceAttr("elasticstack_kibana_space.default", "name", "Default"),
				),
			},
		},
	})
}

func TestAccResourceSpace_importState(t *testing.T) {
	spaceID := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceSpaceDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"space_id": config.StringVariable(spaceID),
				},
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"space_id": config.StringVariable(spaceID),
				},
				ResourceName:      "elasticstack_kibana_space.test_space",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

// TestAccResourceSpace_ClearEmptyFields pins the fix for issue #1881:
// without the configuredString helper SDKv2's d.GetOk treats `description = ""`
// as "attribute unset" and omits it from the PUT body, so Kibana silently
// retains the previous description. Terraform state would then read "" while
// Kibana still held the original value, which surfaced as drift on every
// subsequent plan and an apparent inability to clear the field at all.
//
// This test creates a space with a non-empty description, updates the config
// to set description = "", and asserts via the Kibana Spaces API that the
// stored description is actually empty. State-only assertions wouldn't catch
// the regression because the bug was specifically that state and Kibana
// disagreed.
func TestAccResourceSpace_ClearEmptyFields(t *testing.T) {
	spaceID := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceSpaceDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("with_description"),
				ConfigVariables: config.Variables{
					"space_id": config.StringVariable(spaceID),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_space.test_space", "description", "initial description"),
					checkResourceSpaceAPIDescription(spaceID, "initial description"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("empty_description"),
				ConfigVariables: config.Variables{
					"space_id": config.StringVariable(spaceID),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_space.test_space", "description", ""),
					checkResourceSpaceAPIDescription(spaceID, ""),
				),
			},
		},
	})
}

// TestAccResourceSpace_DescriptionLifecycle walks the Optional-only description
// attribute through unset -> empty -> set -> removed and asserts the state value
// and an empty plan at every step (the #2759 class of bug).
//
// KNOWN BUG, pinned on purpose: the fourth step (removed: set -> unset) fails
// with "Provider produced inconsistent result after apply: .description: was
// null, but now ...". update.go sends a nil description and the Kibana PUT keeps
// the stored value instead of dropping it (TestAccResourceSpace_ClearEmptyFields,
// #1881, documents the same behavior). This test expects that error; when the
// provider is fixed, remove the ExpectError below so the step asserts null.
func TestAccResourceSpace_DescriptionLifecycle(t *testing.T) {
	spaceID := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)

	steps := acctest.AttributeLifecycleSteps(acctest.AttributeLifecycle{
		ResourceAddress:          "elasticstack_kibana_space.test_space",
		AttributePath:            tfjsonpath.New("description"),
		SetValue:                 "lifecycle description",
		Unset:                    acctest.NamedTestCaseDirectory("unset"),
		Empty:                    acctest.NamedTestCaseDirectory("empty"),
		Set:                      acctest.NamedTestCaseDirectory("set"),
		Removed:                  acctest.NamedTestCaseDirectory("removed"),
		ConfigVariables:          config.Variables{"space_id": config.StringVariable(spaceID)},
		ProtoV6ProviderFactories: acctest.Providers,
	})
	// KNOWN BUG: flip (delete this line) when the description-removal bug is fixed.
	steps[3].ExpectError = regexp.MustCompile("inconsistent result after apply")

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceSpaceDestroy,
		Steps:        steps,
	})
}

// checkResourceSpaceAPIDescription queries the Kibana Spaces API directly and
// asserts the stored description matches expected. Used by
// TestAccResourceSpace_ClearEmptyFields to prove the empty-string update
// actually reached Kibana, not just terraform state.
func checkResourceSpaceAPIDescription(spaceID, expected string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		scopedClient, err := clients.NewAcceptanceTestingKibanaScopedClient()
		if err != nil {
			return err
		}
		oapiClient := scopedClient.GetKibanaOapiClient()
		space, diags := kibanaoapi.GetSpace(context.Background(), oapiClient, spaceID)
		if diags.HasError() {
			return fmt.Errorf("error fetching space %q: %s", spaceID, diags[0].Detail())
		}
		if space == nil {
			return fmt.Errorf("space %q not found via Kibana Spaces API", spaceID)
		}
		got := ""
		if space.Description != nil {
			got = *space.Description
		}
		if got != expected {
			return fmt.Errorf("Kibana API description for space %q: got %q, want %q", spaceID, got, expected)
		}
		return nil
	}
}

var checkResourceSpaceDestroy = checks.KibanaResourceDestroyCheck(
	"elasticstack_kibana_space",
	func(ctx context.Context, client *kibanaoapi.Client, id string) (bool, error) {
		space, diags := kibanaoapi.GetSpace(ctx, client, id)
		if diags.HasError() {
			return false, fmt.Errorf("error checking space destroy: %s", diags[0].Detail())
		}
		return space != nil, nil
	},
)

//go:embed testdata/TestAccSpaceResourceFromSDK/create/main.tf
var spaceFromSDKCreateConfig string

func TestAccSpaceResourceFromSDK(t *testing.T) {
	spaceID := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceSpaceDestroy,
		Steps: []resource.TestStep{
			{
				ExternalProviders: map[string]resource.ExternalProvider{
					"elasticstack": {
						Source:            "elastic/elasticstack",
						VersionConstraint: "0.15.1",
					},
				},
				Config: spaceFromSDKCreateConfig,
				ConfigVariables: config.Variables{
					"space_id": config.StringVariable(spaceID),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_space.test_space", "space_id", spaceID),
					resource.TestCheckResourceAttr("elasticstack_kibana_space.test_space", "name", fmt.Sprintf("SDK %s", spaceID)),
					resource.TestCheckResourceAttr("elasticstack_kibana_space.test_space", "description", "Space created by the legacy SDK provider"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"space_id": config.StringVariable(spaceID),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("elasticstack_kibana_space.test_space", "space_id", spaceID),
					resource.TestCheckResourceAttr("elasticstack_kibana_space.test_space", "name", fmt.Sprintf("SDK %s", spaceID)),
					resource.TestCheckResourceAttr("elasticstack_kibana_space.test_space", "description", "Space created by the legacy SDK provider"),
				),
			},
		},
	})
}

func TestAccSpacesDataSource_withKibanaConnectionHeaders(t *testing.T) {
	acctest.SkipIfNotAcceptanceTest(t)

	upstreamEndpoint := strings.TrimSpace(os.Getenv("KIBANA_ENDPOINT"))
	if upstreamEndpoint == "" {
		t.Fatal("KIBANA_ENDPOINT must be set")
	}

	const (
		headerName  = "X-Elasticstack-Entity-Acc-Test"
		headerValue = "entity-header-value"
	)
	proxy := acctest.NewRecordingProxy(t, upstreamEndpoint)
	t.Setenv("KIBANA_ENDPOINT", proxy.URL())
	acctest.PreCheckWithExplicitKibanaEndpoint(t)

	resource.Test(t, resource.TestCase{
		PreCheck: func() { acctest.PreCheck(t) },
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("read"),
				ConfigVariables: acctest.KibanaConnectionVariables(config.Variables{
					"header_name":  config.StringVariable(headerName),
					"header_value": config.StringVariable(headerValue),
				}),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(testSpacesResourceName, "id", "spaces"),
					resource.TestCheckResourceAttr(testSpacesResourceName, "kibana_connection.0.headers.%", "1"),
					resource.TestCheckResourceAttr(testSpacesResourceName, "kibana_connection.0.headers."+headerName, headerValue),
					func(_ *terraform.State) error {
						if slices.Contains(proxy.HeaderValues(headerName), headerValue) {
							return nil
						}
						return fmt.Errorf("recording proxy received %d requests but no %s header with value %q", proxy.RequestCount(), headerName, headerValue)
					},
				),
			},
		},
	})
}

func TestAccSpacesDataSource_withoutKibanaConnectionHeaders(t *testing.T) {
	acctest.SkipIfNotAcceptanceTest(t)

	upstreamEndpoint := strings.TrimSpace(os.Getenv("KIBANA_ENDPOINT"))
	if upstreamEndpoint == "" {
		t.Fatal("KIBANA_ENDPOINT must be set")
	}

	proxy := acctest.NewRecordingProxy(t, upstreamEndpoint)
	t.Setenv("KIBANA_ENDPOINT", proxy.URL())
	acctest.PreCheckWithExplicitKibanaEndpoint(t)
	variables := acctest.KibanaConnectionVariables(config.Variables{})

	resource.Test(t, resource.TestCase{
		PreCheck: func() { acctest.PreCheck(t) },
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("read"),
				ConfigVariables:          variables,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(testSpacesResourceName, "id", "spaces"),
					resource.TestCheckNoResourceAttr(testSpacesResourceName, "kibana_connection.0.headers"),
					func(_ *terraform.State) error {
						if proxy.RequestCount() == 0 {
							return fmt.Errorf("recording proxy received no requests")
						}
						return nil
					},
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("read"),
				ConfigVariables:          variables,
				PlanOnly:                 true,
			},
		},
	})
}

func TestAccSpacesDataSource_rejectsCaseInsensitiveDuplicateHeadersBeforeRequest(t *testing.T) {
	acctest.SkipIfNotAcceptanceTest(t)

	var requestCount atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requestCount.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)
	t.Setenv("KIBANA_ENDPOINT", server.URL)

	resource.Test(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("read"),
				ConfigVariables: config.Variables{
					"kibana_endpoint": config.StringVariable(server.URL),
				},
				ExpectError: regexp.MustCompile(`(?s)(X-Proxy-Token.*x-proxy-token|x-proxy-token.*X-Proxy-Token)`),
			},
		},
	})

	if got := requestCount.Load(); got != 0 {
		t.Fatalf("Kibana received %d requests, want 0", got)
	}
}
