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
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const goMod = "module example.com/m\n\ngo 1.27\n"

// testFile renders a Go test file with the given top-level declarations.
func testFile(pkg string, decls ...string) string {
	return "package " + pkg + "\n\nimport \"testing\"\n\n" + strings.Join(decls, "\n\n") + "\n"
}

func fn(name, body string) string {
	return fmt.Sprintf("func %s(t *testing.T) {\n\t%s\n}", name, body)
}

func selectNames(t *testing.T, r *gitRepo, base, head string) Selection {
	t.Helper()
	sel, err := Select(r.dir, base, head)
	require.NoError(t, err)
	return sel
}

func names(tests []TestRef) []string {
	out := make([]string, 0, len(tests))
	for _, tc := range tests {
		out = append(out, tc.Dir+":"+tc.Name)
	}
	return out
}

func TestSelect_newFunctionAndChangedBody(t *testing.T) {
	r := newGitRepo(t)
	r.write(map[string]string{
		"go.mod":        goMod,
		"a/a_test.go":   testFile("a", fn("TestFoo", "_ = 1"), fn("TestUntouched", "_ = 2")),
		"a/acc_test.go": testFile("a", fn("TestAccBase", "_ = 1")),
	})
	base := r.commit("base")
	r.write(map[string]string{
		"a/a_test.go":   testFile("a", fn("TestFoo", "_ = 100"), fn("TestUntouched", "_ = 2")),
		"a/acc_test.go": testFile("a", fn("TestAccBase", "_ = 1"), fn("TestAccFoo_regression", "_ = 1")),
	})
	head := r.commit("head")

	sel := selectNames(t, r, base, head)
	assert.Equal(t, "example.com/m", sel.Module)
	assert.Equal(t, []string{"a:TestFoo"}, names(sel.Unit()))
	assert.Equal(t, []string{"a:TestAccFoo_regression"}, names(sel.Acceptance()))
}

func TestSelect_helperHunkAfterUnchangedTestSelectsNothing(t *testing.T) {
	r := newGitRepo(t)
	helper := func(v string) string { return "func helper() int {\n\treturn " + v + "\n}" }
	r.write(map[string]string{
		"go.mod":      goMod,
		"a/a_test.go": testFile("a", fn("TestBar", "_ = helper()"), helper("1")),
	})
	base := r.commit("base")
	r.write(map[string]string{"a/a_test.go": testFile("a", fn("TestBar", "_ = helper()"), helper("2"))})
	head := r.commit("head")

	sel := selectNames(t, r, base, head)
	assert.Empty(t, sel.Tests)
}

func TestSelect_testdataOnlyChangeSelectsNothing(t *testing.T) {
	r := newGitRepo(t)
	r.write(map[string]string{
		"go.mod":                goMod,
		"a/a_test.go":           testFile("a", fn("TestAccFoo", "_ = 1")),
		"a/testdata/config.tf":  "resource \"x\" \"y\" {}\n",
		"a/testdata/other/b.tf": "b\n",
	})
	base := r.commit("base")
	r.write(map[string]string{"a/testdata/config.tf": "resource \"x\" \"y\" { z = 1 }\n"})
	head := r.commit("head")

	assert.Empty(t, selectNames(t, r, base, head).Tests)
}

func TestSelect_testMainIsIgnored(t *testing.T) {
	r := newGitRepo(t)
	mainFn := func(v string) string {
		return "func TestMain(m *testing.M) {\n\t_ = " + v + "\n\tm.Run()\n}"
	}
	r.write(map[string]string{"go.mod": goMod, "a/a_test.go": testFile("a", mainFn("1"))})
	base := r.commit("base")
	r.write(map[string]string{"a/a_test.go": testFile("a", mainFn("2"))})
	head := r.commit("head")

	assert.Empty(t, selectNames(t, r, base, head).Tests)
}

