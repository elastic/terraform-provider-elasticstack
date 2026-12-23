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

package output_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/elastic/terraform-provider-elasticstack/generated/kbapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/acctest"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients/fleet"
	"github.com/elastic/terraform-provider-elasticstack/internal/diagutil"
	"github.com/elastic/terraform-provider-elasticstack/internal/fleet/output"
	"github.com/elastic/terraform-provider-elasticstack/internal/versionutils"
	"github.com/hashicorp/go-version"
	"github.com/hashicorp/terraform-plugin-testing/config"
	sdkacctest "github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

const outputResourceName = "elasticstack_fleet_output.test_output"

// TestAccResourceOutputKafkaStoredPassword creates a Kafka output and changes
// its password. When Fleet stores the password, every apply must leave the
// output referencing a stored value that exists and holds the configured
// password.
func TestAccResourceOutputKafkaStoredPassword(t *testing.T) {
	policyName := sdkacctest.RandString(22)
	versionutils.SkipIfUnsupported(t, output.MinVersionOutputKafka, versionutils.FlavorAny)

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceOutputDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"policy_name": config.StringVariable(policyName),
					"password":    config.StringVariable("first-password"),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(outputResourceName, "kafka.password", "first-password"),
					checkOutputStoredValue("password", "first-password"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables: config.Variables{
					"policy_name": config.StringVariable(policyName),
					"password":    config.StringVariable("second-password"),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(outputResourceName, "kafka.username", "updateduser"),
					resource.TestCheckResourceAttr(outputResourceName, "kafka.password", "second-password"),
					checkOutputStoredValue("password", "second-password"),
				),
			},
		},
	})
}

// TestAccResourceOutputKafkaAdoptStoredPassword reproduces the outage that
// motivated sending stored values under `secrets`: a Kafka output whose
// password Fleet already stores (as the Fleet UI creates it) is imported and
// its credentials are changed by Terraform. Sending the plain `password` used
// to delete the stored value while the output kept referencing it, leaving
// agents without a password.
func TestAccResourceOutputKafkaAdoptStoredPassword(t *testing.T) {
	testAccAdoptStoredValue(t, adoptStoredValueCase{
		minVersion:   output.MinVersionOutputSecrets,
		outputSuffix: "kafka-output",
		field:        "password",
		attribute:    "kafka.password",
		variable:     "password",
		uiBody: map[string]any{
			"type":      "kafka",
			"hosts":     []string{"kafka:9092"},
			"auth_type": "user_pass",
			"username":  "logstash",
			"topic":     "beats",
			"sasl":      map[string]any{"mechanism": "PLAIN"},
		},
		extraChecks: []resource.TestCheckFunc{
			resource.TestCheckResourceAttr(outputResourceName, "kafka.username", "logstash-kafka"),
		},
	})
}

// TestAccResourceOutputLogstashAdoptStoredValue is the Logstash ssl.key
// variant of TestAccResourceOutputKafkaAdoptStoredPassword.
func TestAccResourceOutputLogstashAdoptStoredValue(t *testing.T) {
	testAccAdoptStoredValue(t, adoptStoredValueCase{
		minVersion:   output.MinVersionOutputSecrets,
		outputSuffix: "logstash-output",
		field:        "ssl.key",
		attribute:    "ssl.key",
		variable:     "stored_value",
		uiBody: map[string]any{
			"type":  "logstash",
			"hosts": []string{"logstash:5044"},
			"ssl":   map[string]any{"certificate": "placeholder"},
		},
	})
}

// TestAccResourceOutputElasticsearchAdoptStoredValue is the elasticsearch
// ssl.key variant of TestAccResourceOutputKafkaAdoptStoredPassword.
func TestAccResourceOutputElasticsearchAdoptStoredValue(t *testing.T) {
	testAccAdoptStoredValue(t, adoptStoredValueCase{
		minVersion:   output.MinVersionOutputSecretsSSLKeyAllTypes,
		outputSuffix: "elasticsearch-output",
		field:        "ssl.key",
		attribute:    "ssl.key",
		variable:     "stored_value",
		uiBody: map[string]any{
			"type":  "elasticsearch",
			"hosts": []string{"https://elasticsearch:9200"},
			"ssl":   map[string]any{"certificate": "placeholder"},
		},
	})
}

