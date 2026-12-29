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

func cmdSelect(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("select", flag.ContinueOnError)
	fs.SetOutput(stderr)
	repo := fs.String("repo", ".", "git repository directory")
	base := fs.String("base", "", "base commit (required)")
	head := fs.String("head", "HEAD", "head commit")
	out := fs.String("out", "", "write the selection JSON to this file (consumed by classify)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*base) == "" {
		return errors.New("select: --base is required")
	}

	sel, err := Select(*repo, *base, *head)
	if err != nil {
		return fmt.Errorf("select: %w", err)
	}
	if len(sel.Tests) == 0 {
		return fmt.Errorf("select: the PR changes no Test function (a change limited to testdata fixtures or helpers selects none); %s", LabelRemedy)
	}
	if err := sel.CheckCaps(MaxUnitPackages, MaxAcceptancePackages); err != nil {
		return fmt.Errorf("select: %w", err)
	}

	if *out != "" {
		if err := writeSelection(*out, sel); err != nil {
			return fmt.Errorf("select: %w", err)
		}
	}
	for _, tr := range sel.Tests {
		kind := "unit"
		if tr.Acceptance {
			kind = "acceptance"
		}
		fmt.Fprintf(stdout, "selected %s test %s: %s\n", kind, tr.Dir, tr.Name)
	}

	outputs := [][2]string{
		{"has_unit", fmt.Sprint(len(sel.Unit()) > 0)},
		{"has_acc", fmt.Sprint(len(sel.Acceptance()) > 0)},
		{"unit_run", sel.RunRegex(false)},
		{"unit_packages", strings.Join(sel.Packages(false), " ")},
		{"acc_run", sel.RunRegex(true)},
		{"acc_packages", strings.Join(sel.Packages(true), " ")},
	}
	for _, kv := range outputs {
		if err := writeGitHubOutput(kv[0], kv[1]); err != nil {
			return fmt.Errorf("select: %w", err)
		}
	}
	return nil
}

func writeSelection(file string, sel Selection) error {
	data, err := marshalSelection(sel)
	if err != nil {
		return err
	}
	return os.WriteFile(file, data, 0o644)
}