func TestSelect_pureDeletionInsideTestSelectsIt(t *testing.T) {
	r := newGitRepo(t)
	r.write(map[string]string{
		"go.mod": goMod,
		"a/a_test.go": testFile("a",
			fn("TestAbove", "_ = 1"),
			"func TestBaz(t *testing.T) {\n\t_ = 1\n\t_ = 2\n\t_ = 3\n}",
			fn("TestBelow", "_ = 1")),
	})
	base := r.commit("base")
	r.write(map[string]string{
		"a/a_test.go": testFile("a",
			fn("TestAbove", "_ = 1"),
			"func TestBaz(t *testing.T) {\n\t_ = 1\n\t_ = 3\n}",
			fn("TestBelow", "_ = 1")),
	})
	head := r.commit("head")

	assert.Equal(t, []string{"a:TestBaz"}, names(selectNames(t, r, base, head).Tests))
}

func TestSelect_pureDeletionBetweenDeclarationsSelectsNothing(t *testing.T) {
	r := newGitRepo(t)
	r.write(map[string]string{
		"go.mod": goMod,
		"a/a_test.go": testFile("a",
			fn("TestAbove", "_ = 1"),
			"// stray comment\n// another",
			fn("TestBelow", "_ = 1")),
	})
	base := r.commit("base")
	r.write(map[string]string{
		"a/a_test.go": testFile("a",
			fn("TestAbove", "_ = 1"),
			"// stray comment",
			fn("TestBelow", "_ = 1")),
	})
	head := r.commit("head")

	assert.Empty(t, selectNames(t, r, base, head).Tests)
}

func TestSelect_packageLevelVarSelectsNoTest(t *testing.T) {
	r := newGitRepo(t)
	table := func(v string) string { return "var cases = []int{" + v + "}" }
	r.write(map[string]string{
		"go.mod":      goMod,
		"a/a_test.go": testFile("a", table("1"), fn("TestUsesTable", "_ = cases")),
	})
	base := r.commit("base")
	r.write(map[string]string{"a/a_test.go": testFile("a", table("1, 2"), fn("TestUsesTable", "_ = cases"))})
	head := r.commit("head")

	assert.Empty(t, selectNames(t, r, base, head).Tests)
}

func TestSelect_sameNameInTwoPackages(t *testing.T) {
	r := newGitRepo(t)
	r.write(map[string]string{
		"go.mod":      goMod,
		"a/a_test.go": testFile("a", fn("TestFoo", "_ = 1")),
		"b/b_test.go": testFile("b", fn("TestFoo", "_ = 1")),
	})
	base := r.commit("base")
	r.write(map[string]string{"a/a_test.go": testFile("a", fn("TestFoo", "_ = 2"))})
	head := r.commit("head")

	assert.Equal(t, []string{"a:TestFoo"}, names(selectNames(t, r, base, head).Tests))
}

func TestSelect_renamedFunctionSelectsNewName(t *testing.T) {
	r := newGitRepo(t)
	r.write(map[string]string{"go.mod": goMod, "a/a_test.go": testFile("a", fn("TestOld", "_ = 1"))})
	base := r.commit("base")
	r.write(map[string]string{"a/a_test.go": testFile("a", fn("TestNew", "_ = 1"))})
	head := r.commit("head")

	assert.Equal(t, []string{"a:TestNew"}, names(selectNames(t, r, base, head).Tests))
}

func TestSelect_deletedFunctionSelectsNothing(t *testing.T) {
	r := newGitRepo(t)
	r.write(map[string]string{
		"go.mod":      goMod,
		"a/a_test.go": testFile("a", fn("TestKeep", "_ = 1"), fn("TestGone", "_ = 1")),
	})
	base := r.commit("base")
	r.write(map[string]string{"a/a_test.go": testFile("a", fn("TestKeep", "_ = 1"))})
	head := r.commit("head")

	assert.Empty(t, selectNames(t, r, base, head).Tests)
}

func TestSelect_subtestOnlyChangeSelectsParent(t *testing.T) {
	r := newGitRepo(t)
	withSub := func(v string) string {
		return "func TestParent(t *testing.T) {\n\tt.Run(\"sub\", func(t *testing.T) {\n\t\t_ = " + v + "\n\t})\n}"
	}
	r.write(map[string]string{"go.mod": goMod, "a/a_test.go": testFile("a", withSub("1"))})
	base := r.commit("base")
	r.write(map[string]string{"a/a_test.go": testFile("a", withSub("2"))})
	head := r.commit("head")

	assert.Equal(t, []string{"a:TestParent"}, names(selectNames(t, r, base, head).Tests))
}

