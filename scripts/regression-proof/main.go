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

// Command regression-proof implements the helpers behind the regression-proof
// workflow: it selects the Test functions a PR adds or changes, reverts and
// restores the PR's non-test changes, and classifies `go test -json` output
// to decide whether a new or changed test proves the fix it accompanies.
//
// Usage:
//
//	go run ./scripts/regression-proof <subcommand> [flags]
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// LabelRemedy names the only override and is appended to every failure the
// proof cannot resolve by itself.
const LabelRemedy = "Apply the skip-regression-proof label to override."

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "regression-proof: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return usageError(stderr)
	}
	switch args[0] {
	case "select":
		return cmdSelect(args[1:], stdout, stderr)
	case "revert":
		return cmdRevert(args[1:], stdout, stderr)
	case "restore":
		return cmdRestore(args[1:], stdout, stderr)
	case "classify":
		return cmdClassify(args[1:], stdout, stderr)
	default:
		return usageError(stderr)
	}
}

func usageError(w io.Writer) error {
	fmt.Fprintln(w, "Usage: regression-proof <subcommand> [flags]")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Subcommands:")
	fmt.Fprintln(w, "  select    Select the Test functions the PR adds or changes")
	fmt.Fprintln(w, "  revert    Revert the PR's non-test changes to the base commit")
	fmt.Fprintln(w, "  restore   Restore the head tree after a revert")
	fmt.Fprintln(w, "  classify  Classify go test -json output for the reverted or head phase")
	return errors.New("unknown or missing subcommand")
}

// writeGitHubOutput appends name=value to $GITHUB_OUTPUT when it is set.
// Values must be single-line.
func writeGitHubOutput(name, value string) error {
	path := strings.TrimSpace(os.Getenv("GITHUB_OUTPUT"))
	if path == "" {
		return nil
	}
	if strings.ContainsAny(value, "\r\n") {
		return fmt.Errorf("GITHUB_OUTPUT (%s): multi-line value", name)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("GITHUB_OUTPUT (%s): %w", name, err)
	}
	_, writeErr := fmt.Fprintf(f, "%s=%s\n", name, value)
	if closeErr := f.Close(); closeErr != nil && writeErr == nil {
		writeErr = closeErr
	}
	if writeErr != nil {
		return fmt.Errorf("GITHUB_OUTPUT (%s): %w", name, writeErr)
	}
	return nil
}
