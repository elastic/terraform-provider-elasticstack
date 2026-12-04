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

package actionpolicy

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/elastic/terraform-provider-elasticstack/internal/clients"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients/kibanaoapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/entitycore"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

const policyResponseJSON = `{
	"id": "oncall",
	"name": "On-call",
	"enabled": true,
	"created_at": "2026-01-02T03:04:05.000Z",
	"updated_at": "2026-01-03T03:04:05.000Z",
	"destinations": [{"type": "workflow", "id": "wf-notify"}]
}`

const notFoundJSON = `{"code":"ACTION_POLICY_NOT_FOUND","error":"Not Found","message":"gone"}`

type scriptedResponse struct {
	status int
	body   string
}

type scriptedServer struct {
	responses map[string][]scriptedResponse
	requests  []string
	bodies    map[string][]byte
}

// newScriptedClient serves canned responses keyed by "<METHOD> <path>" (or
// "<METHOD> *" for any path), consuming one per call, and records every
// request.
func newScriptedClient(t *testing.T, responses map[string][]scriptedResponse) (*clients.KibanaScopedClient, *scriptedServer) {
	t.Helper()
	script := &scriptedServer{responses: responses, bodies: map[string][]byte{}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Method + " " + r.URL.Path
		script.requests = append(script.requests, key)
		script.bodies[key], _ = io.ReadAll(r.Body)
		queueKey := key
		if _, scripted := script.responses[queueKey]; !scripted {
			queueKey = r.Method + " *"
		}
		queue := script.responses[queueKey]
		if len(queue) == 0 {
			t.Errorf("unexpected request %s", key)
			w.WriteHeader(http.StatusTeapot)
			return
		}
		next := queue[0]
		script.responses[queueKey] = queue[1:]
		if next.body != "" {
			w.Header().Set("Content-Type", "application/json")
		}
		w.WriteHeader(next.status)
		_, _ = w.Write([]byte(next.body))
	}))
	t.Cleanup(server.Close)

	oapi, err := kibanaoapi.NewClient(kibanaoapi.Config{URL: server.URL, Username: "test", Password: "test"})
	require.NoError(t, err)
	return clients.NewKibanaScopedClientForTest(oapi), script
}

func minimalPlan(policyID string) Model {
	plan := Model{
		Name:         types.StringValue("On-call"),
		Enabled:      types.BoolValue(true),
		Destinations: []destinationModel{{Type: types.StringValue("workflow"), ID: types.StringValue("wf-notify")}},
	}
	if policyID != "" {
		plan.ActionPolicyID = types.StringValue(policyID)
	} else {
		plan.ActionPolicyID = types.StringUnknown()
	}
	return plan
}

func TestReadActionPolicy_populatesModelAndIdentity(t *testing.T) {
	t.Parallel()

	client, script := newScriptedClient(t, map[string][]scriptedResponse{
		"GET /s/team-a/api/alerting/v2/action_policies/oncall": {{status: http.StatusOK, body: policyResponseJSON}},
	})

	model, found, diags := readActionPolicy(context.Background(), client, "oncall", "team-a", Model{})

	require.False(t, diags.HasError(), "unexpected diagnostics: %v", diags)
	require.True(t, found)
	require.Equal(t, "team-a/oncall", model.ID.ValueString())
	require.Equal(t, "oncall", model.ActionPolicyID.ValueString())
	require.Equal(t, "team-a", model.SpaceID.ValueString())
	require.Equal(t, "On-call", model.Name.ValueString())
	require.Equal(t, []string{"GET /s/team-a/api/alerting/v2/action_policies/oncall"}, script.requests)
}

func TestReadActionPolicy_notFoundIsNotAnError(t *testing.T) {
	t.Parallel()

	client, _ := newScriptedClient(t, map[string][]scriptedResponse{
		"GET /api/alerting/v2/action_policies/oncall": {{status: http.StatusNotFound, body: notFoundJSON}},
	})

	_, found, diags := readActionPolicy(context.Background(), client, "oncall", "default", Model{})

	require.False(t, diags.HasError(), "unexpected diagnostics: %v", diags)
	require.False(t, found)
}