// TestAccResourceOutputRemoteElasticsearchAdoptStoredValue is the
// remote_elasticsearch service_token variant of
// TestAccResourceOutputKafkaAdoptStoredPassword.
func TestAccResourceOutputRemoteElasticsearchAdoptStoredValue(t *testing.T) {
	acctest.SkipIfNotAcceptanceTest(t)
	versionutils.SkipIfUnsupported(t, output.MinVersionOutputSecrets, versionutils.FlavorAny)

	testAccAdoptStoredValue(t, adoptStoredValueCase{
		minVersion:   output.MinVersionOutputSecrets,
		outputSuffix: "remote-elasticsearch-output",
		field:        "service_token",
		attribute:    "service_token",
		variable:     "stored_value",
		uiValue:      newRemoteServiceToken(t),
		tfValue:      newRemoteServiceToken(t),
		uiBody: map[string]any{
			"type":  "remote_elasticsearch",
			"hosts": []string{"https://elasticsearch:9200"},
		},
	})
}

// TestAccResourceOutputLogstashRemoveStoredValue imports an output whose
// ssl.key Fleet stores and applies a configuration without it. Kibana before
// 9.5.7 would delete the value and keep the reference, so the update must fail.
func TestAccResourceOutputLogstashRemoveStoredValue(t *testing.T) {
	versionutils.SkipIfUnsupportedConstraints(t, removalRefusedConstraints(t), versionutils.FlavorStateful)

	policyName := sdkacctest.RandString(22)
	outputID := fmt.Sprintf("%s-logstash-output", policyName)
	vars := config.Variables{"policy_name": config.StringVariable(policyName)}
	tc := adoptStoredValueCase{
		field:   "ssl.key",
		uiValue: "ui-value",
		uiBody: map[string]any{
			"type":  "logstash",
			"hosts": []string{"logstash:5044"},
			"ssl":   map[string]any{"certificate": "placeholder"},
		},
	}

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceOutputDestroy,
		Steps: []resource.TestStep{
			{
				PreConfig:                func() { createOutputWithStoredValue(t, tc, policyName, outputID) },
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("remove"),
				ConfigVariables:          vars,
				ResourceName:             outputResourceName,
				ImportState:              true,
				ImportStateId:            outputID,
				ImportStatePersist:       true,
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("remove"),
				ConfigVariables:          vars,
				ExpectError:              regexp.MustCompile(`Cannot remove a value stored by Fleet`),
			},
		},
	})
}

// removalRefusedConstraints matches the stacks on which the resource refuses
// to remove a stored value.
func removalRefusedConstraints(t *testing.T) version.Constraints {
	t.Helper()
	constraints, err := version.NewConstraint(fmt.Sprintf(">= %s, < %s", output.MinVersionOutputSecrets, output.MinVersionOutputStoredValueRemovalClears))
	require.NoError(t, err)
	return constraints
}

// adoptStoredValueCase is an output that the Fleet UI created with one value
// under `secrets`, then imported into Terraform, which changes that value.
type adoptStoredValueCase struct {
	minVersion *version.Version
	// outputSuffix follows the policy name in the output id, as in the
	// adopt fixture.
	outputSuffix string
	// field is the stored-value path in the Fleet API ("password",
	// "ssl.key" or "service_token").
	field string
	// attribute is the matching resource attribute.
	attribute string
	// variable is the fixture variable holding the value.
	variable string
	// uiBody is the create request without id, name, default flags and
	// `secrets`.
	uiBody map[string]any
	// uiValue and tfValue default to fixed strings.
	uiValue, tfValue string
	extraChecks      []resource.TestCheckFunc
}

