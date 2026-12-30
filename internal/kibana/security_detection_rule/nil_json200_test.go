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

package securitydetectionrule

import (
	"fmt"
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

// newNonJSON200Client returns a Kibana client whose server answers every request
// with HTTP 200, a text/plain Content-Type and a non-JSON body. The generated
// client returns no error for such a response and leaves JSON200 nil.
func newNonJSON200Client(t *testing.T) *clients.KibanaScopedClient {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, `not-json`)
	}))
	t.Cleanup(srv.Close)
	oapi, err := kibanaoapi.NewClient(kibanaoapi.Config{URL: srv.URL})
	require.NoError(t, err)
	return clients.NewKibanaScopedClientForTest(oapi)
}

func TestCreateDetectionRule_NonJSON200ReturnsDiagnostic(t *testing.T) {
	plan := Data{
		SpaceID:     types.StringValue("default"),
		Type:        types.StringValue("query"),
		Name:        types.StringValue("Test Query Rule"),
		Description: types.StringValue("Test description"),
		Query:       types.StringValue("user.name:test"),
		Language:    types.StringValue("kuery"),
		RiskScore:   types.Int64Value(75),
		Severity:    types.StringValue("medium"),
	}

	_, diags := createDetectionRule(t.Context(), newNonJSON200Client(t), entitycore.KibanaWriteRequest[Data]{Plan: plan})
	require.True(t, diags.HasError())
}

func TestReadDetectionRule_NonJSON200ReturnsDiagnostic(t *testing.T) {
	_, found, diags := readDetectionRule(t.Context(), newNonJSON200Client(t), uuid.NewString(), "default", Data{})
	require.True(t, diags.HasError())
	require.False(t, found)
}
