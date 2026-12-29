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
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const scratchModule = "example.com/scratch"

func fixture(t *testing.T, name string) []Event {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", name+".json"))
	require.NoError(t, err)
	defer f.Close()
	events, err := ParseEvents(f)
	require.NoError(t, err)
	return events
}

func selOf(refs ...string) Selection {
	sel := Selection{Module: scratchModule}
	for _, r := range refs {
		dir, name, _ := strings.Cut(r, ":")
		sel.Tests = append(sel.Tests, TestRef{Dir: dir, Name: name, Acceptance: strings.HasPrefix(name, "TestAcc")})
	}
	return sel
}

func TestClassifyReverted(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name        string
		fixtures    []string
		sel         Selection
		wrapperExit int
		want        Kind
		attributed  []string
		msgContains []string
	}{
		{
			name: "runtime failure with package summary", fixtures: []string{"runtime_fail"},
			sel: selOf("fail:TestFails"), want: KindOK, attributed: []string{"fail:TestFails"},
		},
		{
			name: "passing sibling is not credited", fixtures: []string{"runtime_fail"},
			sel: selOf("fail:TestPasses"), want: KindNoFailure,
			msgContains: []string{"no selected test failed at runtime", "skip-regression-proof"},
		},
		{
			name: "build failure", fixtures: []string{"build_fail"},
			sel: selOf("build:TestBuild"), want: KindBuildFailure,
			msgContains: []string{"does not build", "skip-regression-proof"},
		},
		{
			name: "build failure beside a runtime failure", fixtures: []string{"build_and_runtime"},
			sel: selOf("build:TestBuild", "fail:TestFails"), want: KindBuildFailure,
		},
		{
			name: "skip only", fixtures: []string{"skip_only"},
			sel: selOf("skip:TestSkipped"), want: KindNoFailure,
		},
		{
			name: "zero events for a non-empty selection is inconclusive", fixtures: nil,
			sel: selOf("fail:TestFails"), want: KindInconclusive,
			msgContains: []string{"no go test events", "skip-regression-proof"},
		},
		{
			name: "package fail with FailedBuild and no build-fail event", fixtures: []string{"failedbuild_only"},
			sel: selOf("fbonly:TestX"), want: KindBuildFailure,
			msgContains: []string{"does not build", "fbonly"},
		},
		{
			name: "selected package with events but no terminal event and no in-flight test", fixtures: []string{"no_terminal"},
			sel: selOf("noterm:TestX"), want: KindInconclusive,
			msgContains: []string{"noterm has no final result", "skip-regression-proof"},
		},
		{
			name: "spawned goroutine panic", fixtures: []string{"goroutine_panic"},
			sel: selOf("gopanic:TestSpawned"), want: KindOK, attributed: []string{"gopanic:TestSpawned"},
		},
		{
			name: "subtest panic", fixtures: []string{"subtest_panic"},
			sel: selOf("subpanic:TestSub"), want: KindOK, attributed: []string{"subpanic:TestSub"},
		},
		{
			name: "parallel siblings in flight with panic", fixtures: []string{"parallel_panic"},
			sel: selOf("parallel:TestParA", "parallel:TestParB", "parallel:TestParPanics"), want: KindOK,
			attributed: []string{"parallel:TestParA", "parallel:TestParB", "parallel:TestParPanics"},
		},
		{
			name: "recovered panic in a passing test is not credited", fixtures: []string{"recovered_panic"},
			sel: selOf("recovered:TestRecovers"), want: KindNoFailure,
		},
		{
			name: "same test name in two packages: only the selected package counts", fixtures: []string{"two_packages"},
			sel: selOf("other:TestFails"), want: KindNoFailure,
		},
		{
			name: "same test name in two packages: the failing one selected", fixtures: []string{"two_packages"},
			sel: selOf("fail:TestFails"), want: KindOK, attributed: []string{"fail:TestFails"},
		},
		{
			name: "go test timeout is not a runtime failure", fixtures: []string{"timeout"},
			sel: selOf("timeout:TestSlow"), want: KindInconclusive,
			msgContains: []string{"inconclusive", "skip-regression-proof"},
		},
		{
			name: "killed process is inconclusive", fixtures: []string{"killed"},
			sel: selOf("killed:TestKilled"), want: KindInconclusive,
			msgContains: []string{"killed:TestKilled", "skip-regression-proof"},
		},
		{
			name: "inconclusive wins over a real failure beside a killed package", fixtures: []string{"fail_and_killed"},
			sel: selOf("fail:TestFails", "killed:TestKilled"), want: KindInconclusive,
		},
		{
			name: "wrapper timeout 124 is inconclusive", fixtures: []string{"runtime_fail"},
			sel: selOf("fail:TestFails"), wrapperExit: 124, want: KindInconclusive,
			msgContains: []string{"wrapper", "skip-regression-proof"},
		},
		{
			name: "wrapper kill 137 is inconclusive", fixtures: []string{"runtime_fail"},
			sel: selOf("fail:TestFails"), wrapperExit: 137, want: KindInconclusive,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var events []Event
			for _, f := range tc.fixtures {
				events = append(events, fixture(t, f)...)
			}
			res := ClassifyReverted(tc.sel, events, tc.wrapperExit)
			assert.Equal(t, tc.want, res.Kind, res.Message)
			assert.ElementsMatch(t, tc.attributed, res.Attributed)
			for _, want := range tc.msgContains {
				assert.Contains(t, res.Message, want)
			}
			if tc.want == KindOK {
				assert.Empty(t, res.Message)
			}
		})
	}
}

