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
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
)

// ConflictsWithValidator behaves like the terraform-plugin-framework-validators ConflictsWith
// validators (same description, diagnostics and unknown/null handling) but resolves sibling
// path expressions without walking the whole configuration. See matchPaths.
type ConflictsWithValidator struct {
	PathExpressions path.Expressions
}

var (
	_ validator.String = ConflictsWithValidator{}
	_ validator.Object = ConflictsWithValidator{}
)

// ConflictsWith returns a validator that ensures none of the attributes matched by
// expressions are set when the validated attribute is set.
func ConflictsWith(expressions ...path.Expression) ConflictsWithValidator {
	return ConflictsWithValidator{PathExpressions: expressions}
}

func (v ConflictsWithValidator) Description(ctx context.Context) string {
	return v.MarkdownDescription(ctx)
}

func (v ConflictsWithValidator) MarkdownDescription(_ context.Context) string {
	return fmt.Sprintf("Ensure that if an attribute is set, these are not set: %q", v.PathExpressions)
}

func (v ConflictsWithValidator) validate(ctx context.Context, config tfsdk.Config, configValue attr.Value, reqPath path.Path, reqExpr path.Expression) diag.Diagnostics {
	var diags diag.Diagnostics
	if configValue.IsNull() || configValue.IsUnknown() {
		return diags
	}

	for _, expression := range reqExpr.MergeExpressions(v.PathExpressions...) {
		matchedPaths, matchDiags := matchPaths(ctx, config, reqPath, expression)
		diags.Append(matchDiags...)
		if matchDiags.HasError() {
			continue
		}

		for _, mp := range matchedPaths {
			if mp.Equal(reqPath) {
				continue
			}

			var mpVal attr.Value
			getDiags := config.GetAttribute(ctx, mp, &mpVal)
			diags.Append(getDiags...)
			if getDiags.HasError() {
				continue
			}

			// Delay validation until all involved attributes have a known value.
			if mpVal.IsUnknown() {
				return diags
			}

			if !mpVal.IsNull() {
				diags.AddAttributeError(
					reqPath,
					"Invalid Attribute Combination",
					fmt.Sprintf("Attribute %q cannot be specified when %q is specified", mp, reqPath),
				)
			}
		}
	}
	return diags
}

func (v ConflictsWithValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	resp.Diagnostics.Append(v.validate(ctx, req.Config, req.ConfigValue, req.Path, req.PathExpression)...)
}

func (v ConflictsWithValidator) ValidateObject(ctx context.Context, req validator.ObjectRequest, resp *validator.ObjectResponse) {
	resp.Diagnostics.Append(v.validate(ctx, req.Config, req.ConfigValue, req.Path, req.PathExpression)...)
}
