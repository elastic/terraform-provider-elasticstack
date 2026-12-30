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

package provider_test

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var fakeSchema = schema.Schema{Attributes: map[string]schema.Attribute{
	"id":       schema.StringAttribute{Optional: true},
	"metadata": schema.StringAttribute{Optional: true},
}}

// fakeRawUpgrader nullifies "metadata" when conforming, and leaves "" otherwise.
func fakeRawUpgrader(conforming bool, calls *int) resource.StateUpgrader {
	return resource.StateUpgrader{StateUpgrader: func(_ context.Context, req resource.UpgradeStateRequest, resp *resource.UpgradeStateResponse) {
		*calls++
		out := string(req.RawState.JSON)
		if conforming {
			out = strings.ReplaceAll(out, `"metadata":""`, `"metadata":null`)
		}
		resp.DynamicValue = &tfprotov6.DynamicValue{JSON: []byte(out)}
	}}
}

// fakeTypedUpgrader declares a PriorSchema and writes resp.State, never resp.DynamicValue.
func fakeTypedUpgrader(calls *int) resource.StateUpgrader {
	return resource.StateUpgrader{
		PriorSchema: &fakeSchema,
		StateUpgrader: func(ctx context.Context, req resource.UpgradeStateRequest, resp *resource.UpgradeStateResponse) {
			*calls++
			var prior struct {
				ID       types.String `tfsdk:"id"`
				Metadata types.String `tfsdk:"metadata"`
			}
			resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
			resp.Diagnostics.Append(resp.State.Set(ctx, &prior)...)
		},
	}
}

var rawCase = upgraderCase{
	resource: "fake_raw", version: 0,
	input:  map[string]any{"id": "x", "metadata": ""},
	fields: []jsonField{{in: "metadata", out: "metadata"}},
}

var typedCase = upgraderCase{resource: "fake_typed", version: 0, noJSON: "typed prior state"}

func TestHarness_RunsRawAndPriorSchemaUpgraders(t *testing.T) {
	var rawCalls, typedCalls int
	reg := []registeredUpgrader{
		{"fake_raw", 0, fakeRawUpgrader(true, &rawCalls), fakeSchema},
		{"fake_typed", 0, fakeTypedUpgrader(&typedCalls), fakeSchema},
	}
	problems := checkUpgraders(context.Background(), reg, []upgraderCase{rawCase, typedCase}, nil)
	assert.Empty(t, problems)
	assert.Equal(t, 1, rawCalls, "raw-state upgrader must be run")
	assert.Equal(t, 1, typedCalls, "PriorSchema upgrader must be run")
}

func TestHarness_UnlistedUpgraderFails(t *testing.T) {
	var calls int
	reg := []registeredUpgrader{{"fake_new", 3, fakeRawUpgrader(true, &calls), fakeSchema}}
	problems := checkUpgraders(context.Background(), reg, nil, nil)
	require.Len(t, problems, 1)
	assert.Contains(t, problems[0], "fake_new")
	assert.Contains(t, problems[0], "v3")
}

func TestHarness_NonConformingUpgraderNamesResourceVersionField(t *testing.T) {
	var calls int
	reg := []registeredUpgrader{{"fake_raw", 0, fakeRawUpgrader(false, &calls), fakeSchema}}
	problems := checkUpgraders(context.Background(), reg, []upgraderCase{rawCase}, nil)
	require.Len(t, problems, 1)
	assert.Contains(t, problems[0], "fake_raw")
	assert.Contains(t, problems[0], "v0")
	assert.Contains(t, problems[0], "metadata")
}

func TestHarness_AllowlistedNonConformingIsTolerated(t *testing.T) {
	var calls int
	reg := []registeredUpgrader{{"fake_raw", 0, fakeRawUpgrader(false, &calls), fakeSchema}}
	allow := []allowlistEntry{{resource: "fake_raw", version: 0, issue: 1234, reason: "known"}}
	assert.Empty(t, checkUpgraders(context.Background(), reg, []upgraderCase{rawCase}, allow))
}

func TestHarness_AllowlistEntryWithoutIssueIsRejected(t *testing.T) {
	var calls int
	reg := []registeredUpgrader{{"fake_raw", 0, fakeRawUpgrader(false, &calls), fakeSchema}}
	allow := []allowlistEntry{{resource: "fake_raw", version: 0, reason: "no issue"}}
	problems := checkUpgraders(context.Background(), reg, []upgraderCase{rawCase}, allow)
	require.NotEmpty(t, problems)
	assert.Contains(t, strings.Join(problems, "\n"), "issue number")
}

func TestHarness_FixedUpgraderForcesAllowlistRemoval(t *testing.T) {
	var calls int
	reg := []registeredUpgrader{{"fake_raw", 0, fakeRawUpgrader(true, &calls), fakeSchema}}
	allow := []allowlistEntry{{resource: "fake_raw", version: 0, issue: 1234, reason: "known"}}
	problems := checkUpgraders(context.Background(), reg, []upgraderCase{rawCase}, allow)
	require.Len(t, problems, 1)
	assert.Contains(t, problems[0], "stale")
	assert.Contains(t, problems[0], "fake_raw")
}

