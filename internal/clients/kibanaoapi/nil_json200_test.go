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
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/elastic/terraform-provider-elasticstack/generated/kbapi"
	kibanaoapi "github.com/elastic/terraform-provider-elasticstack/internal/clients/kibanaoapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/models"
	"github.com/stretchr/testify/require"
)

// newNonJSON200Client returns a client whose server answers every request with
// HTTP 200, a text/plain Content-Type and a non-JSON body. The generated client
// returns no error for such a response and leaves JSON200 nil.
func newNonJSON200Client(t *testing.T) *kibanaoapi.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, `not-json`)
	}))
	t.Cleanup(srv.Close)
	client, err := kibanaoapi.NewClient(kibanaoapi.Config{URL: srv.URL})
	require.NoError(t, err)
	return client
}

func TestCreateConnector_NonJSON200ReturnsDiagnostic(t *testing.T) {
	connector := models.KibanaActionConnector{Name: "c", ConnectorTypeID: ".index", ConfigJSON: "{}", SecretsJSON: "{}"}
	id, diags := kibanaoapi.CreateConnector(t.Context(), newNonJSON200Client(t), connector)
	require.True(t, diags.HasError())
	require.Empty(t, id)
}

func TestUpdateConnector_NonJSON200ReturnsDiagnostic(t *testing.T) {
	connector := models.KibanaActionConnector{ConnectorID: "id", Name: "c", ConnectorTypeID: ".index", ConfigJSON: "{}", SecretsJSON: "{}"}
	id, diags := kibanaoapi.UpdateConnector(t.Context(), newNonJSON200Client(t), connector)
	require.True(t, diags.HasError())
	require.Empty(t, id)
}

func TestSearchConnectors_NonJSON200ReturnsDiagnostic(t *testing.T) {
	got, diags := kibanaoapi.SearchConnectors(t.Context(), newNonJSON200Client(t), "c", "default", "")
	require.True(t, diags.HasError())
	require.Nil(t, got)
}

func TestGetPrebuiltRulesStatus_NonJSON200ReturnsDiagnostic(t *testing.T) {
	got, diags := kibanaoapi.GetPrebuiltRulesStatus(t.Context(), newNonJSON200Client(t), "default")
	require.True(t, diags.HasError())
	require.Nil(t, got)
}

func TestCreateMaintenanceWindow_NonJSON200ReturnsDiagnostic(t *testing.T) {
	got, diags := kibanaoapi.CreateMaintenanceWindow(t.Context(), newNonJSON200Client(t), "default", kbapi.PostMaintenanceWindowJSONRequestBody{})
	require.True(t, diags.HasError())
	require.Nil(t, got)
}

func TestGetMaintenanceWindow_NonJSON200ReturnsDiagnostic(t *testing.T) {
	got, diags := kibanaoapi.GetMaintenanceWindow(t.Context(), newNonJSON200Client(t), "default", "id")
	require.True(t, diags.HasError())
	require.Nil(t, got)
}
