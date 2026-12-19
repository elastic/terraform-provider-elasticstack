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

package monitor

import (
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/elastic/terraform-provider-elasticstack/internal/clients"
	"github.com/elastic/terraform-provider-elasticstack/internal/entitycore"
	"github.com/hashicorp/go-version"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMaintenanceWindowsSupported(t *testing.T) {
	t.Parallel()

	tests := []struct {
		version string
		want    bool
	}{
		{version: "7.17.28", want: false},
		{version: "8.18.0", want: false},
		{version: "8.18.8", want: false},
		{version: "8.19.0", want: true},
		{version: "8.19.5", want: true},
		{version: "8.20.0", want: true},
		{version: "9.0.0", want: false},
		{version: "9.0.8", want: false},
		{version: "9.1.0", want: true},
		{version: "9.1.1", want: true},
		{version: "9.4.0", want: true},
		{version: "10.0.0", want: true},
	}

	for _, tt := range tests {
		t.Run(tt.version, func(t *testing.T) {
			t.Parallel()
			parsed := version.Must(version.NewVersion(tt.version))
			assert.Equal(t, tt.want, maintenanceWindowsSupported(parsed))
		})
	}

	t.Run("nil", func(t *testing.T) {
		t.Parallel()
		assert.False(t, maintenanceWindowsSupported(nil))
	})
}

func configuredLabels() types.Map {
	return types.MapValueMust(types.StringType, map[string]attr.Value{
		"env": types.StringValue("prod"),
	})
}

func configuredWindows(ids ...string) types.Set {
	values := make([]attr.Value, len(ids))
	for i, id := range ids {
		values[i] = types.StringValue(id)
	}
	return types.SetValueMust(types.StringType, values)
}

func attributeDiagnostics(diags diag.Diagnostics) map[string]diag.Diagnostic {
	out := map[string]diag.Diagnostic{}
	for _, d := range diags.Errors() {
		withPath, ok := d.(diag.DiagnosticWithPath)
		if !ok {
			continue
		}
		out[withPath.Path().String()] = d
	}
	return out
}

func kibanaClientAtVersion(t *testing.T, number, flavor string, statusCalls *atomic.Int32) *clients.KibanaScopedClient {
	t.Helper()
	return newTestKibanaClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/status" {
			http.Error(w, "unexpected monitor request", http.StatusInternalServerError)
			return
		}
		if statusCalls != nil {
			statusCalls.Add(1)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"version":{"number":%q,"build_flavor":%q}}`, number, flavor)
	})
}

func TestEnforceVersionConstraints(t *testing.T) {
	t.Parallel()

	nullLabels := types.MapNull(types.StringType)
	nullWindows := types.SetNull(types.StringType)
	unknownWindows := types.SetUnknown(types.StringType)
	emptyWindows := configuredWindows()
	assignedWindows := configuredWindows("win-1", "win-2")
	labels := configuredLabels()

	tests := []struct {
		name           string
		version        string
		flavor         string
		labels         types.Map
		windows        types.Set
		wantAttr       string
		wantStatusCall bool
	}{
		{name: "null windows skip the check", version: "8.18.0", flavor: "default", labels: nullLabels, windows: nullWindows},
		{name: "unknown windows skip the check", version: "9.0.0", flavor: "default", labels: nullLabels, windows: unknownWindows},
		{name: "empty set on 8.18.0", version: "8.18.0", flavor: "default", labels: nullLabels, windows: emptyWindows, wantAttr: "maintenance_windows", wantStatusCall: true},
		{name: "assigned on 8.18.0", version: "8.18.0", flavor: "default", labels: nullLabels, windows: assignedWindows, wantAttr: "maintenance_windows", wantStatusCall: true},
		{name: "assigned on 8.19.0", version: "8.19.0", flavor: "default", labels: nullLabels, windows: assignedWindows, wantStatusCall: true},
		{name: "assigned on 8.19.5", version: "8.19.5", flavor: "default", labels: nullLabels, windows: assignedWindows, wantStatusCall: true},
		{name: "assigned on 9.0.0", version: "9.0.0", flavor: "default", labels: nullLabels, windows: assignedWindows, wantAttr: "maintenance_windows", wantStatusCall: true},
		{name: "assigned on 9.0.8", version: "9.0.8", flavor: "default", labels: nullLabels, windows: assignedWindows, wantAttr: "maintenance_windows", wantStatusCall: true},
		{name: "assigned on 9.1.0", version: "9.1.0", flavor: "default", labels: nullLabels, windows: assignedWindows, wantStatusCall: true},
		{name: "assigned on 9.4.0", version: "9.4.0", flavor: "default", labels: nullLabels, windows: assignedWindows, wantStatusCall: true},
		{name: "assigned on 10.0.0", version: "10.0.0", flavor: "default", labels: nullLabels, windows: assignedWindows, wantStatusCall: true},
		{name: "serverless 8.18.0", version: "8.18.0", flavor: clients.ServerlessFlavor, labels: nullLabels, windows: assignedWindows, wantStatusCall: true},
		{name: "serverless 9.0.0", version: "9.0.0", flavor: clients.ServerlessFlavor, labels: nullLabels, windows: assignedWindows, wantStatusCall: true},
		{name: "labels below 8.16.0", version: "8.15.0", flavor: "default", labels: labels, windows: nullWindows, wantAttr: "labels", wantStatusCall: true},
		{name: "labels take precedence below 8.16.0", version: "8.15.0", flavor: "default", labels: labels, windows: assignedWindows, wantAttr: "labels", wantStatusCall: true},
		{name: "labels allowed and windows rejected on 9.0.0", version: "9.0.0", flavor: "default", labels: labels, windows: assignedWindows, wantAttr: "maintenance_windows", wantStatusCall: true},
		{name: "labels and windows allowed on 8.19.0", version: "8.19.0", flavor: "default", labels: labels, windows: assignedWindows, wantStatusCall: true},
		{name: "labels and windows allowed on 9.1.0", version: "9.1.0", flavor: "default", labels: labels, windows: assignedWindows, wantStatusCall: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var statusCalls atomic.Int32
			client := kibanaClientAtVersion(t, tt.version, tt.flavor, &statusCalls)
			diags := tfModelV0{Labels: tt.labels, MaintenanceWindows: tt.windows}.enforceVersionConstraints(t.Context(), client)

			if tt.wantStatusCall {
				assert.Positive(t, statusCalls.Load())
			} else {
				assert.Zero(t, statusCalls.Load())
			}

			attrs := attributeDiagnostics(diags)
			if tt.wantAttr == "" {
				require.False(t, diags.HasError(), diags)
				assert.Empty(t, attrs)
				return
			}

			require.True(t, diags.HasError(), diags)
			require.Len(t, attrs, 1)
			got := attrs[tt.wantAttr]
			require.NotNil(t, got, "expected attribute diagnostic on %s, got %#v", tt.wantAttr, attrs)
			assert.Equal(t, fmt.Sprintf("Unsupported version for `%s` attribute", tt.wantAttr), got.Summary())
			if tt.wantAttr == "maintenance_windows" {
				assert.Contains(t, got.Detail(), maintenanceWindowsVersion8.String())
				assert.Contains(t, got.Detail(), maintenanceWindowsVersion9.String())
			}
			if tt.wantAttr == "labels" {
				assert.Contains(t, got.Detail(), MinLabelsVersion.String())
			}
		})
	}

	t.Run("version lookup error is returned unchanged", func(t *testing.T) {
		t.Parallel()

		client := kibanaClientAtVersion(t, "not-a-version", "default", nil)
		diags := tfModelV0{MaintenanceWindows: assignedWindows}.enforceVersionConstraints(t.Context(), client)
		require.True(t, diags.HasError())
		assert.Empty(t, attributeDiagnostics(diags))
	})
}

func TestCreateAndUpdateMaintenanceWindowsVersionConstraints(t *testing.T) {
	t.Parallel()

	const monitorID = "e3c90fb3-46c0-46d2-8827-7524f234f58d"
	const monitorBody = `{"id":"` + monitorID + `","type":"http","name":"issue-4986","url":"http://localhost:5601","locations":[{"id":"us_west","label":"US West","isServiceManaged":true}]}`
	windows := configuredWindows("win-1")

	tests := []struct {
		version string
		flavor  string
		wantErr bool
	}{
		{version: "8.18.0", flavor: "default", wantErr: true},
		{version: "8.19.0", flavor: "default", wantErr: false},
		{version: "9.0.0", flavor: "default", wantErr: true},
		{version: "9.1.0", flavor: "default", wantErr: false},
		{version: "9.0.0", flavor: clients.ServerlessFlavor, wantErr: false},
	}

	for _, tt := range tests {
		t.Run(tt.version+"/"+tt.flavor, func(t *testing.T) {
			t.Parallel()

			for _, op := range []string{"create", "update"} {
				t.Run(op, func(t *testing.T) {
					t.Parallel()

					var monitorCalls atomic.Int32
					client := newTestKibanaClient(t, func(w http.ResponseWriter, r *http.Request) {
						if r.URL.Path == "/api/status" {
							w.Header().Set("Content-Type", "application/json")
							_, _ = fmt.Fprintf(w, `{"version":{"number":%q,"build_flavor":%q}}`, tt.version, tt.flavor)
							return
						}
						monitorCalls.Add(1)
						if tt.wantErr {
							http.Error(w, "monitor API must not be called", http.StatusInternalServerError)
							return
						}
						respondJSON(w, monitorBody)
					})

					plan := httpMonitorPlan()
					plan.MaintenanceWindows = windows
					var diags diag.Diagnostics
					switch op {
					case "create":
						_, diags = createMonitor(t.Context(), client, entitycore.KibanaWriteRequest[tfModelV0]{
							Plan:    plan,
							SpaceID: "default",
						})
					case "update":
						plan.ID = types.StringValue("default/" + monitorID)
						plan.SpaceID = types.StringValue("default")
						_, diags = updateMonitor(t.Context(), client, entitycore.KibanaWriteRequest[tfModelV0]{
							Plan:    plan,
							SpaceID: "default",
							WriteID: monitorID,
						})
					}

					if tt.wantErr {
						require.True(t, diags.HasError(), diags)
						attrs := attributeDiagnostics(diags)
						require.Contains(t, attrs, "maintenance_windows")
						assert.Equal(t, "Unsupported version for `maintenance_windows` attribute", attrs["maintenance_windows"].Summary())
						assert.Zero(t, monitorCalls.Load())
						return
					}
					require.False(t, diags.HasError(), diags)
					assert.Positive(t, monitorCalls.Load())
				})
			}
		})
	}
}
