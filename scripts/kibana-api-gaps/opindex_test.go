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

package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOpIndexMapsClientMethodsToOperations(t *testing.T) {
	mod := loadFixture(t, "testdata/fixture")
	idx, err := buildOpIndex(mod.pkg(t, fixtureKbapi))
	require.NoError(t, err)

	for _, method := range []string{"CreateWidget", "CreateWidgetWithResponse"} {
		op, ok := idx.method(method)
		require.True(t, ok, method)
		assert.Equal(t, "POST", op.Method)
		assert.Equal(t, "/api/widgets", op.Path)
	}
	op, ok := idx.method("GetWidgetWithResponse")
	require.True(t, ok)
	assert.Equal(t, "GET", op.Method)
	assert.Equal(t, "/api/widgets/%s", op.Path)
}

func TestOpIndexExposesConstructorRequestTypes(t *testing.T) {
	mod := loadFixture(t, "testdata/fixture")
	idx, err := buildOpIndex(mod.pkg(t, fixtureKbapi))
	require.NoError(t, err)

	op, ok := idx.method("CreateWidgetWithResponse")
	require.True(t, ok)
	require.NotNil(t, op.ParamsType)
	require.NotNil(t, op.BodyType)
	assert.Equal(t, "fixture/kbapi.CreateWidgetParams", op.ParamsType.String())
	assert.Equal(t, "fixture/kbapi.Widget", op.BodyType.String())

	get, ok := idx.method("GetWidget")
	require.True(t, ok)
	assert.Nil(t, get.ParamsType)
	assert.Nil(t, get.BodyType)
}

func TestOpIndexReportsClientMethodWithoutConstructor(t *testing.T) {
	mod := loadFixture(t, "testdata/badclient")
	_, err := buildOpIndex(mod.pkg(t, "badclient/kbapi"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "Orphan")
}

func TestOpIndexReportsConstructorDelegationCycles(t *testing.T) {
	mod := loadFixture(t, "testdata/badctor")
	_, err := buildOpIndex(mod.pkg(t, "badctor/cycle"))
	require.Error(t, err)
}

func TestOpIndexReportsConstructorsWithoutLiteralPath(t *testing.T) {
	mod := loadFixture(t, "testdata/badctor")
	_, err := buildOpIndex(mod.pkg(t, "badctor/literalless"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "NewOpRequest")
}

func TestReadConstructorOperationPath(t *testing.T) {
	tests := []struct {
		name     string
		pathStmt string
		wantPath string
	}{
		{"legacy Sprintf literal", `operationPath := fmt.Sprintf("/api/widgets")`, "/api/widgets"},
		{"legacy Sprintf with param", `operationPath := fmt.Sprintf("/api/widgets/%s", pathParam0)`, "/api/widgets/%s"},
		{"bare literal", `operationPath := "/api/widgets"`, "/api/widgets"},
		{"raw string literal", "operationPath := `/api/widgets`", "/api/widgets"},
		{"trailing param", `operationPath := "/api/widgets/" + pathParam0`, "/api/widgets/%s"},
		{"middle param", `operationPath := "/api/widgets/" + pathParam0 + "/_update"`, "/api/widgets/%s/_update"},
		{"two params", `operationPath := "/api/s/" + pathParam0 + "/w/" + pathParam1`, "/api/s/%s/w/%s"},
		{"consecutive params", `operationPath := "/api/" + pathParam0 + pathParam1`, "/api/%s%s"},
		{"leading param", `operationPath := pathParam0 + "/x"`, "%s/x"},
		{"call operand is not a path", `operationPath := "/api/" + escape(pathParam0)`, ""},
		{"non-string literal is not a path", `operationPath := 42`, ""},
		{"non-concatenation operator is not a path", `operationPath := "/api/" - pathParam0`, ""},
		{"reassignment is ignored", `operationPath = "." + operationPath`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src := "package p\nfunc NewThingRequest() {\n" + tt.pathStmt + "\n_ = http.MethodGet\n}\n"
			file, err := parser.ParseFile(token.NewFileSet(), "p.go", src, 0)
			require.NoError(t, err)
			fn, ok := file.Decls[0].(*ast.FuncDecl)
			require.True(t, ok)

			info := readConstructor(fn)
			assert.Equal(t, tt.wantPath, info.path)
			assert.Equal(t, "GET", info.httpVerb)
		})
	}
}

func TestReadConstructorKeepsDefinitionOverLaterReassignment(t *testing.T) {
	src := `package p
func NewThingRequest() {
	operationPath := "/api/widgets/" + pathParam0
	if operationPath[0] == '/' {
		operationPath = "." + operationPath
	}
	_ = http.MethodDelete
}
`
	file, err := parser.ParseFile(token.NewFileSet(), "p.go", src, 0)
	require.NoError(t, err)
	fn, ok := file.Decls[0].(*ast.FuncDecl)
	require.True(t, ok)

	info := readConstructor(fn)
	assert.Equal(t, "/api/widgets/%s", info.path)
	assert.Equal(t, "DELETE", info.httpVerb)
}
