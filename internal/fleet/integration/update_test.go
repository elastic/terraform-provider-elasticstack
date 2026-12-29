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

package integration

import (
	"testing"

	"github.com/elastic/terraform-provider-elasticstack/internal/clients"
	"github.com/elastic/terraform-provider-elasticstack/internal/entitycore"
	providerschema "github.com/elastic/terraform-provider-elasticstack/internal/schema"
	"github.com/elastic/terraform-provider-elasticstack/internal/utils/typeutils"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUpdateIntegration_installsOnlyWhenInstallInputsChange(t *testing.T) {
	tests := []struct {
		name        string
		change      func(plan, prior *integrationModel)
		wantInstall bool
	}{
		{
			name: "acknowledge_breaking_changes removed",
			change: func(_, prior *integrationModel) {
				prior.AcknowledgeBreakingChanges = types.BoolValue(true)
			},
		},
		{
			name: "acknowledge_breaking_changes added",
			change: func(plan, _ *integrationModel) {
				plan.AcknowledgeBreakingChanges = types.BoolValue(true)
			},
		},
		{
			name: "skip_destroy changed",
			change: func(plan, _ *integrationModel) {
				plan.SkipDestroy = types.BoolValue(true)
			},
		},
		{
			name: "version changed",
			change: func(plan, prior *integrationModel) {
				prior.Version = types.StringValue("0.9.0")
				plan.AcknowledgeBreakingChanges = types.BoolValue(true)
			},
			wantInstall: true,
		},
		{
			name: "kibana_connection changed",
			change: func(_, prior *integrationModel) {
				prior.KibanaConnection = types.ListValueMust(providerschema.KibanaConnectionObjectType(), []attr.Value{})
			},
			wantInstall: true,
		},
		{
			name:        "force changed",
			change:      func(plan, _ *integrationModel) { plan.Force = types.BoolValue(false) },
			wantInstall: true,
		},
		{
			name:        "prerelease changed",
			change:      func(plan, _ *integrationModel) { plan.Prerelease = types.BoolValue(true) },
			wantInstall: true,
		},
		{
			name:        "ignore_mapping_update_errors changed",
			change:      func(plan, _ *integrationModel) { plan.IgnoreMappingUpdateErrors = types.BoolValue(true) },
			wantInstall: true,
		},
		{
			name:        "skip_data_stream_rollover changed",
			change:      func(plan, _ *integrationModel) { plan.SkipDataStreamRollover = types.BoolValue(true) },
			wantInstall: true,
		},
		{
			name:        "ignore_constraints changed",
			change:      func(plan, _ *integrationModel) { plan.IgnoreConstraints = types.BoolValue(true) },
			wantInstall: true,
		},
		{
			name:        "allow_outdated_version changed",
			change:      func(plan, _ *integrationModel) { plan.AllowOutdatedVersion = types.BoolValue(true) },
			wantInstall: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			kibana := newFakeKibana(t, "9.6.0")
			client := clients.NewKibanaScopedClientWithFleetForTest(newTestFleetClient(t, kibana.Server))

			plan := integrationModel{
				KibanaConnection: providerschema.KibanaConnectionNullList(),
				ID:               types.StringUnknown(),
				Name:             types.StringValue(testPackageName),
				Version:          types.StringValue(testPackageVersion),
				SpaceID:          types.StringValue("default"),
				Force:            types.BoolValue(true),
			}
			prior := plan
			prior.ID = types.StringValue(typeutils.HashedPackageID(testPackageName, testPackageVersion))
			tt.change(&plan, &prior)

			result, diags := updateIntegration(t.Context(), client, entitycore.KibanaWriteRequest[integrationModel]{
				Plan:  plan,
				Prior: &prior,
			})
			require.False(t, diags.HasError(), "%v", diags)

			want := plan
			want.ID = types.StringValue(typeutils.HashedPackageID(testPackageName, testPackageVersion))
			assert.Equal(t, want, result.Model)

			if !tt.wantInstall {
				assert.Empty(t, kibana.installRequests())
				return
			}
			assert.Len(t, kibana.installRequests(), 1)
		})
	}
}
