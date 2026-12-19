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

package fleet

import (
	"bytes"
	"context"
	"encoding/json"

	"github.com/elastic/terraform-provider-elasticstack/generated/kbapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients/kibanaoapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients/kibanautil"
	"github.com/elastic/terraform-provider-elasticstack/internal/diagutil"
	"github.com/hashicorp/terraform-plugin-framework/diag"
)

// GetPackagePolicy reads a specific package policy from the API.
func GetPackagePolicy(ctx context.Context, client *Client, id string, spaceID string) (*kbapi.PackagePolicy, diag.Diagnostics) {
	params := kbapi.GetFleetPackagePoliciesPackagepolicyidParams{
		Format: new(kbapi.GetFleetPackagePoliciesPackagepolicyidParamsFormatSimplified),
	}

	resp, err := client.API.GetFleetPackagePoliciesPackagepolicyidWithResponse(ctx, id, &params, kibanautil.SpaceAwarePathRequestEditor(spaceID))
	if err != nil {
		return nil, diagutil.FrameworkDiagFromError(err)
	}

	return kibanaoapi.HandleGetTypedResponse(resp.StatusCode(), resp.Body, func() *kbapi.PackagePolicy { return &resp.JSON200.Item })
}

// GetDefendPackagePolicy reads a specific Elastic Defend package policy. See
// GetPackagePolicyTyped.
func GetDefendPackagePolicy(ctx context.Context, client *Client, id string, spaceID string) (*kbapi.PackagePolicy, diag.Diagnostics) {
	return GetPackagePolicyTyped(ctx, client, id, spaceID)
}

// GetPackagePolicyTyped reads a specific package policy from the Fleet API
// without requesting the simplified format. This preserves the typed input
// shape, input and stream config payloads, and the top-level version token.
func GetPackagePolicyTyped(ctx context.Context, client *Client, id string, spaceID string) (*kbapi.PackagePolicy, diag.Diagnostics) {
	resp, err := client.API.GetFleetPackagePoliciesPackagepolicyidWithResponse(ctx, id, nil, kibanautil.SpaceAwarePathRequestEditor(spaceID))
	if err != nil {
		return nil, diagutil.FrameworkDiagFromError(err)
	}

	return kibanaoapi.HandleGetTypedResponse(resp.StatusCode(), resp.Body, func() *kbapi.PackagePolicy { return &resp.JSON200.Item })
}

// CreatePackagePolicy creates a new package policy.
func CreatePackagePolicy(ctx context.Context, client *Client, spaceID string, req kbapi.PackagePolicyRequestMappedInputs) (*kbapi.PackagePolicy, diag.Diagnostics) {
	params := kbapi.PostFleetPackagePoliciesParams{
		Format: new(kbapi.PostFleetPackagePoliciesParamsFormatSimplified),
	}

	var unionReq kbapi.PackagePolicyCreateRequest
	if err := unionReq.FromPackagePolicyRequestMappedInputs(req); err != nil {
		return nil, diagutil.FrameworkDiagFromError(err)
	}

	return kibanautil.ConflictRetry(ctx, kibanautil.ConflictMaxAttempts, func() (*kbapi.PackagePolicy, int, diag.Diagnostics) {
		resp, err := client.API.PostFleetPackagePoliciesWithResponse(ctx, &params, unionReq, kibanautil.SpaceAwarePathRequestEditor(spaceID))
		if err != nil {
			return nil, 0, diagutil.FrameworkDiagFromError(err)
		}

		result, diags := kibanaoapi.HandleMutateTypedResponse(resp.StatusCode(), resp.Body, func() *kbapi.PackagePolicy { return &resp.JSON200.Item })
		return result, resp.StatusCode(), diags
	})
}

// CreateDefendPackagePolicy creates a new Elastic Defend package policy using
// the typed-input request body without requesting the simplified format. This
// is used for the Defend bootstrap create step.
func CreateDefendPackagePolicy(ctx context.Context, client *Client, spaceID string, req kbapi.PackagePolicyCreateRequestTypedInputs) (*kbapi.PackagePolicy, diag.Diagnostics) {
	var unionReq kbapi.PackagePolicyCreateRequest
	if err := unionReq.FromPackagePolicyCreateRequestTypedInputs(req); err != nil {
		return nil, diagutil.FrameworkDiagFromError(err)
	}

	return kibanautil.ConflictRetry(ctx, kibanautil.ConflictMaxAttempts, func() (*kbapi.PackagePolicy, int, diag.Diagnostics) {
		resp, err := client.API.PostFleetPackagePoliciesWithResponse(ctx, nil, unionReq, kibanautil.SpaceAwarePathRequestEditor(spaceID))
		if err != nil {
			return nil, 0, diagutil.FrameworkDiagFromError(err)
		}

		result, diags := kibanaoapi.HandleMutateTypedResponse(resp.StatusCode(), resp.Body, func() *kbapi.PackagePolicy { return &resp.JSON200.Item })
		return result, resp.StatusCode(), diags
	})
}

