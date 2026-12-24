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

package kibanaoapi_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/elastic/terraform-provider-elasticstack/generated/kbapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients/kibanaoapi"
	"github.com/stretchr/testify/require"
)

const alertingV2ActionPolicyJSON = `{
	"id": "oncall",
	"name": "On-call",
	"enabled": false,
	"created_at": "2026-01-02T03:04:05.000Z",
	"updated_at": "2026-01-03T03:04:05.000Z",
	"destinations": [{"type": "workflow", "id": "wf-notify"}]
}`

func minimalPutActionPolicyBody(t *testing.T) kbapi.KibanaHTTPAPIsAlertingPutActionPolicy {
	t.Helper()
	var destination kbapi.KibanaHTTPAPIsAlertingActionPolicyDestination
	require.NoError(t, destination.FromKibanaHTTPAPIsAlertingWorkflowActionPolicyDestination(kbapi.KibanaHTTPAPIsAlertingWorkflowActionPolicyDestination{
		Type: kbapi.KibanaHTTPAPIsAlertingWorkflowActionPolicyDestinationTypeWorkflow,
		Id:   "wf-notify",
	}))
	enabled := false
	return kbapi.KibanaHTTPAPIsAlertingPutActionPolicy{
		Name:         "On-call",
		Enabled:      &enabled,
		Destinations: []kbapi.KibanaHTTPAPIsAlertingActionPolicyDestination{destination},
	}
}

func TestGetAlertingV2ActionPolicy_returnsPolicyFromSpacePrefixedPath(t *testing.T) {
	t.Parallel()

	var recorded recordedRequest
	client := newAlertingV2Client(t, http.StatusOK, alertingV2ActionPolicyJSON, &recorded)

	policy, diags := kibanaoapi.GetAlertingV2ActionPolicy(context.Background(), client, "team-a", "oncall")

	require.False(t, diags.HasError(), "unexpected diagnostics: %v", diags)
	require.NotNil(t, policy)
	require.Equal(t, "oncall", policy.Id)
	require.False(t, policy.Enabled)
	require.Len(t, policy.Destinations, 1)
	require.Equal(t, http.MethodGet, recorded.method)
	require.Equal(t, "/s/team-a/api/alerting/v2/action_policies/oncall", recorded.path)
}

func TestGetAlertingV2ActionPolicy_defaultSpaceUsesUnprefixedPath(t *testing.T) {
	t.Parallel()

	var recorded recordedRequest
	client := newAlertingV2Client(t, http.StatusOK, alertingV2ActionPolicyJSON, &recorded)

	_, diags := kibanaoapi.GetAlertingV2ActionPolicy(context.Background(), client, "default", "oncall")

	require.False(t, diags.HasError(), "unexpected diagnostics: %v", diags)
	require.Equal(t, "/api/alerting/v2/action_policies/oncall", recorded.path)
}

func TestGetAlertingV2ActionPolicy_statusMapping(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		status        int
		body          string
		wantError     bool
		wantInSummary string
		wantInDetail  string
	}{
		"404 is absent without error": {status: http.StatusNotFound, body: `{"code":"ACTION_POLICY_NOT_FOUND","error":"Not Found","message":"gone"}`},
		"503 names advanced setting": {
			status:       http.StatusServiceUnavailable,
			body:         `{"code":"ALERTING_DISABLED","error":"Service Unavailable","message":"Alerting v2 is disabled"}`,
			wantError:    true,
			wantInDetail: "alerting:v2:enabled",
		},
		"400 surfaces code and message": {
			status:        http.StatusBadRequest,
			body:          `{"code":"INVALID_REQUEST","error":"Bad Request","message":"bad id"}`,
			wantError:     true,
			wantInSummary: "INVALID_REQUEST",
			wantInDetail:  "bad id",
		},
		"200 without body is an error": {status: http.StatusOK, wantError: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			client := newAlertingV2Client(t, tc.status, tc.body, nil)

			policy, diags := kibanaoapi.GetAlertingV2ActionPolicy(context.Background(), client, "default", "oncall")

			require.Nil(t, policy)
			if !tc.wantError {
				require.False(t, diags.HasError(), "unexpected diagnostics: %v", diags)
				return
			}
			require.True(t, diags.HasError())
			require.Contains(t, diags[0].Summary(), tc.wantInSummary)
			require.Contains(t, diags[0].Detail(), tc.wantInDetail)
		})
	}
}

func TestPutAlertingV2ActionPolicy_distinguishesCreatedFromReplaced(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		status  int
		created bool
	}{
		"201 means created":  {status: http.StatusCreated, created: true},
		"200 means replaced": {status: http.StatusOK, created: false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var recorded recordedRequest
			client := newAlertingV2Client(t, tc.status, alertingV2ActionPolicyJSON, &recorded)

			created, ambiguous, diags := kibanaoapi.PutAlertingV2ActionPolicy(context.Background(), client, "team-a", "oncall", minimalPutActionPolicyBody(t))

			require.False(t, diags.HasError(), "unexpected diagnostics: %v", diags)
			require.Equal(t, tc.created, created)
			require.False(t, ambiguous)
			require.Equal(t, http.MethodPut, recorded.method)
			require.Equal(t, "/s/team-a/api/alerting/v2/action_policies/oncall", recorded.path)
			require.JSONEq(t, `{
				"name": "On-call",
				"enabled": false,
				"destinations": [{"type": "workflow", "id": "wf-notify"}]
			}`, string(recorded.body))
		})
	}
}

