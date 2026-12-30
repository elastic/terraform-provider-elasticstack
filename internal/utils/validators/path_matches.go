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
	"github.com/hashicorp/terraform-plugin-go/tftypes"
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
// For a declared sibling or ancestor attribute, walking just its concrete path in Raw
// verifies that every parent is known and non-null and that the target exists. The
// target itself may be null or unknown. Otherwise PathMatches resolves the expression
// and supplies any parent matches or schema diagnostics.
func matchPaths(ctx context.Context, config tfsdk.Config, currentPath path.Path, expr path.Expression) (path.Paths, diag.Diagnostics) {
	p, tfPath := concretePathFromExpression(expr)
	if tfPath != nil && isStrictAncestor(p.ParentPath(), currentPath) {
		_, _, walkErr := tftypes.WalkAttributePath(config.Raw, tfPath)
		_, schemaErr := config.Schema.AttributeAtTerraformPath(ctx, tfPath)
		if walkErr == nil && schemaErr == nil {
			return path.Paths{p}, nil
		}
	}
	return config.PathMatches(ctx, expr)
}

// concretePathFromExpression builds the framework path to return and the Terraform
// path to look up in the schema and raw value. A nil Terraform path indicates that
// the expression cannot be resolved to a single supported path.
func concretePathFromExpression(expr path.Expression) (path.Path, *tftypes.AttributePath) {
	steps := expr.Resolve().Steps()
	if len(steps) == 0 {
		return path.Empty(), nil
	}
	root, ok := steps[0].(path.ExpressionStepAttributeNameExact)
	if !ok {
		return path.Empty(), nil
	}

	p := path.Root(string(root))
	tfSteps := make([]tftypes.AttributePathStep, len(steps))
	tfSteps[0] = tftypes.AttributeName(root)
	for i, step := range steps[1:] {
		switch s := step.(type) {
		case path.ExpressionStepAttributeNameExact:
			p = p.AtName(string(s))
			tfSteps[i+1] = tftypes.AttributeName(s)
		case path.ExpressionStepElementKeyIntExact:
			p = p.AtListIndex(int(s))
			tfSteps[i+1] = tftypes.ElementKeyInt(s)
		case path.ExpressionStepElementKeyStringExact:
			p = p.AtMapKey(string(s))
			tfSteps[i+1] = tftypes.ElementKeyString(s)
		default:
			return path.Empty(), nil
		}
	}
	return p, tftypes.NewAttributePathWithSteps(tfSteps)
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
