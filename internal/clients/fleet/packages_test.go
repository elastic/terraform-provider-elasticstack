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
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/elastic/terraform-provider-elasticstack/generated/kbapi"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestContainsInstallSpaceDeleteRejection(t *testing.T) {
	tests := []struct {
		name  string
		diags diag.Diagnostics
		want  bool
	}{
		{
			name: "matches detail with normalized whitespace",
			diags: diag.Diagnostics{
				diag.NewErrorDiagnostic(
					"Unexpected status code from server: got HTTP 400",
					"{\"statusCode\":400,\"message\":\"Impossible to delete kibana assets from the space\nwhere the package was installed\"}",
				),
			},
			want: true,
		},
		{
			name: "matches summary",
			diags: diag.Diagnostics{
				diag.NewErrorDiagnostic(
					"Impossible to delete kibana assets from the space where the package was installed",
					"{\"statusCode\":400}",
				),
			},
			want: true,
		},
		{
			name: "does not match unrelated error",
			diags: diag.Diagnostics{
				diag.NewErrorDiagnostic(
					"Unexpected status code from server: got HTTP 400",
					`{"statusCode":400,"message":"Some other validation error"}`,
				),
			},
			want: false,
		},
		{
			name: "does not match warning severity even with sentinel text",
			diags: diag.Diagnostics{
				diag.NewWarningDiagnostic(
					"Unexpected status code from server: got HTTP 400",
					"Impossible to delete kibana assets from the space where the package was installed",
				),
			},
			want: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := ContainsInstallSpaceDeleteRejection(tc.diags); got != tc.want {
				t.Errorf("ContainsInstallSpaceDeleteRejection() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestIsPackageInstalled(t *testing.T) {
	tests := []struct {
		name string
		pkg  *kbapi.KibanaHTTPAPIsGetPackageInfo
		want bool
	}{
		{"nil package", nil, false},
		{"no installation info, no status", &kbapi.KibanaHTTPAPIsGetPackageInfo{}, false},
		{
			"enum installed",
			&kbapi.KibanaHTTPAPIsGetPackageInfo{
				InstallationInfo: &kbapi.KibanaHTTPAPIsPackageInfoInstallationInfo{
					InstallStatus: kbapi.KibanaHTTPAPIsPackageInfoInstallationInfoInstallStatusInstalled,
				},
			},
			true,
		},
		{
			"enum install_failed short-circuits even with legacy status installed",
			&kbapi.KibanaHTTPAPIsGetPackageInfo{
				InstallationInfo: &kbapi.KibanaHTTPAPIsPackageInfoInstallationInfo{
					InstallStatus: kbapi.KibanaHTTPAPIsPackageInfoInstallationInfoInstallStatusInstallFailed,
				},
				Status: new("installed"),
			},
			false,
		},
		{
			"enum installing falls back to legacy status installed",
			&kbapi.KibanaHTTPAPIsGetPackageInfo{
				InstallationInfo: &kbapi.KibanaHTTPAPIsPackageInfoInstallationInfo{
					InstallStatus: kbapi.KibanaHTTPAPIsPackageInfoInstallationInfoInstallStatusInstalling,
				},
				Status: new("Installed"),
			},
			true,
		},
		{"legacy status only, case-insensitive", &kbapi.KibanaHTTPAPIsGetPackageInfo{Status: new("INSTALLED")}, true},
		{"legacy status install_failed", &kbapi.KibanaHTTPAPIsGetPackageInfo{Status: new("install_failed")}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, IsPackageInstalled(tc.pkg))
		})
	}
}

func TestIsPackageInstallFailed(t *testing.T) {
	tests := []struct {
		name string
		pkg  *kbapi.KibanaHTTPAPIsGetPackageInfo
		want bool
	}{
		{"nil package", nil, false},
		{"no installation info, no status", &kbapi.KibanaHTTPAPIsGetPackageInfo{}, false},
		{
			"enum install_failed",
			&kbapi.KibanaHTTPAPIsGetPackageInfo{
				InstallationInfo: &kbapi.KibanaHTTPAPIsPackageInfoInstallationInfo{
					InstallStatus: kbapi.KibanaHTTPAPIsPackageInfoInstallationInfoInstallStatusInstallFailed,
				},
			},
			true,
		},
		{
			"enum installed short-circuits even with legacy status install_failed",
			&kbapi.KibanaHTTPAPIsGetPackageInfo{
				InstallationInfo: &kbapi.KibanaHTTPAPIsPackageInfoInstallationInfo{
					InstallStatus: kbapi.KibanaHTTPAPIsPackageInfoInstallationInfoInstallStatusInstalled,
				},
				Status: new("install_failed"),
			},
			false,
		},
		{"legacy status install_failed, case-insensitive", &kbapi.KibanaHTTPAPIsGetPackageInfo{Status: new("INSTALL_FAILED")}, true},
		{"legacy status installed", &kbapi.KibanaHTTPAPIsGetPackageInfo{Status: new("installed")}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, IsPackageInstallFailed(tc.pkg))
		})
	}
}

func newTestPackagesClient(t *testing.T, server *httptest.Server) *Client {
	t.Helper()
	client, err := NewClient(Config{URL: server.URL})
	require.NoError(t, err)
	return client
}