func TestPutAlertingV2ActionPolicy_errorStatuses(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		status        int
		body          string
		wantInSummary string
		wantInDetail  string
	}{
		"400 surfaces message": {
			status:       http.StatusBadRequest,
			body:         `{"code":"INVALID_REQUEST","error":"Bad Request","message":"destinations must not be empty"}`,
			wantInDetail: "destinations must not be empty",
		},
		"503 names advanced setting": {status: http.StatusServiceUnavailable, body: `{"code":"ALERTING_DISABLED","error":"Service Unavailable","message":"disabled"}`, wantInDetail: "alerting:v2:enabled"},
		"403 surfaces the licence code": {
			status:        http.StatusForbidden,
			body:          `{"code":"ACTION_POLICY_LICENSE_NOT_SUPPORTED","error":"Forbidden","message":"Action policies require an active enterprise license"}`,
			wantInSummary: "ACTION_POLICY_LICENSE_NOT_SUPPORTED",
			wantInDetail:  "require an active enterprise license",
		},
		"400 surfaces the Cloud API key code": {
			status:        http.StatusBadRequest,
			body:          `{"code":"ACTION_POLICY_CLOUD_API_KEY_NOT_SUPPORTED","error":"Bad Request","message":"Cannot use a Cloud API key to create or update action policy \"oncall\"."}`,
			wantInSummary: "ACTION_POLICY_CLOUD_API_KEY_NOT_SUPPORTED",
			wantInDetail:  "Cannot use a Cloud API key",
		},
		"409 surfaces the conflict code": {
			status:        http.StatusConflict,
			body:          `{"code":"ACTION_POLICY_ALREADY_EXISTS","error":"Conflict","message":"Action policy with id \"oncall\" already exists"}`,
			wantInSummary: "HTTP 409 ACTION_POLICY_ALREADY_EXISTS",
			wantInDetail:  "already exists",
		},
		"201 without body": {status: http.StatusCreated, wantInDetail: "API returned 201"},
		"200 without body": {status: http.StatusOK, wantInDetail: "API returned 200"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			client := newAlertingV2Client(t, tc.status, tc.body, nil)

			_, ambiguous, diags := kibanaoapi.PutAlertingV2ActionPolicy(context.Background(), client, "default", "oncall", minimalPutActionPolicyBody(t))

			require.False(t, ambiguous)
			require.True(t, diags.HasError())
			require.Contains(t, diags[0].Summary(), tc.wantInSummary)
			require.Contains(t, diags[0].Detail(), tc.wantInDetail)
		})
	}
}

func TestPutAlertingV2ActionPolicy_transportErrorIsAmbiguous(t *testing.T) {
	t.Parallel()

	client, err := kibanaoapi.NewClient(kibanaoapi.Config{URL: "http://127.0.0.1:1", Username: "test", Password: "test"})
	require.NoError(t, err)

	created, ambiguous, diags := kibanaoapi.PutAlertingV2ActionPolicy(context.Background(), client, "default", "oncall", minimalPutActionPolicyBody(t))

	require.False(t, created)
	require.True(t, ambiguous)
	require.True(t, diags.HasError())
}

func TestDeleteAlertingV2ActionPolicy_statusMapping(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		status       int
		body         string
		wantError    bool
		wantInDetail string
	}{
		"204 no body is success": {status: http.StatusNoContent},
		"404 is success":         {status: http.StatusNotFound, body: `{"code":"ACTION_POLICY_NOT_FOUND","error":"Not Found","message":"gone"}`},
		"503 alerting disabled": {
			status:       http.StatusServiceUnavailable,
			body:         `{"code":"ALERTING_DISABLED","error":"Service Unavailable","message":"disabled"}`,
			wantError:    true,
			wantInDetail: "alerting:v2:enabled",
		},
		"500 surfaces message": {status: http.StatusInternalServerError, body: `{"code":"INTERNAL","error":"Internal Server Error","message":"boom"}`, wantError: true, wantInDetail: "boom"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var recorded recordedRequest
			client := newAlertingV2Client(t, tc.status, tc.body, &recorded)

			diags := kibanaoapi.DeleteAlertingV2ActionPolicy(context.Background(), client, "team-a", "oncall")

			require.Equal(t, http.MethodDelete, recorded.method)
			require.Equal(t, "/s/team-a/api/alerting/v2/action_policies/oncall", recorded.path)
			if !tc.wantError {
				require.False(t, diags.HasError(), "unexpected diagnostics: %v", diags)
				return
			}
			require.True(t, diags.HasError())
			require.Contains(t, diags[0].Detail(), tc.wantInDetail)
		})
	}
}
