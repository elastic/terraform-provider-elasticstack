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
	"fmt"
	"net/http"
	"testing"

	"github.com/elastic/terraform-provider-elasticstack/internal/acctest"
	"github.com/elastic/terraform-provider-elasticstack/internal/versionutils"
	"github.com/hashicorp/go-version"
	"github.com/hashicorp/terraform-plugin-testing/config"
	sdkacctest "github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/stretchr/testify/require"
)

// TestAccResourceOutputKafkaConnectionTypeSetOutsideTerraform covers a
// user_pass Kafka output that carries a connection_type saved outside
// Terraform, as the Fleet UI does on every save. Fleet keeps it on updates that
// omit it, so reading it into state planned its removal on every run and the
// apply failed with "Provider produced inconsistent result after apply".
func TestAccResourceOutputKafkaConnectionTypeSetOutsideTerraform(t *testing.T) {
	policyName := sdkacctest.RandString(22)
	outputID := fmt.Sprintf("%s-kafka-output", policyName)
	// Before 9.5.0 the Fleet API rejects connection_type unless auth_type is
	// "none", so the test cannot save one on a user_pass output.
	versionutils.SkipIfUnsupported(t, version.Must(version.NewVersion("9.5.0")), versionutils.FlavorAny)

	const resourceName = "elasticstack_fleet_output.test_output"

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acctest.PreCheck(t) },
		CheckDestroy: checkResourceOutputDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
				ConfigVariables: config.Variables{
					"policy_name": config.StringVariable(policyName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "kafka.auth_type", "user_pass"),
					resource.TestCheckNoResourceAttr(resourceName, "kafka.connection_type"),
				),
			},
			{
				PreConfig: func() {
					_, err := acctest.FleetAPIRequest(http.MethodPut, "/api/fleet/outputs/"+outputID,
						fmt.Sprintf(`{"type":"kafka","name":"Kafka Output %s","connection_type":"plaintext"}`, policyName))
					require.NoError(t, err)
				},
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables: config.Variables{
					"policy_name": config.StringVariable(policyName),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "kafka.username", "updateduser"),
					resource.TestCheckNoResourceAttr(resourceName, "kafka.connection_type"),
				),
			},
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          acctest.NamedTestCaseDirectory("update"),
				ConfigVariables: config.Variables{
					"policy_name": config.StringVariable(policyName),
				},
				PlanOnly: true,
			},
		},
	})
}
