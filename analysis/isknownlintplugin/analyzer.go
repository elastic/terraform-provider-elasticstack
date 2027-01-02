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

// Package isknownlint flags a hand-written typeutils.IsKnown check:
// !x.IsNull() && !x.IsUnknown(), in either order, on a Plugin Framework value.
//
// The two operands must be next to each other in a chain of && operators, so
// `ok && !x.IsNull() && !x.IsUnknown()` is flagged too. x counts as a Plugin
// Framework value when it can be passed to typeutils.IsKnown, that is, when it
// implements attr.Value.
//
// Known limits, deliberately not detected: the negated form
// !(x.IsNull() || x.IsUnknown()), a pair with another operand in between, and
// an x that is more than a plain read of variables, fields and elements: two
// calls or two channel receives may give different values.
package isknownlint

import (
	"go/ast"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

const attrPkgPath = "github.com/hashicorp/terraform-plugin-framework/attr"

var Analyzer = &analysis.Analyzer{
	Name: "isknownlint",
	Doc:  "flag !x.IsNull() && !x.IsUnknown() on a Plugin Framework value, use typeutils.IsKnown(x)",
	Run:  run,
}

func run(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		if ast.IsGenerated(file) {
			continue
		}
		// && expressions that were already checked as part of a longer chain.
		checked := map[*ast.BinaryExpr]bool{}
		ast.Inspect(file, func(n ast.Node) bool {
			if and, ok := n.(*ast.BinaryExpr); ok && and.Op == token.LAND && !checked[and] {
				checkChain(pass, operands(and, checked))
			}
			return true
		})
	}
	return nil, nil
}

// operands returns the operands of a chain of && operators from left to right
// and marks every && of the chain as checked.
func operands(expr ast.Expr, checked map[*ast.BinaryExpr]bool) []ast.Expr {
	and, ok := ast.Unparen(expr).(*ast.BinaryExpr)
	if !ok || and.Op != token.LAND {
		return []ast.Expr{expr}
	}
	checked[and] = true
	return append(operands(and.X, checked), operands(and.Y, checked)...)
}

func checkChain(pass *analysis.Pass, chain []ast.Expr) {
	for i := 0; i+1 < len(chain); i++ {
		first, firstMethod := negatedCheck(chain[i])
		second, secondMethod := negatedCheck(chain[i+1])
		if first == nil || second == nil || firstMethod == secondMethod {
			continue
		}
		x := types.ExprString(first)
		if x != types.ExprString(second) || !isPlainRead(first) || !isFrameworkValue(pass, first) {
			continue
		}
		pass.Reportf(chain[i].Pos(), "use typeutils.IsKnown(%s) instead of !%s.%s() && !%s.%s()", x, x, firstMethod, x, secondMethod)
		i++ // the second operand belongs to this pair
	}
}

// negatedCheck returns x and the method name for !x.IsNull() and !x.IsUnknown().
func negatedCheck(expr ast.Expr) (ast.Expr, string) {
	not, ok := ast.Unparen(expr).(*ast.UnaryExpr)
	if !ok || not.Op != token.NOT {
		return nil, ""
	}
	call, ok := ast.Unparen(not.X).(*ast.CallExpr)
	if !ok || len(call.Args) != 0 {
		return nil, ""
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || (sel.Sel.Name != "IsNull" && sel.Sel.Name != "IsUnknown") {
		return nil, ""
	}
	return ast.Unparen(sel.X), sel.Sel.Name
}

// isPlainRead reports whether x only reads variables, fields and elements, so
// that evaluating it once or twice gives the same value. It also leaves out
// composite and type literals, which types.ExprString shortens: two different
// ones can have the same text.
func isPlainRead(x ast.Expr) bool {
	plain := true
	ast.Inspect(x, func(n ast.Node) bool {
		switch n := n.(type) {
		case nil, *ast.Ident, *ast.BasicLit, *ast.SelectorExpr, *ast.IndexExpr, *ast.ParenExpr,
			*ast.StarExpr, *ast.BinaryExpr, *ast.TypeAssertExpr:
		case *ast.UnaryExpr:
			plain = plain && n.Op != token.ARROW
		default:
			plain = false
		}
		return plain
	})
	return plain
}

// isFrameworkValue reports whether x implements attr.Value. The interface is
// taken from the parameter of x.Equal(attr.Value), so the analyzer does not
// need the Plugin Framework as a dependency.
func isFrameworkValue(pass *analysis.Pass, x ast.Expr) bool {
	t := pass.TypesInfo.TypeOf(x)
	if t == nil {
		return false
	}
	obj, _, _ := types.LookupFieldOrMethod(t, true, pass.Pkg, "Equal")
	equal, ok := obj.(*types.Func)
	if !ok {
		return false
	}
	params := equal.Signature().Params()
	if params.Len() != 1 {
		return false
	}
	param, ok := types.Unalias(params.At(0).Type()).(*types.Named)
	if !ok || param.Obj().Name() != "Value" || param.Obj().Pkg() == nil || param.Obj().Pkg().Path() != attrPkgPath {
		return false
	}
	value, ok := param.Underlying().(*types.Interface)
	return ok && types.Implements(t, value)
}
