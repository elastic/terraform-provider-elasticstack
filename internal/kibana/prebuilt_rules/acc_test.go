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

package prebuiltrules_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/elastic/terraform-provider-elasticstack/generated/kbapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/acctest"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients/kibanaoapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients/kibanautil"
	"github.com/elastic/terraform-provider-elasticstack/internal/versionutils"
	"github.com/google/uuid"
	"github.com/hashicorp/go-version"
	"github.com/hashicorp/terraform-plugin-testing/config"
	sdkacctest "github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/stretchr/testify/require"
)

var (
	minVersionPrebuiltRules = version.Must(version.NewVersion("8.0.0"))
)

func TestAccResourcePrebuiltRules(t *testing.T) {
	// Despite its name, this subtest does not target the Kibana "default" space: sharing it with
	// other acceptance tests (e.g. elastic_defend_integration_policy) made the delete/reinstall
	// flow non-deterministic. It installs into its own randomly named space, created by the
	// fixture, and the install resource references that space so Terraform creates it first.
	t.Run("default", func(t *testing.T) {
		spaceID := "security_rules" + sdkacctest.RandStringFromCharSet(4, sdkacctest.CharSetAlphaNum)
		testAccResourcePrebuiltRules(t, spaceID)
	})
}

func testAccResourcePrebuiltRules(t *testing.T, spaceID string) {
	versionutils.SkipIfUnsupported(t, minVersionPrebuiltRules, versionutils.FlavorAny)

	// Captured from the initial create step so the post-reinstall step can
	// assert the dataset returned to its original, deterministic shape
	// instead of only checking that the counters are set.
	var initialRulesInstalled, initialTimelinesInstalled string

	resource.ParallelTest(t, resource.TestCase{
		PreCheck: func() { acctest.PreCheck(t) },
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"space_id": config.StringVariable(spaceID),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("elasticstack_kibana_install_prebuilt_rules.test", "id"),
					resource.TestCheckResourceAttr("elasticstack_kibana_install_prebuilt_rules.test", "space_id", spaceID),
					resource.TestCheckResourceAttrSet("elasticstack_kibana_install_prebuilt_rules.test", "rules_installed"),
					resource.TestCheckResourceAttrSet("elasticstack_kibana_install_prebuilt_rules.test", "rules_not_installed"),
					resource.TestCheckResourceAttrSet("elasticstack_kibana_install_prebuilt_rules.test", "rules_not_updated"),
					resource.TestCheckResourceAttrSet("elasticstack_kibana_install_prebuilt_rules.test", "timelines_installed"),
					resource.TestCheckResourceAttrSet("elasticstack_kibana_install_prebuilt_rules.test", "timelines_not_installed"),
					resource.TestCheckResourceAttrSet("elasticstack_kibana_install_prebuilt_rules.test", "timelines_not_updated"),
					resource.TestCheckResourceAttrWith("elasticstack_kibana_install_prebuilt_rules.test", "rules_installed", func(value string) error {
						initialRulesInstalled = value
						return nil
					}),
					resource.TestCheckResourceAttrWith("elasticstack_kibana_install_prebuilt_rules.test", "timelines_installed", func(value string) error {
						initialTimelinesInstalled = value
						return nil
					}),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"space_id": config.StringVariable(spaceID),
				},
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
				PreConfig: func() {
					// PlanOnly steps skip Check functions, so assert the _status delta here.
					before := readPrebuiltRulesStatus(t, spaceID)
					deleteSingleDetectionRule(t, spaceID)
					// Allow for brief lag between the rule delete and the _status counters.
					require.NoError(t, waitForStatusDelta(t, spaceID, before))
				},
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"space_id": config.StringVariable(spaceID),
				},
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectKnownValue("elasticstack_kibana_install_prebuilt_rules.test", tfjsonpath.New("rules_not_installed"), knownvalue.Int64Exact(0)),
						plancheck.ExpectKnownValue("elasticstack_kibana_install_prebuilt_rules.test", tfjsonpath.New("rules_not_updated"), knownvalue.Int64Exact(0)),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("elasticstack_kibana_install_prebuilt_rules.test", "id"),
					resource.TestCheckResourceAttr("elasticstack_kibana_install_prebuilt_rules.test", "space_id", spaceID),
					resource.TestCheckResourceAttr("elasticstack_kibana_install_prebuilt_rules.test", "rules_not_installed", "0"),
					resource.TestCheckResourceAttrSet("elasticstack_kibana_install_prebuilt_rules.test", "rules_not_updated"),
					resource.TestCheckResourceAttr("elasticstack_kibana_install_prebuilt_rules.test", "timelines_not_installed", "0"),
					resource.TestCheckResourceAttrSet("elasticstack_kibana_install_prebuilt_rules.test", "timelines_not_updated"),
					resource.TestCheckResourceAttrWith("elasticstack_kibana_install_prebuilt_rules.test", "rules_installed", func(value string) error {
						if value != initialRulesInstalled {
							return fmt.Errorf("expected rules_installed to return to its pre-delete value %q after reinstall, got %q", initialRulesInstalled, value)
						}
						return nil
					}),
					resource.TestCheckResourceAttrWith("elasticstack_kibana_install_prebuilt_rules.test", "timelines_installed", func(value string) error {
						if value != initialTimelinesInstalled {
							return fmt.Errorf("expected timelines_installed to remain unchanged at %q after reinstall, got %q", initialTimelinesInstalled, value)
						}
						return nil
					}),
				),
			},
		},
	})
}

