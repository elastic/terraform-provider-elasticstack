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

package validators

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework-validators/objectvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"
)

// listNestedTestSchema is a list of nested objects, each with a type discriminator, a string
// attribute and two mutually exclusive nested object attributes. It exercises sibling-path
// expressions resolved from inside list elements.
func listNestedTestSchema() schema.Schema {
	block := schema.SingleNestedAttribute{
		Optional: true,
		Attributes: map[string]schema.Attribute{
			"value": schema.StringAttribute{Optional: true},
		},
	}
	return schema.Schema{
		Attributes: map[string]schema.Attribute{
			"title":  schema.StringAttribute{Optional: true},
			"labels": schema.MapAttribute{Optional: true, ElementType: types.StringType},
			"items": schema.ListNestedAttribute{
				Optional: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"type":        schema.StringAttribute{Optional: true},
						"config_json": schema.StringAttribute{Optional: true},
						"a_config":    block,
						"b_config":    block,
					},
				},
			},
		},
	}
}

var (
	blockTFType = tftypes.Object{AttributeTypes: map[string]tftypes.Type{"value": tftypes.String}}
	itemTFType  = tftypes.Object{AttributeTypes: map[string]tftypes.Type{
		"type":        tftypes.String,
		"config_json": tftypes.String,
		"a_config":    blockTFType,
		"b_config":    blockTFType,
	}}
	labelsTFType = tftypes.Map{ElementType: tftypes.String}
	rootTFType   = tftypes.Object{AttributeTypes: map[string]tftypes.Type{
		"title":  tftypes.String,
		"labels": labelsTFType,
		"items":  tftypes.List{ElementType: itemTFType},
	}}
)

func blockValue(v any) tftypes.Value {
	if v == nil {
		return tftypes.NewValue(blockTFType, nil)
	}
	if v == tftypes.UnknownValue {
		return tftypes.NewValue(blockTFType, tftypes.UnknownValue)
	}
	return tftypes.NewValue(blockTFType, map[string]tftypes.Value{"value": tftypes.NewValue(tftypes.String, v)})
}

func itemValue(typ, configJSON any, a, b tftypes.Value) tftypes.Value {
	return tftypes.NewValue(itemTFType, map[string]tftypes.Value{
		"type":        tftypes.NewValue(tftypes.String, typ),
		"config_json": tftypes.NewValue(tftypes.String, configJSON),
		"a_config":    a,
		"b_config":    b,
	})
}

func itemsConfig(items ...tftypes.Value) tfsdk.Config {
	return tfsdk.Config{
		Schema: listNestedTestSchema(),
		Raw: tftypes.NewValue(rootTFType, map[string]tftypes.Value{
			"title":  tftypes.NewValue(tftypes.String, "t"),
			"labels": tftypes.NewValue(labelsTFType, map[string]tftypes.Value{"a": tftypes.NewValue(tftypes.String, "value")}),
			"items":  tftypes.NewValue(tftypes.List{ElementType: itemTFType}, items),
		}),
	}
}

func TestConcretePathFromExpression(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		expr path.Expression
		want path.Path
		ok   bool
	}{
		{
			name: "sibling via parent step resolves to concrete path",
			expr: path.MatchRoot("items").AtListIndex(1).AtName("a_config").AtParent().AtName("type"),
			want: path.Root("items").AtListIndex(1).AtName("type"),
			ok:   true,
		},
		{
			name: "map key",
			expr: path.MatchRoot("m").AtMapKey("k").AtName("x"),
			want: path.Root("m").AtMapKey("k").AtName("x"),
			ok:   true,
		},
		{
			name: "any list index is not concrete",
			expr: path.MatchRoot("items").AtAnyListIndex().AtName("type"),
			ok:   false,
		},
		{
			name: "set value step is not supported",
			expr: path.MatchRoot("s").AtSetValue(nil),
			ok:   false,
		},
		{
			name: "relative expression without root is not concrete",
			expr: path.MatchRelative().AtParent().AtName("type"),
			ok:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, tfPath := concretePathFromExpression(tt.expr)
			require.Equal(t, tt.ok, tfPath != nil)
			if tt.ok {
				require.True(t, tt.want.Equal(got), "want %s, got %s", tt.want, got)
			}
		})
	}
}

