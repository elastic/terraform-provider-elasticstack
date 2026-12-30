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
	"encoding/json"
	"fmt"
	"math/big"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// registeredUpgrader is one state upgrader discovered from a registered
// resource: the resource type name, the prior schema version it upgrades from,
// the upgrader itself and the resource's current schema.
type registeredUpgrader struct {
	typeName string
	version  int64
	upgrader resource.StateUpgrader
	schema   schema.Schema
}

// jsonField names a legacy JSON string attribute: its path in the prior
// (SDKv2-shaped) input and its path in the upgraded output. Paths are dot
// separated; "*" matches every element of a list or value of a map.
type jsonField struct{ in, out string }

// upgraderCase is the explicit per-upgrader test data. Exactly one of fields
// and noJSON must be set: fields lists the legacy JSON attributes that must go
// from "" to null, noJSON records the author's reason for listing none.
type upgraderCase struct {
	resource string
	version  int64
	input    map[string]any // prior state as JSON; for PriorSchema upgraders it is decoded into the prior schema (nil means all null)
	fields   []jsonField
	noJSON   string
}

// allowlistEntry tolerates a known-nonconforming upgrader. issue is required.
type allowlistEntry struct {
	resource string
	version  int64
	issue    int
	reason   string
}

type upgraderKey struct {
	resource string
	version  int64
}

func (k upgraderKey) String() string { return fmt.Sprintf("%s v%d", k.resource, k.version) }

// checkUpgraders runs every registered upgrader through its real contract and
// returns human-readable problems (empty when everything conforms).
func checkUpgraders(ctx context.Context, registry []registeredUpgrader, cases []upgraderCase, allow []allowlistEntry) []string {
	var problems []string

	allowed := map[upgraderKey]allowlistEntry{}
	for _, a := range allow {
		k := upgraderKey{a.resource, a.version}
		if a.issue <= 0 {
			problems = append(problems, fmt.Sprintf("%s: allowlist entry has no issue number (reason: %q)", k, a.reason))
		}
		allowed[k] = a
	}

	byKey := map[upgraderKey]upgraderCase{}
	registered := map[upgraderKey]bool{}
	for _, r := range registry {
		registered[upgraderKey{r.typeName, r.version}] = true
	}
	for _, c := range cases {
		k := upgraderKey{c.resource, c.version}
		if _, dup := byKey[k]; dup {
			problems = append(problems, fmt.Sprintf("%s: duplicate conformance table entry", k))
		}
		byKey[k] = c
		if !registered[k] {
			problems = append(problems, fmt.Sprintf("%s: stale conformance table entry, no such registered state upgrader", k))
		}
		if (len(c.fields) == 0) == (c.noJSON == "") {
			problems = append(problems, fmt.Sprintf("%s: entry must either list legacy JSON fields or give a noJSON reason, not both or neither", k))
		}
	}

	for _, r := range registry {
		k := upgraderKey{r.typeName, r.version}
		c, ok := byKey[k]
		if !ok {
			problems = append(problems, fmt.Sprintf("%s: state upgrader has no entry in the conformance table; add one deciding its legacy JSON fields", k))
			continue
		}
		nonconforming := runUpgrader(ctx, r, c)
		if a, isAllowed := allowed[k]; isAllowed {
			if len(nonconforming) == 0 {
				problems = append(problems, fmt.Sprintf("%s: stale allowlist entry (issue #%d), the upgrader now conforms; remove the entry", k, a.issue))
			}
			continue
		}
		problems = append(problems, nonconforming...)
	}
	return problems
}