func TestAccResourcePrebuiltRulesDefaultSpaceID(t *testing.T) {
	versionutils.SkipIfUnsupported(t, minVersionPrebuiltRules, versionutils.FlavorAny)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck: func() { acctest.PreCheck(t) },
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("elasticstack_kibana_install_prebuilt_rules.test", "id"),
					resource.TestCheckResourceAttr("elasticstack_kibana_install_prebuilt_rules.test", "space_id", "default"),
					resource.TestCheckResourceAttrSet("elasticstack_kibana_install_prebuilt_rules.test", "rules_installed"),
					resource.TestCheckResourceAttrSet("elasticstack_kibana_install_prebuilt_rules.test", "rules_not_installed"),
					resource.TestCheckResourceAttrSet("elasticstack_kibana_install_prebuilt_rules.test", "rules_not_updated"),
					resource.TestCheckResourceAttrSet("elasticstack_kibana_install_prebuilt_rules.test", "timelines_installed"),
					resource.TestCheckResourceAttrSet("elasticstack_kibana_install_prebuilt_rules.test", "timelines_not_installed"),
					resource.TestCheckResourceAttrSet("elasticstack_kibana_install_prebuilt_rules.test", "timelines_not_updated"),
				),
			},
		},
	})
}

// TestAccResourcePrebuiltRulesSpaceIDForcesReplace verifies that changing
// space_id on an existing prebuilt rules resource actually triggers the
// RequiresReplace plan modifier, not just that the resource defaults to and
// reflects a given space_id.
func TestAccResourcePrebuiltRulesSpaceIDForcesReplace(t *testing.T) {
	versionutils.SkipIfUnsupported(t, minVersionPrebuiltRules, versionutils.FlavorAny)

	spaceAID := "security_rules_a_" + sdkacctest.RandStringFromCharSet(4, sdkacctest.CharSetAlphaNum)
	spaceBID := "security_rules_b_" + sdkacctest.RandStringFromCharSet(4, sdkacctest.CharSetAlphaNum)
	resourceID := "elasticstack_kibana_install_prebuilt_rules.test"

	resource.Test(t, resource.TestCase{
		PreCheck: func() { acctest.PreCheck(t) },
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("force_replace"),
				ConfigVariables: config.Variables{
					"space_a_id":      config.StringVariable(spaceAID),
					"space_b_id":      config.StringVariable(spaceBID),
					"active_space_id": config.StringVariable(spaceAID),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(resourceID, "id"),
					resource.TestCheckResourceAttr(resourceID, "space_id", spaceAID),
					resource.TestCheckResourceAttrSet(resourceID, "rules_installed"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("force_replace"),
				ConfigVariables: config.Variables{
					"space_a_id":      config.StringVariable(spaceAID),
					"space_b_id":      config.StringVariable(spaceBID),
					"active_space_id": config.StringVariable(spaceBID),
				},
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceID, plancheck.ResourceActionDestroyBeforeCreate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(resourceID, "id"),
					resource.TestCheckResourceAttr(resourceID, "space_id", spaceBID),
					resource.TestCheckResourceAttrSet(resourceID, "rules_installed"),
				),
			},
		},
	})
}

