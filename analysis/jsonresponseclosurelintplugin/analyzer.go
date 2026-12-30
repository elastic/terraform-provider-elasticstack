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

// Package jsonresponseclosurelint flags an unguarded &resp.JSON200.<Field>
// inside a function literal.
//
// A site is guarded when an earlier statement of a block enclosing it, within
// the innermost function literal, is `if <expr>.JSON200 == nil { ... }` whose
// body cannot fall through (return, panic, os.Exit, runtime.Goexit,
// log.Fatal*/Panic*, testing Fatal*/FailNow/Skip*, or continue/break inside a
// loop). Calls and variables are resolved through type information, so a
// shadowing variable or a local function named like one of these is not
// confused with the real one. A site lexically inside the then-body of
// `if <expr>.JSON200 != nil { ... }` is also accepted.
//
// Known limits, deliberately not detected: non-address dereferences
// (resp.JSON200.Items, *resp.JSON200), other typed bodies (JSON201, ...),
// `||` guards, else-exit guards, and a guard in an outer closure that
// precedes an inner closure capturing the response.
//
// Further limits: only `&<expr>.JSON200.<Field>` is matched, so deeper
// addresses such as `&resp.JSON200.Item.Sub.X` and `&resp.JSON200.Items[0]`
// are not flagged. `if resp.JSON200 != nil && cond { return &resp.JSON200.Item }`
// IS flagged (a false positive on a common safe form, because only a plain
// `!= nil` condition counts); prefer the early-return form or add a
// //nolint:jsonresponseclosurelint with a reason. Reassigning the response
// variable after the guard is not detected.
package jsonresponseclosurelint

import (
	"go/ast"
	"go/token"
	"go/types"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const bodyField = "JSON200"

var Analyzer = &analysis.Analyzer{
	Name: "jsonresponseclosurelint",
	Doc:  "flag an unguarded &resp.JSON200.<Field> inside a function literal",
	Run:  run,
}

func run(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		if ast.IsGenerated(file) {
			continue
		}
		var stack []ast.Node
		ast.Inspect(file, func(n ast.Node) bool {
			if n == nil {
				stack = stack[:len(stack)-1]
				return true
			}
			stack = append(stack, n)
			if site, ok := matchSite(pass, n); ok && !isGuarded(pass, stack, site) {
				if hasFuncLit(stack) {
					pass.Reportf(n.Pos(), "unguarded &%s.%s.%s in a closure: check `%s.%s == nil` and exit first",
						site.base, bodyField, site.field, site.base, bodyField)
				}
			}
			return true
		})
	}
	return nil, nil
}

type site struct {
	base  string // source text of <expr> in <expr>.JSON200.<Field>
	key   string // binding-aware identity of <expr>.JSON200, see exprKey
	field string
}

// matchSite recognises &<expr>.JSON200.<Field> where JSON200 is a pointer field.
func matchSite(pass *analysis.Pass, n ast.Node) (site, bool) {
	u, ok := n.(*ast.UnaryExpr)
	if !ok || u.Op != token.AND {
		return site{}, false
	}
	outer, ok := ast.Unparen(u.X).(*ast.SelectorExpr)
	if !ok {
		return site{}, false
	}
	inner, ok := outer.X.(*ast.SelectorExpr)
	if !ok || inner.Sel.Name != bodyField {
		return site{}, false
	}
	sel := pass.TypesInfo.Selections[inner]
	if sel == nil || sel.Kind() != types.FieldVal {
		return site{}, false
	}
	if _, isPtr := sel.Type().Underlying().(*types.Pointer); !isPtr {
		return site{}, false
	}
	return site{base: types.ExprString(inner.X), key: exprKey(pass, inner), field: outer.Sel.Name}, true
}

func hasFuncLit(stack []ast.Node) bool {
	return innermostFuncLit(stack) >= 0
}

func innermostFuncLit(stack []ast.Node) int {
	for i := len(stack) - 1; i >= 0; i-- {
		if _, ok := stack[i].(*ast.FuncLit); ok {
			return i
		}
	}
	return -1
}

// isGuarded reports whether the site (last element of stack) is protected by a
// dominating exiting guard, or lies inside an `if <expr>.JSON200 != nil` body.
func isGuarded(pass *analysis.Pass, stack []ast.Node, s site) bool {
	fl := innermostFuncLit(stack)
	if fl < 0 {
		return true // out of scope; the caller also checks hasFuncLit
	}
	target := s.key

	for i := fl + 1; i < len(stack)-1; i++ {
		// Then-body of `if <expr>.JSON200 != nil`.
		if ifs, ok := stack[i].(*ast.IfStmt); ok && stack[i+1] == ast.Node(ifs.Body) && isNilCompare(pass, ifs, token.NEQ, target) {
			return true
		}
		list := stmtList(stack[i])
		if list == nil {
			continue
		}
		for idx, st := range list {
			if ast.Node(st) != stack[i+1] {
				continue
			}
			for _, prev := range list[:idx] {
				if isExitingGuard(pass, prev, target, stack[fl+1:i+1]) {
					return true
				}
			}
			break
		}
	}
	return false
}

