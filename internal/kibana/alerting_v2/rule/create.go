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
	"time"

	"github.com/elastic/terraform-provider-elasticstack/internal/clients"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients/kibanaoapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/entitycore"
	"github.com/elastic/terraform-provider-elasticstack/internal/kibana/alerting_v2/utils"
	"github.com/elastic/terraform-provider-elasticstack/internal/utils/typeutils"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const ruleNoun = "rule"

func createRule(ctx context.Context, client *clients.KibanaScopedClient, req entitycore.KibanaWriteRequest[Model]) (entitycore.KibanaWriteResult[Model], diag.Diagnostics) {
	plan := req.Plan
	var diags diag.Diagnostics

	// A generated id is the dangerous case: if the create cannot be completed
	// and no state is saved, a retry mints a new id and creates a second,
	// unmanaged rule. For those, roll the orphan back so a retry stays safe. A
	// supplied id needs no rollback: a retry hits the existence check below and
	// is told to import.
	generatedID := !typeutils.IsKnown(plan.RuleID)
	ruleID := plan.RuleID.ValueString()
	if generatedID {
		ruleID = uuid.NewString()
	}
	importID := clients.CompositeIDValue(req.SpaceID, ruleID).ValueString()

	existing, getDiags := kibanaoapi.GetAlertingV2Rule(ctx, client.GetKibanaOapiClient(), req.SpaceID, ruleID)
	diags.Append(getDiags...)
	if diags.HasError() {
		return entitycore.KibanaWriteResult[Model]{}, diags
	}
	if existing != nil {
		diags.Append(utils.AlreadyExistsDiagnostic(ruleNoun, importID))
		return entitycore.KibanaWriteResult[Model]{}, diags
	}

	created, ambiguous, _, putDiags := putRule(ctx, client, req.SpaceID, ruleID, plan)
	diags.Append(putDiags...)
	if diags.HasError() {
		// Roll back only when the write could have committed: a 201 (created) or
		// a transport error (ambiguous, so Kibana may have committed before the
		// connection dropped). A definitive HTTP error means the rule was not
		// created, so there is nothing to clean up. The id was confirmed absent
		// above, so an idempotent DELETE (404 is success) is safe either way.
		if generatedID && (created || ambiguous) {
			diags.Append(rollbackOrphanedRule(ctx, client, req.SpaceID, ruleID, created)...)
		}
		return entitycore.KibanaWriteResult[Model]{}, diags
	}
	if !created {
		diags.Append(utils.AlreadyReplacedDiagnostic(ruleNoun, importID))
		return entitycore.KibanaWriteResult[Model]{}, diags
	}

	// Own the read-after-write so a read failure on a generated id can be
	// compensated before the envelope discards the unsaved state. This replaces
	// the envelope's own read (SkipReadAfterWrite), so the call count is
	// unchanged.
	state, found, readDiags := readRule(ctx, client, ruleID, req.SpaceID, plan)
	diags.Append(readDiags...)
	if diags.HasError() || !found {
		// The write returned 201, so the rule was created; a failed or empty
		// read-after-write leaves no usable state. Roll the orphan back so a
		// retry of a generated id does not create a duplicate.
		if generatedID {
			diags.Append(rollbackOrphanedRule(ctx, client, req.SpaceID, ruleID, true)...)
		}
		if !found && !readDiags.HasError() {
			diags.AddError(
				"Alerting v2 rule not found after creation",
				"The rule \""+importID+"\" was created but could not be read back. It may have been deleted concurrently; run a new plan to reconcile.",
			)
		}
		return entitycore.KibanaWriteResult[Model]{}, diags
	}

	return entitycore.KibanaWriteResult[Model]{Model: state, SkipReadAfterWrite: true}, diags
}

// rollbackOrphanedRule deletes a rule left behind by a create that could not be
// completed, so a retry does not create a duplicate. committed reports whether
// the write definitely created the rule (201); when false the outcome was
// ambiguous (a transport error). A failed rollback is reported as its own
// error, including the DELETE's own diagnostics, because the rule may then
// survive unmanaged and the user must act on it.
//
// The DELETE runs on a context detached from the create's cancellation and
// timeout: the create context may already be cancelled (the operation timed out
// or the user interrupted), which is exactly when a hung-then-committed PUT
// most needs cleaning up.
func rollbackOrphanedRule(ctx context.Context, client *clients.KibanaScopedClient, spaceID, ruleID string, committed bool) diag.Diagnostics {
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), rollbackTimeout)
	defer cancel()

	delDiags := kibanaoapi.DeleteAlertingV2Rule(cleanupCtx, client.GetKibanaOapiClient(), spaceID, ruleID)
	if !delDiags.HasError() {
		return nil
	}

	importID := clients.CompositeIDValue(spaceID, ruleID).ValueString()
	existence := "was created"
	if !committed {
		existence = "may have been created"
	}
	out := diag.Diagnostics{diag.NewErrorDiagnostic(
		"Failed to roll back a partially created Alerting v2 rule",
		"The rule \""+importID+"\" "+existence+" but the create could not be completed, and the automatic cleanup also failed, so it may now exist unmanaged. "+
			"Delete it manually or import it with `terraform import`, then retry.",
	)}
	// Surface the DELETE's own diagnostics so the cleanup failure is visible.
	return append(out, delDiags...)
}

// rollbackTimeout bounds the compensating DELETE independently of the create
// operation's timeout.
const rollbackTimeout = 30 * time.Second

// putRule issues the create-or-replace write. created reports an HTTP 201
// (created) rather than 200 (replaced); ambiguous reports a transport error, so
// the caller can tell "the rule may have been committed" from a definitive
// failure. A body-mapping error happens before any request, so both are false.
func putRule(ctx context.Context, client *clients.KibanaScopedClient, spaceID, ruleID string, plan Model) (created bool, ambiguous bool, written Model, diags diag.Diagnostics) {
	body, bodyDiags := plan.toAPIPutBody(ctx)
	diags.Append(bodyDiags...)
	if diags.HasError() {
		return false, false, plan, diags
	}

	created, ambiguous, putDiags := kibanaoapi.PutAlertingV2Rule(ctx, client.GetKibanaOapiClient(), spaceID, ruleID, body)
	// Prefix the write diagnostics with the composite id, as readRule does, so
	// a failed write still names the rule to import.
	diags.Append(withCompositeID(putDiags, spaceID, ruleID)...)
	if diags.HasError() {
		return created, ambiguous, plan, diags
	}

	plan.ID, plan.SpaceID = clients.CompositeIdentityValues(spaceID, ruleID)
	plan.RuleID = types.StringValue(ruleID)
	return created, ambiguous, plan, diags
}