func TestReadActionPolicy_errorsCarryCompositeID(t *testing.T) {
	t.Parallel()

	client, _ := newScriptedClient(t, map[string][]scriptedResponse{
		"GET /s/team-a/api/alerting/v2/action_policies/oncall": {{status: http.StatusInternalServerError, body: `{"code":"INTERNAL","error":"Internal Server Error","message":"boom"}`}},
	})

	_, _, diags := readActionPolicy(context.Background(), client, "oncall", "team-a", Model{})

	require.True(t, diags.HasError())
	require.Equal(t, `Action policy "team-a/oncall": boom`, diags[0].Detail())
}

func TestCreateActionPolicy_refusesToAdoptExistingPolicy(t *testing.T) {
	t.Parallel()

	client, script := newScriptedClient(t, map[string][]scriptedResponse{
		"GET /s/team-a/api/alerting/v2/action_policies/oncall": {{status: http.StatusOK, body: policyResponseJSON}},
	})

	_, diags := createActionPolicy(context.Background(), client, entitycore.KibanaWriteRequest[Model]{
		Plan: minimalPlan("oncall"), SpaceID: "team-a", WriteID: "oncall",
	})

	require.True(t, diags.HasError())
	require.Contains(t, diags[0].Summary(), "action policy already exists")
	require.Contains(t, diags[0].Detail(), "team-a/oncall")
	require.Contains(t, diags[0].Detail(), "terraform import")
	require.Equal(t, []string{"GET /s/team-a/api/alerting/v2/action_policies/oncall"}, script.requests, "no PUT may be issued")
}

func TestCreateActionPolicy_putsFullBodyAndReadsBack(t *testing.T) {
	t.Parallel()

	const policyPath = "/s/team-a/api/alerting/v2/action_policies/oncall"
	client, script := newScriptedClient(t, map[string][]scriptedResponse{
		"GET " + policyPath: {{status: http.StatusNotFound, body: notFoundJSON}, {status: http.StatusOK, body: policyResponseJSON}},
		"PUT " + policyPath: {{status: http.StatusCreated, body: policyResponseJSON}},
	})

	plan := minimalPlan("oncall")
	plan.Enabled = types.BoolValue(false)
	result, diags := createActionPolicy(context.Background(), client, entitycore.KibanaWriteRequest[Model]{
		Plan: plan, SpaceID: "team-a", WriteID: "oncall",
	})

	require.False(t, diags.HasError(), "unexpected diagnostics: %v", diags)
	require.True(t, result.SkipReadAfterWrite, "create owns the read-after-write")
	require.Equal(t, "team-a/oncall", result.Model.ID.ValueString())
	require.Equal(t, "2026-01-02T03:04:05.000Z", result.Model.CreatedAt.ValueString())
	require.Equal(t, []string{"GET " + policyPath, "PUT " + policyPath, "GET " + policyPath}, script.requests)
	require.JSONEq(t, `{
		"name": "On-call",
		"enabled": false,
		"destinations": [{"type": "workflow", "id": "wf-notify"}]
	}`, string(script.bodies["PUT "+policyPath]))
}

func TestCreateActionPolicy_generatesAndPersistsUUID(t *testing.T) {
	t.Parallel()

	client, script := newScriptedClient(t, map[string][]scriptedResponse{
		"GET *": {{status: http.StatusNotFound, body: notFoundJSON}, {status: http.StatusOK, body: policyResponseJSON}},
		"PUT *": {{status: http.StatusCreated, body: policyResponseJSON}},
	})

	result, diags := createActionPolicy(context.Background(), client, entitycore.KibanaWriteRequest[Model]{
		Plan: minimalPlan(""), SpaceID: "default",
	})

	require.False(t, diags.HasError(), "unexpected diagnostics: %v", diags)
	generated := result.Model.ActionPolicyID.ValueString()
	_, err := uuid.Parse(generated)
	require.NoError(t, err, "generated id must be a UUID")
	require.Equal(t, "default/"+generated, result.Model.ID.ValueString())
	require.Equal(t, "PUT /api/alerting/v2/action_policies/"+generated, script.requests[1], "the generated id must be the one written")
}