// runUpgrader executes one upgrader and returns its nonconformances.
func runUpgrader(ctx context.Context, r registeredUpgrader, c upgraderCase) []string {
	k := upgraderKey{r.typeName, r.version}
	fail := func(format string, args ...any) []string {
		return []string{k.String() + ": " + fmt.Sprintf(format, args...)}
	}

	req := resource.UpgradeStateRequest{}
	resp := &resource.UpgradeStateResponse{
		State: tfsdk.State{Schema: r.schema, Raw: tftypes.NewValue(r.schema.Type().TerraformType(ctx), nil)},
	}

	for _, f := range c.fields {
		vals, found := lookup(c.input, f.in)
		if !found {
			return fail("test data is stale: input path %q does not exist", f.in)
		}
		for _, v := range vals {
			if s, ok := v.(string); !ok || s != "" {
				return fail("test data is stale: input path %q must hold \"\", got %#v", f.in, v)
			}
		}
	}
	raw, err := json.Marshal(c.input)
	if err != nil {
		return fail("cannot marshal input: %v", err)
	}
	rawState := &tfprotov6.RawState{JSON: raw}
	if r.upgrader.PriorSchema != nil {
		// A prior schema may model a legacy JSON field as a plain string, so
		// the typed prior state is built from the same input as the raw state.
		// With no input, every attribute is null.
		prior := nullAttributesObject(r.upgrader.PriorSchema.Type().TerraformType(ctx))
		if c.input != nil {
			var err error
			prior, err = rawState.UnmarshalWithOpts(r.upgrader.PriorSchema.Type().TerraformType(ctx), tfprotov6.UnmarshalOpts{})
			if err != nil {
				return fail("test data does not fit the prior schema: %v", err)
			}
		}
		req.State = &tfsdk.State{Schema: *r.upgrader.PriorSchema, Raw: prior}
	} else {
		req.RawState = rawState
	}

	r.upgrader.StateUpgrader(ctx, req, resp)
	if resp.Diagnostics.HasError() {
		return fail("upgrader returned errors: %s", diagText(resp))
	}

	out, err := upgraderOutput(ctx, r, resp)
	if err != nil {
		return fail("%v", err)
	}

	var problems []string
	for _, f := range c.fields {
		if !pathInSchema(r.schema.Type().TerraformType(ctx), f.out) {
			problems = append(problems, fmt.Sprintf("%s: field %q: output path %q is not an attribute of the current schema", k, f.in, f.out))
			continue
		}
		vals, found := lookup(out, f.out)
		if !found {
			problems = append(problems, fmt.Sprintf("%s: field %q: output path %q does not exist", k, f.in, f.out))
			continue
		}
		for _, v := range vals {
			if v != nil {
				problems = append(problems, fmt.Sprintf("%s: field %q: expected null after upgrade, got %s", k, f.out, describeValue(v)))
			}
		}
	}
	return problems
}

// unknownValue marks an unknown tftypes value in the converted output, so it is
// never mistaken for null.
type unknownValue struct{}

func describeValue(v any) string {
	if _, ok := v.(unknownValue); ok {
		return "an unknown value"
	}
	return fmt.Sprintf("%#v", v)
}

func diagText(resp *resource.UpgradeStateResponse) string {
	var parts []string
	for _, d := range resp.Diagnostics.Errors() {
		parts = append(parts, d.Summary()+": "+d.Detail())
	}
	return strings.Join(parts, "; ")
}

// upgraderOutput reads the upgraded state from resp.DynamicValue or, when that
// is unset, resp.State, whichever the upgrader populated.
func upgraderOutput(ctx context.Context, r registeredUpgrader, resp *resource.UpgradeStateResponse) (any, error) {
	if dv := resp.DynamicValue; dv != nil {
		if dv.JSON != nil {
			var out any
			if err := json.Unmarshal(dv.JSON, &out); err != nil {
				return nil, fmt.Errorf("output JSON is invalid: %w", err)
			}
			return out, nil
		}
		v, err := dv.Unmarshal(r.schema.Type().TerraformType(ctx))
		if err != nil {
			return nil, fmt.Errorf("cannot decode output DynamicValue: %w", err)
		}
		return tftypesToAny(v), nil
	}
	if !resp.State.Raw.IsNull() {
		return tftypesToAny(resp.State.Raw), nil
	}
	return nil, fmt.Errorf("upgrader set neither resp.DynamicValue nor resp.State")
}

