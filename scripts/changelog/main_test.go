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
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elastic/terraform-provider-elasticstack/scripts/changelog/internal/prcheck"
)

func TestRun_missingSubcommand(t *testing.T) {
	t.Parallel()
	var stderr strings.Builder
	err := run([]string{}, &stderr)
	if err == nil {
		t.Fatal("expected error")
	}
	out := stderr.String()
	if !strings.Contains(out, "Usage: changelog") {
		t.Fatalf("expected usage output, stderr:\n%s", out)
	}
}

func TestRun_unknownSubcommand(t *testing.T) {
	t.Parallel()
	var stderr strings.Builder
	err := run([]string{"not-a-real-subcommand"}, &stderr)
	if err == nil {
		t.Fatal("expected error")
	}
	out := stderr.String()
	if !strings.Contains(out, "Usage: changelog") {
		t.Fatalf("expected usage output, stderr:\n%s", out)
	}
	if !strings.Contains(out, "gather-evidence") {
		t.Fatalf("expected listed subcommands on stderr:\n%s", out)
	}
}

func TestRun_runEngine_requiresGitHubRepository(t *testing.T) {
	t.Setenv("GITHUB_REPOSITORY", "")
	var stderr strings.Builder
	err := run([]string{"run-engine"}, &stderr)
	if err == nil || !strings.Contains(err.Error(), "GITHUB_REPOSITORY") {
		t.Fatalf("expected github repository env error, got %v / stderr=%q", err, stderr.String())
	}
}

type impactStubFetcher struct{ body string }

func (s impactStubFetcher) GetPullRequest(_ context.Context, _, _ string, n int) (*prcheck.PullRequest, error) {
	return &prcheck.PullRequest{Number: n, Body: s.body}, nil
}

func TestWritePRImpact_writesGitHubOutput(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out")
	t.Setenv("GITHUB_OUTPUT", out)
	var stdout strings.Builder
	err := writePRImpact(context.Background(), impactStubFetcher{body: "## Changelog\nCustomer impact: breaking"}, "o", "r", 7, &stdout)
	if err != nil {
		t.Fatal(err)
	}
	data, rerr := os.ReadFile(out)
	if rerr != nil {
		t.Fatal(rerr)
	}
	if string(data) != "impact=breaking\n" {
		t.Fatalf("unexpected GITHUB_OUTPUT: %q", data)
	}
	if !strings.Contains(stdout.String(), "impact=breaking") {
		t.Fatalf("stdout missing impact: %q", stdout.String())
	}
}

func TestWritePRImpact_unknown(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out")
	t.Setenv("GITHUB_OUTPUT", out)
	var stdout strings.Builder
	if err := writePRImpact(context.Background(), impactStubFetcher{body: ""}, "o", "r", 7, &stdout); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(out)
	if string(data) != "impact=unknown\n" {
		t.Fatalf("unexpected GITHUB_OUTPUT: %q", data)
	}
}

func TestRun_prImpact_requiresPRNumber(t *testing.T) {
	t.Setenv("GITHUB_EVENT_PATH", "")
	t.Setenv("GITHUB_REPOSITORY", "o/r")
	var stderr strings.Builder
	err := run([]string{"pr-impact"}, &stderr)
	if err == nil || !strings.Contains(err.Error(), "pull request number") {
		t.Fatalf("expected pull request number error, got %v", err)
	}
}