func TestClassifyHead(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name        string
		fixtures    []string
		sel         Selection
		wrapperExit int
		want        Kind
		msgContains []string
	}{
		{name: "all pass", fixtures: []string{"head_pass"}, sel: selOf("pass:TestFails", "pass:TestPasses"), want: KindOK},
		{
			name: "skip does not count", fixtures: []string{"skip_only"}, sel: selOf("skip:TestSkipped"),
			want: KindHeadNotPassing, msgContains: []string{"skip:TestSkipped", "skipped"},
		},
		{
			name: "runtime failure", fixtures: []string{"runtime_fail"}, sel: selOf("fail:TestFails"),
			want: KindHeadNotPassing, msgContains: []string{"fail:TestFails", "failed"},
		},
		{
			name: "missing events", fixtures: nil, sel: selOf("pass:TestPasses"),
			want: KindHeadNotPassing, msgContains: []string{"no result"},
		},
		{
			name: "build failure", fixtures: []string{"build_fail"}, sel: selOf("build:TestBuild"),
			want: KindHeadNotPassing, msgContains: []string{"build"},
		},
		{
			name: "same name in another package passes while the selected one fails", fixtures: []string{"two_packages"},
			sel: selOf("fail:TestFails"), want: KindHeadNotPassing,
		},
		{
			name: "same name in another package: selected one passes", fixtures: []string{"two_packages"},
			sel: selOf("other:TestFails"), want: KindOK,
		},
		{
			name: "killed process", fixtures: []string{"killed"}, sel: selOf("killed:TestKilled"),
			want: KindHeadNotPassing,
		},
		{
			name: "goroutine panic", fixtures: []string{"goroutine_panic"}, sel: selOf("gopanic:TestSpawned"),
			want: KindHeadNotPassing,
		},
		{
			name: "recovered panic that passed is fine", fixtures: []string{"recovered_panic"}, sel: selOf("recovered:TestRecovers"),
			want: KindOK,
		},
		{
			name: "wrapper timeout is inconclusive", fixtures: []string{"head_pass"}, sel: selOf("pass:TestPasses"),
			wrapperExit: 124, want: KindInconclusive, msgContains: []string{"skip-regression-proof"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var events []Event
			for _, f := range tc.fixtures {
				events = append(events, fixture(t, f)...)
			}
			res := ClassifyHead(tc.sel, events, tc.wrapperExit)
			assert.Equal(t, tc.want, res.Kind, res.Message)
			for _, want := range tc.msgContains {
				assert.Contains(t, res.Message, want)
			}
		})
	}
}

func TestClassifyReverted_failedSubtestWithoutParentResult(t *testing.T) {
	t.Parallel()
	pkg := scratchModule + "/sub"
	events := []Event{
		{Action: "run", Package: pkg, Test: "TestP"},
		{Action: "run", Package: pkg, Test: "TestP/case"},
		{Action: "fail", Package: pkg, Test: "TestP/case"},
		{Action: "fail", Package: pkg},
	}
	res := ClassifyReverted(selOf("sub:TestP"), events, 0)
	assert.Equal(t, KindOK, res.Kind, res.Message)
	assert.Equal(t, []string{"sub:TestP"}, res.Attributed)
}

func TestParseEvents_setupFailureLinesCountAsBuildFailure(t *testing.T) {
	events, err := ParseEvents(strings.NewReader("FAIL\texample.com/scratch/x [setup failed]\n"))
	require.NoError(t, err)
	res := ClassifyReverted(selOf("x:TestX"), events, 0)
	assert.Equal(t, KindBuildFailure, res.Kind)
}

func TestPackageDir(t *testing.T) {
	assert.Equal(t, ".", packageDir("example.com/m", "example.com/m"))
	assert.Equal(t, "a/b", packageDir("example.com/m", "example.com/m/a/b"))
	assert.Equal(t, "other.com/x", packageDir("example.com/m", "other.com/x"))
}

func TestRunClassify(t *testing.T) {
	dir := t.TempDir()
	selPath := filepath.Join(dir, "selection.json")
	require.NoError(t, writeSelection(selPath, selOf("fail:TestFails")))

	var stdout, stderr strings.Builder
	err := run([]string{"classify", "--phase", "reverted", "--selection", selPath, "testdata/runtime_fail.json"}, &stdout, &stderr)
	require.NoError(t, err)
	assert.Contains(t, stdout.String(), "fail:TestFails")

	err = run([]string{"classify", "--phase", "head", "--selection", selPath, "testdata/runtime_fail.json"}, io.Discard, io.Discard)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "head phase")

	err = run([]string{"classify", "--phase", "reverted", "--selection", selPath, "--wrapper-exit", "124", "testdata/runtime_fail.json"}, io.Discard, io.Discard)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "inconclusive")

	err = run([]string{"classify", "--phase", "bogus", "--selection", selPath}, io.Discard, io.Discard)
	require.Error(t, err)
	err = run([]string{"classify", "--phase", "head"}, io.Discard, io.Discard)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--selection")
	err = run([]string{"classify", "--phase", "head", "--selection", selPath, filepath.Join(dir, "missing.json")}, io.Discard, io.Discard)
	require.Error(t, err)
}
