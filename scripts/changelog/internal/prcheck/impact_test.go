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

package prcheck_test

import (
	"context"
	"errors"
	"testing"

	"github.com/elastic/terraform-provider-elasticstack/scripts/changelog/internal/prcheck"
)

func TestImpact_values(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		body string
		want string
	}{
		{"fix", "## Changelog\nCustomer impact: fix\nSummary: x", "fix"},
		{"enhancement", "## Changelog\nCustomer impact: enhancement\nSummary: x", "enhancement"},
		{"breaking", "## Changelog\nCustomer impact: breaking\nSummary: x", "breaking"},
		{"none", "## Changelog\nCustomer impact: none", "none"},
		{"missing section", "just a description", "unknown"},
		{"empty body", "", "unknown"},
		{"missing impact line", "## Changelog\nSummary: x", "unknown"},
		{"unparseable value", "## Changelog\nCustomer impact: bugfix", "unknown"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := prcheck.Impact(context.Background(), prcheck.ImpactOptions{
				Owner: "o", Repo: "r", Number: 1,
				Fetcher: stubFetcher{pr: prcheck.PullRequest{Number: 1, Body: tc.body}},
			})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("got %q want %q", got, tc.want)
			}
		})
	}
}

func TestImpact_errors(t *testing.T) {
	t.Parallel()
	if _, err := prcheck.Impact(context.Background(), prcheck.ImpactOptions{Owner: "o", Repo: "r", Number: 1}); err == nil {
		t.Fatal("expected error for nil fetcher")
	}
	if _, err := prcheck.Impact(context.Background(), prcheck.ImpactOptions{Owner: "o", Repo: "r", Number: 0, Fetcher: stubFetcher{}}); err == nil {
		t.Fatal("expected error for bad number")
	}
	if _, err := prcheck.Impact(context.Background(), prcheck.ImpactOptions{Owner: "", Repo: "r", Number: 1, Fetcher: stubFetcher{}}); err == nil {
		t.Fatal("expected error for missing owner")
	}
	_, err := prcheck.Impact(context.Background(), prcheck.ImpactOptions{
		Owner: "o", Repo: "r", Number: 1,
		Fetcher: stubFetcher{err: errors.New("boom")},
	})
	if err == nil {
		t.Fatal("expected fetch error")
	}
}