// nullAttributesObject returns an object value whose attributes are all null.
func nullAttributesObject(t tftypes.Type) tftypes.Value {
	obj, ok := t.(tftypes.Object)
	if !ok {
		return tftypes.NewValue(t, nil)
	}
	vals := make(map[string]tftypes.Value, len(obj.AttributeTypes))
	for name, at := range obj.AttributeTypes {
		vals[name] = tftypes.NewValue(at, nil)
	}
	return tftypes.NewValue(obj, vals)
}

func tftypesToAny(v tftypes.Value) any {
	if !v.IsKnown() {
		return unknownValue{}
	}
	if v.IsNull() {
		return nil
	}
	switch {
	case v.Type().Is(tftypes.String):
		var s string
		_ = v.As(&s)
		return s
	case v.Type().Is(tftypes.Bool):
		var b bool
		_ = v.As(&b)
		return b
	case v.Type().Is(tftypes.Number):
		n := new(big.Float)
		_ = v.As(&n)
		f, _ := n.Float64()
		return f
	case v.Type().Is(tftypes.Object{}) || v.Type().Is(tftypes.Map{}):
		m := map[string]tftypes.Value{}
		_ = v.As(&m)
		out := make(map[string]any, len(m))
		for k, e := range m {
			out[k] = tftypesToAny(e)
		}
		return out
	case v.Type().Is(tftypes.List{}) || v.Type().Is(tftypes.Set{}) || v.Type().Is(tftypes.Tuple{}):
		var l []tftypes.Value
		_ = v.As(&l)
		out := make([]any, len(l))
		for i, e := range l {
			out[i] = tftypesToAny(e)
		}
		return out
	}
	return nil
}

// lookup resolves a dot-separated path ("*" fans out over list elements or map
// values) and returns every value found. A missing final key under an existing
// object is reported as a nil value, because an upgrader writing raw JSON may
// express null by omitting the key; callers must first check the path against
// the schema with pathInSchema so that a mistyped key cannot pass as null.
// An unknown value met before the end of the path is carried through to the result.
// found is false when an intermediate path does not exist.
func lookup(root any, path string) (vals []any, found bool) {
	cur := []any{root}
	segs := strings.Split(path, ".")
	for i, seg := range segs {
		last := i == len(segs)-1
		var next []any
		for _, n := range cur {
			switch node := n.(type) {
			case map[string]any:
				if seg == "*" {
					for _, v := range node {
						next = append(next, v)
					}
					continue
				}
				v, ok := node[seg]
				if !ok && !last {
					continue
				}
				next = append(next, v)
			case []any:
				if seg != "*" {
					continue
				}
				next = append(next, node...)
			case unknownValue:
				// An unknown branch must reach the caller, not vanish from a wildcard
				// fan-out, so partially unknown output cannot pass as null.
				next = append(next, node)
			}
		}
		if len(next) == 0 {
			return nil, false
		}
		cur = next
	}
	return cur, true
}

// pathInSchema reports whether a dot-separated path ("*" for any list, set or
// map element) names an attribute that exists in the given type.
func pathInSchema(t tftypes.Type, path string) bool {
	for seg := range strings.SplitSeq(path, ".") {
		switch typ := t.(type) {
		case tftypes.Object:
			at, ok := typ.AttributeTypes[seg]
			if !ok {
				return false
			}
			t = at
		case tftypes.List:
			if seg != "*" {
				return false
			}
			t = typ.ElementType
		case tftypes.Set:
			if seg != "*" {
				return false
			}
			t = typ.ElementType
		case tftypes.Map:
			if seg != "*" {
				return false
			}
			t = typ.ElementType
		default:
			return false
		}
	}
	return true
}
