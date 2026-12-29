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


package prcheck

import (
	"context"
	"errors"
	"fmt"

	"github.com/elastic/terraform-provider-elasticstack/scripts/changelog/internal/section"
)

// ImpactUnknown is returned by Impact when the PR body has no parseable "Customer impact:" value.
const ImpactUnknown = "unknown"

// ImpactOptions configures Impact (no environment access).
type ImpactOptions struct {
	Owner   string
	Repo    string
	Number  int
	Fetcher PullRequestFetcher
}

// Impact loads the live PR and returns its Customer impact value: one of
// fix, enhancement, breaking, none, or ImpactUnknown when the changelog section or a valid
// impact line is missing.
func Impact(ctx context.Context, opts ImpactOptions) (string, error) {
	switch {
	case opts.Fetcher == nil:
		return "", errors.New("fetcher required")
	case opts.Owner == "" || opts.Repo == "":
		return "", errors.New("owner and repo are required")
	case opts.Number <= 0:
		return "", errors.New("pull request number must be positive")
	}

	pr, err := opts.Fetcher.GetPullRequest(ctx, opts.Owner, opts.Repo, opts.Number)
	if err != nil {
		return "", fmt.Errorf("fetch pull request #%d: %w", opts.Number, err)
	}

	sec, parseErr := section.Parse([]byte(pr.Body))
	if parseErr != nil {
		if errors.Is(parseErr, section.ErrNoChangelogSection) {
			return ImpactUnknown, nil
		}
		return "", fmt.Errorf("parse changelog section: %w", parseErr)
	}
	// CustomerImpact's zero value equals "none", so gate on the raw value actually parsing.
	impact, ok := section.ParseCustomerImpact(sec.ImpactRaw)
	if !ok {
		return ImpactUnknown, nil
	}
	return impact.String(), nil
}
