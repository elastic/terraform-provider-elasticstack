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

package actionpolicy

import (
	"context"
	"reflect"
	"sort"
	"testing"

	"github.com/elastic/terraform-provider-elasticstack/generated/kbapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/kibana/alerting_v2/fieldaccounting"
	"github.com/stretchr/testify/require"
)

// serverOwnedAttributes are schema attributes with no counterpart in the PUT body.
var serverOwnedAttributes = map[string]bool{
	"id": true, "action_policy_id": true, "space_id": true, "created_at": true, "updated_at": true,
}

var modelledUnionVariants = map[string][]string{
	"destinations": {"KibanaHTTPAPIsAlertingWorkflowActionPolicyDestination"},
	"grouping":     {"All", "PerAlert", "PerField"},
	"throttle":     {"EveryTime", "OnStatusChange", "PerStatusInterval", "TimeInterval"},
}

// TestPutBodyFieldAccounting_schemaModelsEveryWriteField fails closed: a PUT
// body field, including one inside the anonymous matcher struct or a new
// union variant, that the schema does not model fails the test instead of
// being silently dropped on write.
func TestPutBodyFieldAccounting_schemaModelsEveryWriteField(t *testing.T) {
	t.Parallel()

	walked := fieldaccounting.WalkWriteBody(reflect.TypeFor[kbapi.KibanaHTTPAPIsAlertingPutActionPolicy]())
	modelled := fieldaccounting.SchemaPaths(getSchema(context.Background()).Attributes, serverOwnedAttributes)

	var missingFromSchema, missingFromAPI []string
	for p := range walked.Paths {
		if !modelled[p] {
			missingFromSchema = append(missingFromSchema, p)
		}
	}
	for p := range modelled {
		if !walked.Paths[p] {
			missingFromAPI = append(missingFromAPI, p)
		}
	}
	sort.Strings(missingFromSchema)
	sort.Strings(missingFromAPI)
	require.Empty(t, missingFromSchema, "PUT body fields not modelled in the schema")
	require.Empty(t, missingFromAPI, "schema attributes with no PUT body field")

	for union, variants := range walked.Variants {
		sort.Strings(variants)
		require.Equalf(t, modelledUnionVariants[union], variants, "union %s variants differ from the modelled set", union)
	}
	require.Len(t, walked.Variants, len(modelledUnionVariants), "modelled unions no longer present in the PUT body")
}
