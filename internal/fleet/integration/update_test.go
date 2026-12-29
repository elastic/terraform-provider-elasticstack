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
	"reflect"
	"testing"

	"github.com/elastic/terraform-provider-elasticstack/internal/clients"
	"github.com/elastic/terraform-provider-elasticstack/internal/entitycore"
	providerschema "github.com/elastic/terraform-provider-elasticstack/internal/schema"
	"github.com/elastic/terraform-provider-elasticstack/internal/utils/typeutils"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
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

// TestInstallInputsUnchanged_classifiesEveryField fails when a field is added
// to integrationModel without deciding whether changing it needs an install
// request. Each field maps to a value that differs from the base model.
func TestInstallInputsUnchanged_classifiesEveryField(t *testing.T) {
	compared := map[string]attr.Value{
		"AllowOutdatedVersion":      types.BoolValue(true),
		"Force":                     types.BoolValue(true),
		"IgnoreConstraints":         types.BoolValue(true),
		"IgnoreMappingUpdateErrors": types.BoolValue(true),
		"KibanaConnection":          types.ListValueMust(providerschema.KibanaConnectionObjectType(), []attr.Value{}),
		"Prerelease":                types.BoolValue(true),
		"SkipDataStreamRollover":    types.BoolValue(true),
		"SpaceID":                   types.StringValue("other"),
		"Version":                   types.StringValue("0.9.0"),
	}
	ignored := map[string]attr.Value{
		// Fleet only checks it when the version changes.
		"AcknowledgeBreakingChanges": types.BoolValue(true),
		// Computed from the name and version.
		"ID": types.StringValue("other"),
		// Changing it replaces the resource.
		"Name": types.StringValue("other"),
		// Only used by delete.
		"SkipDestroy": types.BoolValue(true),
		// Not sent to Fleet.
		"Timeouts": timeouts.Value{Object: types.ObjectUnknown(nil)},
	}

	for _, field := range reflect.VisibleFields(reflect.TypeFor[integrationModel]()) {
		if field.Anonymous {
			continue // The promoted fields are visited on their own.
		}

		t.Run(field.Name, func(t *testing.T) {
			comparedValue, isCompared := compared[field.Name]
			ignoredValue, isIgnored := ignored[field.Name]
			require.NotEqual(t, isCompared, isIgnored,
				"add %s to exactly one of compared or ignored; if changing it needs an install request, also compare it in installInputsUnchanged", field.Name)

			value := ignoredValue
			if isCompared {
				value = comparedValue
			}

			prior := integrationModel{KibanaConnection: providerschema.KibanaConnectionNullList()}
			plan := prior
			require.True(t, installInputsUnchanged(plan, prior))

			reflect.ValueOf(&plan).Elem().FieldByIndex(field.Index).Set(reflect.ValueOf(value))
			assert.Equal(t, isIgnored, installInputsUnchanged(plan, prior))
		})
	}
}
