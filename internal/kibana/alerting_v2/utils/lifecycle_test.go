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
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/stretchr/testify/require"
)

func TestParseImportID(t *testing.T) {
	t.Parallel()

	composite, ok := ParseImportID("team-a/my-rule")
	require.True(t, ok)
	require.Equal(t, "team-a", composite.ClusterID)
	require.Equal(t, "my-rule", composite.ResourceID)

	for name, importID := range map[string]string{
		"no separator":    "my-rule",
		"empty space":     "/my-rule",
		"empty id":        "team-a/",
		"only separator":  "/",
		"nested segments": "team-a/my/rule",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, ok := ParseImportID(importID)
			require.False(t, ok)
		})
	}
}

func TestInvalidImportIDDiagnostic_namesFormat(t *testing.T) {
	t.Parallel()

	d := InvalidImportIDDiagnostic("action_policy_id", "oncall", "oncall")

	require.Equal(t, "Invalid import ID", d.Summary())
	require.Contains(t, d.Detail(), `"<space_id>/<action_policy_id>"`)
	require.Contains(t, d.Detail(), `"default/oncall"`)
}

func TestWithCompositeID_prefixesErrorsAndKeepsWarnings(t *testing.T) {
	t.Parallel()

	in := diag.Diagnostics{
		diag.NewWarningDiagnostic("heads up", "builder present"),
		diag.NewErrorDiagnostic("failed", "boom"),
	}

	out := WithCompositeID(in, "action policy", "team-a", "oncall")

	require.Len(t, out, 2)
	require.Equal(t, in[0], out[0])
	require.Equal(t, "failed", out[1].Summary())
	require.Equal(t, `Action policy "team-a/oncall": boom`, out[1].Detail())
}

func TestWithCompositeID_preservesAttributePath(t *testing.T) {
	t.Parallel()

	attrPath := path.Root("artifacts").AtListIndex(0).AtName("data")
	in := diag.Diagnostics{diag.NewAttributeErrorDiagnostic(attrPath, "marshal failure", "boom")}

	out := WithCompositeID(in, "rule", "team-a", "my-rule")

	require.Len(t, out, 1)
	withPath, ok := out[0].(diag.DiagnosticWithPath)
	require.True(t, ok, "composite-id wrap must keep the attribute path")
	require.Equal(t, attrPath, withPath.Path())
	require.Equal(t, `Rule "team-a/my-rule": boom`, out[0].Detail())
}

func TestRollbackOrphan(t *testing.T) {
	t.Parallel()

	t.Run("successful delete reports nothing", func(t *testing.T) {
		t.Parallel()
		out := RollbackOrphan(context.Background(), "rule", "default/r", true, func(context.Context) diag.Diagnostics { return nil })
		require.Empty(t, out)
	})

	t.Run("runs on a context that outlives a cancelled create", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		var cleanupErr error
		RollbackOrphan(ctx, "rule", "default/r", true, func(c context.Context) diag.Diagnostics {
			cleanupErr = c.Err()
			_, hasDeadline := c.Deadline()
			require.True(t, hasDeadline, "cleanup must be bounded by its own timeout")
			return nil
		})
		require.NoError(t, cleanupErr)
	})

	for name, tc := range map[string]struct {
		committed bool
		want      string
	}{
		"committed write": {committed: true, want: "was created"},
		"ambiguous write": {committed: false, want: "may have been created"},
	} {
		t.Run("failed delete is surfaced: "+name, func(t *testing.T) {
			t.Parallel()
			out := RollbackOrphan(context.Background(), "action policy", "team-a/oncall", tc.committed, func(context.Context) diag.Diagnostics {
				return diag.Diagnostics{diag.NewErrorDiagnostic("delete failed", "delete boom")}
			})
			require.Len(t, out, 2)
			require.Equal(t, "Failed to roll back a partially created Alerting v2 action policy", out[0].Summary())
			require.Contains(t, out[0].Detail(), `The action policy "team-a/oncall" `+tc.want)
			require.Equal(t, "delete boom", out[1].Detail())
		})
	}
}