func TestCreateActionPolicy_replacedOnRaceReportsImport(t *testing.T) {
	t.Parallel()

	client, _ := newScriptedClient(t, map[string][]scriptedResponse{
		"GET *": {{status: http.StatusNotFound, body: notFoundJSON}},
		"PUT *": {{status: http.StatusOK, body: policyResponseJSON}},
	})

	_, diags := createActionPolicy(context.Background(), client, entitycore.KibanaWriteRequest[Model]{
		Plan: minimalPlan("oncall"), SpaceID: "default", WriteID: "oncall",
	})

	require.True(t, diags.HasError())
	require.Contains(t, diags[0].Detail(), "terraform import")
	require.Contains(t, diags[0].Detail(), "already replaced its configuration server-side")
}

func TestCreateActionPolicy_generatedIDRollsBackWhenReadAfterWriteFails(t *testing.T) {
	t.Parallel()

	client, script := newScriptedClient(t, map[string][]scriptedResponse{
		"GET *":    {{status: http.StatusNotFound, body: notFoundJSON}, {status: http.StatusInternalServerError, body: `{"code":"INTERNAL","error":"Internal Server Error","message":"boom"}`}},
		"PUT *":    {{status: http.StatusCreated, body: policyResponseJSON}},
		"DELETE *": {{status: http.StatusNoContent}},
	})

	_, diags := createActionPolicy(context.Background(), client, entitycore.KibanaWriteRequest[Model]{
		Plan: minimalPlan(""), SpaceID: "default",
	})

	require.True(t, diags.HasError())
	require.Len(t, script.requests, 4)
	putPath := script.requests[1][len("PUT "):]
	require.Equal(t, "DELETE "+putPath, script.requests[3], "the generated id that was written must be the one rolled back")
}

// A failed PUT on a generated id must name the composite id, so the user can
// still import a policy the server may have created.
func TestCreateActionPolicy_putErrorNamesGeneratedID(t *testing.T) {
	t.Parallel()

	client, script := newScriptedClient(t, map[string][]scriptedResponse{
		"GET *": {{status: http.StatusNotFound, body: notFoundJSON}},
		"PUT *": {{status: http.StatusInternalServerError, body: `{"code":"INTERNAL","error":"Internal Server Error","message":"boom"}`}},
	})

	_, diags := createActionPolicy(context.Background(), client, entitycore.KibanaWriteRequest[Model]{
		Plan: minimalPlan(""), SpaceID: "default",
	})

	require.True(t, diags.HasError())
	generated := script.requests[1][len("PUT /api/alerting/v2/action_policies/"):]
	require.Equal(t, `Action policy "default/`+generated+`": boom`, diags[0].Detail())
	require.Len(t, script.requests, 2, "a definitive HTTP error must not trigger a rollback")
}

func TestUpdateActionPolicy_replaceSucceeds(t *testing.T) {
	t.Parallel()

	client, script := newScriptedClient(t, map[string][]scriptedResponse{
		"PUT /api/alerting/v2/action_policies/oncall": {{status: http.StatusOK, body: policyResponseJSON}},
	})

	result, diags := updateActionPolicy(context.Background(), client, entitycore.KibanaWriteRequest[Model]{
		Plan: minimalPlan("oncall"), SpaceID: "default", WriteID: "oncall",
	})

	require.False(t, diags.HasError(), "unexpected diagnostics: %v", diags)
	require.Equal(t, "default/oncall", result.Model.ID.ValueString())
	require.Equal(t, []string{"PUT /api/alerting/v2/action_policies/oncall"}, script.requests, "update must not PATCH")
}

func TestUpdateActionPolicy_recreatedPolicyFails(t *testing.T) {
	t.Parallel()

	client, _ := newScriptedClient(t, map[string][]scriptedResponse{
		"PUT /api/alerting/v2/action_policies/oncall": {{status: http.StatusCreated, body: policyResponseJSON}},
	})

	_, diags := updateActionPolicy(context.Background(), client, entitycore.KibanaWriteRequest[Model]{
		Plan: minimalPlan("oncall"), SpaceID: "default", WriteID: "oncall",
	})

	require.True(t, diags.HasError())
	require.Equal(t, "Alerting v2 action policy was recreated", diags[0].Summary())
	require.Contains(t, diags[0].Detail(), "deleted outside Terraform")
}
