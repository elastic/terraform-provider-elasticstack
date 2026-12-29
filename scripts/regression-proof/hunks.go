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
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// hunk is the new-side range of one `git diff -U0` hunk. A zero Count is a
// pure deletion located after line Start.
type hunk struct {
	Start, Count int
}

var hunkHeader = regexp.MustCompile(`^@@ -\d+(?:,\d+)? \+(\d+)(?:,(\d+))? @@`)

func parseHunks(diff string) []hunk {
	var hunks []hunk
	for line := range strings.SplitSeq(diff, "\n") {
		m := hunkHeader.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		start, _ := strconv.Atoi(m[1])
		count := 1
		if m[2] != "" {
			count, _ = strconv.Atoi(m[2])
		}
		hunks = append(hunks, hunk{Start: start, Count: count})
	}
	return hunks
}

type declRange struct {
	start, end int // inclusive, 1-based, including the doc comment
	testName   string
}

// changedTestFuncs maps each changed line of the post-image src to its
// enclosing top-level declaration and returns the names of the Test functions
// among them.
func changedTestFuncs(filename string, src []byte, hunks []hunk) ([]string, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filename, src, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", filename, err)
	}
	var decls []declRange
	for _, d := range f.Decls {
		start := d.Pos()
		var doc *ast.CommentGroup
		var name string
		switch d := d.(type) {
		case *ast.FuncDecl:
			doc = d.Doc
			if isTestFunc(d) {
				name = d.Name.Name
			}
		case *ast.GenDecl:
			doc = d.Doc
		}
		if doc != nil {
			start = doc.Pos()
		}
		decls = append(decls, declRange{
			start:    fset.Position(start).Line,
			end:      fset.Position(d.End()).Line,
			testName: name,
		})
	}

	selected := map[string]struct{}{}
	var out []string
	pick := func(d declRange) {
		if d.testName == "" {
			return
		}
		if _, ok := selected[d.testName]; !ok {
			selected[d.testName] = struct{}{}
			out = append(out, d.testName)
		}
	}
	for _, h := range hunks {
		for _, d := range decls {
			if h.Count > 0 {
				// Changed lines Start..Start+Count-1 overlap the declaration.
				if h.Start <= d.end && h.Start+h.Count-1 >= d.start {
					pick(d)
				}
				continue
			}
			// Pure deletion after line Start: inside only when both
			// neighbouring lines belong to the declaration.
			if d.start <= h.Start && h.Start < d.end {
				pick(d)
			}
		}
	}
	return out, nil
}

// isTestFunc reports whether d is a top-level `func TestXxx(t *testing.T)`
// other than TestMain.
func isTestFunc(d *ast.FuncDecl) bool {
	name := d.Name.Name
	if d.Recv != nil || d.Type.TypeParams != nil || !strings.HasPrefix(name, "Test") || name == "TestMain" {
		return false
	}
	if rest := name[len("Test"):]; rest != "" {
		r, _ := utf8.DecodeRuneInString(rest)
		if unicode.IsLower(r) {
			return false
		}
	}
	params := d.Type.Params.List
	if len(params) != 1 || len(params[0].Names) > 1 {
		return false
	}
	star, ok := params[0].Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "T"
}