func TestWaitForPackageInstalled_succeedsFromPackageInfo(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"item":{"assets":{},"name":"system","title":"System","version":"1.0.0","status":"installed"}}`)
	}))
	defer srv.Close()

	err := WaitForPackageInstalled(t.Context(), newTestPackagesClient(t, srv), "system", "1.0.0", "", 10*time.Second, false)
	require.NoError(t, err)
}

func TestWaitForPackageInstalled_installFailedReturnsError(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"item":{"assets":{},"name":"system","title":"System","version":"1.0.0","status":"install_failed"}}`)
	}))
	defer srv.Close()

	err := WaitForPackageInstalled(t.Context(), newTestPackagesClient(t, srv), "system", "1.0.0", "", 10*time.Second, false)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "installation failed")
}

func TestWaitForPackageInstalled_fallbackToListScan(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/fleet/epm/packages" {
			fmt.Fprint(w, `{"items":[{"id":"system","name":"system","title":"System","version":"1.0.0","status":"installed"}]}`)
			return
		}
		// The package-info endpoint has not caught up yet.
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	err := WaitForPackageInstalled(t.Context(), newTestPackagesClient(t, srv), "system", "1.0.0", "", 10*time.Second, true)
	require.NoError(t, err)
}

func TestWaitForPackageInstalled_noFallbackTimesOut(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	err := WaitForPackageInstalled(t.Context(), newTestPackagesClient(t, srv), "system", "1.0.0", "", 2500*time.Millisecond, false)
	require.Error(t, err)
}

func TestInstallPackage_allowOutdatedVersion(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		value *bool // nil means the key must be omitted
	}{
		{name: "unset omits key", value: nil},
		{name: "explicit false", value: new(false)},
		{name: "explicit true", value: new(true)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var captured map[string]any
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.NoError(t, json.NewDecoder(r.Body).Decode(&captured))
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, `{"items":[]}`)
			}))
			defer srv.Close()

			diags := InstallPackage(t.Context(), newTestPackagesClient(t, srv), "system", "1.0.0", InstallPackageOptions{
				AllowOutdatedVersion: tt.value,
			})
			require.False(t, diags.HasError(), "%v", diags)

			if tt.value == nil {
				assert.NotContains(t, captured, "allow_outdated_version")
				return
			}
			assert.Equal(t, *tt.value, captured["allow_outdated_version"])
		})
	}
}

func TestInstallPackage_acknowledgeBreakingChanges(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		value *bool // nil means the key must be omitted
	}{
		{name: "unset omits key", value: nil},
		{name: "explicit false", value: new(false)},
		{name: "explicit true", value: new(true)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var captured map[string]any
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.NoError(t, json.NewDecoder(r.Body).Decode(&captured))
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, `{"items":[]}`)
			}))
			defer srv.Close()

			diags := InstallPackage(t.Context(), newTestPackagesClient(t, srv), "system", "1.0.0", InstallPackageOptions{
				AcknowledgeBreakingChanges: tt.value,
			})
			require.False(t, diags.HasError(), "%v", diags)

			if tt.value == nil {
				assert.NotContains(t, captured, "acknowledge_breaking_changes")
				return
			}
			assert.Equal(t, *tt.value, captured["acknowledge_breaking_changes"])
		})
	}
}

func TestUninstall_NonJSON400ReturnsDiagnostic(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, "bad gateway-ish plain text body")
	}))
	defer srv.Close()

	var diags diag.Diagnostics
	require.NotPanics(t, func() {
		diags = Uninstall(t.Context(), newTestPackagesClient(t, srv), "system", "1.0.0", "", false)
	})
	require.True(t, diags.HasError())
	assert.Contains(t, diags[0].Summary(), "HTTP 400")
	assert.Contains(t, diags[0].Detail(), "bad gateway-ish plain text body")
}

func TestUninstall_JSON400NotInstalledIsIgnored(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"statusCode":400,"error":"Bad Request","message":"system is not installed"}`)
	}))
	defer srv.Close()

	diags := Uninstall(t.Context(), newTestPackagesClient(t, srv), "system", "1.0.0", "", false)
	require.False(t, diags.HasError(), "unexpected diagnostics: %v", diags)
}

func TestUninstall_JSON400OtherMessageReturnsDiagnostic(t *testing.T) {
	t.Parallel()

	const body = `{"statusCode":400,"error":"Bad Request","message":"something else went wrong"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, body)
	}))
	defer srv.Close()

	diags := Uninstall(t.Context(), newTestPackagesClient(t, srv), "system", "1.0.0", "", false)
	require.True(t, diags.HasError())
	assert.Contains(t, diags[0].Summary(), "HTTP 400")
	assert.Contains(t, diags[0].Detail(), body)
}

func TestUninstall_NonBadRequestStatuses(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		status    int
		body      string
		wantError bool
	}{
		{name: "404 is ignored", status: http.StatusNotFound, body: `{"message":"not found"}`, wantError: false},
		{name: "500 returns diagnostic", status: http.StatusInternalServerError, body: `{"message":"boom"}`, wantError: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tt.status)
				fmt.Fprint(w, tt.body)
			}))
			defer srv.Close()

			diags := Uninstall(t.Context(), newTestPackagesClient(t, srv), "system", "1.0.0", "", false)
			if !tt.wantError {
				require.False(t, diags.HasError(), "unexpected diagnostics: %v", diags)
				return
			}
			require.True(t, diags.HasError())
			assert.Contains(t, diags[0].Summary(), fmt.Sprint(tt.status))
			assert.Contains(t, diags[0].Detail(), tt.body)
		})
	}
}