func TestSelect_addedFileSelectsAllTests(t *testing.T) {
	r := newGitRepo(t)
	r.write(map[string]string{"go.mod": goMod, "README.md": "x\n"})
	base := r.commit("base")
	r.write(map[string]string{
		"internal/pkg/new_test.go": testFile("pkg", fn("TestOne", "_ = 1"), fn("TestAccTwo", "_ = 1"), "func helper() {}"),
	})
	head := r.commit("head")

	sel := selectNames(t, r, base, head)
	assert.Equal(t, []string{"internal/pkg:TestOne"}, names(sel.Unit()))
	assert.Equal(t, []string{"internal/pkg:TestAccTwo"}, names(sel.Acceptance()))
}

func TestSelect_rootPackageAndNonTestFunctions(t *testing.T) {
	r := newGitRepo(t)
	r.write(map[string]string{"go.mod": goMod})
	base := r.commit("base")
	r.write(map[string]string{
		"root_test.go": testFile("m",
			fn("TestRoot", "_ = 1"),
			"func Testlower(t *testing.T) {}",
			"func TestWrongSig(t *testing.B) {}",
			"func BenchmarkX(b *testing.B) {}"),
		"prod.go": "package m\n",
	})
	head := r.commit("head")

	assert.Equal(t, []string{".:TestRoot"}, names(selectNames(t, r, base, head).Tests))
}

func TestSelect_docCommentChangeSelectsTest(t *testing.T) {
	r := newGitRepo(t)
	with := func(c string) string { return c + "\n" + fn("TestDoc", "_ = 1") }
	r.write(map[string]string{"go.mod": goMod, "a/a_test.go": testFile("a", with("// old"))})
	base := r.commit("base")
	r.write(map[string]string{"a/a_test.go": testFile("a", with("// new"))})
	head := r.commit("head")

	assert.Equal(t, []string{"a:TestDoc"}, names(selectNames(t, r, base, head).Tests))
}

func TestSelect_deletedTestFileIsSkipped(t *testing.T) {
	r := newGitRepo(t)
	r.write(map[string]string{"go.mod": goMod, "a/a_test.go": testFile("a", fn("TestX", "_ = 1"))})
	base := r.commit("base")
	r.remove("a/a_test.go")
	head := r.commit("head")

	assert.Empty(t, selectNames(t, r, base, head).Tests)
}

func TestSelect_oddFileNames(t *testing.T) {
	r := newGitRepo(t)
	r.write(map[string]string{"go.mod": goMod, "dir with space/é_test.go": testFile("x", fn("TestOdd", "_ = 1"))})
	base := r.commit("base")
	r.write(map[string]string{"dir with space/é_test.go": testFile("x", fn("TestOdd", "_ = 2"))})
	head := r.commit("head")

	assert.Equal(t, []string{"dir with space:TestOdd"}, names(selectNames(t, r, base, head).Tests))
}

func TestSelect_packageCap(t *testing.T) {
	build := func(unit, acc int) (*gitRepo, string, string) {
		r := newGitRepo(t)
		r.write(map[string]string{"go.mod": goMod})
		base := r.commit("base")
		files := map[string]string{}
		for i := range unit {
			files[fmt.Sprintf("u%d/u_test.go", i)] = testFile("u", fn("TestU", "_ = 1"))
		}
		for i := range acc {
			files[fmt.Sprintf("a%d/a_test.go", i)] = testFile("a", fn("TestAccA", "_ = 1"))
		}
		r.write(files)
		return r, base, r.commit("head")
	}

	t.Run("at the cap passes", func(t *testing.T) {
		r, base, head := build(6, 3)
		sel, err := Select(r.dir, base, head)
		require.NoError(t, err)
		require.NoError(t, sel.CheckCaps(MaxUnitPackages, MaxAcceptancePackages))
	})
	t.Run("7 unit packages fail", func(t *testing.T) {
		r, base, head := build(7, 0)
		sel, err := Select(r.dir, base, head)
		require.NoError(t, err)
		err = sel.CheckCaps(MaxUnitPackages, MaxAcceptancePackages)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "skip-regression-proof")
		assert.Contains(t, err.Error(), "7 unit")
	})
	t.Run("4 acceptance packages fail", func(t *testing.T) {
		r, base, head := build(0, 4)
		sel, err := Select(r.dir, base, head)
		require.NoError(t, err)
		err = sel.CheckCaps(MaxUnitPackages, MaxAcceptancePackages)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "skip-regression-proof")
		assert.Contains(t, err.Error(), "4 acceptance")
	})
}

