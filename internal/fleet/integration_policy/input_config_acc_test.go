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

package integrationpolicy_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/elastic/terraform-provider-elasticstack/generated/kbapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/acctest"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients/fleet"
	"github.com/elastic/terraform-provider-elasticstack/internal/versionutils"
	"github.com/hashicorp/go-version"
	"github.com/hashicorp/terraform-plugin-testing/config"
	sdkacctest "github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const (
	integrationPolicyResourceAddress = "elasticstack_fleet_integration_policy.test_policy"
	outOfBandConfigKey               = "tf_acc_out_of_band"
	concurrentConfigKey              = "tf_acc_concurrent"
)

// readTypedPolicyInputs reads the integration policy referenced by the given
// resource address in the typed (non-simplified) format and returns its inputs
// as generic maps, so that input and stream config can be inspected.
func readTypedPolicyInputs(s *terraform.State, resourceAddress string) (*kbapi.PackagePolicy, []map[string]any, error) {
	rs, ok := s.RootModule().Resources[resourceAddress]
	if !ok {
		return nil, nil, fmt.Errorf("resource %q not found in state", resourceAddress)
	}
	apiClient, err := clients.NewAcceptanceTestingKibanaScopedClient()
	if err != nil {
		return nil, nil, err
	}
	policyID := rs.Primary.Attributes["policy_id"]
	policy, diags := fleet.GetPackagePolicyTyped(context.Background(), apiClient.GetFleetClient(), policyID, "")
	if diags.HasError() || policy == nil {
		return nil, nil, fmt.Errorf("error reading policy %q: %v", policyID, diags)
	}
	data, err := json.Marshal(policy.Inputs)
	if err != nil {
		return nil, nil, err
	}
	var inputs []map[string]any
	if err := json.Unmarshal(data, &inputs); err != nil {
		return nil, nil, err
	}
	return policy, inputs, nil
}

// setInputConfigOutOfBand writes a marker into the input-level config and the
// first stream's config of every input of the test integration policy through
// the typed Fleet API, the way Kibana features such as APM or Osquery store
// data the resource does not manage.
func setInputConfigOutOfBand() resource.TestCheckFunc {
	return func(s *terraform.State) error {
		policy, inputs, err := readTypedPolicyInputs(s, integrationPolicyResourceAddress)
		if err != nil {
			return err
		}
		for _, input := range inputs {
			delete(input, "compiled_input")
			cfg, _ := input["config"].(map[string]any)
			if cfg == nil {
				cfg = map[string]any{}
			}
			cfg[outOfBandConfigKey] = map[string]any{"value": map[string]any{"nested": map[string]any{"secret": "input-marker"}}}
			input["config"] = cfg
			streams, _ := input["streams"].([]any)
			for i, st := range streams {
				stream, _ := st.(map[string]any)
				delete(stream, "compiled_stream")
				if i == 0 {
					stream["config"] = map[string]any{outOfBandConfigKey: map[string]any{"value": "stream-marker"}}
				}
			}
		}

		data, err := json.Marshal(inputs)
		if err != nil {
			return err
		}
		var requestInputs []kbapi.PackagePolicyRequestTypedInput
		if err := json.Unmarshal(data, &requestInputs); err != nil {
			return err
		}
		apiClient, err := clients.NewAcceptanceTestingKibanaScopedClient()
		if err != nil {
			return err
		}
		// Kibana 8.x clears policy_id and output_id on a typed update that
		// omits them, so both are sent back as read.
		req := kbapi.PackagePolicyUpdateRequestTypedInputs{
			Inputs:    &requestInputs,
			PolicyId:  policy.PolicyId,
			PolicyIds: policy.PolicyIds,
			OutputId:  policy.OutputId,
		}
		if _, diags := fleet.UpdatePackagePolicyTyped(context.Background(), apiClient.GetFleetClient(), policy.Id, "", req); diags.HasError() {
			return fmt.Errorf("error writing input config out of band: %v", diags)
		}
		return nil
	}
}

