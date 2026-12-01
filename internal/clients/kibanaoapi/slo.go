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
	"encoding/json"
	"net/http"

	"github.com/elastic/terraform-provider-elasticstack/generated/kbapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients/kibanautil"
	"github.com/elastic/terraform-provider-elasticstack/internal/diagutil"
	"github.com/elastic/terraform-provider-elasticstack/internal/models"
	"github.com/hashicorp/terraform-plugin-framework/diag"
)

// GetSlo retrieves a single SLO by space and ID. Returns (nil, nil) when
// the SLO is not found (HTTP 404), consistent with the resource layer's
// "not found" contract.
func GetSlo(ctx context.Context, client *Client, spaceID string, sloID string) (*kbapi.KibanaHTTPAPIsSLOWithSummaryResponse, diag.Diagnostics) {
	resp, err := client.API.GetSloOpWithBodyWithResponse(
		ctx,
		sloID,
		&kbapi.GetSloOpParams{},
		"application/json",
		nil,
		kibanautil.SpaceAwarePathRequestEditor(spaceID),
	)
	if err != nil {
		return nil, diagutil.FrameworkDiagFromError(err)
	}

	return HandleGetTypedResponse(resp.StatusCode(), resp.Body,
		func() *kbapi.KibanaHTTPAPIsSLOWithSummaryResponse { return resp.JSON200 })
}

// EnableSlo calls the Kibana API to enable an existing SLO.
func EnableSlo(ctx context.Context, client *Client, spaceID, sloID string) diag.Diagnostics {
	resp, err := client.API.EnableSloOpWithBodyWithResponse(ctx, sloID, "application/json", nil, kibanautil.SpaceAwarePathRequestEditor(spaceID))
	if err != nil {
		return diagutil.FrameworkDiagFromError(err)
	}
	return diagutil.HandleStatusResponse(resp.StatusCode(), resp.Body, http.StatusOK, http.StatusNoContent)
}

// DisableSlo calls the Kibana API to disable an existing SLO.
func DisableSlo(ctx context.Context, client *Client, spaceID, sloID string) diag.Diagnostics {
	resp, err := client.API.DisableSloOpWithBodyWithResponse(ctx, sloID, "application/json", nil, kibanautil.SpaceAwarePathRequestEditor(spaceID))
	if err != nil {
		return diagutil.FrameworkDiagFromError(err)
	}
	return diagutil.HandleStatusResponse(resp.StatusCode(), resp.Body, http.StatusOK, http.StatusNoContent)
}

// CreateSlo creates a new SLO in the given space and returns the created SLO's ID.
func CreateSlo(ctx context.Context, client *Client, spaceID string, req kbapi.CreateSloOpJSONRequestBody) (*kbapi.KibanaHTTPAPIsSLOCreateResponse, diag.Diagnostics) {
	resp, err := client.API.CreateSloOpWithResponse(
		ctx,
		req,
		kibanautil.SpaceAwarePathRequestEditor(spaceID),
	)
	if err != nil {
		return nil, diagutil.FrameworkDiagFromError(err)
	}

	return HandleMutateTypedResponse(resp.StatusCode(), resp.Body,
		func() *kbapi.KibanaHTTPAPIsSLOCreateResponse { return resp.JSON200 })
}

// UpdateSlo updates an existing SLO by space and ID.
func UpdateSlo(ctx context.Context, client *Client, spaceID string, sloID string, req kbapi.UpdateSloOpJSONRequestBody) diag.Diagnostics {
	resp, err := client.API.UpdateSloOpWithResponse(
		ctx,
		sloID,
		req,
		kibanautil.SpaceAwarePathRequestEditor(spaceID),
	)
	if err != nil {
		return diagutil.FrameworkDiagFromError(err)
	}

	return diagutil.HandleStatusResponse(resp.StatusCode(), resp.Body, http.StatusOK)
}

