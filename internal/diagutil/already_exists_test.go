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
	t.Run("names the object and gives the import ID in both import forms", func(t *testing.T) {
		d := AlreadyExistsDiagnostic("elasticstack_elasticsearch_security_user", "security user", "repro", "abc123/repro")

		assert.Equal(t, diag.SeverityError, d.Severity())
		assert.Equal(t, `Security user "repro" already exists`, d.Summary())
		assert.Equal(t, `The security user "repro" already exists on the cluster, but it is not in the Terraform state. `+
			`Creating it would overwrite the existing security user, so the create was stopped and nothing was changed.

To manage the existing security user with Terraform, import it, then apply again:

  terraform import elasticstack_elasticsearch_security_user.<name> 'abc123/repro'

or add an import block to the configuration:

  import {
    to = elasticstack_elasticsearch_security_user.<name>
    id = "abc123/repro"
  }

Otherwise, use a name that is not taken on the cluster.`, d.Detail())
	})

	t.Run("quotes import IDs that contain shell or HCL special characters", func(t *testing.T) {
		d := AlreadyExistsDiagnostic("elasticstack_elasticsearch_security_role", "security role", `it's "mine"`, `abc123/it's "mine"`)

		assert.Equal(t, `Security role "it's \"mine\"" already exists`, d.Summary())
		assert.Contains(t, d.Detail(), `terraform import elasticstack_elasticsearch_security_role.<name> 'abc123/it'\''s "mine"'`)
		assert.Contains(t, d.Detail(), `id = "abc123/it's \"mine\""`)
	})

	t.Run("escapes HCL template introducers in the import block", func(t *testing.T) {
		d := AlreadyExistsDiagnostic("elasticstack_elasticsearch_security_user", "security user", "user${1+1}%{if}", `abc123/user${1+1}%{if}`)

		assert.Contains(t, d.Detail(), `id = "abc123/user$${1+1}%%{if}"`)
		assert.Contains(t, d.Detail(), `terraform import elasticstack_elasticsearch_security_user.<name> 'abc123/user${1+1}%{if}'`)
	})

	t.Run("escapes backslashes and control characters in the import block", func(t *testing.T) {
		d := AlreadyExistsDiagnostic("elasticstack_elasticsearch_index_template", "index template", "a\\b\tc", "abc123/a\\b\tc")

		assert.Contains(t, d.Detail(), `id = "abc123/a\\b\tc"`)
	})
}
