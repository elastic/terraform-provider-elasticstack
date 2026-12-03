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

package utils

import (
	"context"
	"strings"
	"time"

	"github.com/elastic/terraform-provider-elasticstack/internal/clients"
	"github.com/hashicorp/terraform-plugin-framework/diag"
)

// RollbackTimeout bounds a compensating DELETE independently of the create
// operation's own timeout.
const RollbackTimeout = 30 * time.Second

// ParseImportID splits an import id of the form <space_id>/<id>, requiring
// both segments and no further separator.
func ParseImportID(importID string) (*clients.CompositeID, bool) {
	spaceID, resourceID, found := strings.Cut(importID, "/")
	if !found || spaceID == "" || resourceID == "" || strings.Contains(resourceID, "/") {
		return nil, false
	}
	return &clients.CompositeID{ClusterID: spaceID, ResourceID: resourceID}, true
}

// InvalidImportIDDiagnostic is the error for an import id ParseImportID
// rejects. idAttribute names the resource's own id attribute (for example
// "rule_id") so the expected format reads as the user would write it.
func InvalidImportIDDiagnostic(idAttribute, example, importID string) diag.Diagnostic {
	return diag.NewErrorDiagnostic(
		"Invalid import ID",
		"The import ID must be in the format \"<space_id>/<"+idAttribute+">\", for example \"default/"+example+"\". Got: \""+importID+"\".",
	)
}

// WithCompositeID prefixes every error detail with the object's composite id so
// that a failed read-after-write still tells the user which id to import: the
// envelope discards state on that failure, and a generated id would otherwise
// be lost. noun is the lower-case object name, for example "rule".
func WithCompositeID(in diag.Diagnostics, noun, spaceID, resourceID string) diag.Diagnostics {
	importID := clients.CompositeIDValue(spaceID, resourceID).ValueString()
	prefix := strings.ToUpper(noun[:1]) + noun[1:] + " \"" + importID + "\": "
	out := make(diag.Diagnostics, 0, len(in))
	for _, d := range in {
		if d.Severity() != diag.SeverityError {
			out = append(out, d)
			continue
		}
		// Preserve the attribute path when the diagnostic carries one, so the
		// user still sees which attribute is at fault.
		if withPath, ok := d.(diag.DiagnosticWithPath); ok {
			out = append(out, diag.NewAttributeErrorDiagnostic(withPath.Path(), d.Summary(), prefix+d.Detail()))
			continue
		}
		out = append(out, diag.NewErrorDiagnostic(d.Summary(), prefix+d.Detail()))
	}
	return out
}

// RollbackOrphan deletes an object left behind by a create that could not be
// completed, so a retry with a freshly generated id does not create a
// duplicate. committed reports whether the write definitely created the object
// (HTTP 201); when false the outcome was ambiguous (a transport error). A
// failed rollback is reported as its own error, followed by the DELETE's own
// diagnostics, because the object may then survive unmanaged.
//
// The DELETE runs on a context detached from the create's cancellation and
// timeout: the create context may already be cancelled (the operation timed
// out or the user interrupted), which is exactly when a hung-then-committed
// write most needs cleaning up.
func RollbackOrphan(ctx context.Context, noun, importID string, committed bool, deleteFn func(context.Context) diag.Diagnostics) diag.Diagnostics {
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), RollbackTimeout)
	defer cancel()

	delDiags := deleteFn(cleanupCtx)
	if !delDiags.HasError() {
		return nil
	}

	existence := "was created"
	if !committed {
		existence = "may have been created"
	}
	out := diag.Diagnostics{diag.NewErrorDiagnostic(
		"Failed to roll back a partially created Alerting v2 "+noun,
		"The "+noun+" \""+importID+"\" "+existence+" but the create could not be completed, and the automatic cleanup also failed, so it may now exist unmanaged. "+
			"Delete it manually or import it with `terraform import`, then retry.",
	)}
	return append(out, delDiags...)
}
