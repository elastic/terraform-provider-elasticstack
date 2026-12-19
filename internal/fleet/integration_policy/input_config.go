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

package integrationpolicy

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/elastic/terraform-provider-elasticstack/generated/kbapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/asyncutils"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients/fleet"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients/kibanautil"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

// The simplified (mapped-inputs) package policy API used by Update only
// carries enabled/vars/streams/condition per input. Kibana rebuilds every input
// from the package template and drops the input- and stream-level `config`
// objects, which are written by Kibana itself or by other Kibana features (for
// example Osquery packs, or the APM plugin's source map and agent
// configuration API keys on stacks without elastic/kibana#274647) and are not
// managed by this resource. The helpers below snapshot that `config` before the
// update and write back whatever the update removed.
//
// This is a workaround for elastic/kibana#310037; #5570 tracks removing it.

const (
	inputConfigKey     = "config"
	inputStreamsKey    = "streams"
	compiledInputKey   = "compiled_input"
	compiledStreamKey  = "compiled_stream"
	inputTypeKey       = "type"
	policyTemplateKey  = "policy_template"
	streamDataStream   = "data_stream"
	streamDatasetKey   = "dataset"
	identitySeparator  = "\x00"
	missingIdentityKey = ""
)

// inputConfigSnapshot holds the `config` objects of a package policy's inputs
// and streams, keyed by a stable identity. Input ids are not stable across the
// typed and simplified representations, so inputs are identified by type and
// policy template, and streams additionally by their data stream dataset. The
// policy revision the snapshot was read at is kept to detect later writes.
type inputConfigSnapshot struct {
	revision float32
	inputs   map[string]map[string]any
	streams  map[string]map[string]any
}

func (s inputConfigSnapshot) isEmpty() bool {
	return len(s.inputs) == 0 && len(s.streams) == 0
}

func inputIdentity(raw map[string]any) string {
	inputType, _ := raw[inputTypeKey].(string)
	policyTemplate, _ := raw[policyTemplateKey].(string)
	return inputType + identitySeparator + policyTemplate
}

func streamIdentity(inputID string, raw map[string]any) string {
	dataStream, _ := raw[streamDataStream].(map[string]any)
	dataset, _ := dataStream[streamDatasetKey].(string)
	if dataset == "" {
		return missingIdentityKey
	}
	return inputID + identitySeparator + dataset
}

// rawTypedInputs decodes the inputs of a package policy read in the typed
// (non-simplified) format into generic maps, so that no field is lost.
func rawTypedInputs(policy *kbapi.PackagePolicy) ([]map[string]any, error) {
	if policy == nil {
		return nil, nil
	}
	data, err := json.Marshal(policy.Inputs)
	if err != nil {
		return nil, err
	}
	if len(data) == 0 || string(data) == "null" {
		return nil, nil
	}
	var inputs []map[string]any
	if err := json.Unmarshal(data, &inputs); err != nil {
		return nil, fmt.Errorf("package policy inputs are not in the typed format: %w", err)
	}
	return inputs, nil
}

// countIdentities counts every input and stream identity of a list of typed
// inputs, whether or not the element has config. An identity that occurs more
// than once cannot be matched to a single element.
func countIdentities(inputs []map[string]any) map[string]int {
	counts := map[string]int{}
	for _, input := range inputs {
		inputID := inputIdentity(input)
		counts[inputID]++
		streams, _ := input[inputStreamsKey].([]any)
		for _, s := range streams {
			stream, ok := s.(map[string]any)
			if !ok {
				continue
			}
			if streamID := streamIdentity(inputID, stream); streamID != missingIdentityKey {
				counts[streamID]++
			}
		}
	}
	return counts
}

