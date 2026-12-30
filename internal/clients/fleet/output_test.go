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

func TestGetOutputs_NonJSON200ReturnsDiagnostic(t *testing.T) {
	got, diags := fleet.GetOutputs(t.Context(), newNonJSON200Client(t), "")
	require.True(t, diags.HasError())
	require.Nil(t, got)
}

func TestGetOutput_NonJSON200ReturnsDiagnostic(t *testing.T) {
	got, diags := fleet.GetOutput(t.Context(), newNonJSON200Client(t), "id", "")
	require.True(t, diags.HasError())
	require.Nil(t, got)
}

func TestCreateOutput_NonJSON200ReturnsDiagnostic(t *testing.T) {
	got, diags := fleet.CreateOutput(t.Context(), newNonJSON200Client(t), "", kbapi.NewOutputUnion{})
	require.True(t, diags.HasError())
	require.Nil(t, got)
}

func TestUpdateOutput_NonJSON200ReturnsDiagnostic(t *testing.T) {
	got, diags := fleet.UpdateOutput(t.Context(), newNonJSON200Client(t), "id", "", kbapi.UpdateOutputUnion{})
	require.True(t, diags.HasError())
	require.Nil(t, got)
}
