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

package rule

import (
	"context"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/elastic/terraform-provider-elasticstack/generated/kbapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/kibana/alerting_v2/fieldaccounting"
	"github.com/stretchr/testify/require"
)

// waivedPutBodyPaths are PUT body fields deliberately left out of the schema.
// metadata.builder marks the Kibana UI form that authored a rule; Terraform
// manages ES|QL rules only (design D3), so it is never sent.
// reason.template was introduced for Kibana 9.7.0 (elastic/kibana#306574,
// elastic/kibana#308880; not present in 9.6.0) and is waived until 9.7.0
// acceptance coverage is available.
var waivedPutBodyPaths = []string{"metadata.builder", "reason.template"}

// serverOwnedAttributes are schema attributes with no counterpart in the PUT body.
var serverOwnedAttributes = map[string]bool{
	"id": true, "rule_id": true, "space_id": true, "version": true, "created_at": true, "updated_at": true,
}

var modelledUnionVariants = map[string][]string{
	"recovery": {"Condition", "Manual", "NoBreach", "Query"},
	"no_data":  {"Alert", "Ignore", "KeepLast", "Resolve"},
}

func TestPutBodyFieldAccounting_schemaModelsEveryWriteField(t *testing.T) {
	t.Parallel()

	walked := fieldaccounting.WalkWriteBody(reflect.TypeFor[kbapi.KibanaHTTPAPIsAlertingPutRule]())
	modelled := fieldaccounting.SchemaPaths(getSchema(context.Background()).Attributes, serverOwnedAttributes)

	var missingFromSchema, missingFromAPI []string
	for p := range walked.Paths {
		if !modelled[p] && !isWaived(p) {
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
	require.Empty(t, missingFromSchema, "PUT body fields not modelled in the schema (model them or add them to waivedPutBodyPaths)")
	require.Empty(t, missingFromAPI, "schema attributes with no PUT body field")

	for union, variants := range walked.Variants {
		sort.Strings(variants)
		require.Equalf(t, modelledUnionVariants[union], variants, "union %s variants differ from the modelled set", union)
	}
	require.Len(t, walked.Variants, len(modelledUnionVariants), "modelled unions no longer present in the PUT body")
}

func isWaived(path string) bool {
	for _, waived := range waivedPutBodyPaths {
		if path == waived || strings.HasPrefix(path, waived+".") {
			return true
		}
	}
	return false
}
