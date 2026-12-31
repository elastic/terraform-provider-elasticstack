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

package kibanaoapi

import (
	"context"
	"net/http"

	"github.com/elastic/terraform-provider-elasticstack/generated/kbapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients/kibanautil"
	"github.com/elastic/terraform-provider-elasticstack/internal/diagutil"
	"github.com/hashicorp/terraform-plugin-framework/diag"
)

const alertingV2ActionPolicyEntity = "alerting v2 action policy"

// GetAlertingV2ActionPolicy reads an Alerting v2 action policy. A nil result
// without error diagnostics means the policy does not exist.
func GetAlertingV2ActionPolicy(ctx context.Context, client *Client, spaceID, policyID string) (*kbapi.KibanaHTTPAPIsAlertingActionPolicyResponse, diag.Diagnostics) {
	resp, err := client.API.GetAlertingV2ActionPoliciesIdWithResponse(ctx, policyID, kibanautil.SpaceAwarePathRequestEditor(spaceID))
	if err != nil {
		return nil, diagutil.ErrDiag("Unable to get "+alertingV2ActionPolicyEntity, err)
	}

	switch resp.StatusCode() {
	case http.StatusOK:
		return diagutil.UnwrapJSONStatus(resp.JSON200, alertingV2ActionPolicyEntity, http.StatusOK)
	case http.StatusNotFound:
		return nil, nil
	default:
		return nil, alertingV2ErrorDiagnostics(resp.StatusCode(), resp.Body)
	}
}

// PutAlertingV2ActionPolicy creates or replaces an Alerting v2 action policy.
// created reports an HTTP 201 (created) rather than 200 (replaced). ambiguous
// reports a transport error: the request never got a response, so Kibana may
// or may not have committed the write. A definitive HTTP error is neither. The
// response body is never used as state; callers read the policy back.
func PutAlertingV2ActionPolicy(ctx context.Context, client *Client, spaceID, policyID string, body kbapi.KibanaHTTPAPIsAlertingPutActionPolicy) (created bool, ambiguous bool, diags diag.Diagnostics) {
	resp, err := client.API.PutAlertingV2ActionPoliciesIdWithResponse(ctx, policyID, body, kibanautil.SpaceAwarePathRequestEditor(spaceID))
	if err != nil {
		return false, true, diagutil.ErrDiag("Unable to put "+alertingV2ActionPolicyEntity, err)
	}

	switch resp.StatusCode() {
	case http.StatusCreated:
		_, diags = diagutil.UnwrapJSONStatus(resp.JSON201, alertingV2ActionPolicyEntity, http.StatusCreated)
		return true, false, diags
	case http.StatusOK:
		_, diags = diagutil.UnwrapJSONStatus(resp.JSON200, alertingV2ActionPolicyEntity, http.StatusOK)
		return false, false, diags
	default:
		return false, false, alertingV2ErrorDiagnostics(resp.StatusCode(), resp.Body)
	}
}

// DeleteAlertingV2ActionPolicy deletes an Alerting v2 action policy. An
// already-absent policy (HTTP 404) is treated as success.
func DeleteAlertingV2ActionPolicy(ctx context.Context, client *Client, spaceID, policyID string) diag.Diagnostics {
	resp, err := client.API.DeleteAlertingV2ActionPoliciesIdWithResponse(ctx, policyID, kibanautil.SpaceAwarePathRequestEditor(spaceID))
	if err != nil {
		return diagutil.ErrDiag("Unable to delete "+alertingV2ActionPolicyEntity, err)
	}

	switch resp.StatusCode() {
	case http.StatusNoContent, http.StatusNotFound:
		return nil
	default:
		return alertingV2ErrorDiagnostics(resp.StatusCode(), resp.Body)
	}
}
