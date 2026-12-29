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
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path"
	"sort"
	"strings"
)

const (
	// MaxUnitPackages and MaxAcceptancePackages cap the packages one proof run executes.
	MaxUnitPackages       = 6
	MaxAcceptancePackages = 3
)

// TestRef identifies a selected test function by package directory (slash
// separated, relative to the repository root, "." for the root) and name.
type TestRef struct {
	Dir        string `json:"dir"`
	Name       string `json:"name"`
	Acceptance bool   `json:"acceptance,omitempty"`
}

// Selection is the set of Test functions a PR adds or changes.
type Selection struct {
	// Module is the Go module path, used to map `go test -json` package import
	// paths back to directories.
	Module string    `json:"module"`
	Tests  []TestRef `json:"tests"`
}

// Unit returns the selected non-acceptance tests.
func (s Selection) Unit() []TestRef { return s.filter(false) }

// Acceptance returns the selected TestAcc* tests.
func (s Selection) Acceptance() []TestRef { return s.filter(true) }

func (s Selection) filter(acc bool) []TestRef {
	var out []TestRef
	for _, tr := range s.Tests {
		if tr.Acceptance == acc {
			out = append(out, tr)
		}
	}
	return out
}

// RunRegex returns an anchored go test -run expression matching the selected names.
func (s Selection) RunRegex(acc bool) string {
	set := map[string]struct{}{}
	for _, tr := range s.filter(acc) {
		set[tr.Name] = struct{}{}
	}
	names := make([]string, 0, len(set))
	for n := range set {
		names = append(names, n)
	}
	sort.Strings(names)
	return "^(" + strings.Join(names, "|") + ")$"
}

// Packages returns the sorted go test package arguments (./dir) of the selected tests.
func (s Selection) Packages(acc bool) []string {
	set := map[string]struct{}{}
	for _, tr := range s.filter(acc) {
		set[tr.Dir] = struct{}{}
	}
	dirs := make([]string, 0, len(set))
	for d := range set {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)
	pkgs := make([]string, len(dirs))
	for i, d := range dirs {
		if d == "." {
			pkgs[i] = "."
		} else {
			pkgs[i] = "./" + d
		}
	}
	return pkgs
}

// CheckCaps fails when more than maxUnit unit or maxAcc acceptance packages are selected.
func (s Selection) CheckCaps(maxUnit, maxAcc int) error {
	if n := len(s.Packages(false)); n > maxUnit {
		return fmt.Errorf("the PR changes tests in %d unit packages (cap %d); %s", n, maxUnit, LabelRemedy)
	}
	if n := len(s.Packages(true)); n > maxAcc {
		return fmt.Errorf("the PR changes tests in %d acceptance packages (cap %d); %s", n, maxAcc, LabelRemedy)
	}
	return nil
}

// LoadSelection reads a selection written by `select --out`.
func LoadSelection(file string) (Selection, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return Selection{}, fmt.Errorf("read selection: %w", err)
	}
	var sel Selection
	if err := json.Unmarshal(data, &sel); err != nil {
		return Selection{}, fmt.Errorf("parse selection %s: %w", file, err)
	}
	return sel, nil
}

func git(repo string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = repo
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

// changedFile is one entry of `git diff --name-status --no-renames -z`.
type changedFile struct {
	Status string // single letter: A, M, D, T
	Path   string
}

func changedFiles(repo, base, head string) ([]changedFile, error) {
	out, err := git(repo, "diff", "--name-status", "--no-renames", "-z", base+".."+head)
	if err != nil {
		return nil, err
	}
	parts := strings.Split(string(out), "\x00")
	var files []changedFile
	for i := 0; i+1 < len(parts); i += 2 {
		files = append(files, changedFile{Status: parts[i], Path: parts[i+1]})
	}
	return files, nil
}

func isTestFile(p string) bool {
	if strings.HasSuffix(p, "_test.go") {
		return true
	}
	return slicesContains(strings.Split(p, "/"), "testdata")
}

func slicesContains(items []string, want string) bool {
	for _, it := range items {
		if it == want {
			return true
		}
	}
	return false
}

// Select returns the Test functions that are added, or have a changed line in
// their declaration range, in the _test.go files changed between base and head.
func Select(repo, base, head string) (Selection, error) {
	mod, err := git(repo, "show", head+":go.mod")
	if err != nil {
		return Selection{}, err
	}
	sel := Selection{Module: modulePath(string(mod))}

	files, err := changedFiles(repo, base, head)
	if err != nil {
		return Selection{}, err
	}
	seen := map[TestRef]struct{}{}
	for _, f := range files {
		if f.Status == "D" || !strings.HasSuffix(f.Path, "_test.go") {
			continue
		}
		src, err := git(repo, "show", head+":"+f.Path)
		if err != nil {
			return Selection{}, err
		}
		diff, err := git(repo, "diff", "-U0", "--no-renames", "--no-color", "--no-ext-diff", base+".."+head, "--", ":(literal)"+f.Path)
		if err != nil {
			return Selection{}, err
		}
		hunks := parseHunks(string(diff))
		names, err := changedTestFuncs(f.Path, src, hunks)
		if err != nil {
			return Selection{}, err
		}
		dir := path.Dir(f.Path)
		for _, n := range names {
			ref := TestRef{Dir: dir, Name: n, Acceptance: strings.HasPrefix(n, "TestAcc")}
			if _, dup := seen[ref]; !dup {
				seen[ref] = struct{}{}
				sel.Tests = append(sel.Tests, ref)
			}
		}
	}
	sort.Slice(sel.Tests, func(i, j int) bool {
		a, b := sel.Tests[i], sel.Tests[j]
		if a.Dir != b.Dir {
			return a.Dir < b.Dir
		}
		return a.Name < b.Name
	})
	return sel, nil
}

func modulePath(goMod string) string {
	for line := range strings.SplitSeq(goMod, "\n") {
		line = strings.TrimSpace(line)
		if rest, ok := strings.CutPrefix(line, "module "); ok {
			return strings.Trim(strings.TrimSpace(rest), `"`)
		}
	}
	return ""
}

func marshalSelection(sel Selection) ([]byte, error) {
	return json.MarshalIndent(sel, "", "  ")
}