func TestHarness_CaseMustDecideAboutJSONFields(t *testing.T) {
	var calls int
	reg := []registeredUpgrader{{"fake_raw", 0, fakeRawUpgrader(true, &calls), fakeSchema}}
	undecided := upgraderCase{resource: "fake_raw", version: 0, input: map[string]any{"id": "x"}}
	problems := checkUpgraders(context.Background(), reg, []upgraderCase{undecided}, nil)
	require.NotEmpty(t, problems)
	assert.Contains(t, strings.Join(problems, "\n"), "fake_raw")
}

func TestHarness_StaleCaseIsReported(t *testing.T) {
	problems := checkUpgraders(context.Background(), nil, []upgraderCase{rawCase}, nil)
	require.Len(t, problems, 1)
	assert.Contains(t, problems[0], "stale")
}

// typedNullifier is a PriorSchema upgrader that turns a legacy "" metadata into null.
func typedNullifier(conforming bool) resource.StateUpgrader {
	return resource.StateUpgrader{
		PriorSchema: &fakeSchema,
		StateUpgrader: func(ctx context.Context, req resource.UpgradeStateRequest, resp *resource.UpgradeStateResponse) {
			var prior struct {
				ID       types.String `tfsdk:"id"`
				Metadata types.String `tfsdk:"metadata"`
			}
			resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
			if conforming && prior.Metadata.ValueString() == "" {
				prior.Metadata = types.StringNull()
			}
			resp.Diagnostics.Append(resp.State.Set(ctx, &prior)...)
		},
	}
}

var typedFieldCase = upgraderCase{
	resource: "fake_typed", version: 0,
	input:  map[string]any{"id": "x", "metadata": ""},
	fields: []jsonField{{in: "metadata", out: "metadata"}},
}

func TestHarness_PriorSchemaUpgraderIsFedPopulatedState(t *testing.T) {
	ctx := context.Background()
	good := []registeredUpgrader{{"fake_typed", 0, typedNullifier(true), fakeSchema}}
	assert.Empty(t, checkUpgraders(ctx, good, []upgraderCase{typedFieldCase}, nil))

	bad := []registeredUpgrader{{"fake_typed", 0, typedNullifier(false), fakeSchema}}
	problems := checkUpgraders(ctx, bad, []upgraderCase{typedFieldCase}, nil)
	require.Len(t, problems, 1)
	assert.Contains(t, problems[0], "expected null")
}

func TestHarness_UnknownOutputIsNotNull(t *testing.T) {
	up := resource.StateUpgrader{StateUpgrader: func(ctx context.Context, _ resource.UpgradeStateRequest, resp *resource.UpgradeStateResponse) {
		resp.State.Raw = tftypes.NewValue(fakeSchema.Type().TerraformType(ctx), map[string]tftypes.Value{
			"id":       tftypes.NewValue(tftypes.String, "x"),
			"metadata": tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
		})
	}}
	reg := []registeredUpgrader{{"fake_raw", 0, up, fakeSchema}}
	problems := checkUpgraders(context.Background(), reg, []upgraderCase{rawCase}, nil)
	require.Len(t, problems, 1)
	assert.Contains(t, problems[0], "unknown")
}

func TestHarness_MistypedOutputPathFails(t *testing.T) {
	var calls int
	reg := []registeredUpgrader{{"fake_raw", 0, fakeRawUpgrader(true, &calls), fakeSchema}}
	typo := rawCase
	typo.fields = []jsonField{{in: "metadata", out: "metdata"}}
	problems := checkUpgraders(context.Background(), reg, []upgraderCase{typo}, nil)
	require.Len(t, problems, 1)
	assert.Contains(t, problems[0], "not an attribute of the current schema")
}

// A raw-JSON upgrader may express null by omitting the key; that is valid on
// the wire, and the schema check above is what stops a wrong path passing.
func TestHarness_RawUpgraderMayOmitKeyForNull(t *testing.T) {
	up := resource.StateUpgrader{StateUpgrader: func(_ context.Context, _ resource.UpgradeStateRequest, resp *resource.UpgradeStateResponse) {
		resp.DynamicValue = &tfprotov6.DynamicValue{JSON: []byte(`{"id":"x"}`)}
	}}
	reg := []registeredUpgrader{{"fake_raw", 0, up, fakeSchema}}
	assert.Empty(t, checkUpgraders(context.Background(), reg, []upgraderCase{rawCase}, nil))
}

// A wildcard fan-out must not drop an unknown branch: one null and one unknown
// entry under inputs.*.vars has to surface the unknown value.
func TestHarness_LookupKeepsUnknownBranchesInWildcard(t *testing.T) {
	root := map[string]any{"inputs": map[string]any{
		"a": map[string]any{"vars": nil},
		"b": unknownValue{},
	}}
	vals, found := lookup(root, "inputs.*.vars")
	require.True(t, found)
	require.Len(t, vals, 2)
	assert.Contains(t, vals, any(nil))
	assert.Contains(t, vals, any(unknownValue{}))
}
