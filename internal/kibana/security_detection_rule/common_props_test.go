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
	"reflect"
	"testing"

	"github.com/elastic/terraform-provider-elasticstack/generated/kbapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type convertNamedItem struct {
	Name string
	Type string
}

func TestConvertAPIField(t *testing.T) {
	t.Parallel()

	anonSliceType := reflect.TypeOf([]struct {
		Name string
		Type string
	}{})
	namedSliceType := reflect.TypeFor[[]convertNamedItem]()

	t.Run("directly convertible values are converted", func(t *testing.T) {
		t.Parallel()

		got, ok := convertAPIField(reflect.ValueOf(int(7)), reflect.TypeFor[int64]())

		require.True(t, ok)
		assert.Equal(t, int64(7), got.Interface())
	})

	t.Run("slice of anonymous struct converts element-wise", func(t *testing.T) {
		t.Parallel()

		src := []struct {
			Name string
			Type string
		}{{Name: "a", Type: "keyword"}, {Name: "b", Type: "long"}}

		got, ok := convertAPIField(reflect.ValueOf(src), namedSliceType)

		require.True(t, ok)
		assert.Equal(t, []convertNamedItem{{Name: "a", Type: "keyword"}, {Name: "b", Type: "long"}}, got.Interface())
	})

	t.Run("nil slice stays nil", func(t *testing.T) {
		t.Parallel()

		got, ok := convertAPIField(reflect.Zero(anonSliceType), namedSliceType)

		require.True(t, ok)
		assert.True(t, got.IsNil())
	})

	t.Run("empty slice stays empty and non-nil", func(t *testing.T) {
		t.Parallel()

		got, ok := convertAPIField(reflect.MakeSlice(anonSliceType, 0, 0), namedSliceType)

		require.True(t, ok)
		assert.False(t, got.IsNil())
		assert.Equal(t, 0, got.Len())
	})

	t.Run("slice with non-convertible elements is rejected", func(t *testing.T) {
		t.Parallel()

		src := []struct{ Other int }{{Other: 1}}

		_, ok := convertAPIField(reflect.ValueOf(src), namedSliceType)

		assert.False(t, ok)
	})

	t.Run("non-slice mismatch is rejected", func(t *testing.T) {
		t.Parallel()

		_, ok := convertAPIField(reflect.ValueOf("x"), namedSliceType)

		assert.False(t, ok)
	})
}

// TestBuildCommonAPIRuleFields_RequiredFieldsElementValues covers every generated rule response type whose RequiredFields is emitted as an
// inline anonymous slice and therefore needs the element-wise conversion path.
func TestBuildCommonAPIRuleFields_RequiredFieldsElementValues(t *testing.T) {
	t.Parallel()

	t.Run("EqlRule", func(t *testing.T) { t.Parallel(); assertRequiredFieldsCopied[kbapi.SecurityDetectionsAPIEqlRule](t) })
	t.Run("EsqlRule", func(t *testing.T) { t.Parallel(); assertRequiredFieldsCopied[kbapi.SecurityDetectionsAPIEsqlRule](t) })
	t.Run("MachineLearningRule", func(t *testing.T) {
		t.Parallel()
		assertRequiredFieldsCopied[kbapi.SecurityDetectionsAPIMachineLearningRule](t)
	})
	t.Run("NewTermsRule", func(t *testing.T) {
		t.Parallel()
		assertRequiredFieldsCopied[kbapi.SecurityDetectionsAPINewTermsRule](t)
	})
	t.Run("QueryRule", func(t *testing.T) { t.Parallel(); assertRequiredFieldsCopied[kbapi.SecurityDetectionsAPIQueryRule](t) })
	t.Run("SavedQueryRule", func(t *testing.T) {
		t.Parallel()
		assertRequiredFieldsCopied[kbapi.SecurityDetectionsAPISavedQueryRule](t)
	})
	t.Run("ThreatMatchRule", func(t *testing.T) {
		t.Parallel()
		assertRequiredFieldsCopied[kbapi.SecurityDetectionsAPIThreatMatchRule](t)
	})
	t.Run("ThresholdRule", func(t *testing.T) {
		t.Parallel()
		assertRequiredFieldsCopied[kbapi.SecurityDetectionsAPIThresholdRule](t, "AlertSuppression")
	})
}

// assertRequiredFieldsCopied populates RequiredFields on a generated rule type with two elements and
// checks buildCommonAPIRuleFields copies every element value, and that an empty and a nil source stay
// empty and nil respectively.
func assertRequiredFieldsCopied[T any](t *testing.T, exclude ...string) {
	t.Helper()

	setRequiredFields := func(rule *T, value reflect.Value) {
		field := reflect.ValueOf(rule).Elem().FieldByName("RequiredFields")
		require.Truef(t, field.IsValid(), "%T has no RequiredFields field", rule)
		field.Set(value)
	}
	newSlice := func(rule *T, n int) reflect.Value {
		sliceType := reflect.ValueOf(rule).Elem().FieldByName("RequiredFields").Type()
		out := reflect.MakeSlice(sliceType, n, n)
		for i := range n {
			elem := out.Index(i)
			elem.FieldByName("Name").SetString([]string{"event.action", "host.name"}[i])
			elem.FieldByName("Type").SetString([]string{"keyword", "keyword"}[i])
			elem.FieldByName("Ecs").SetBool(i == 0)
		}
		return out
	}

	var populated T
	setRequiredFields(&populated, newSlice(&populated, 2))
	got := buildCommonAPIRuleFields("id", &populated, exclude...).RequiredFields
	require.Len(t, got, 2)
	assert.Equal(t, kbapi.SecurityDetectionsAPIRequiredField{Name: "event.action", Type: "keyword", Ecs: true}, got[0])
	assert.Equal(t, kbapi.SecurityDetectionsAPIRequiredField{Name: "host.name", Type: "keyword", Ecs: false}, got[1])

	var empty T
	setRequiredFields(&empty, newSlice(&empty, 0))
	gotEmpty := buildCommonAPIRuleFields("id", &empty, exclude...).RequiredFields
	assert.NotNil(t, gotEmpty)
	assert.Empty(t, gotEmpty)

	var nilRule T
	assert.Nil(t, buildCommonAPIRuleFields("id", &nilRule, exclude...).RequiredFields)
}

func TestBuildCommonAPIRuleFields_NonConvertibleElementsPanic(t *testing.T) {
	t.Parallel()

	rule := struct {
		RequiredFields []struct{ Other int }
	}{RequiredFields: []struct{ Other int }{{Other: 1}}}

	defer func() {
		msg, ok := recover().(string)
		require.True(t, ok, "expected buildCommonAPIRuleFields to panic with a string message")
		assert.Contains(t, msg, `common API field "RequiredFields" type mismatch`)
	}()

	buildCommonAPIRuleFields("id", &rule)
	t.Fatal("expected buildCommonAPIRuleFields to panic for non-convertible element types")
}