// snapshotInputConfig records the non-empty `config` of every input and stream
// of a package policy read in the typed format. Identities that occur more
// than once (counting elements with and without config) are left out, since
// their config could not be restored to the right element unambiguously.
func snapshotInputConfig(policy *kbapi.PackagePolicy) (inputConfigSnapshot, error) {
	if policy == nil {
		return inputConfigSnapshot{}, nil
	}
	inputs, err := rawTypedInputs(policy)
	if err != nil {
		return inputConfigSnapshot{}, err
	}

	counts := countIdentities(inputs)
	snapshot := inputConfigSnapshot{revision: policy.Revision, inputs: map[string]map[string]any{}, streams: map[string]map[string]any{}}
	for _, input := range inputs {
		inputID := inputIdentity(input)
		if cfg, ok := input[inputConfigKey].(map[string]any); ok && len(cfg) > 0 && counts[inputID] == 1 {
			snapshot.inputs[inputID] = cfg
		}
		streams, _ := input[inputStreamsKey].([]any)
		for _, s := range streams {
			stream, ok := s.(map[string]any)
			if !ok {
				continue
			}
			streamID := streamIdentity(inputID, stream)
			if streamID == missingIdentityKey || counts[streamID] != 1 {
				continue
			}
			if cfg, ok := stream[inputConfigKey].(map[string]any); ok && len(cfg) > 0 {
				snapshot.streams[streamID] = cfg
			}
		}
	}
	return snapshot, nil
}

// deepFill copies into dst every key of src that is absent in dst (even when
// its value in src is null) or null in dst (when its value in src is not),
// recursing when both sides hold objects. Values already present in dst win.
// It reports whether dst was modified.
func deepFill(dst, src map[string]any) bool {
	changed := false
	for key, srcValue := range src {
		dstValue, ok := dst[key]
		if !ok {
			dst[key] = srcValue
			changed = true
			continue
		}
		if dstValue == nil {
			if srcValue != nil {
				dst[key] = srcValue
				changed = true
			}
			continue
		}
		dstMap, dstIsMap := dstValue.(map[string]any)
		srcMap, srcIsMap := srcValue.(map[string]any)
		if dstIsMap && srcIsMap && deepFill(dstMap, srcMap) {
			changed = true
		}
	}
	return changed
}

// fillConfig restores the snapshot config into the element's `config` object
// and reports whether anything was added.
func fillConfig(element map[string]any, prior map[string]any) bool {
	if len(prior) == 0 {
		return false
	}
	current, ok := element[inputConfigKey].(map[string]any)
	if !ok || current == nil {
		current = map[string]any{}
	}
	if !deepFill(current, prior) {
		return false
	}
	element[inputConfigKey] = current
	return true
}

// stripCompiledFields removes the fields that Kibana compiles from the package
// template (`compiled_input`, `compiled_stream`) from typed inputs read from
// the API, so that the inputs can be sent back in an update request.
func stripCompiledFields(inputs []map[string]any) {
	for _, input := range inputs {
		delete(input, compiledInputKey)
		streams, _ := input[inputStreamsKey].([]any)
		for _, s := range streams {
			if stream, ok := s.(map[string]any); ok {
				delete(stream, compiledStreamKey)
			}
		}
	}
}

// restoreInputConfig merges the snapshot into the inputs of a package policy
// read in the typed format after an update. It returns those inputs as read,
// with the config restored and the compiled fields removed, and whether any
// config was restored. When nothing was restored the returned inputs are nil.
func restoreInputConfig(snapshot inputConfigSnapshot, policy *kbapi.PackagePolicy) ([]map[string]any, bool, error) {
	if snapshot.isEmpty() {
		return nil, false, nil
	}
	inputs, err := rawTypedInputs(policy)
	if err != nil {
		return nil, false, err
	}

	// Only identities that are unique after the update as well are restored,
	// so config never lands on more than one element.
	counts := countIdentities(inputs)
	changed := false
	for _, input := range inputs {
		inputID := inputIdentity(input)
		if counts[inputID] == 1 && fillConfig(input, snapshot.inputs[inputID]) {
			changed = true
		}
		streams, _ := input[inputStreamsKey].([]any)
		for _, s := range streams {
			stream, ok := s.(map[string]any)
			if !ok {
				continue
			}
			streamID := streamIdentity(inputID, stream)
			if streamID != missingIdentityKey && counts[streamID] == 1 && fillConfig(stream, snapshot.streams[streamID]) {
				changed = true
			}
		}
	}
	if !changed {
		return nil, false, nil
	}
	stripCompiledFields(inputs)
	return inputs, true, nil
}