func TestSelection_runRegexAndPackages(t *testing.T) {
	sel := Selection{Module: "example.com/m", Tests: []TestRef{
		{Dir: "b", Name: "TestB"},
		{Dir: "a", Name: "TestA"},
		{Dir: "a", Name: "TestA2"},
		{Dir: ".", Name: "TestRoot"},
		{Dir: "a", Name: "TestAccX", Acceptance: true},
	}}
	assert.Equal(t, "^(TestA|TestA2|TestB|TestRoot)$", sel.RunRegex(false))
	assert.Equal(t, "^(TestAccX)$", sel.RunRegex(true))
	assert.Equal(t, []string{".", "./a", "./b"}, sel.Packages(false))
	assert.Equal(t, []string{"./a"}, sel.Packages(true))
}

func TestRunSelect_writesOutputsAndFailsOnEmpty(t *testing.T) {
	r := newGitRepo(t)
	r.write(map[string]string{"go.mod": goMod, "a/a_test.go": testFile("a", fn("TestFoo", "_ = 1"))})
	base := r.commit("base")
	r.write(map[string]string{
		"a/a_test.go":     testFile("a", fn("TestFoo", "_ = 2")),
		"a/acc_test.go":   testFile("a", fn("TestAccFoo", "_ = 1")),
		"a/testdata/x.tf": "x\n",
	})
	head := r.commit("head")

	out := filepath.Join(t.TempDir(), "out")
	t.Setenv("GITHUB_OUTPUT", out)
	selPath := filepath.Join(t.TempDir(), "selection.json")
	var stdout, stderr strings.Builder
	err := run([]string{"select", "--repo", r.dir, "--base", base, "--head", head, "--out", selPath}, &stdout, &stderr)
	require.NoError(t, err)

	got := parseGitHubOutput(t, out)
	assert.Equal(t, "true", got["has_unit"])
	assert.Equal(t, "true", got["has_acc"])
	assert.Equal(t, "^(TestFoo)$", got["unit_run"])
	assert.Equal(t, "./a", got["unit_packages"])
	assert.Equal(t, "^(TestAccFoo)$", got["acc_run"])
	assert.Equal(t, "./a", got["acc_packages"])

	loaded, err := LoadSelection(selPath)
	require.NoError(t, err)
	assert.Len(t, loaded.Tests, 2)

	// A testdata-only change fails and names the label.
	r.write(map[string]string{"a/testdata/x.tf": "y\n"})
	head2 := r.commit("fixture only")
	err = run([]string{"select", "--repo", r.dir, "--base", head, "--head", head2, "--out", selPath}, &stdout, &stderr)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no Test function")
	assert.Contains(t, err.Error(), "skip-regression-proof")
}

func TestRunSelect_requiresBase(t *testing.T) {
	var stdout, stderr strings.Builder
	err := run([]string{"select"}, &stdout, &stderr)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--base")
}

func parseGitHubOutput(t *testing.T, path string) map[string]string {
	t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	out := map[string]string{}
	for line := range strings.SplitSeq(string(raw), "\n") {
		if line == "" {
			continue
		}
		name, value, ok := strings.Cut(line, "=")
		require.True(t, ok, "invalid GITHUB_OUTPUT line %q", line)
		out[name] = value
	}
	return out
}