// DeleteSlo deletes an SLO by space and ID. A 404 response is treated as
// success (idempotent delete).
func DeleteSlo(ctx context.Context, client *Client, spaceID string, sloID string) diag.Diagnostics {
	resp, err := client.API.DeleteSloOpWithBodyWithResponse(
		ctx,
		sloID,
		"application/json",
		nil,
		kibanautil.SpaceAwarePathRequestEditor(spaceID),
	)
	if err != nil {
		return diagutil.FrameworkDiagFromError(err)
	}

	return diagutil.HandleStatusResponse(resp.StatusCode(), resp.Body,
		http.StatusNoContent, http.StatusOK, http.StatusNotFound)
}

// SloResponseToModel converts a kbapi SLO response into the internal models.Slo type.
func SloResponseToModel(spaceID string, res *kbapi.KibanaHTTPAPIsSLOWithSummaryResponse) *models.Slo {
	if res == nil {
		return nil
	}

	return &models.Slo{
		SloID:           res.Id,
		SpaceID:         spaceID,
		Name:            res.Name,
		Description:     res.Description,
		BudgetingMethod: res.BudgetingMethod,
		Indicator:       res.Indicator,
		TimeWindow:      res.TimeWindow,
		Objective:       res.Objective,
		Settings: &models.SloSettings{
			SyncDelay:              &res.Settings.SyncDelay,
			Frequency:              &res.Settings.Frequency,
			SyncField:              res.Settings.SyncField,
			PreventInitialBackfill: &res.Settings.PreventInitialBackfill,
		},
		GroupBy:   TransformGroupByFromResponse(res.GroupBy),
		Tags:      res.Tags,
		Enabled:   res.Enabled,
		Artifacts: res.Artifacts,
	}
}

// TransformGroupBy converts a slice of group-by field names to the kbapi union type.
func TransformGroupBy(groupBy []string, supportsGroupByList bool) *kbapi.KibanaHTTPAPIsSLOGroupBy {
	if groupBy == nil {
		return nil
	}

	var raw []byte
	var err error
	switch {
	case supportsGroupByList:
		raw, err = json.Marshal(groupBy)
	case len(groupBy) == 0:
		return nil
	default:
		raw, err = json.Marshal(groupBy[0])
	}
	if err != nil {
		return nil
	}

	var gb kbapi.KibanaHTTPAPIsSLOGroupBy
	if err := gb.UnmarshalJSON(raw); err != nil {
		return nil
	}
	return &gb
}

// TransformGroupByFromResponse converts the kbapi GroupBy union back to a string slice.
func TransformGroupByFromResponse(groupBy kbapi.KibanaHTTPAPIsSLOGroupBy) []string {
	raw, err := groupBy.MarshalJSON()
	if err != nil || len(raw) == 0 || string(raw) == "null" {
		return nil
	}

	var single string
	if err := json.Unmarshal(raw, &single); err == nil {
		return []string{single}
	}

	var list []string
	if err := json.Unmarshal(raw, &list); err == nil {
		return list
	}

	return nil
}

// NewSloTimeWindow builds the kbapi time window union from the window type
// ("rolling" or "calendarAligned") and its duration.
func NewSloTimeWindow(windowType, duration string) (kbapi.KibanaHTTPAPIsSLOTimeWindow, error) {
	raw, err := json.Marshal(map[string]string{"type": windowType, "duration": duration})
	if err != nil {
		return kbapi.KibanaHTTPAPIsSLOTimeWindow{}, err
	}

	var tw kbapi.KibanaHTTPAPIsSLOTimeWindow
	if err := tw.UnmarshalJSON(raw); err != nil {
		return kbapi.KibanaHTTPAPIsSLOTimeWindow{}, err
	}
	return tw, nil
}

// SloTimeWindowParts returns the window type and duration held by the kbapi
// time window union.
func SloTimeWindowParts(tw kbapi.KibanaHTTPAPIsSLOTimeWindow) (windowType, duration string, err error) {
	raw, err := tw.MarshalJSON()
	if err != nil {
		return "", "", err
	}

	var parts struct {
		Type     string `json:"type"`
		Duration string `json:"duration"`
	}
	if err := json.Unmarshal(raw, &parts); err != nil {
		return "", "", err
	}
	return parts.Type, parts.Duration, nil
}