func testAccAdoptStoredValue(t *testing.T, tc adoptStoredValueCase) {
	t.Helper()
	versionutils.SkipIfUnsupported(t, tc.minVersion, versionutils.FlavorAny)

	if tc.uiValue == "" {
		tc.uiValue = "ui-value"
	}
	if tc.tfValue == "" {
		tc.tfValue = "terraform-value"
	}
	policyName := sdkacctest.RandString(22)
	outputID := fmt.Sprintf("%s-%s", policyName, tc.outputSuffix)

	vars := func(value string) config.Variables {
		return config.Variables{
			"policy_name": config.StringVariable(policyName),
			tc.variable:   config.StringVariable(value),
		}
	}
	checks := append([]resource.TestCheckFunc{
		resource.TestCheckResourceAttr(outputResourceName, tc.attribute, tc.tfValue),
		checkOutputStoredValue(tc.field, tc.tfValue),
	}, tc.extraChecks...)

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceOutputDestroy,
		Steps: []resource.TestStep{
			{
				PreConfig:                func() { createOutputWithStoredValue(t, tc, policyName, outputID) },
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("adopt"),
				ConfigVariables:          vars(tc.uiValue),
				ResourceName:             outputResourceName,
				ImportState:              true,
				ImportStateId:            outputID,
				ImportStatePersist:       true,
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("adopt"),
				ConfigVariables:          vars(tc.tfValue),
				Check:                    resource.ComposeTestCheckFunc(checks...),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("adopt"),
				ConfigVariables:          vars(tc.tfValue),
				PlanOnly:                 true,
			},
		},
	})
}

// createOutputWithStoredValue creates the output the way the Fleet UI does,
// with tc.uiValue under `secrets`. The test is skipped when Fleet keeps the
// value in plain text (secret storage disabled), because it would then not
// exercise a stored value.
func createOutputWithStoredValue(t *testing.T, tc adoptStoredValueCase, policyName, outputID string) {
	t.Helper()

	path := strings.Split(tc.field, ".")
	var stored any = tc.uiValue
	for _, p := range slices.Backward(path) {
		stored = map[string]any{p: stored}
	}

	body := maps.Clone(tc.uiBody)
	body["id"] = outputID
	body["name"] = fmt.Sprintf("Adopted Output %s", policyName)
	body["is_default"] = false
	body["is_default_monitoring"] = false
	body["secrets"] = stored
	raw, err := json.Marshal(body)
	require.NoError(t, err)

	var union kbapi.NewOutputUnion
	require.NoError(t, union.UnmarshalJSON(raw))

	client, err := clients.NewAcceptanceTestingKibanaScopedClient()
	require.NoError(t, err)
	created, diags := fleet.CreateOutput(context.Background(), client.GetFleetClient(), "", union)
	require.NoError(t, diagutil.FwDiagsAsError(diags))
	require.NotNil(t, created)

	createdRaw, err := created.MarshalJSON()
	require.NoError(t, err)
	var item map[string]any
	require.NoError(t, json.Unmarshal(createdRaw, &item))
	if id, _ := lookupPath(item, append(append([]string{"secrets"}, path...), "id")...); id == nil || id == "" {
		diags = fleet.DeleteOutput(context.Background(), client.GetFleetClient(), outputID, "")
		require.NoError(t, diagutil.FwDiagsAsError(diags))
		t.Skipf("Fleet keeps %s in plain text (secret storage disabled); the regression test needs a stored value", tc.field)
	}
}

