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

package utils

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/stretchr/testify/require"
)

type fakeOps struct {
	exists    bool
	existsErr bool
	created   bool
	ambiguous bool
	putErr    bool
	found     bool
	readErr   bool
	deleteErr bool
	calls     []string
}

func (f *fakeOps) ops() CreateOps[string] {
	errDiags := func(on bool, what string) diag.Diagnostics {
		if !on {
			return nil
		}
		return diag.Diagnostics{diag.NewErrorDiagnostic(what+" failed", what+" boom")}
	}
	return CreateOps[string]{
		Noun: "rule",
		Exists: func(context.Context) (bool, diag.Diagnostics) {
			f.calls = append(f.calls, "exists")
			return f.exists, errDiags(f.existsErr, "get")
		},
		Put: func(context.Context) (bool, bool, diag.Diagnostics) {
			f.calls = append(f.calls, "put")
			return f.created, f.ambiguous, errDiags(f.putErr, "put")
		},
		Read: func(context.Context) (string, bool, diag.Diagnostics) {
			f.calls = append(f.calls, "read")
			return "state", f.found, errDiags(f.readErr, "read")
		},
		Delete: func(context.Context) diag.Diagnostics {
			f.calls = append(f.calls, "delete")
			return errDiags(f.deleteErr, "delete")
		},
	}
}

func TestGuardedCreate(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		fake        fakeOps
		generatedID bool
		wantCalls   []string
		wantError   string
	}{
		"happy path": {
			fake:      fakeOps{created: true, found: true},
			wantCalls: []string{"exists", "put", "read"},
		},
		"existing id is refused before any write": {
			fake:      fakeOps{exists: true},
			wantCalls: []string{"exists"},
			wantError: "already exists",
		},
		"existence check failure stops the create": {
			fake:      fakeOps{existsErr: true},
			wantCalls: []string{"exists"},
			wantError: "get boom",
		},
		"200 on create reports the replacement": {
			fake:        fakeOps{created: false, found: true},
			generatedID: true,
			wantCalls:   []string{"exists", "put"},
			wantError:   "already replaced its configuration",
		},
		"definitive put error does not roll back": {
			fake:        fakeOps{putErr: true},
			generatedID: true,
			wantCalls:   []string{"exists", "put"},
			wantError:   "put boom",
		},
		"ambiguous put error rolls back a generated id": {
			fake:        fakeOps{putErr: true, ambiguous: true},
			generatedID: true,
			wantCalls:   []string{"exists", "put", "delete"},
			wantError:   "put boom",
		},
		"ambiguous put error keeps a supplied id": {
			fake:      fakeOps{putErr: true, ambiguous: true},
			wantCalls: []string{"exists", "put"},
			wantError: "put boom",
		},
		"read failure after 201 rolls back a generated id": {
			fake:        fakeOps{created: true, readErr: true},
			generatedID: true,
			wantCalls:   []string{"exists", "put", "read", "delete"},
			wantError:   "read boom",
		},
		"empty read after 201 rolls back and explains": {
			fake:        fakeOps{created: true, found: false},
			generatedID: true,
			wantCalls:   []string{"exists", "put", "read", "delete"},
			wantError:   "could not be read back",
		},
		"failed rollback is surfaced": {
			fake:        fakeOps{created: true, readErr: true, deleteErr: true},
			generatedID: true,
			wantCalls:   []string{"exists", "put", "read", "delete"},
			wantError:   "delete boom",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			fake := tc.fake
			state, diags := GuardedCreate(context.Background(), "team-a/my-rule", tc.generatedID, fake.ops())

			require.Equal(t, tc.wantCalls, fake.calls)
			if tc.wantError == "" {
				require.False(t, diags.HasError(), "unexpected diagnostics: %v", diags)
				require.Equal(t, "state", state)
				return
			}
			require.True(t, diags.HasError())
			require.Empty(t, state)
			var details string
			for _, d := range diags {
				details += d.Detail() + "\n"
			}
			require.Contains(t, details, tc.wantError)
		})
	}
}
