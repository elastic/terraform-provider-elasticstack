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

package fleet_test

import (
	"testing"

	"github.com/elastic/terraform-provider-elasticstack/generated/kbapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients/fleet"
	"github.com/stretchr/testify/require"
)

func TestGetPackagePolicy_NonJSON200ReturnsDiagnostic(t *testing.T) {
	got, diags := fleet.GetPackagePolicy(t.Context(), newNonJSON200Client(t), "id", "")
	require.True(t, diags.HasError())
	require.Nil(t, got)
}

func TestGetDefendPackagePolicy_NonJSON200ReturnsDiagnostic(t *testing.T) {
	got, diags := fleet.GetDefendPackagePolicy(t.Context(), newNonJSON200Client(t), "id", "")
	require.True(t, diags.HasError())
	require.Nil(t, got)
}

func TestCreatePackagePolicy_NonJSON200ReturnsDiagnostic(t *testing.T) {
	got, diags := fleet.CreatePackagePolicy(t.Context(), newNonJSON200Client(t), "", kbapi.PackagePolicyRequestMappedInputs{})
	require.True(t, diags.HasError())
	require.Nil(t, got)
}

func TestCreateDefendPackagePolicy_NonJSON200ReturnsDiagnostic(t *testing.T) {
	got, diags := fleet.CreateDefendPackagePolicy(t.Context(), newNonJSON200Client(t), "", kbapi.PackagePolicyCreateRequestTypedInputs{})
	require.True(t, diags.HasError())
	require.Nil(t, got)
}

func TestUpdatePackagePolicy_NonJSON200ReturnsDiagnostic(t *testing.T) {
	got, diags := fleet.UpdatePackagePolicy(t.Context(), newNonJSON200Client(t), "id", "", kbapi.PackagePolicyRequestMappedInputs{})
	require.True(t, diags.HasError())
	require.Nil(t, got)
}

func TestUpdateDefendPackagePolicy_NonJSON200ReturnsDiagnostic(t *testing.T) {
	got, diags := fleet.UpdateDefendPackagePolicy(t.Context(), newNonJSON200Client(t), "id", "", kbapi.PackagePolicyUpdateRequestTypedInputs{})
	require.True(t, diags.HasError())
	require.Nil(t, got)
}