func stmtList(n ast.Node) []ast.Stmt {
	switch v := n.(type) {
	case *ast.BlockStmt:
		return v.List
	case *ast.CaseClause:
		return v.Body
	case *ast.CommClause:
		return v.Body
	}
	return nil
}

// isNilCompare matches a plain `<target> == nil` / `<target> != nil` condition.
func isNilCompare(pass *analysis.Pass, ifs *ast.IfStmt, op token.Token, target string) bool {
	be, ok := ast.Unparen(ifs.Cond).(*ast.BinaryExpr)
	if !ok || be.Op != op {
		return false
	}
	isNil := func(e ast.Expr) bool {
		id, ok := ast.Unparen(e).(*ast.Ident)
		return ok && id.Name == "nil"
	}
	return (exprKey(pass, be.X) == target && isNil(be.Y)) || (exprKey(pass, be.Y) == target && isNil(be.X))
}

// isExitingGuard reports whether st is `if <target> == nil { ...exit }`.
// enclosing holds the nodes from just inside the function literal down to and
// including the block that contains st, used to validate loop exits.
func isExitingGuard(pass *analysis.Pass, st ast.Stmt, target string, enclosing []ast.Node) bool {
	ifs, ok := st.(*ast.IfStmt)
	if !ok || !isNilCompare(pass, ifs, token.EQL, target) || len(ifs.Body.List) == 0 {
		return false
	}
	switch last := ifs.Body.List[len(ifs.Body.List)-1].(type) {
	case *ast.ReturnStmt:
		return true
	case *ast.ExprStmt:
		return isTerminatingCall(pass, last.X)
	case *ast.BranchStmt:
		switch last.Tok {
		case token.CONTINUE:
			return inLoop(enclosing, false)
		case token.BREAK:
			return inLoop(enclosing, true)
		}
	}
	return false
}

// inLoop reports whether the guard sits inside a loop. For break, the
// innermost breakable statement must be that loop (a break inside a switch or
// select only leaves the switch/select).
func inLoop(enclosing []ast.Node, isBreak bool) bool {
	for i := len(enclosing) - 1; i >= 0; i-- {
		switch enclosing[i].(type) {
		case *ast.ForStmt, *ast.RangeStmt:
			return true
		case *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt:
			if isBreak {
				return false
			}
		}
	}
	return false
}

// exprKey renders e like types.ExprString but qualifies every identifier with
// the position of the object it resolves to, so two variables with the same
// spelling (for example a loop variable shadowing an outer one) get different
// keys. Identifiers that do not resolve (nil, blank) keep their plain name.
func exprKey(pass *analysis.Pass, e ast.Expr) string {
	switch v := ast.Unparen(e).(type) {
	case *ast.Ident:
		if obj := pass.TypesInfo.ObjectOf(v); obj != nil && obj.Pos().IsValid() {
			return v.Name + "#" + strconv.Itoa(int(obj.Pos()))
		}
		return v.Name
	case *ast.SelectorExpr:
		return exprKey(pass, v.X) + "." + v.Sel.Name
	case *ast.StarExpr:
		return "*" + exprKey(pass, v.X)
	}
	return types.ExprString(e)
}

// isTerminatingCall reports whether e calls the panic builtin, runtime.Goexit,
// os.Exit, log.Fatal*/Panic*, or (*testing.common).Fatal*/FailNow/Skip*,
// resolved through type information so local look-alikes do not count.
func isTerminatingCall(pass *analysis.Pass, e ast.Expr) bool {
	call, ok := ast.Unparen(e).(*ast.CallExpr)
	if !ok {
		return false
	}
	var id *ast.Ident
	switch fn := ast.Unparen(call.Fun).(type) {
	case *ast.Ident:
		id = fn
	case *ast.SelectorExpr:
		id = fn.Sel
	default:
		return false
	}
	switch obj := pass.TypesInfo.ObjectOf(id).(type) {
	case *types.Builtin:
		return obj.Name() == "panic"
	case *types.Func:
		if obj.Pkg() == nil {
			return false
		}
		name := obj.Name()
		switch obj.Pkg().Path() {
		case "os":
			return name == "Exit"
		case "runtime":
			return name == "Goexit"
		case "log":
			return strings.HasPrefix(name, "Fatal") || strings.HasPrefix(name, "Panic")
		case "testing":
			return name == "FailNow" || name == "SkipNow" || strings.HasPrefix(name, "Fatal") || name == "Skip" || name == "Skipf"
		}
	}
	return false
}
