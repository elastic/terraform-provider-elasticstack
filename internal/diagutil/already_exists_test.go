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

package diagutil

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/stretchr/testify/assert"
)

func TestAlreadyExistsDiagnostic(t *testing.T) {
	d := AlreadyExistsDiagnostic("elasticstack_elasticsearch_security_user", "security user", "repro", "abc123/repro")

	assert.Equal(t, diag.SeverityError, d.Severity())
	assert.Equal(t, `Security user "repro" already exists`, d.Summary())
	assert.Equal(t, "terraform import elasticstack_elasticsearch_security_user.<name> 'abc123/repro'", d.Detail())
}

func TestAlreadyExistsDiagnostic_QuotesShellMetacharacters(t *testing.T) {
	tests := []struct {
		name       string
		importID   string
		wantDetail string
	}{
		{
			name:       "dollar sign is not expanded",
			importID:   "abc123/svc$prod",
			wantDetail: "terraform import elasticstack_elasticsearch_security_user.<name> 'abc123/svc$prod'",
		},
		{
			name:       "single quote is escaped",
			importID:   "abc123/it's",
			wantDetail: `terraform import elasticstack_elasticsearch_security_user.<name> 'abc123/it'\''s'`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := AlreadyExistsDiagnostic("elasticstack_elasticsearch_security_user", "security user", "x", tt.importID)
			assert.Equal(t, tt.wantDetail, d.Detail())
		})
	}
}
