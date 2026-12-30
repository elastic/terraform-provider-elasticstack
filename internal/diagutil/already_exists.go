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
// Terraform state. The detail is the command that imports it, with the import
// ID single-quoted so that the shell passes it through unchanged. The provider
// does not know the resource's address in the configuration, so the address
// uses a `<name>` placeholder.
func AlreadyExistsDiagnostic(resourceType, objectKind, name, importID string) fwdiag.Diagnostic {
	summary := fmt.Sprintf("%s%s %q already exists", strings.ToUpper(objectKind[:1]), objectKind[1:], name)
	detail := fmt.Sprintf("terraform import %s.<name> %s", resourceType, shellQuote(importID))
	return fwdiag.NewErrorDiagnostic(summary, detail)
}

// shellQuote returns s as a single POSIX shell word: it is wrapped in single
// quotes, and each single quote inside it closes the quoting, is escaped with
// a backslash, and reopens it.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
