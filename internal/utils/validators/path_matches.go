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

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
)

// matchPaths resolves expr (already merged with the validated attribute's path) to the
// concrete paths it matches in config.
//
// tfsdk.Config.PathMatches walks the entire configuration and, for every visited node,
// rebuilds schema type information. On large nested schemas that makes each call cost
// hundreds of milliseconds, and sibling-path validators (ConflictsWith, AllowedIf, etc.)
// call it once per validated attribute, so the cost grows with the number of list elements
// times the size of the configuration.
//
// When expr resolves to a single concrete path whose parent is a strict ancestor of
// currentPath, the result of PathMatches is known without walking: the framework only
// validates attributes nested inside known, non-null objects/elements, so every strict
// ancestor of currentPath is known and non-null, and an object attribute is always present
// in its parent value. In that case the concrete path is returned directly. All other
// expressions fall back to PathMatches.
func matchPaths(ctx context.Context, config tfsdk.Config, currentPath path.Path, expr path.Expression) (path.Paths, diag.Diagnostics) {
	if p, ok := concretePathFromExpression(expr); ok && isStrictAncestor(p.ParentPath(), currentPath) {
		return path.Paths{p}, nil
	}
	return config.PathMatches(ctx, expr)
}

// concretePathFromExpression converts an expression consisting only of exact attribute
// name, list index, and map key steps (after resolving parent steps) into a path.Path.
func concretePathFromExpression(expr path.Expression) (path.Path, bool) {
	var p path.Path
	steps := expr.Resolve().Steps()
	if len(steps) == 0 {
		return path.Empty(), false
	}
	for i, step := range steps {
		switch s := step.(type) {
		case path.ExpressionStepAttributeNameExact:
			if i == 0 {
				p = path.Root(string(s))
			} else {
				p = p.AtName(string(s))
			}
		case path.ExpressionStepElementKeyIntExact:
			if i == 0 {
				return path.Empty(), false
			}
			p = p.AtListIndex(int(s))
		case path.ExpressionStepElementKeyStringExact:
			if i == 0 {
				return path.Empty(), false
			}
			p = p.AtMapKey(string(s))
		default:
			return path.Empty(), false
		}
	}
	return p, true
}

// isStrictAncestor reports whether ancestor is a proper prefix of p. The empty (root) path is
// a strict ancestor of every non-empty path.
func isStrictAncestor(ancestor, p path.Path) bool {
	pSteps := p.Steps()
	aSteps := ancestor.Steps()
	if len(aSteps) >= len(pSteps) {
		return false
	}
	return aSteps.Equal(pSteps[:len(aSteps)])
}
