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
	"fmt"
	"strings"

	fwdiag "github.com/hashicorp/terraform-plugin-framework/diag"
)

// AlreadyExistsDiagnostic is the error a resource's Create returns when the
// object it would create already exists on the cluster but is not in the
// Terraform state. Terraform never adopts such an object implicitly, so the
// detail gives importID both as a `terraform import` command and as an import
// block. The provider does not know the resource's address in the
// configuration, so the address uses a `<name>` placeholder.
func AlreadyExistsDiagnostic(resourceType, objectKind, name, importID string) fwdiag.Diagnostic {
	address := resourceType + ".<name>"
	summary := fmt.Sprintf("%s%s %q already exists", strings.ToUpper(objectKind[:1]), objectKind[1:], name)
	detail := fmt.Sprintf(`The %[1]s %[2]q already exists on the cluster, but it is not in the Terraform state. `+
		`Creating it would overwrite the existing %[1]s, so the create was stopped and nothing was changed.

To manage the existing %[1]s with Terraform, import it, then apply again:

  terraform import %[3]s %[4]s

or add an import block to the configuration:

  import {
    to = %[3]s
    id = %[5]s
  }

Otherwise, use a name that is not taken on the cluster.`, objectKind, name, address, shellQuote(importID), hclQuote(importID))
	return fwdiag.NewErrorDiagnostic(summary, detail)
}

// hclQuote returns s as an HCL quoted string literal. Besides the usual
// escapes, it doubles the template introducers so that a name containing
// "${" or "%{" is taken literally rather than evaluated as a template.
func hclQuote(s string) string {
	return `"` + hclEscaper.Replace(s) + `"`
}

var hclEscaper = strings.NewReplacer(
	`\`, `\\`,
	`"`, `\"`,
	"\n", `\n`,
	"\r", `\r`,
	"\t", `\t`,
	"${", "$${",
	"%{", "%%{",
)

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
