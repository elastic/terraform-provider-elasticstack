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

package actionpolicy_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/elastic/terraform-provider-elasticstack/internal/acctest"
	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// Every case plans the module in testdata/<test>/<case> without a live stack
// and expects the validation diagnostic before any API call. Terraform wraps
// diagnostic text, so a space in a pattern matches any whitespace run.
func TestUnitResourceAlertingV2ActionPolicy_validation(t *testing.T) {
	cases := map[string]string{
		"action_policy_id_invalid":                    `action_policy_id.*1-150 characters of letters, digits, underscores, or hyphens`,
		"name_too_long":                               `name.*between 1 and 256`,
		"name_emoji_too_long":                         `name.*between 1 and 256 UTF-16 code units`,
		"description_too_long":                        `description.*between 1 and 1024`,
		"destinations_empty":                          `destinations list must contain at least 1 elements and at most 10`,
		"destinations_too_many":                       `destinations list must contain at least 1 elements and at most 10`,
		"destination_duplicate":                       `Duplicate destination.*"wf-1" is listed more than once`,
		"destination_type_unknown":                    `destinations\[0\]\.type.*\["workflow"\]`,
		"destination_id_too_long":                     `destinations\[0\]\.id.*between 1 and 150`,
		"matcher_empty":                               "`matcher` must set at least one of `tags` and `expression`",
		"matcher_tags_empty":                          `tags = \[\].*at least one item.*omit the attribute`,
		"matcher_tags_too_many":                       `matcher\.tags.*at most 50`,
		"matcher_tag_too_long":                        `matcher\.tags\[0\].*between 1 and 128`,
		"matcher_expression_too_long":                 `matcher\.expression.*between 1 and 4096`,
		"grouping_mode_unknown":                       `grouping\.mode.*\["per_alert" "all" "per_field"\]`,
		"grouping_fields_with_all":                    "`fields` is only allowed with `mode = \"per_field\"`",
		"grouping_per_field_without_fields":           "`fields` is required for `mode = \"per_field\"`",
		"grouping_fields_too_many":                    `grouping\.fields.*at most 16`,
		"throttle_strategy_unknown":                   `throttle\.strategy.*\["on_status_change" "per_status_interval" "time_interval" "every_time"\]`,
		"throttle_interval_not_allowed":               "`interval` is only allowed with `strategy` `per_status_interval` or `time_interval`",
		"throttle_interval_missing":                   "`interval` is required for `strategy = \"time_interval\"`",
		"throttle_interval_malformed":                 `throttle\.interval.*unsigned integer followed by one of ms, s, m, h, d, or w`,
		"throttle_incompatible_with_all":              "With `grouping.mode = \"all\"`, `throttle.strategy` must be one of: `time_interval`, `every_time`",
		"throttle_incompatible_with_default_grouping": "When `grouping` is omitted, notifications are sent per alert",
		"name_padded":                                 `Kibana trims leading and trailing whitespace from name,`,
		"description_heredoc":                         `Kibana trims leading and trailing whitespace from description,.*chomp\(\)`,
		"matcher_expression_padded":                   `Kibana trims leading and trailing whitespace from matcher\.expression,`,
		"grouping_field_padded":                       `Kibana trims leading and trailing whitespace from grouping\.fields\[0\],`,
	}

	for name, expectError := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			resource.UnitTest(t, resource.TestCase{
				Steps: []resource.TestStep{
					{
						ProtoV6ProviderFactories: acctest.Providers,
						ConfigDirectory:          config.TestNameDirectory(),
						ExpectError:              wrappedDiagnostic(expectError),
					},
				},
			})
		})
	}
}

func wrappedDiagnostic(pattern string) *regexp.Regexp {
	return regexp.MustCompile(`(?s)` + strings.ReplaceAll(pattern, " ", `\s+`))
}

// TestUnitResourceAlertingV2ActionPolicy_multiByteAccepted verifies every
// length bound counts UTF-16 code units, not bytes, since that is how Kibana
// counts: multi-byte values within the limit must plan cleanly.
func TestUnitResourceAlertingV2ActionPolicy_multiByteAccepted(t *testing.T) {
	t.Parallel()
	resource.UnitTest(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: acctest.Providers,
				ConfigDirectory:          config.TestNameDirectory(),
				PlanOnly:                 true,
				ExpectNonEmptyPlan:       true,
			},
		},
	})
}
