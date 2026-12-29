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
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// Event is one `go test -json` event.
type Event struct {
	Action      string `json:"Action"`
	Package     string `json:"Package"`
	Test        string `json:"Test"`
	Output      string `json:"Output"`
	FailedBuild string `json:"FailedBuild"`
	ImportPath  string `json:"ImportPath"`
}

// Kind is the outcome of classifying one phase.
type Kind string

const (
	// KindOK means the phase satisfied its criteria.
	KindOK Kind = "ok"
	// KindBuildFailure means a package failed to build (reverted phase).
	KindBuildFailure Kind = "build-failure"
	// KindInconclusive means a killed process, timeout or wrapper expiry hides the result.
	KindInconclusive Kind = "inconclusive"
	// KindNoFailure means no selected test failed at runtime on the reverted tree.
	KindNoFailure Kind = "no-runtime-failure"
	// KindHeadNotPassing means a selected test did not pass on the head tree.
	KindHeadNotPassing Kind = "head-not-passing"
)

// Result is the classification of one phase.
type Result struct {
	Kind Kind
	// Message is the failure message (empty for KindOK).
	Message string
	// Attributed lists the selected tests attributed a runtime failure (reverted phase).
	Attributed []string
}

var (
	setupFailedLine = regexp.MustCompile(`^FAIL\s+\S+\s+\[(?:setup|build) failed\]`)
	panicLine       = regexp.MustCompile(`^panic: `)
	timeoutPanic    = regexp.MustCompile(`^panic: test timed out`)
)

const (
	actionFail    = "fail"
	actionPass    = "pass"
	actionSkip    = "skip"
	phaseReverted = "reverted"
	phaseHead     = "head"
)

// wrapperExpired reports the exit codes of `timeout -k`: 124 (TERM after the
// budget), 137 (SIGKILL) and 143 (SIGTERM).
func wrapperExpired(code int) bool {
	return code == 124 || code == 137 || code == 143
}

// ParseEvents reads `go test -json` output. Lines that are not JSON are
// ignored, except `FAIL <pkg> [setup failed]` / `[build failed]` text lines,
// which become build-fail events.
func ParseEvents(r io.Reader) ([]Event, error) {
	br := bufio.NewReaderSize(r, 1<<20)
	var events []Event
	for {
		line, err := br.ReadString('\n')
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			var ev Event
			switch jerr := json.Unmarshal([]byte(trimmed), &ev); {
			case jerr == nil:
				events = append(events, ev)
			case setupFailedLine.MatchString(trimmed):
				events = append(events, Event{Action: "build-fail", ImportPath: trimmed})
			}
		}
		if errors.Is(err, io.EOF) {
			return events, nil
		}
		if err != nil {
			return nil, err
		}
	}
}

type testState struct {
	run      bool
	terminal string // pass, fail, skip or empty
}

type pkgState struct {
	tests       map[string]*testState
	panic       bool // a `panic:` line other than a go test timeout
	terminal    string
	failedBuild bool
}

// phaseState is the per-package view of a phase's events.
type phaseState struct {
	pkgs      map[string]*pkgState
	buildFail []string
}

func (ps *phaseState) pkg(name string) *pkgState {
	p, ok := ps.pkgs[name]
	if !ok {
		p = &pkgState{tests: map[string]*testState{}}
		ps.pkgs[name] = p
	}
	return p
}

