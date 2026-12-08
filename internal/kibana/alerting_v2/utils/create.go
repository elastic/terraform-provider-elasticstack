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

	"github.com/hashicorp/terraform-plugin-framework/diag"
)

// CreateOps are the per-entity calls GuardedCreate drives, each bound to the
// target space and id.
type CreateOps[M any] struct {
	// Noun is the lower-case object name used in diagnostics, for example "rule".
	Noun string
	// Exists reports whether the target id is already taken.
	Exists func(ctx context.Context) (bool, diag.Diagnostics)
	// Put issues the create-or-replace write. created reports an HTTP 201;
	// ambiguous reports a transport error after which the write may or may not
	// have committed.
	Put func(ctx context.Context) (created bool, ambiguous bool, diags diag.Diagnostics)
	// Read is the read-after-write; found is false when the object is absent.
	Read func(ctx context.Context) (state M, found bool, diags diag.Diagnostics)
	// Delete removes the object, treating an absent one as success.
	Delete func(ctx context.Context) diag.Diagnostics
}

// GuardedCreate runs the Alerting v2 create flow shared by every resource:
//
//   - It refuses to adopt an existing object, before any write.
//   - It refuses a PUT that answers 200 (replaced) instead of 201 (created),
//     because the object appeared after the existence check.
//   - It owns the read-after-write, so the caller should skip the envelope's.
//
// A generated id is the dangerous case: if the create cannot be completed and
// no state is saved, a retry mints a new id and creates a second, unmanaged
// object. For a generated id the orphan is rolled back whenever the write
// could have committed: a 201, a transport error, or a failed or empty
// read-after-write. A definitive HTTP error means nothing was created. A
// supplied id needs no rollback: a retry hits the existence check and is told
// to import.
func GuardedCreate[M any](ctx context.Context, importID string, generatedID bool, ops CreateOps[M]) (M, diag.Diagnostics) {
	var zero M
	var diags diag.Diagnostics

	exists, existsDiags := ops.Exists(ctx)
	diags.Append(existsDiags...)
	if diags.HasError() {
		return zero, diags
	}
	if exists {
		diags.Append(AlreadyExistsDiagnostic(ops.Noun, importID))
		return zero, diags
	}

	rollback := func(committed bool) {
		if generatedID {
			diags.Append(RollbackOrphan(ctx, ops.Noun, importID, committed, ops.Delete)...)
		}
	}

	created, ambiguous, putDiags := ops.Put(ctx)
	diags.Append(putDiags...)
	if diags.HasError() {
		if created || ambiguous {
			rollback(created)
		}
		return zero, diags
	}
	if !created {
		diags.Append(AlreadyReplacedDiagnostic(ops.Noun, importID))
		return zero, diags
	}

	state, found, readDiags := ops.Read(ctx)
	diags.Append(readDiags...)
	if diags.HasError() || !found {
		// The write returned 201, so the object exists; a failed or empty
		// read-after-write leaves no usable state.
		rollback(true)
		if !found && !readDiags.HasError() {
			diags.AddError(
				"Alerting v2 "+ops.Noun+" not found after creation",
				"The "+ops.Noun+" \""+importID+"\" was created but could not be read back. It may have been deleted concurrently; run a new plan to reconcile.",
			)
		}
		return zero, diags
	}

	return state, diags
}