// TestAccResourcePrebuiltRulesKibanaConnection exercises the kibana_connection
// override block, which is injected by the shared Kibana resource envelope but
// had no dedicated fixture for this resource.
func TestAccResourcePrebuiltRulesKibanaConnection(t *testing.T) {
	versionutils.SkipIfUnsupported(t, minVersionPrebuiltRules, versionutils.FlavorAny)

	resourceID := "elasticstack_kibana_install_prebuilt_rules.test"

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			acctest.PreCheck(t)
			acctest.PreCheckWithExplicitKibanaEndpoint(t)
		},
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("kibana_connection"),
				ConfigVariables:          acctest.KibanaConnectionVariables(),
				Check:                    prebuiltRulesKibanaConnectionChecks(resourceID),
			},
		},
	})
}

func prebuiltRulesKibanaConnectionChecks(resourceID string) resource.TestCheckFunc {
	checks := []resource.TestCheckFunc{
		resource.TestCheckResourceAttrSet(resourceID, "id"),
		resource.TestCheckResourceAttr(resourceID, "space_id", "default"),
		resource.TestCheckResourceAttrSet(resourceID, "rules_installed"),
		resource.TestCheckResourceAttr(resourceID, "kibana_connection.#", "1"),
		resource.TestCheckResourceAttr(resourceID, "kibana_connection.0.endpoints.0", acctest.KibanaConnectionEndpoint()),
		resource.TestCheckResourceAttr(resourceID, "kibana_connection.0.insecure", "false"),
	}
	checks = append(checks, acctest.KibanaConnectionAuthChecks(resourceID)...)

	return resource.ComposeAggregateTestCheckFunc(checks...)
}

// prebuiltRulesStatus mirrors the _status counters asserted around the delete step.
type prebuiltRulesStatus struct {
	RulesInstalled        int
	RulesNotInstalled     int
	RulesNotUpdated       int
	TimelinesNotInstalled int
	TimelinesNotUpdated   int
}

// statusDeltaAfterRuleDeleteError verifies that deleting one bundled prebuilt rule moved
// exactly one rule from installed to not-installed and left every other counter unchanged.
func statusDeltaAfterRuleDeleteError(before, after prebuiltRulesStatus) error {
	var errs []error
	if after.RulesNotInstalled != before.RulesNotInstalled+1 {
		errs = append(errs, fmt.Errorf("rules_not_installed should increase by exactly 1: before=%d after=%d", before.RulesNotInstalled, after.RulesNotInstalled))
	}
	if after.RulesInstalled != before.RulesInstalled-1 {
		errs = append(errs, fmt.Errorf("rules_installed should decrease by exactly 1: before=%d after=%d", before.RulesInstalled, after.RulesInstalled))
	}
	if after.RulesNotUpdated != before.RulesNotUpdated {
		errs = append(errs, fmt.Errorf("rules_not_updated should be unchanged: before=%d after=%d", before.RulesNotUpdated, after.RulesNotUpdated))
	}
	if after.TimelinesNotInstalled != before.TimelinesNotInstalled {
		errs = append(errs, fmt.Errorf("timelines_not_installed should be unchanged: before=%d after=%d", before.TimelinesNotInstalled, after.TimelinesNotInstalled))
	}
	if after.TimelinesNotUpdated != before.TimelinesNotUpdated {
		errs = append(errs, fmt.Errorf("timelines_not_updated should be unchanged: before=%d after=%d", before.TimelinesNotUpdated, after.TimelinesNotUpdated))
	}
	return errors.Join(errs...)
}

const statusDeltaTimeout = 30 * time.Second

// waitForStatusDelta polls _status until the counters reflect exactly one deleted prebuilt
// rule, returning the last mismatch (or read error) if that does not happen in time.
func waitForStatusDelta(t *testing.T, spaceID string, before prebuiltRulesStatus) error {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), statusDeltaTimeout)
	defer cancel()

	oapiClient, err := newPrebuiltRulesOapiClient()
	if err != nil {
		return err
	}

	return pollStatusDelta(ctx, before, time.Second, func(ctx context.Context) (prebuiltRulesStatus, error) {
		return tryReadPrebuiltRulesStatus(ctx, oapiClient, spaceID)
	})
}

// pollStatusDelta calls read every interval until the delta is correct or ctx ends. Both the
// reads and the waits between them are bound by ctx, so a stalled read cannot outlive the deadline.
func pollStatusDelta(ctx context.Context, before prebuiltRulesStatus, interval time.Duration, read func(context.Context) (prebuiltRulesStatus, error)) error {
	for {
		after, err := read(ctx)
		if err == nil {
			err = statusDeltaAfterRuleDeleteError(before, after)
		}
		if err == nil {
			return nil
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("timed out waiting for expected _status delta: %w", errors.Join(err, ctx.Err()))
		case <-time.After(interval):
		}
	}
}