// checkOutOfBandInputConfig asserts the marker written by
// setInputConfigOutOfBand is still present on the server.
func checkOutOfBandInputConfig() resource.TestCheckFunc {
	return func(s *terraform.State) error {
		_, inputs, err := readTypedPolicyInputs(s, integrationPolicyResourceAddress)
		if err != nil {
			return err
		}
		if len(inputs) == 0 {
			return fmt.Errorf("policy has no inputs")
		}
		for _, input := range inputs {
			cfg, _ := input["config"].(map[string]any)
			marker, _ := cfg[outOfBandConfigKey].(map[string]any)
			value, _ := marker["value"].(map[string]any)
			nested, _ := value["nested"].(map[string]any)
			if nested["secret"] != "input-marker" {
				return fmt.Errorf("input %v lost its out-of-band config key %q", input["type"], outOfBandConfigKey)
			}
			streams, _ := input["streams"].([]any)
			if len(streams) == 0 {
				continue
			}
			stream, _ := streams[0].(map[string]any)
			streamCfg, _ := stream["config"].(map[string]any)
			streamMarker, _ := streamCfg[outOfBandConfigKey].(map[string]any)
			if streamMarker["value"] != "stream-marker" {
				return fmt.Errorf("stream %v lost its out-of-band config key %q", stream["data_stream"], outOfBandConfigKey)
			}
		}
		return nil
	}
}

// TestAccResourceIntegrationPolicyPreservesInputConfig verifies that input and
// stream config written outside Terraform survives an update of the policy.
func TestAccResourceIntegrationPolicyPreservesInputConfig(t *testing.T) {
	versionutils.SkipIfUnsupported(t, minVersionIntegrationPolicy, versionutils.FlavorAny)

	policyName := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)
	vars := func() config.Variables {
		return config.Variables{"policy_name": config.StringVariable(policyName)}
	}

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceIntegrationPolicyDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables:          vars(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(integrationPolicyResourceAddress, "id"),
					setInputConfigOutOfBand(),
					checkOutOfBandInputConfig(),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables:          vars(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(integrationPolicyResourceAddress, "description", "IntegrationPolicyTest Policy updated"),
					resource.TestCheckResourceAttr(integrationPolicyResourceAddress, "inputs.tcp-tcp.streams.tcp.generic.vars", tcpGenericVarsExpected8085),
					checkOutOfBandInputConfig(),
				),
			},
		},
	})
}

// TestAccResourceIntegrationPolicyPreservesInputConfigWithOutput verifies that
// writing the input config back keeps the policy's output: Kibana before 9.0.0
// clears output_id on an update that omits it.
func TestAccResourceIntegrationPolicyPreservesInputConfigWithOutput(t *testing.T) {
	versionutils.SkipIfUnsupported(t, minVersionOutputID, versionutils.FlavorAny)

	policyName := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)
	outputID := policyName + "-output"
	vars := func() config.Variables {
		return config.Variables{"policy_name": config.StringVariable(policyName)}
	}

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceIntegrationPolicyDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables:          vars(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(integrationPolicyResourceAddress, "output_id", outputID),
					setInputConfigOutOfBand(),
					checkOutOfBandInputConfig(),
					checkPackagePolicyOutputIDOnServer(outputID),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables:          vars(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(integrationPolicyResourceAddress, "description", "IntegrationPolicyTest Policy updated"),
					resource.TestCheckResourceAttr(integrationPolicyResourceAddress, "output_id", outputID),
					checkOutOfBandInputConfig(),
					checkPackagePolicyOutputIDOnServer(outputID),
				),
			},
		},
	})
}

// typedUpdateProxy forwards requests to Kibana and intercepts typed
// (non-simplified) package policy updates, which is how the input config is
// written back, and counts them in typedUpdates. While failing is set, it
// answers them with an error instead of forwarding them, so that writing the
// config back fails after the simplified update has been applied. When
// writeBefore is set, it adds a key to the input config of the policy once,
// before it forwards the next typed update, as another client (for example
// Osquery assigning a pack) would between the restoring read and the restoring
// update, and records that in wroteBefore.
type typedUpdateProxy struct {
	server       *httptest.Server
	failing      atomic.Bool
	writeBefore  atomic.Bool
	wroteBefore  atomic.Bool
	typedUpdates atomic.Int32
}

