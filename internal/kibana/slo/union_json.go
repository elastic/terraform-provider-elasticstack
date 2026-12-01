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

package slo

import (
	"encoding/json"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// The generated kbapi client models JSON "anyOf"/"oneOf" values as distinct wrapper types per
// field, each exposing MarshalJSON/UnmarshalJSON over a raw message. These helpers convert
// between plain Go values and any such wrapper without naming its arms.

// unionFromValue builds a generated union wrapper of type T from a Go value.
func unionFromValue[T any, PT interface {
	*T
	UnmarshalJSON(data []byte) error
}](v any) (T, error) {
	var out T
	raw, err := json.Marshal(v)
	if err != nil {
		return out, err
	}
	err = PT(&out).UnmarshalJSON(raw)
	return out, err
}

// unionToValue decodes a generated union wrapper into dst (a pointer to a string,
// slice, struct, ...).
func unionToValue(union interface{ MarshalJSON() ([]byte, error) }, dst any) error {
	raw, err := union.MarshalJSON()
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, dst)
}

// unionString returns the string held by a union wrapper. A missing or non-string
// value yields "".
func unionString(union interface{ MarshalJSON() ([]byte, error) }) string {
	var s string
	if err := unionToValue(union, &s); err != nil {
		return ""
	}
	return s
}

// unionOrDiag is unionFromValue that records a failure as an error diagnostic and
// returns the zero value.
func unionOrDiag[T any, PT interface {
	*T
	UnmarshalJSON(data []byte) error
}](diags *diag.Diagnostics, path string, v any) T {
	out, err := unionFromValue[T, PT](v)
	if err != nil {
		diags.AddError("Invalid configuration", path+": "+err.Error())
	}
	return out
}

// optUnionString returns the string held by an optional string-valued union
// wrapper, or a null string when the pointer is nil.
func optUnionString[T interface{ MarshalJSON() ([]byte, error) }](union *T) types.String {
	if union == nil {
		return types.StringNull()
	}
	return types.StringValue(unionString(*union))
}