func readPrebuiltRulesStatus(t *testing.T, spaceID string) prebuiltRulesStatus {
	t.Helper()

	oapiClient, err := newPrebuiltRulesOapiClient()
	require.NoError(t, err)

	status, err := tryReadPrebuiltRulesStatus(t.Context(), oapiClient, spaceID)
	require.NoError(t, err)

	return status
}

func newPrebuiltRulesOapiClient() (*kibanaoapi.Client, error) {
	client, err := clients.NewAcceptanceTestingKibanaScopedClient()
	if err != nil {
		return nil, err
	}

	return client.GetKibanaOapiClient(), nil
}

func tryReadPrebuiltRulesStatus(ctx context.Context, oapiClient *kibanaoapi.Client, spaceID string) (prebuiltRulesStatus, error) {
	resp, diags := kibanaoapi.GetPrebuiltRulesStatus(ctx, oapiClient, spaceID)
	if diags.HasError() {
		return prebuiltRulesStatus{}, fmt.Errorf("failed to read prebuilt rules status: %v", diags)
	}
	if resp.JSON200 == nil {
		return prebuiltRulesStatus{}, errors.New("prebuilt rules status response had no body")
	}

	return prebuiltRulesStatus{
		RulesInstalled:        resp.JSON200.RulesInstalled,
		RulesNotInstalled:     resp.JSON200.RulesNotInstalled,
		RulesNotUpdated:       resp.JSON200.RulesNotUpdated,
		TimelinesNotInstalled: resp.JSON200.TimelinesNotInstalled,
		TimelinesNotUpdated:   resp.JSON200.TimelinesNotUpdated,
	}, nil
}

// findEligibleRuleID returns the ID of the first rule that is a bundled prebuilt rule:
// `immutable` is true (deprecated, but still returned) or `rule_source.type` is "external".
func findEligibleRuleID(rules []map[string]any) (string, bool) {
	for _, rule := range rules {
		immutable, _ := rule["immutable"].(bool)
		ruleSource, _ := rule["rule_source"].(map[string]any)
		sourceType, _ := ruleSource["type"].(string)
		if !immutable && sourceType != "external" {
			continue
		}
		if id, ok := rule["id"].(string); ok && id != "" {
			return id, true
		}
	}

	return "", false
}

func TestFindEligibleRuleID(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		rules  []map[string]any
		wantID string
		wantOK bool
	}{
		{name: "nil", rules: nil},
		{
			name:  "only custom rules",
			rules: []map[string]any{{"id": "a", "immutable": false, "rule_source": map[string]any{"type": "internal"}}, {"id": "b"}},
		},
		{
			name:   "skips custom, picks first immutable",
			rules:  []map[string]any{{"id": "a", "immutable": false}, {"id": "b", "immutable": true}, {"id": "c", "immutable": true}},
			wantID: "b",
			wantOK: true,
		},
		{
			name:   "external rule_source without immutable",
			rules:  []map[string]any{{"id": "a"}, {"id": "b", "rule_source": map[string]any{"type": "external"}}},
			wantID: "b",
			wantOK: true,
		},
		{
			name:  "eligible rule without id is ignored",
			rules: []map[string]any{{"immutable": true}},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			id, ok := findEligibleRuleID(tc.rules)
			require.Equal(t, tc.wantOK, ok)
			require.Equal(t, tc.wantID, id)
		})
	}
}