// restoringRequest is the body of the typed update that writes restored config
// back. The inputs are sent as read instead of through the generated
// kbapi.PackagePolicyRequestTypedInput type, which drops whatever it does not
// model: fields Kibana adds to inputs or streams before the client is
// regenerated, and config entries not shaped {value, type, frozen}.
type restoringRequest struct {
	PolicyID  *string          `json:"policy_id,omitempty"`
	PolicyIDs *[]string        `json:"policy_ids,omitempty"`
	OutputID  *string          `json:"output_id,omitempty"`
	Version   *string          `json:"version,omitempty"`
	Inputs    []map[string]any `json:"inputs"`
}

// restoreBackoff bounds the read, merge and write cycles of the restore. A
// cycle is repeated when Kibana answers the restoring write with 409: the
// policy was written by someone else after the restoring read, or Kibana hit a
// conflict of its own (see kibanautil.ConflictRetry). Tests shorten it.
var restoreBackoff = asyncutils.BackoffConfig{
	Initial:     500 * time.Millisecond,
	Max:         4 * time.Second,
	MaxAttempts: kibanautil.ConflictMaxAttempts,
	Jitter:      0.5,
}

// restoreAttempt is the outcome of one read, merge and write cycle.
type restoreAttempt struct {
	// read is the restoring read, nil when it failed.
	read *kbapi.PackagePolicy
	// written is the response of the restoring write, nil when no write was
	// sent or it failed.
	written *kbapi.PackagePolicy
	// status is the HTTP status of the restoring write, 0 when none was sent.
	status int
	diags  diag.Diagnostics
}

// readInputConfigSnapshot reads the package policy in the typed format and
// returns the config of its inputs and streams. A policy that is not found is
// an error, so that the update is never sent without a snapshot.
func readInputConfigSnapshot(ctx context.Context, client *fleet.Client, policyID, spaceID string) (inputConfigSnapshot, diag.Diagnostics) {
	policy, diags := fleet.GetPackagePolicyTyped(ctx, client, policyID, spaceID)
	if diags.HasError() {
		return inputConfigSnapshot{}, diags
	}
	if policy == nil {
		diags.AddError(
			"Failed to read integration policy input config",
			fmt.Sprintf("The integration policy %q was not found when reading its input config before the update.", policyID),
		)
		return inputConfigSnapshot{}, diags
	}
	snapshot, err := snapshotInputConfig(policy)
	if err != nil {
		diags.AddError("Failed to read integration policy input config", err.Error())
	}
	return snapshot, diags
}