func buildState(module string, events []Event) *phaseState {
	ps := &phaseState{pkgs: map[string]*pkgState{}}
	addBuildFail := func(s string) {
		if slices.Contains(ps.buildFail, s) {
			return
		}
		ps.buildFail = append(ps.buildFail, s)
	}
	for _, ev := range events {
		if ev.Action == "build-fail" {
			addBuildFail(firstNonEmpty(ev.ImportPath, ev.Package, "unknown package"))
			continue
		}
		if ev.Package == "" {
			continue
		}
		dir := packageDir(module, ev.Package)
		p := ps.pkg(dir)
		if ev.Test == "" {
			switch ev.Action {
			case actionPass, actionFail, actionSkip:
				p.terminal = ev.Action
			}
			if ev.Action == actionFail && ev.FailedBuild != "" {
				p.failedBuild = true
				addBuildFail(ev.FailedBuild)
			}
		}
		if ev.Action == "output" {
			for line := range strings.SplitSeq(ev.Output, "\n") {
				if panicLine.MatchString(line) && !timeoutPanic.MatchString(line) {
					p.panic = true
				}
			}
		}
		if ev.Test == "" {
			continue
		}
		ts, ok := p.tests[ev.Test]
		if !ok {
			ts = &testState{}
			p.tests[ev.Test] = ts
		}
		switch ev.Action {
		case "run":
			ts.run = true
		case actionPass, actionFail, actionSkip:
			ts.terminal = ev.Action
		}
	}
	return ps
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// packageDir maps a package import path to its directory relative to the module root.
func packageDir(module, pkg string) string {
	if pkg == module {
		return "."
	}
	if rest, ok := strings.CutPrefix(pkg, module+"/"); ok {
		return rest
	}
	return pkg
}

func key(tr TestRef) string { return tr.Dir + ":" + tr.Name }

// failedAtRuntime reports whether the selected function or one of its subtests
// emitted a `fail` event.
func (p *pkgState) failedAtRuntime(name string) bool {
	if ts, ok := p.tests[name]; ok && ts.terminal == actionFail {
		return true
	}
	for n, ts := range p.tests {
		if strings.HasPrefix(n, name+"/") && ts.terminal == actionFail {
			return true
		}
	}
	return false
}

// ClassifyReverted decides whether the reverted-tree run proves the tests.
// wrapperExit is the exit status of the phase's `timeout` wrapper.
func ClassifyReverted(sel Selection, events []Event, wrapperExit int) Result {
	ps := buildState(sel.Module, events)

	if len(ps.buildFail) > 0 {
		return Result{Kind: KindBuildFailure, Message: fmt.Sprintf(
			"the reverted tree does not build (%s): a build failure is not a regression proof. %s",
			strings.Join(ps.buildFail, ", "), LabelRemedy)}
	}

	if len(events) == 0 && len(sel.Tests) > 0 {
		return Result{Kind: KindInconclusive, Message: fmt.Sprintf(
			"inconclusive reverted run: no go test events were produced for %d selected test(s) (go test did not start or its output was lost). %s",
			len(sel.Tests), LabelRemedy)}
	}

	var attributed, inconclusive []string
	if wrapperExpired(wrapperExit) {
		inconclusive = append(inconclusive, fmt.Sprintf("the phase wrapper timeout expired (exit %d)", wrapperExit))
	}
	selectedPkgs := map[string]struct{}{}
	for _, tr := range sel.Tests {
		selectedPkgs[tr.Dir] = struct{}{}
		p, ok := ps.pkgs[tr.Dir]
		if !ok {
			continue
		}
		ts := p.tests[tr.Name]
		switch {
		case p.failedAtRuntime(tr.Name):
			attributed = append(attributed, key(tr))
		case ts == nil:
			// never ran: nothing to attribute
		case ts.run && ts.terminal == "" && p.panic:
			// In flight when a panic took the process down; the panic may be this
			// test's or a sibling's, and the head phase must pass every selected test.
			attributed = append(attributed, key(tr))
		case ts.run && ts.terminal == "":
			inconclusive = append(inconclusive, fmt.Sprintf("%s has no result and its package output has no panic (killed process or timeout)", key(tr)))
		}
	}
	for dir := range selectedPkgs {
		if p, ok := ps.pkgs[dir]; ok && p.terminal == "" {
			inconclusive = append(inconclusive, fmt.Sprintf("package %s has no final result", dir))
		}
	}
	if len(inconclusive) > 0 {
		sort.Strings(inconclusive)
		return Result{Kind: KindInconclusive, Message: fmt.Sprintf(
			"inconclusive reverted run: %s. %s", strings.Join(inconclusive, "; "), LabelRemedy)}
	}
	if len(attributed) == 0 {
		return Result{Kind: KindNoFailure, Message: "no selected test failed at runtime on the reverted tree " +
			"(the tests passed, were skipped or version-gated, or their failure could not be attributed), " +
			"so the new or changed tests do not prove the fix. " + LabelRemedy}
	}
	sort.Strings(attributed)
	return Result{Kind: KindOK, Attributed: attributed}
}

// ClassifyHead decides whether the head-tree run passes every selected test.
func ClassifyHead(sel Selection, events []Event, wrapperExit int) Result {
	if wrapperExpired(wrapperExit) {
		return Result{Kind: KindInconclusive, Message: fmt.Sprintf(
			"inconclusive head run: the phase wrapper timeout expired (exit %d). %s", wrapperExit, LabelRemedy)}
	}
	ps := buildState(sel.Module, events)

	var problems []string
	if len(ps.buildFail) > 0 {
		problems = append(problems, fmt.Sprintf("build failure (%s)", strings.Join(ps.buildFail, ", ")))
	}
	dirs := map[string]struct{}{}
	for _, tr := range sel.Tests {
		dirs[tr.Dir] = struct{}{}
		p, ok := ps.pkgs[tr.Dir]
		var ts *testState
		if ok {
			ts = p.tests[tr.Name]
		}
		switch {
		case ok && p.failedAtRuntime(tr.Name):
			problems = append(problems, key(tr)+" failed")
		case ts == nil:
			problems = append(problems, key(tr)+" has no result (did not run)")
		case ts.terminal == actionPass:
			// good
		case ts.terminal == actionSkip:
			problems = append(problems, key(tr)+" was skipped")
		default:
			problems = append(problems, key(tr)+" has no result (no terminal event)")
		}
	}
	for dir := range dirs {
		if p, ok := ps.pkgs[dir]; ok && p.terminal == actionFail {
			problems = append(problems, fmt.Sprintf("package %s failed", dir))
		}
	}
	if len(problems) > 0 {
		sort.Strings(problems)
		return Result{Kind: KindHeadNotPassing, Message: "head phase: the selected tests do not all pass on the head tree: " +
			strings.Join(dedupe(problems), "; ")}
	}
	return Result{Kind: KindOK}
}

func dedupe(sorted []string) []string {
	out := sorted[:0:0]
	for i, s := range sorted {
		if i == 0 || s != sorted[i-1] {
			out = append(out, s)
		}
	}
	return out
}

func cmdClassify(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("classify", flag.ContinueOnError)
	fs.SetOutput(stderr)
	phase := fs.String("phase", "", "reverted or head (required)")
	selPath := fs.String("selection", "", "selection JSON written by select (required)")
	wrapperExit := fs.Int("wrapper-exit", 0, "exit status of the phase's timeout wrapper (124/137/143 = expired)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *phase != phaseReverted && *phase != phaseHead {
		return fmt.Errorf("classify: --phase must be reverted or head, got %q", *phase)
	}
	if *selPath == "" {
		return errors.New("classify: --selection is required")
	}
	sel, err := LoadSelection(*selPath)
	if err != nil {
		return fmt.Errorf("classify: %w", err)
	}

	var events []Event
	for _, file := range fs.Args() {
		evs, err := readEvents(file)
		if err != nil {
			return fmt.Errorf("classify: %w", err)
		}
		events = append(events, evs...)
	}

	var res Result
	if *phase == phaseReverted {
		res = ClassifyReverted(sel, events, *wrapperExit)
	} else {
		res = ClassifyHead(sel, events, *wrapperExit)
	}
	if res.Kind != KindOK {
		return fmt.Errorf("classify: %s phase: %s", *phase, res.Message)
	}
	if *phase == phaseReverted {
		fmt.Fprintf(stdout, "reverted phase: runtime failure attributed to %s\n", strings.Join(res.Attributed, ", "))
	} else {
		fmt.Fprintln(stdout, "head phase: every selected test passed")
	}
	return nil
}

func readEvents(file string) ([]Event, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return ParseEvents(f)
}
