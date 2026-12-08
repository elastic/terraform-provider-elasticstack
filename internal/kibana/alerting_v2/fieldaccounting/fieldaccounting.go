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

// Package fieldaccounting lets an Alerting v2 resource prove, in a unit test,
// that its schema models every field of the generated write body: a field
// added upstream fails the test instead of being silently dropped on write.
package fieldaccounting

import (
	"encoding/json"
	"reflect"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

// WriteBody holds the dotted JSON paths of a generated request body and, for
// every union, the names of its variants.
type WriteBody struct {
	Paths    map[string]bool
	Variants map[string][]string
}

// WalkWriteBody walks a generated request body type, recursing through
// pointers, slices, nested and anonymous structs, and every variant of a
// generated union, so a new upstream variant shows up both as a variant name
// and as any field it carries.
func WalkWriteBody(bodyType reflect.Type) WriteBody {
	w := WriteBody{Paths: map[string]bool{}, Variants: map[string][]string{}}
	w.walkStruct(bodyType, "")
	return w
}

func (w WriteBody) walkStruct(structType reflect.Type, prefix string) {
	for field := range structType.Fields() {
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if name == "" || name == "-" {
			continue
		}
		w.walkField(field.Type, JoinPath(prefix, name))
	}
}

func (w WriteBody) walkField(fieldType reflect.Type, path string) {
	for fieldType.Kind() == reflect.Pointer || fieldType.Kind() == reflect.Slice {
		fieldType = fieldType.Elem()
	}
	if fieldType.Kind() != reflect.Struct {
		w.Paths[path] = true
		return
	}
	if isGeneratedUnion(fieldType) {
		w.walkUnion(fieldType, path)
		return
	}
	if fieldType.NumField() == 0 {
		w.Paths[path] = true
		return
	}
	w.walkStruct(fieldType, path)
}

func isGeneratedUnion(structType reflect.Type) bool {
	if structType.NumField() != 1 {
		return false
	}
	field := structType.Field(0)
	return field.Name == "union" && field.Type == reflect.TypeFor[json.RawMessage]()
}

// walkUnion enumerates the As<Variant>() accessors the generator emits on a
// union type. A variant whose type name extends the union's name is reported
// by its suffix (RuleRecovery -> RuleRecoveryNoBreach is "NoBreach");
// otherwise by its full type name.
func (w WriteBody) walkUnion(unionType reflect.Type, path string) {
	for method := range unionType.Methods() {
		if !strings.HasPrefix(method.Name, "As") || method.Type.NumOut() != 2 || method.Type.Out(0).Kind() != reflect.Struct {
			continue
		}
		variantType := method.Type.Out(0)
		name := variantType.Name()
		if suffix, ok := strings.CutPrefix(name, unionType.Name()); ok && suffix != "" {
			name = suffix
		}
		w.Variants[path] = append(w.Variants[path], name)
		w.walkStruct(variantType, path)
	}
}

// SchemaPaths returns the dotted paths of every leaf attribute in a resource
// schema, skipping top-level attributes in skip (server-owned or identity
// attributes with no write-body counterpart).
func SchemaPaths(attributes map[string]schema.Attribute, skip map[string]bool) map[string]bool {
	into := map[string]bool{}
	collect(attributes, "", skip, into)
	return into
}

func collect(attributes map[string]schema.Attribute, prefix string, skip, into map[string]bool) {
	for name, attribute := range attributes {
		if prefix == "" && skip[name] {
			continue
		}
		path := JoinPath(prefix, name)
		switch nested := attribute.(type) {
		case schema.SingleNestedAttribute:
			collect(nested.Attributes, path, skip, into)
		case schema.ListNestedAttribute:
			collect(nested.NestedObject.Attributes, path, skip, into)
		default:
			into[path] = true
		}
	}
}

// JoinPath joins a dotted path prefix and a field name.
func JoinPath(prefix, name string) string {
	if prefix == "" {
		return name
	}
	return prefix + "." + name
}