// restoreInputConfigOnce reads the policy in the typed format, merges the
// snapshot into it and, when that restored anything, writes the inputs back.
// The write carries the agent policy assignment and the output as read
// (Kibana 8.x clears policy_id on a typed update that omits policy_ids, and
// Kibana before 9.0.0 clears an omitted output_id) and the version token of
// the read, so that Kibana 9.6.0 rejects it with 409 instead of overwriting a
// write made after the read.
func restoreInputConfigOnce(ctx context.Context, client *fleet.Client, policyID, spaceID string, snapshot inputConfigSnapshot) restoreAttempt {
	policy, diags := fleet.GetPackagePolicyTyped(ctx, client, policyID, spaceID)
	if diags.HasError() {
		return restoreAttempt{diags: diags}
	}
	if policy == nil {
		diags.AddError(
			"Failed to restore integration policy input config",
			fmt.Sprintf("The integration policy %q was not found when re-reading it to restore input config after the update.", policyID),
		)
		return restoreAttempt{diags: diags}
	}

	inputs, changed, err := restoreInputConfig(snapshot, policy)
	if err != nil {
		diags.AddError("Failed to restore integration policy input config", err.Error())
		return restoreAttempt{read: policy, diags: diags}
	}
	if !changed {
		return restoreAttempt{read: policy, diags: diags}
	}

	body, err := json.Marshal(restoringRequest{
		PolicyID:  policy.PolicyId,
		PolicyIDs: policy.PolicyIds,
		OutputID:  policy.OutputId,
		Version:   policy.Version,
		Inputs:    inputs,
	})
	if err != nil {
		diags.AddError("Failed to restore integration policy input config", err.Error())
		return restoreAttempt{read: policy, diags: diags}
	}
	written, status, updateDiags := fleet.UpdatePackagePolicyTypedJSONOnce(ctx, client, policyID, spaceID, body)
	diags.Append(updateDiags...)
	return restoreAttempt{read: policy, written: written, status: status, diags: diags}
}

// restorePreservedInputConfig writes back any input or stream config that the
// simplified update removed. It issues no request when the snapshot is empty,
// and no update when nothing was removed.
//
// The restoring write replaces the whole inputs array, so a write by someone
// else between the restoring read and the restoring write must not be
// overwritten. When Kibana rejects the restoring write with 409, the policy is
// read again, the snapshot is merged into what that read returns (current
// values win, so the other write is kept) and the write is sent again, up to
// restoreBackoff.MaxAttempts times. Kibana before 9.6.0 accepts an outdated
// version token; there the other write is detected afterwards, from the
// revision of the restoring write's response, and reported as an error.
//
// When the policy was also written by someone else since the snapshot, it adds
// a warning and still restores the config. When reading or writing fails, the
// errors are returned together with an error stating that the config was not
// written back.
func restorePreservedInputConfig(ctx context.Context, client *fleet.Client, policyID, spaceID string, snapshot inputConfigSnapshot) diag.Diagnostics {
	if snapshot.isEmpty() {
		return nil
	}

	attempt, err := asyncutils.PollWithBackoff(ctx, restoreBackoff, func(ctx context.Context, attemptNum int) (restoreAttempt, bool, error) {
		attempt := restoreInputConfigOnce(ctx, client, policyID, spaceID, snapshot)
		conflict := attempt.status == http.StatusConflict
		if conflict {
			tflog.Debug(ctx, fmt.Sprintf("Restoring the input config of integration policy %q: HTTP 409 Conflict (attempt %d/%d)",
				policyID, attemptNum, restoreBackoff.MaxAttempts))
		}
		return attempt, !conflict, nil
	})
	diags := attempt.diags
	if err != nil {
		diags.AddError("Failed to restore integration policy input config", err.Error())
	} else if attempt.status == http.StatusConflict {
		diags.AddError(
			"Failed to restore integration policy input config",
			fmt.Sprintf("Each of the %d attempts to write the input config of the integration policy %q back was rejected "+
				"with 409 Conflict, because the policy kept being written by someone else or Kibana kept reporting a conflict.",
				restoreBackoff.MaxAttempts, policyID),
		)
	}
	if diags.HasError() {
		return withConfigNotRestoredError(diags, policyID)
	}
	if attempt.written == nil {
		return diags
	}

	// The simplified update ignores the version token, so it cannot be made
	// conditional on the snapshot. Kibana bumps the revision by one per update,
	// and a rejected write does not bump it, so any other revision means the
	// policy was also written after the snapshot, by another client or by
	// Kibana in the background, and the snapshot may hold config removed on
	// purpose in the meantime (for example an Osquery pack). One revision per
	// update is not a documented contract, so this is a warning and the config
	// is restored anyway: failing here would lose the config the simplified
	// update removed.
	read := attempt.read
	if read.Revision != snapshot.revision+1 {
		diags.AddWarning(
			"Integration policy modified during update",
			fmt.Sprintf("The integration policy %q was also written by another client, or by Kibana in the background, "+
				"while it was being updated (revision %d before the update, %d after it, expected %d). The input and "+
				"stream config read before the update was written back. If that other write removed config on purpose, "+
				"for example an Osquery pack, it has been restored. If it came before the update and added config, the "+
				"update removed that config and it was not written back. Check the input config of the integration "+
				"policy in Kibana and correct it where needed.",
				policyID, int64(snapshot.revision), int64(read.Revision), int64(snapshot.revision)+1),
		)
	}

	// The restoring write is based on the restoring read, so its revision is one
	// more than the read's unless the policy was written in between. Kibana
	// 9.6.0 rejects such a write with 409 (see above); earlier versions accept
	// it, and the restoring write then replaced the inputs of that other write.
	if written := attempt.written; written.Revision != read.Revision+1 {
		diags.AddError(
			"Integration policy write by another client overwritten",
			fmt.Sprintf("The integration policy %q was written by another client, or by Kibana in the background, after "+
				"the provider read it to write back the input config that the update removed, and before that write "+
				"(revision %d when read, %d after the write, expected %d). The provider's write replaced the inputs "+
				"of that other write, so input or stream config that write added, for example an Osquery pack, may be "+
				"lost. Re-running apply does not restore it. Check the input config of the integration policy in "+
				"Kibana and recreate it where needed.",
				policyID, int64(read.Revision), int64(written.Revision), int64(read.Revision)+1),
		)
	}
	return diags
}

