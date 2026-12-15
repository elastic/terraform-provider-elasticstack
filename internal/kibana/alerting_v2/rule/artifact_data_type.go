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

package rule

import (
	"context"
	"encoding/json"
	"reflect"

	"github.com/elastic/terraform-provider-elasticstack/internal/utils/typeutils"
	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// artifactDataType is the attribute type for artifacts[].data. It behaves like
// jsontypes.Normalized (valid JSON, whitespace- and key-order-insensitive) but
// its semantic equality compares numbers by value rather than by text.
//
// Kibana canonicalises artifact data numbers as IEEE-754 doubles: 1.0 becomes
// 1, 1.50 becomes 1.5, 1e3 becomes 1000, and integers above 2^53 are rounded
// (9007199254740993 becomes 9007199254740992). jsontypes.Normalized compares
// number text literally, so a config like {"n":1.0} would fail apply against
// the server's {"n":1} with "inconsistent result after apply". Comparing by
// value removes that false drift.
type artifactDataType struct {
	jsontypes.NormalizedType
}

var (
	_ basetypes.StringTypable                    = artifactDataType{}
	_ basetypes.StringValuable                   = artifactDataValue{}
	_ basetypes.StringValuableWithSemanticEquals = artifactDataValue{}
)

func newArtifactDataType() artifactDataType {
	return artifactDataType{NormalizedType: jsontypes.NormalizedType{}}
}

func (t artifactDataType) String() string {
	return "rule.artifactDataType"
}

func (t artifactDataType) ValueType(_ context.Context) attr.Value {
	return artifactDataValue{}
}

func (t artifactDataType) Equal(o attr.Type) bool {
	other, ok := o.(artifactDataType)
	if !ok {
		return false
	}
	return t.NormalizedType.Equal(other.NormalizedType)
}

func (t artifactDataType) ValueFromString(_ context.Context, in basetypes.StringValue) (basetypes.StringValuable, diag.Diagnostics) {
	return artifactDataValue{Normalized: jsontypes.Normalized{StringValue: in}}, nil //nolint:modernize // named embedded field documents the wrapped StringValue
}

func (t artifactDataType) ValueFromTerraform(ctx context.Context, in tftypes.Value) (attr.Value, error) {
	return typeutils.StringTypableValueFromTerraform(ctx, t.StringType, t.ValueFromString, in)
}

// artifactDataValue carries an artifacts[].data JSON string with numeric-aware
// semantic equality.
type artifactDataValue struct {
	jsontypes.Normalized
}

func newArtifactDataValue(value string) artifactDataValue {
	return artifactDataValue{Normalized: jsontypes.NewNormalizedValue(value)}
}

func artifactDataFromNormalized(n jsontypes.Normalized) artifactDataValue {
	return artifactDataValue{Normalized: n}
}

func (v artifactDataValue) Type(_ context.Context) attr.Type {
	return newArtifactDataType()
}

func (v artifactDataValue) Equal(o attr.Value) bool {
	other, ok := o.(artifactDataValue)
	if !ok {
		return false
	}
	return v.Normalized.Equal(other.Normalized)
}

// StringSemanticEquals compares two artifact data values, treating numbers that
// are equal in value but differ in text (1.0 vs 1) as equal, so a config does
// not drift from Kibana's canonicalised response. It falls back to the
// structural comparison when either value cannot be decoded (for example a
// number outside float64 range), so such a value still reports as changed
// rather than erroring.
func (v artifactDataValue) StringSemanticEquals(ctx context.Context, newValuable basetypes.StringValuable) (bool, diag.Diagnostics) {
	other, ok, diags := typeutils.AssertSameType(v, newValuable)
	if !ok {
		return false, diags
	}
	if v.IsNull() || v.IsUnknown() || other.IsNull() || other.IsUnknown() {
		return v.Normalized.StringSemanticEquals(ctx, other.Normalized)
	}
	if equal, ok := jsonNumericEqual(v.ValueString(), other.ValueString()); ok {
		return equal, diags
	}
	return v.Normalized.StringSemanticEquals(ctx, other.Normalized)
}

// jsonNumericEqual reports whether two JSON documents are equal with numbers
// compared as float64 (ok is false when either side cannot be decoded).
func jsonNumericEqual(a, b string) (equal bool, ok bool) {
	var av, bv any
	if json.Unmarshal([]byte(a), &av) != nil {
		return false, false
	}
	if json.Unmarshal([]byte(b), &bv) != nil {
		return false, false
	}
	return reflect.DeepEqual(av, bv), true
}
