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
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// revertFixture builds a base commit and a PR head touching every kind of path.
func revertFixture(t *testing.T) (r *gitRepo, base, head string) {
	t.Helper()
	r = newGitRepo(t)
	r.write(map[string]string{
		"go.mod":                   goMod,
		"go.sum":                   "sum-base\n",
		"internal/create.go":       "package internal // base\n",
		"internal/old.go":          "package internal // old\n",
		"internal/acc_test.go":     "package internal // base test\n",
		"internal/testdata/cfg.tf": "base fixture\n",
		"internal/acctest/help.go": "package acctest // base\n",
		"gen/api.gen.go":           "package gen // base\n",
		"my dir/naïve file.go":     "package x // base\n",
		"old dir/renamed.go":       "package x // renamed base\n",
		"star/[glob]*.go":          "package x // base glob\n",
		"star/g_x_test.go":         "package x // base test\n",
		"internal/unchanged.go":    "package internal // untouched\n",
	})
	base = r.commit("base")

	r.write(map[string]string{
		"go.mod":                   goMod + "// head\n",
		"go.sum":                   "sum-head\n",
		"internal/create.go":       "package internal // head\n",
		"internal/new_helper.go":   "package internal // added\n",
		"internal/acc_test.go":     "package internal // head test\n",
		"internal/testdata/cfg.tf": "head fixture\n",
		"internal/testdata/new.tf": "new fixture\n",
		"internal/acctest/help.go": "package acctest // head\n",
		"gen/api.gen.go":           "package gen // head\n",
		"my dir/naïve file.go":     "package x // head\n",
		"new dir/renamed.go":       "package x // renamed base\n",
		"star/[glob]*.go":          "package x // head glob\n",
		"star/g_x_test.go":         "package x // head test\n",
	})
	r.remove("internal/old.go", "old dir/renamed.go")
	head = r.commit("head")
	return r, base, head
}

func TestRevert_restoresNonTestFilesToBase(t *testing.T) {
	r, base, head := revertFixture(t)

	reverted, err := Revert(r.dir, base, head)
	require.NoError(t, err)
	assert.NotEmpty(t, reverted)

	read := func(name string) string {
		v, ok := r.read(name)
		require.True(t, ok, name)
		return v
	}
	assert.Equal(t, "package internal // base\n", read("internal/create.go"))
	assert.Equal(t, "package internal // old\n", read("internal/old.go"), "deleted file comes back")
	_, exists := r.read("internal/new_helper.go")
	assert.False(t, exists, "added file is removed")
	_, exists = r.read("new dir/renamed.go")
	assert.False(t, exists, "rename target is removed")
	assert.Equal(t, "package x // renamed base\n", read("old dir/renamed.go"), "rename source comes back")

	assert.Equal(t, "package internal // head test\n", read("internal/acc_test.go"), "test file stays at head")
	assert.Equal(t, "head fixture\n", read("internal/testdata/cfg.tf"), "fixture stays at head")
	assert.Equal(t, "new fixture\n", read("internal/testdata/new.tf"), "added fixture stays")

	assert.Equal(t, "package acctest // base\n", read("internal/acctest/help.go"), "acctest is reverted")
	assert.Equal(t, goMod, read("go.mod"), "go.mod is reverted")
	assert.Equal(t, "sum-base\n", read("go.sum"), "go.sum is reverted")
	assert.Equal(t, "package gen // base\n", read("gen/api.gen.go"), "generated code is reverted")
	assert.Equal(t, "package x // base\n", read("my dir/naïve file.go"), "odd names are reverted")
	assert.Equal(t, "package x // base glob\n", read("star/[glob]*.go"), "glob characters are literal")
	assert.Equal(t, "package x // head test\n", read("star/g_x_test.go"), "a glob-matching sibling test file stays at head")
}