// TestMatchPathsEquivalentToPathMatches asserts matchPaths returns exactly what
// tfsdk.Config.PathMatches returns, for both the fast path and the fallback.
func TestMatchPathsEquivalentToPathMatches(t *testing.T) {
	t.Parallel()

	config := itemsConfig(
		itemValue("a", nil, blockValue("x"), blockValue(nil)),
		itemValue(nil, "{}", blockValue(nil), blockValue(tftypes.UnknownValue)),
		itemValue(tftypes.UnknownValue, nil, blockValue(nil), blockValue(nil)),
		tftypes.NewValue(itemTFType, tftypes.UnknownValue),
		tftypes.NewValue(itemTFType, nil),
	)

	tests := []struct {
		name    string
		current path.Path
		rel     path.Expression
	}{
		{"sibling string of typed block", path.Root("items").AtListIndex(0).AtName("a_config"), path.MatchRelative().AtParent().AtName("type")},
		{"sibling null block", path.Root("items").AtListIndex(0).AtName("a_config"), path.MatchRelative().AtParent().AtName("b_config")},
		{"sibling unknown block", path.Root("items").AtListIndex(1).AtName("config_json"), path.MatchRelative().AtParent().AtName("b_config")},
		{"sibling unknown string", path.Root("items").AtListIndex(2).AtName("a_config"), path.MatchRelative().AtParent().AtName("type")},
		{"unknown list element", path.Root("items").AtListIndex(3).AtName("a_config"), path.MatchRelative().AtParent().AtName("type")},
		{"null list element", path.Root("items").AtListIndex(4).AtName("a_config"), path.MatchRelative().AtParent().AtName("type")},
		{"out-of-range list index", path.Root("items").AtListIndex(0).AtName("type"), path.MatchRoot("items").AtListIndex(5)},
		{"undeclared sibling", path.Root("items").AtListIndex(0).AtName("type"), path.MatchRelative().AtParent().AtName("missing")},
		{"child of null sibling block falls back", path.Root("items").AtListIndex(0).AtName("a_config"), path.MatchRelative().AtParent().AtName("b_config").AtName("value")},
		{"child of unknown sibling block falls back", path.Root("items").AtListIndex(1).AtName("config_json"), path.MatchRelative().AtParent().AtName("b_config").AtName("value")},
		{"child of current attribute falls back", path.Root("items").AtListIndex(0).AtName("a_config"), path.MatchRelative().AtName("value")},
		{"root attribute from nested path", path.Root("items").AtListIndex(0).AtName("type"), path.MatchRoot("title")},
		{"missing map key", path.Root("labels").AtMapKey("a"), path.MatchRelative().AtParent().AtMapKey("b")},
		{"wildcard falls back", path.Root("items").AtListIndex(0).AtName("type"), path.MatchRoot("items").AtAnyListIndex().AtName("type")},
	}

	ctx := context.Background()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			merged := tt.current.Expression().Merge(tt.rel)

			want, wantDiags := config.PathMatches(ctx, merged)
			got, gotDiags := matchPaths(ctx, config, tt.current, merged)
			require.Equal(t, wantDiags, gotDiags)
			require.Len(t, got, len(want))
			for i := range want {
				require.True(t, want[i].Equal(got[i]), "want %s, got %s", want[i], got[i])
			}
		})
	}
}

// TestConflictsWithMatchesFrameworkValidator asserts ConflictsWith produces the same
// description and diagnostics as the terraform-plugin-framework-validators implementation.
func TestConflictsWithMatchesFrameworkValidator(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	siblings := []path.Expression{
		path.MatchRelative().AtParent().AtName("a_config"),
		path.MatchRelative().AtParent().AtName("b_config"),
		path.MatchRelative().AtParent().AtName("config_json"),
	}

	configs := map[string]tfsdk.Config{
		"only a set":           itemsConfig(itemValue("a", nil, blockValue("x"), blockValue(nil))),
		"a and b set":          itemsConfig(itemValue("a", nil, blockValue("x"), blockValue("y"))),
		"a and config_json":    itemsConfig(itemValue("a", "{}", blockValue("x"), blockValue(nil))),
		"a set, b unknown":     itemsConfig(itemValue("a", "{}", blockValue("x"), blockValue(tftypes.UnknownValue))),
		"a unknown, b set":     itemsConfig(itemValue("a", nil, blockValue(tftypes.UnknownValue), blockValue("y"))),
		"nothing set":          itemsConfig(itemValue("a", nil, blockValue(nil), blockValue(nil))),
		"second element clash": itemsConfig(itemValue("a", nil, blockValue("x"), blockValue(nil)), itemValue("b", "{}", blockValue(nil), blockValue("y"))),
	}

	ours := ConflictsWith(siblings...)
	require.Equal(t, objectvalidator.ConflictsWith(siblings...).Description(ctx), ours.Description(ctx))
	require.Equal(t, stringvalidator.ConflictsWith(siblings...).MarkdownDescription(ctx), ours.MarkdownDescription(ctx))

	errorCount := 0
	for name, config := range configs {
		var items []attr.Value
		var list attr.Value
		require.False(t, config.GetAttribute(ctx, path.Root("items"), &list).HasError())
		items = list.(interface{ Elements() []attr.Value }).Elements()

		for i := range items {
			for _, attrName := range []string{"a_config", "b_config"} {
				p := path.Root("items").AtListIndex(i).AtName(attrName)
				req := validator.ObjectRequest{Path: p, PathExpression: p.Expression(), Config: config}
				require.False(t, config.GetAttribute(ctx, p, &req.ConfigValue).HasError())

				want := &validator.ObjectResponse{}
				objectvalidator.ConflictsWith(siblings...).ValidateObject(ctx, req, want)
				got := &validator.ObjectResponse{}
				ours.ValidateObject(ctx, req, got)
				require.Equal(t, want.Diagnostics, got.Diagnostics, "%s: %s", name, p)
				errorCount += want.Diagnostics.ErrorsCount()
			}

			p := path.Root("items").AtListIndex(i).AtName("config_json")
			req := validator.StringRequest{Path: p, PathExpression: p.Expression(), Config: config}
			require.False(t, config.GetAttribute(ctx, p, &req.ConfigValue).HasError())
			want := &validator.StringResponse{}
			stringvalidator.ConflictsWith(siblings...).ValidateString(ctx, req, want)
			got := &validator.StringResponse{}
			ours.ValidateString(ctx, req, got)
			require.Equal(t, want.Diagnostics, got.Diagnostics, "%s: %s", name, p)
			errorCount += want.Diagnostics.ErrorsCount()
		}
	}
	require.Positive(t, errorCount, "expected at least one conflict diagnostic across the cases")
}