// withConfigNotRestoredError adds to the errors of a failed restore an error
// stating that the config was not written back. The simplified update has
// been applied at that point, so any config it removed is gone from the
// server, and the next update's snapshot will not contain it either.
func withConfigNotRestoredError(diags diag.Diagnostics, policyID string) diag.Diagnostics {
	diags.AddError(
		"Integration policy input config not restored",
		fmt.Sprintf("The integration policy %q was updated, but any input or stream config the update removed "+
			"could not be written back (see the other errors). Re-running apply does not restore it, because the "+
			"next update reads the policy without that config. Check the input config of the integration policy "+
			"in Kibana, for example Osquery packs, and recreate it where needed.", policyID),
	)
	return diags
}

// updatePackagePolicyPreservingInputConfig sends the simplified update and
// writes back any input or stream config it removed. The config is
// snapshotted first; when that read fails no update is sent, since the update
// would otherwise drop the config without any way to restore it.
//
// An error in diags means the update was not applied, and policy is nil.
// Otherwise policy is the response of the simplified update, and restoreDiags
// holds the warnings and errors of writing the config back. The simplified
// update is applied whether or not the restore succeeds, so the caller saves
// state from policy before it reports restoreDiags.
//
// When the update removed config, the policy is written twice: that makes two
// package policy and two agent policy revisions, and agents can briefly
// receive the first one, without the config.
//
// TODO(#5570): remove this workaround, and the second write it adds, once
// elastic/kibana#310037 is fixed.
func updatePackagePolicyPreservingInputConfig(
	ctx context.Context, client *fleet.Client, policyID, spaceID string, body kbapi.PackagePolicyRequestMappedInputs,
) (policy *kbapi.PackagePolicy, restoreDiags diag.Diagnostics, diags diag.Diagnostics) {
	snapshot, diags := readInputConfigSnapshot(ctx, client, policyID, spaceID)
	if diags.HasError() {
		return nil, nil, diags
	}

	policy, updateDiags := fleet.UpdatePackagePolicy(ctx, client, policyID, spaceID, body)
	diags.Append(updateDiags...)
	if diags.HasError() {
		return nil, nil, diags
	}

	return policy, restorePreservedInputConfig(ctx, client, policyID, spaceID, snapshot), diags
}