// newTypedUpdateProxy starts a typedUpdateProxy in front of the Kibana of the
// acceptance test environment and points the provider under test at it.
func newTypedUpdateProxy(t *testing.T) *typedUpdateProxy {
	t.Helper()
	upstreamEndpoint := strings.TrimSpace(os.Getenv("KIBANA_ENDPOINT"))
	if upstreamEndpoint == "" {
		t.Fatal("KIBANA_ENDPOINT must be set")
	}
	upstream, err := url.Parse(upstreamEndpoint)
	if err != nil {
		t.Fatalf("parse proxy upstream endpoint: %v", err)
	}
	// Created before KIBANA_ENDPOINT points at the proxy, so its requests
	// reach Kibana directly.
	apiClient, err := clients.NewAcceptanceTestingKibanaScopedClient()
	if err != nil {
		t.Fatalf("create the Kibana client: %v", err)
	}
	proxy := &typedUpdateProxy{}
	reverseProxy := httputil.NewSingleHostReverseProxy(upstream)
	proxy.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		typedPackagePolicyUpdate := r.Method == http.MethodPut &&
			strings.Contains(r.URL.Path, "/api/fleet/package_policies/") &&
			r.URL.Query().Get("format") != "simplified"
		if typedPackagePolicyUpdate {
			proxy.typedUpdates.Add(1)
		}
		if proxy.failing.Load() && typedPackagePolicyUpdate {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"statusCode":500,"error":"Internal Server Error","message":"typed update rejected by the acceptance test"}`))
			return
		}
		if typedPackagePolicyUpdate && proxy.writeBefore.CompareAndSwap(true, false) {
			if err := addInputConfigKeyOutOfBand(r.Context(), apiClient.GetFleetClient(), path.Base(r.URL.Path)); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			proxy.wroteBefore.Store(true)
		}
		reverseProxy.ServeHTTP(w, r)
	}))
	t.Cleanup(proxy.server.Close)

	t.Setenv("KIBANA_ENDPOINT", proxy.server.URL)
	if _, ok := os.LookupEnv("FLEET_ENDPOINT"); ok {
		t.Setenv("FLEET_ENDPOINT", proxy.server.URL)
	}
	return proxy
}

// typedUpdateBody returns the body of a typed update that writes the inputs of
// policy back as read, with compiled fields removed and mutate, when not nil,
// applied to each input. It carries the agent policy assignment and the output
// as read, since Kibana 8.x clears them on a typed update that omits them, and
// the given version token.
func typedUpdateBody(policy *kbapi.PackagePolicy, versionToken *string, mutate func(input map[string]any)) ([]byte, error) {
	data, err := json.Marshal(policy.Inputs)
	if err != nil {
		return nil, err
	}
	var inputs []map[string]any
	if err := json.Unmarshal(data, &inputs); err != nil {
		return nil, err
	}
	for _, input := range inputs {
		delete(input, "compiled_input")
		streams, _ := input["streams"].([]any)
		for _, st := range streams {
			if stream, ok := st.(map[string]any); ok {
				delete(stream, "compiled_stream")
			}
		}
		if mutate != nil {
			mutate(input)
		}
	}
	return json.Marshal(struct {
		PolicyID  *string          `json:"policy_id,omitempty"`
		PolicyIDs *[]string        `json:"policy_ids,omitempty"`
		OutputID  *string          `json:"output_id,omitempty"`
		Version   *string          `json:"version,omitempty"`
		Inputs    []map[string]any `json:"inputs"`
	}{policy.PolicyId, policy.PolicyIds, policy.OutputId, versionToken, inputs})
}

// addInputConfigKeyOutOfBand adds concurrentConfigKey to the config of every
// input of the policy through the typed Fleet API, without a version token, as
// another Kibana feature would.
func addInputConfigKeyOutOfBand(ctx context.Context, client *fleet.Client, policyID string) error {
	policy, diags := fleet.GetPackagePolicyTyped(ctx, client, policyID, "")
	if diags.HasError() || policy == nil {
		return fmt.Errorf("error reading policy %q: %v", policyID, diags)
	}
	body, err := typedUpdateBody(policy, nil, func(input map[string]any) {
		cfg, _ := input["config"].(map[string]any)
		if cfg == nil {
			cfg = map[string]any{}
		}
		cfg[concurrentConfigKey] = map[string]any{"value": "concurrent-marker"}
		input["config"] = cfg
	})
	if err != nil {
		return err
	}
	if _, diags := fleet.UpdatePackagePolicyTypedJSON(ctx, client, policyID, "", body); diags.HasError() {
		return fmt.Errorf("error writing policy %q: %v", policyID, diags)
	}
	return nil
}

// checkConcurrentInputConfig asserts whether the key added by
// addInputConfigKeyOutOfBand is present on the server.
func checkConcurrentInputConfig(present bool) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		_, inputs, err := readTypedPolicyInputs(s, integrationPolicyResourceAddress)
		if err != nil {
			return err
		}
		if len(inputs) == 0 {
			return fmt.Errorf("policy has no inputs")
		}
		for _, input := range inputs {
			cfg, _ := input["config"].(map[string]any)
			entry, _ := cfg[concurrentConfigKey].(map[string]any)
			switch found := entry["value"] == "concurrent-marker"; {
			case present && !found:
				return fmt.Errorf("input %v lost the config key %q written by another client during the update", input["type"], concurrentConfigKey)
			case !present && found:
				return fmt.Errorf("input %v still has the config key %q, which the restoring update was expected to replace", input["type"], concurrentConfigKey)
			}
		}
		return nil
	}
}

// minVersionVersionTokenEnforced is the first stack version whose Kibana
// answers a package policy update that carries an outdated version token with
// 409. 8.19.23, 9.4.2 and 9.5.6 accept the token and overwrite.
var minVersionVersionTokenEnforced = version.Must(version.NewVersion("9.6.0"))

// probeOutdatedVersionToken records in rejects whether Kibana rejects a typed
// update of the test integration policy that carries an outdated version
// token. It reads the policy, writes it unchanged so that the token of that
// read is outdated, then sends the inputs as read with that token. A stack that
// accepts the token writes them back unchanged. A stack from
// minVersionVersionTokenEnforced on (a pre-release counts as its release, so
// 9.6.0-SNAPSHOT as 9.6.0) must reject it.
func probeOutdatedVersionToken(rejects *atomic.Bool) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[integrationPolicyResourceAddress]
		if !ok {
			return fmt.Errorf("resource %q not found in state", integrationPolicyResourceAddress)
		}
		policyID := rs.Primary.Attributes["policy_id"]
		ctx := context.Background()
		apiClient, err := clients.NewAcceptanceTestingKibanaScopedClient()
		if err != nil {
			return err
		}
		client := apiClient.GetFleetClient()
		policy, diags := fleet.GetPackagePolicyTyped(ctx, client, policyID, "")
		if diags.HasError() || policy == nil {
			return fmt.Errorf("error reading policy %q: %v", policyID, diags)
		}
		unchanged, err := typedUpdateBody(policy, nil, nil)
		if err != nil {
			return err
		}
		if _, diags := fleet.UpdatePackagePolicyTypedJSON(ctx, client, policyID, "", unchanged); diags.HasError() {
			return fmt.Errorf("error writing policy %q: %v", policyID, diags)
		}
		outdated, err := typedUpdateBody(policy, policy.Version, nil)
		if err != nil {
			return err
		}
		_, status, diags := fleet.UpdatePackagePolicyTypedJSONOnce(ctx, client, policyID, "", outdated)
		switch status {
		case http.StatusConflict:
			rejects.Store(true)
		case http.StatusOK:
			rejects.Store(false)
		default:
			return fmt.Errorf("unexpected answer to an update with an outdated version token: HTTP %d: %v", status, diags)
		}

		esClient, err := clients.NewAcceptanceTestingElasticsearchScopedClient()
		if err != nil {
			return err
		}
		serverVersion, _, diags := clients.AcceptanceServerInfo(ctx, esClient)
		if diags.HasError() {
			return fmt.Errorf("error reading the stack version: %v", diags)
		}
		if serverVersion.Core().GreaterThanOrEqual(minVersionVersionTokenEnforced) && !rejects.Load() {
			return fmt.Errorf("stack %s accepted an update with an outdated version token; Kibana %s and later reject it",
				serverVersion, minVersionVersionTokenEnforced)
		}
		return nil
	}
}

// TestAccResourceIntegrationPolicyRestoreFailureSavesState verifies that when
// writing the input config back fails, the resource reports the error but
// still saves the state of the simplified update, which has been applied.
// `force` is not read back from the API, so the plan after the failed apply is
// only empty when the failed apply saved the new state.
func TestAccResourceIntegrationPolicyRestoreFailureSavesState(t *testing.T) {
	acctest.SkipIfNotAcceptanceTest(t)
	versionutils.SkipIfUnsupported(t, minVersionIntegrationPolicy, versionutils.FlavorAny)

	proxy := newTypedUpdateProxy(t)

	policyName := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)
	vars := func() config.Variables {
		return config.Variables{"policy_name": config.StringVariable(policyName)}
	}

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceIntegrationPolicyDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables:          vars(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckNoResourceAttr(integrationPolicyResourceAddress, "force"),
					setInputConfigOutOfBand(),
					checkOutOfBandInputConfig(),
				),
			},
			{
				PreConfig:                func() { proxy.failing.Store(true) },
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables:          vars(),
				ExpectError:              regexp.MustCompile(`Integration policy input config not restored`),
			},
			{
				PreConfig:                func() { proxy.failing.Store(false) },
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables:          vars(),
				PlanOnly:                 true,
			},
		},
	})
}

// TestAccResourceIntegrationPolicyRestoresAfterConcurrentWrite verifies what
// happens when another client adds input config between the restoring read and
// the restoring update, which carries the version token of the restoring read.
// The first step probes whether the stack rejects an outdated token (Kibana
// 9.6.0 and later do). If it does, the resource reads the policy again after
// the 409 and writes the config back on top of the other write, so both
// survive. If it does not, the restoring update replaces the other write's
// inputs, and the resource reports that as an error after saving state.
func TestAccResourceIntegrationPolicyRestoresAfterConcurrentWrite(t *testing.T) {
	acctest.SkipIfNotAcceptanceTest(t)
	versionutils.SkipIfUnsupported(t, minVersionIntegrationPolicy, versionutils.FlavorStateful)

	proxy := newTypedUpdateProxy(t)
	var rejectsOutdatedToken atomic.Bool

	policyName := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)
	vars := func() config.Variables {
		return config.Variables{"policy_name": config.StringVariable(policyName)}
	}
	startConcurrentWrite := func() {
		proxy.typedUpdates.Store(0)
		proxy.writeBefore.Store(true)
	}
	checkWroteBefore := func(*terraform.State) error {
		if !proxy.wroteBefore.Load() {
			return fmt.Errorf("the policy was not written before the restoring update")
		}
		return nil
	}

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceIntegrationPolicyDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables:          vars(),
				Check: resource.ComposeTestCheckFunc(
					setInputConfigOutOfBand(),
					checkOutOfBandInputConfig(),
					probeOutdatedVersionToken(&rejectsOutdatedToken),
				),
			},
			{
				// The stack rejects an outdated token: the rejected restoring
				// update is retried on top of the other write.
				SkipFunc:                 func() (bool, error) { return !rejectsOutdatedToken.Load(), nil },
				PreConfig:                startConcurrentWrite,
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables:          vars(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(integrationPolicyResourceAddress, "description", "IntegrationPolicyTest Policy updated"),
					checkWroteBefore,
					func(*terraform.State) error {
						if n := proxy.typedUpdates.Load(); n < 2 {
							return fmt.Errorf("expected the rejected restoring update to be retried, got %d typed updates", n)
						}
						return nil
					},
					checkOutOfBandInputConfig(),
					checkConcurrentInputConfig(true),
				),
			},
			{
				// The stack accepts an outdated token: the overwrite is reported.
				SkipFunc:                 func() (bool, error) { return rejectsOutdatedToken.Load(), nil },
				PreConfig:                startConcurrentWrite,
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables:          vars(),
				ExpectError:              regexp.MustCompile(`Integration policy write by another client overwritten`),
			},
			{
				// The update was applied and its state saved, error or not.
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables:          vars(),
				PlanOnly:                 true,
			},
			{
				// Nothing to change: this only runs the checks against the server.
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables:          vars(),
				Check: resource.ComposeTestCheckFunc(
					checkWroteBefore,
					checkOutOfBandInputConfig(),
					func(s *terraform.State) error {
						if rejectsOutdatedToken.Load() {
							return checkConcurrentInputConfig(true)(s)
						}
						// The error was not a false alarm: the single restoring
						// update replaced the other write.
						if n := proxy.typedUpdates.Load(); n != 1 {
							return fmt.Errorf("expected exactly one restoring update, got %d typed updates", n)
						}
						return checkConcurrentInputConfig(false)(s)
					},
				),
			},
		},
	})
}

// checkAPMAPIKeysInConfig asserts the API keys Kibana's APM plugin stores in
// the APM input config are present on the server.
func checkAPMAPIKeysInConfig(resourceAddress string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		_, inputs, err := readTypedPolicyInputs(s, resourceAddress)
		if err != nil {
			return err
		}
		for _, input := range inputs {
			if input["type"] != "apm" {
				continue
			}
			cfg, _ := input["config"].(map[string]any)
			apmServer, _ := cfg["apm-server"].(map[string]any)
			value, _ := apmServer["value"].(map[string]any)
			for _, keys := range [][]string{{"rum", "source_mapping", "elasticsearch"}, {"agent", "config", "elasticsearch"}} {
				node := value
				for _, key := range keys {
					node, _ = node[key].(map[string]any)
				}
				// Never include config values in the message: they hold API keys.
				if key, _ := node["api_key"].(string); key == "" {
					return fmt.Errorf("APM input config is missing apm-server.value.%s.api_key", strings.Join(keys, "."))
				}
			}
			return nil
		}
		return fmt.Errorf("policy has no apm input")
	}
}

// versionsWithoutAPMAPIKeysFix are the stack versions (from
// minVersionIntegrationPolicy on) without elastic/kibana#274647. From 8.19.18,
// 9.3.7, 9.4.4 and 9.5.0 on, Kibana's APM plugin puts its API keys back itself
// when a package policy is updated.
var versionsWithoutAPMAPIKeysFix = []version.Constraints{
	version.MustConstraints(version.NewConstraint(">= 8.10.0, < 8.19.18")),
	version.MustConstraints(version.NewConstraint(">= 9.0.0, < 9.3.7")),
	version.MustConstraints(version.NewConstraint(">= 9.4.0, < 9.4.4")),
}

// TestAccResourceIntegrationPolicyAPMPreservesAPIKeys is a regression guard
// for stacks without elastic/kibana#274647: Kibana's APM plugin stores the
// source map and agent configuration API keys in the APM input config, and an
// update of the policy must not remove them. On stacks with that fix Kibana
// restores the keys itself, so the test would pass without the resource's
// restore step and is skipped. TestAccResourceIntegrationPolicyPreservesInputConfig
// covers the restore step on every version.
func TestAccResourceIntegrationPolicyAPMPreservesAPIKeys(t *testing.T) {
	versionutils.SkipIfUnsupportedAnyConstraints(t, versionutils.FlavorStateful, versionsWithoutAPMAPIKeysFix...)

	policyName := sdkacctest.RandStringFromCharSet(22, sdkacctest.CharSetAlphaNum)
	vars := func() config.Variables {
		return config.Variables{"policy_name": config.StringVariable(policyName)}
	}

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceIntegrationPolicyDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables:          vars(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(integrationPolicyResourceAddress, "id"),
					checkAPMAPIKeysInConfig(integrationPolicyResourceAddress),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables:          vars(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(integrationPolicyResourceAddress, "id"),
					checkAPMAPIKeysInConfig(integrationPolicyResourceAddress),
				),
			},
		},
	})
}