// UpdatePackagePolicy updates an existing package policy.
func UpdatePackagePolicy(ctx context.Context, client *Client, id string, spaceID string, req kbapi.PackagePolicyRequestMappedInputs) (*kbapi.PackagePolicy, diag.Diagnostics) {
	params := kbapi.PutFleetPackagePoliciesPackagepolicyidParams{
		Format: new(kbapi.PutFleetPackagePoliciesPackagepolicyidParamsFormatSimplified),
	}

	var unionReq kbapi.PackagePolicyUpdateRequest
	if err := unionReq.FromPackagePolicyRequestMappedInputs(req); err != nil {
		return nil, diagutil.FrameworkDiagFromError(err)
	}

	return kibanautil.ConflictRetry(ctx, kibanautil.ConflictMaxAttempts, func() (*kbapi.PackagePolicy, int, diag.Diagnostics) {
		resp, err := client.API.PutFleetPackagePoliciesPackagepolicyidWithResponse(ctx, id, &params, unionReq, kibanautil.SpaceAwarePathRequestEditor(spaceID))
		if err != nil {
			return nil, 0, diagutil.FrameworkDiagFromError(err)
		}

		result, diags := kibanaoapi.HandleMutateTypedResponse(resp.StatusCode(), resp.Body, func() *kbapi.PackagePolicy { return &resp.JSON200.Item })
		return result, resp.StatusCode(), diags
	})
}

// UpdateDefendPackagePolicy updates an existing Elastic Defend package policy.
// See UpdatePackagePolicyTyped.
func UpdateDefendPackagePolicy(ctx context.Context, client *Client, id string, spaceID string, req kbapi.PackagePolicyUpdateRequestTypedInputs) (*kbapi.PackagePolicy, diag.Diagnostics) {
	return UpdatePackagePolicyTyped(ctx, client, id, spaceID, req)
}

// UpdatePackagePolicyTyped updates an existing package policy using the
// typed-input request body without requesting the simplified format. Kibana
// merges the body over the stored policy, so fields left unset are kept. A
// body that carries the top-level "version" token makes the update
// conditional: Kibana 9.6.0 answers 409 when the policy has been written since
// the token was read (8.19.23, 9.4.2 and 9.5.6 accept the outdated token and
// overwrite). Omit the token for last-write-wins. A 409 is retried with the
// same body, so a body with an outdated token fails after the retries; use
// UpdatePackagePolicyTypedJSONOnce to read the policy again before retrying.
func UpdatePackagePolicyTyped(ctx context.Context, client *Client, id string, spaceID string, req kbapi.PackagePolicyUpdateRequestTypedInputs) (*kbapi.PackagePolicy, diag.Diagnostics) {
	var unionReq kbapi.PackagePolicyUpdateRequest
	if err := unionReq.FromPackagePolicyUpdateRequestTypedInputs(req); err != nil {
		return nil, diagutil.FrameworkDiagFromError(err)
	}
	body, err := json.Marshal(unionReq)
	if err != nil {
		return nil, diagutil.FrameworkDiagFromError(err)
	}
	return UpdatePackagePolicyTypedJSON(ctx, client, id, spaceID, body)
}

// UpdatePackagePolicyTypedJSON is UpdatePackagePolicyTyped with the request
// body given as JSON. Use it when the body must carry fields that the generated
// request types do not model, since encoding through those types drops them.
func UpdatePackagePolicyTypedJSON(ctx context.Context, client *Client, id string, spaceID string, body []byte) (*kbapi.PackagePolicy, diag.Diagnostics) {
	return kibanautil.ConflictRetry(ctx, kibanautil.ConflictMaxAttempts, func() (*kbapi.PackagePolicy, int, diag.Diagnostics) {
		return UpdatePackagePolicyTypedJSONOnce(ctx, client, id, spaceID, body)
	})
}

// UpdatePackagePolicyTypedJSONOnce is UpdatePackagePolicyTypedJSON without the
// retry on 409. It also returns the HTTP status code (0 when no response was
// received), so that the caller can tell a conflict apart from other errors.
func UpdatePackagePolicyTypedJSONOnce(ctx context.Context, client *Client, id string, spaceID string, body []byte) (*kbapi.PackagePolicy, int, diag.Diagnostics) {
	resp, err := client.API.PutFleetPackagePoliciesPackagepolicyidWithBodyWithResponse(
		ctx, id, nil, "application/json", bytes.NewReader(body), kibanautil.SpaceAwarePathRequestEditor(spaceID),
	)
	if err != nil {
		return nil, 0, diagutil.FrameworkDiagFromError(err)
	}

	result, diags := kibanaoapi.HandleMutateTypedResponse(resp.StatusCode(), resp.Body, func() *kbapi.PackagePolicy { return &resp.JSON200.Item })
	return result, resp.StatusCode(), diags
}

// DeletePackagePolicy deletes an existing package policy.
func DeletePackagePolicy(ctx context.Context, client *Client, id string, spaceID string, force bool) diag.Diagnostics {
	params := kbapi.DeleteFleetPackagePoliciesPackagepolicyidParams{
		Force: &force,
	}

	_, diags := kibanautil.ConflictRetry(ctx, kibanautil.ConflictMaxAttempts, func() (struct{}, int, diag.Diagnostics) {
		resp, err := client.API.DeleteFleetPackagePoliciesPackagepolicyidWithResponse(ctx, id, &params, kibanautil.SpaceAwarePathRequestEditor(spaceID))
		if err != nil {
			return struct{}{}, 0, diagutil.FrameworkDiagFromError(err)
		}
		return struct{}{}, resp.StatusCode(), handleDeleteResponse(resp.StatusCode(), resp.Body)
	})
	return diags
}