func TestStatusDeltaAfterRuleDeleteError(t *testing.T) {
	t.Parallel()

	before := prebuiltRulesStatus{RulesInstalled: 10, RulesNotInstalled: 2, RulesNotUpdated: 1, TimelinesNotInstalled: 3, TimelinesNotUpdated: 4}

	tests := []struct {
		name    string
		mutate  func(*prebuiltRulesStatus)
		wantErr string
	}{
		{name: "expected delta", mutate: func(a *prebuiltRulesStatus) { a.RulesInstalled--; a.RulesNotInstalled++ }},
		{name: "no change", mutate: func(*prebuiltRulesStatus) {}, wantErr: "rules_not_installed"},
		{name: "installed not decremented", mutate: func(a *prebuiltRulesStatus) { a.RulesNotInstalled++ }, wantErr: "rules_installed"},
		{name: "not_updated changed", mutate: func(a *prebuiltRulesStatus) { a.RulesInstalled--; a.RulesNotInstalled++; a.RulesNotUpdated++ }, wantErr: "rules_not_updated"},
		{name: "timelines_not_installed changed", mutate: func(a *prebuiltRulesStatus) { a.RulesInstalled--; a.RulesNotInstalled++; a.TimelinesNotInstalled++ }, wantErr: "timelines_not_installed"},
		{name: "timelines_not_updated changed", mutate: func(a *prebuiltRulesStatus) { a.RulesInstalled--; a.RulesNotInstalled++; a.TimelinesNotUpdated-- }, wantErr: "timelines_not_updated"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			after := before
			tc.mutate(&after)
			err := statusDeltaAfterRuleDeleteError(before, after)
			if tc.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorContains(t, err, tc.wantErr)
		})
	}
}

func TestPollStatusDelta(t *testing.T) {
	t.Parallel()

	before := prebuiltRulesStatus{RulesInstalled: 10, RulesNotInstalled: 2}
	good := prebuiltRulesStatus{RulesInstalled: 9, RulesNotInstalled: 3}

	t.Run("succeeds after transient errors and lag", func(t *testing.T) {
		t.Parallel()
		calls := 0
		err := pollStatusDelta(t.Context(), before, time.Millisecond, func(context.Context) (prebuiltRulesStatus, error) {
			calls++
			switch calls {
			case 1:
				return prebuiltRulesStatus{}, errors.New("transient")
			case 2:
				return before, nil // counters have not caught up yet
			}
			return good, nil
		})
		require.NoError(t, err)
		require.Equal(t, 3, calls)
	})

	t.Run("stalled read is bounded by the context", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
		defer cancel()

		start := time.Now()
		err := pollStatusDelta(ctx, before, time.Millisecond, func(ctx context.Context) (prebuiltRulesStatus, error) {
			<-ctx.Done() // simulates an HTTP call that only returns when cancelled
			return prebuiltRulesStatus{}, ctx.Err()
		})
		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.Less(t, time.Since(start), 5*time.Second)
	})

	t.Run("persistent mismatch times out with the last delta error", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
		defer cancel()

		err := pollStatusDelta(ctx, before, time.Millisecond, func(context.Context) (prebuiltRulesStatus, error) {
			return before, nil
		})
		require.ErrorContains(t, err, "rules_not_installed")
		require.ErrorIs(t, err, context.DeadlineExceeded)
	})
}

func deleteSingleDetectionRule(t *testing.T, spaceID string) {
	unsupported, err := versionutils.CheckIfVersionIsUnsupported(minVersionPrebuiltRules)()
	require.NoError(t, err)

	if unsupported {
		return
	}

	client, err := clients.NewAcceptanceTestingKibanaScopedClient()
	require.NoError(t, err)

	oapiClient := client.GetKibanaOapiClient()

	// A single large page is enough: the subtest's space is isolated, so the bundled
	// prebuilt set is the only writer of rules in it.
	perPage := 500
	resp, err := oapiClient.API.FindRulesWithResponse(t.Context(), &kbapi.FindRulesParams{PerPage: &perPage}, kibanautil.SpaceAwarePathRequestEditor(spaceID))
	require.NoError(t, err)
	require.Equal(t, 200, resp.StatusCode())
	require.NotNil(t, resp.JSON200)

	rules := make([]map[string]any, 0, len(resp.JSON200.Data))
	for _, rule := range resp.JSON200.Data {
		ruleBytes, marshalErr := rule.MarshalJSON()
		require.NoError(t, marshalErr)

		var ruleMap map[string]any
		require.NoError(t, json.Unmarshal(ruleBytes, &ruleMap))
		rules = append(rules, ruleMap)
	}

	id, found := findEligibleRuleID(rules)
	require.True(t, found, "no prebuilt rule (immutable or rule_source.type=external) found among %d rules in space %q", len(rules), spaceID)

	idUUID, err := uuid.Parse(id)
	require.NoError(t, err)

	deleteResp, err := oapiClient.API.DeleteRuleWithResponse(t.Context(), spaceID, &kbapi.DeleteRuleParams{Id: &idUUID})
	require.NoError(t, err)
	require.Equal(t, 200, deleteResp.StatusCode())
}
