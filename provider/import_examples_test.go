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

package provider_test

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path"
	"testing"
	"testing/fstest"

	"github.com/elastic/terraform-provider-elasticstack/provider"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/stretchr/testify/require"
)

// importExamplesPattern matches the import examples that the documentation
// generator renders. The directory name is the resource type.
const importExamplesPattern = "resources/*/import.sh"

// discoverImportSupport maps the type name of every resource registered with
// the provider to whether it implements resource.ResourceWithImportState.
func discoverImportSupport(ctx context.Context) map[string]bool {
	out := map[string]bool{}
	// AccTestVersion includes experimental resources, as acceptance tests do.
	for _, newResource := range provider.NewFrameworkProvider(provider.AccTestVersion).Resources(ctx) {
		r := newResource()
		var meta resource.MetadataResponse
		r.Metadata(ctx, resource.MetadataRequest{ProviderTypeName: provider.ProviderTypeName}, &meta)
		_, out[meta.TypeName] = r.(resource.ResourceWithImportState)
	}
	return out
}

// checkImportExamples returns the number of import examples found in examples
// and one problem for each of them that documents an import that cannot work.
func checkImportExamples(examples fs.FS, importSupport map[string]bool) (int, []string, error) {
	scripts, err := fs.Glob(examples, importExamplesPattern)
	if err != nil {
		return 0, nil, err
	}
	var problems []string
	for _, script := range scripts {
		typeName := path.Base(path.Dir(script))
		canImport, registered := importSupport[typeName]
		switch {
		case !registered:
			problems = append(problems, fmt.Sprintf(
				"examples/%s: no resource %q is registered with the provider; rename the directory to the resource type or delete it", script, typeName))
		case !canImport:
			problems = append(problems, fmt.Sprintf(
				"examples/%s: resource %q does not implement resource.ResourceWithImportState; add import support or delete the example", script, typeName))
		}
	}
	return len(scripts), problems, nil
}

// TestImportExamplesHaveImportSupport guards against an import.sh example for a
// resource without import support: the generated docs would show an import
// command that cannot work.
func TestImportExamplesHaveImportSupport(t *testing.T) {
	t.Parallel()

	found, problems, err := checkImportExamples(os.DirFS("../examples"), discoverImportSupport(context.Background()))
	require.NoError(t, err)
	require.NotZero(t, found, "no import examples discovered: discovery is broken")
	for _, problem := range problems {
		t.Error(problem)
	}
}

func TestCheckImportExamples(t *testing.T) {
	t.Parallel()

	importSupport := map[string]bool{
		"elasticstack_importable":     true,
		"elasticstack_not_importable": false,
	}
	tests := []struct {
		name     string
		file     string
		found    int
		problems []string
	}{
		{
			name:  "resource with import support",
			file:  "resources/elasticstack_importable/import.sh",
			found: 1,
		},
		{
			name:  "resource without import support",
			file:  "resources/elasticstack_not_importable/import.sh",
			found: 1,
			problems: []string{
				`examples/resources/elasticstack_not_importable/import.sh: resource "elasticstack_not_importable" does not implement resource.ResourceWithImportState; ` +
					`add import support or delete the example`,
			},
		},
		{
			name:  "directory that matches no registered resource",
			file:  "resources/elasticstack_renamed/import.sh",
			found: 1,
			problems: []string{
				`examples/resources/elasticstack_renamed/import.sh: no resource "elasticstack_renamed" is registered with the provider; ` +
					`rename the directory to the resource type or delete it`,
			},
		},
		{
			name: "resource without import support and without an import example",
			file: "resources/elasticstack_not_importable/resource.tf",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			found, problems, err := checkImportExamples(fstest.MapFS{tt.file: &fstest.MapFile{}}, importSupport)
			require.NoError(t, err)
			require.Equal(t, tt.found, found)
			require.Equal(t, tt.problems, problems)
		})
	}
}