// newRemoteServiceToken creates a remote Fleet service token, skipping the
// test when the stack cannot create one.
func newRemoteServiceToken(t *testing.T) string {
	t.Helper()

	client, err := clients.NewAcceptanceTestingKibanaScopedClient()
	require.NoError(t, err)
	remote := true
	resp, err := client.GetKibanaOapiClient().API.PostFleetServiceTokensWithResponse(t.Context(), kbapi.PostFleetServiceTokensJSONRequestBody{
		Remote: &remote,
	})
	require.NoError(t, err)
	if resp == nil {
		t.Skip("skipping remote output acceptance test: no response when creating remote service token")
	}
	if resp.JSON200 == nil || strings.TrimSpace(resp.JSON200.Value) == "" {
		t.Skipf("skipping remote output acceptance test: unable to create remote service token (status=%d, body=%s)", resp.StatusCode(), string(resp.Body))
	}
	return resp.JSON200.Value
}

// checkOutputStoredValue verifies how Fleet holds field ("password",
// "service_token" or "ssl.key") of the output in outputResourceName. When the
// output references a stored value under `secrets`, the plain field must be
// empty and the reference must resolve in Elasticsearch to want. Without
// secret storage (older Fleet Server, or stacks before 8.13) Kibana keeps the
// value in the plain field instead.
func checkOutputStoredValue(field, want string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[outputResourceName]
		if !ok || rs.Primary == nil {
			return fmt.Errorf("resource %s not found in state", outputResourceName)
		}

		kbClient, err := clients.NewAcceptanceTestingKibanaScopedClient()
		if err != nil {
			return err
		}
		union, diags := fleet.GetOutput(context.Background(), kbClient.GetFleetClient(), rs.Primary.Attributes["output_id"], rs.Primary.Attributes["space_ids.0"])
		if diags.HasError() {
			return diagutil.FwDiagsAsError(diags)
		}
		if union == nil {
			return fmt.Errorf("output %s not found", rs.Primary.Attributes["output_id"])
		}
		raw, err := union.MarshalJSON()
		if err != nil {
			return err
		}
		var item map[string]any
		if err := json.Unmarshal(raw, &item); err != nil {
			return err
		}

		path := strings.Split(field, ".")
		plain, _ := lookupPath(item, path...)
		ref, stored := lookupPath(item, append([]string{"secrets"}, path...)...)
		if !stored {
			if plain != want {
				return fmt.Errorf("output %s holds %s neither under secrets nor as the configured plain value", rs.Primary.ID, field)
			}
			return nil
		}

		if plain != nil && plain != "" {
			return fmt.Errorf("output %s holds %s both plain and under secrets", rs.Primary.ID, field)
		}
		refObj, ok := ref.(map[string]any)
		if !ok {
			return fmt.Errorf("output %s: secrets.%s is not a stored-value reference", rs.Primary.ID, field)
		}
		id, _ := refObj["id"].(string)
		if id == "" {
			return fmt.Errorf("output %s: secrets.%s has no id", rs.Primary.ID, field)
		}

		value, status, err := readFleetStoredValue(id)
		if err != nil {
			return err
		}
		if status != http.StatusOK {
			return fmt.Errorf("output %s: secrets.%s references a stored value that does not resolve (HTTP %d)", rs.Primary.ID, field, status)
		}
		if value != want {
			return fmt.Errorf("output %s: stored value for %s does not match the configuration", rs.Primary.ID, field)
		}
		return nil
	}
}

func lookupPath(m map[string]any, path ...string) (any, bool) {
	var cur any = m
	for _, p := range path {
		obj, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		cur, ok = obj[p]
		if !ok {
			return nil, false
		}
	}
	return cur, true
}

// readFleetStoredValue reads a Fleet stored value through the Elasticsearch
// Fleet secrets API.
func readFleetStoredValue(id string) (string, int, error) {
	esClient, err := clients.NewAcceptanceTestingElasticsearchScopedClient()
	if err != nil {
		return "", 0, err
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/_fleet/secret/"+id, nil)
	if err != nil {
		return "", 0, err
	}
	res, err := esClient.GetESClient().Transport.Perform(req)
	if err != nil {
		return "", 0, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, res.Body)
		return "", res.StatusCode, nil
	}
	var body struct {
		Value string `json:"value"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		return "", res.StatusCode, err
	}
	return body.Value, res.StatusCode, nil
}
