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
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

// Revert restores every changed path except test files to its base state and
// returns the paths it touched. Test files (_test.go and testdata/ paths) stay
// at head.
func Revert(repo, base, head string) ([]string, error) {
	files, err := changedFiles(repo, base, head)
	if err != nil {
		return nil, err
	}
	var reverted []string
	for _, f := range files {
		if isTestFile(f.Path) {
			continue
		}
		switch f.Status {
		case "A":
			if err := os.Remove(joinRepo(repo, f.Path)); err != nil && !errors.Is(err, os.ErrNotExist) {
				return nil, fmt.Errorf("remove added file %q: %w", f.Path, err)
			}
		case "M", "D", "T":
			if _, err := git(repo, "checkout", base, "--", ":(literal)"+f.Path); err != nil {
				return nil, fmt.Errorf("revert %q: %w", f.Path, err)
			}
		default:
			return nil, fmt.Errorf("unsupported change status %q for %q", f.Status, f.Path)
		}
		reverted = append(reverted, f.Path)
	}
	return reverted, nil
}

// Restore resets the tree to head and removes untracked, non-ignored files.
func Restore(repo, head string) error {
	if _, err := git(repo, "reset", "--hard", head); err != nil {
		return err
	}
	if _, err := git(repo, "clean", "-fd"); err != nil {
		return err
	}
	return nil
}

// requireDisposableCheckout refuses to run a destructive subcommand (it
// overwrites tracked files or runs `git reset --hard` and `git clean -fd`)
// unless GITHUB_ACTIONS=true (set by the runner) or --force was given.
func requireDisposableCheckout(cmd string, force bool) error {
	if force || os.Getenv("GITHUB_ACTIONS") == "true" {
		return nil
	}
	return fmt.Errorf("%s: refusing to modify the working tree outside GitHub Actions; "+
		"this command discards local changes. Run it in a disposable checkout and pass --force", cmd)
}

func joinRepo(repo, rel string) string {
	return strings.TrimRight(repo, "/") + "/" + rel
}

func cmdRevert(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("revert", flag.ContinueOnError)
	fs.SetOutput(stderr)
	repo := fs.String("repo", ".", "git repository directory")
	base := fs.String("base", "", "base commit (required)")
	head := fs.String("head", "HEAD", "head commit")
	force := fs.Bool("force", false, "allow running outside GitHub Actions (destructive: use a disposable checkout)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := requireDisposableCheckout("revert", *force); err != nil {
		return err
	}
	if strings.TrimSpace(*base) == "" {
		return errors.New("revert: --base is required")
	}
	reverted, err := Revert(*repo, *base, *head)
	if err != nil {
		return fmt.Errorf("revert: %w", err)
	}
	for _, p := range reverted {
		fmt.Fprintf(stdout, "reverted %s\n", p)
	}
	return nil
}

func cmdRestore(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("restore", flag.ContinueOnError)
	fs.SetOutput(stderr)
	repo := fs.String("repo", ".", "git repository directory")
	head := fs.String("head", "", "head commit to restore (required)")
	force := fs.Bool("force", false, "allow running outside GitHub Actions (destructive: use a disposable checkout)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := requireDisposableCheckout("restore", *force); err != nil {
		return err
	}
	if strings.TrimSpace(*head) == "" {
		return errors.New("restore: --head is required")
	}
	if err := Restore(*repo, *head); err != nil {
		return fmt.Errorf("restore: %w", err)
	}
	fmt.Fprintf(stdout, "restored %s\n", *head)
	return nil
}