func TestRestore_resetsTreeToHead(t *testing.T) {
	r, base, head := revertFixture(t)
	_, err := Revert(r.dir, base, head)
	require.NoError(t, err)
	// Stray untracked, non-ignored files must go; ignored files (.env) stay.
	r.write(map[string]string{"internal/stray.go": "stray\n", ".gitignore": ".env\n"})
	r.write(map[string]string{".env": "STACK_VERSION=9.6.0\n"})

	require.NoError(t, Restore(r.dir, head))

	assert.Empty(t, r.git("diff", "--stat", head), "tracked files equal head")
	_, exists := r.read("internal/stray.go")
	assert.False(t, exists, "untracked files are cleaned")
	_, exists = r.read("internal/new_helper.go")
	assert.True(t, exists, "files the revert removed come back")
	_, exists = r.read("internal/old.go")
	assert.False(t, exists, "files the PR deleted stay deleted")
	env, exists := r.read(".env")
	assert.True(t, exists, "ignored files survive git clean -fd")
	assert.Equal(t, "STACK_VERSION=9.6.0\n", env)
}

func TestRestore_restoredTreeEqualsHeadTree(t *testing.T) {
	r, base, head := revertFixture(t)
	_, err := Revert(r.dir, base, head)
	require.NoError(t, err)
	require.NoError(t, Restore(r.dir, head))

	r.git("add", "-A")
	assert.Equal(t, r.git("rev-parse", head+"^{tree}"), r.git("write-tree"))
}

func TestRevertRestoreCommands(t *testing.T) {
	t.Setenv("GITHUB_ACTIONS", "true")
	r, base, head := revertFixture(t)
	var stdout, stderr strings.Builder
	require.NoError(t, run([]string{"revert", "--repo", r.dir, "--base", base, "--head", head}, &stdout, &stderr))
	assert.Contains(t, stdout.String(), "internal/create.go")
	require.NoError(t, run([]string{"restore", "--repo", r.dir, "--head", head}, io.Discard, io.Discard))
	assert.Empty(t, r.git("diff", "--stat", head))

	err := run([]string{"revert", "--repo", r.dir}, io.Discard, io.Discard)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--base")
}

func TestIsTestFile(t *testing.T) {
	for p, want := range map[string]bool{
		"a/b_test.go":              true,
		"a/testdata/x.tf":          true,
		"a/testdata/deep/y.json":   true,
		"a/mytestdata/x.tf":        false,
		"a/b.go":                   false,
		"internal/acctest/help.go": false,
		"go.mod":                   false,
		"testdata/root.txt":        true,
	} {
		assert.Equal(t, want, isTestFile(p), p)
	}
}

func TestDestructiveCommandsRefuseOutsideGitHubActions(t *testing.T) {
	t.Setenv("GITHUB_ACTIONS", "")
	r, base, head := revertFixture(t)
	before := r.git("status", "--porcelain")

	err := run([]string{"revert", "--repo", r.dir, "--base", base, "--head", head}, io.Discard, io.Discard)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--force")
	err = run([]string{"restore", "--repo", r.dir, "--head", head}, io.Discard, io.Discard)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--force")
	assert.Equal(t, before, r.git("status", "--porcelain"), "refusal leaves the tree untouched")
	read, _ := r.read("internal/create.go")
	assert.Equal(t, "package internal // head\n", read)

	// Any value other than "true" still refuses.
	t.Setenv("GITHUB_ACTIONS", "false")
	require.Error(t, run([]string{"revert", "--repo", r.dir, "--base", base, "--head", head}, io.Discard, io.Discard))

	// --force opts in outside Actions.
	require.NoError(t, run([]string{"revert", "--force", "--repo", r.dir, "--base", base, "--head", head}, io.Discard, io.Discard))
	require.NoError(t, run([]string{"restore", "--force", "--repo", r.dir, "--head", head}, io.Discard, io.Discard))
}

func TestRestoreRequiresExplicitHead(t *testing.T) {
	t.Setenv("GITHUB_ACTIONS", "true")
	r, _, _ := revertFixture(t)
	err := run([]string{"restore", "--repo", r.dir}, io.Discard, io.Discard)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--head")
}
