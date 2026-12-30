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

package rule

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestArtifactDataValue_StringSemanticEquals(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		config string
		server string
		equal  bool
	}{
		// Kibana canonicalises numbers as float64, so these configs must not
		// drift from the server's canonical response.
		"trailing zero":              {config: `{"n":1.0}`, server: `{"n":1}`, equal: true},
		"trailing fraction zero":     {config: `{"n":1.50}`, server: `{"n":1.5}`, equal: true},
		"exponent":                   {config: `{"n":1e3}`, server: `{"n":1000}`, equal: true},
		"integer rounded past 2^53":  {config: `{"n":9007199254740993}`, server: `{"n":9007199254740992}`, equal: true},
		"whitespace and key order":   {config: `{"a":1,  "b":2}`, server: `{"b":2,"a":1}`, equal: true},
		"genuinely different number": {config: `{"n":1}`, server: `{"n":2}`, equal: false},
		"different string":           {config: `{"s":"a"}`, server: `{"s":"b"}`, equal: false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			equal, diags := newArtifactDataValue(tc.config).StringSemanticEquals(context.Background(), newArtifactDataValue(tc.server))
			require.False(t, diags.HasError(), "%v", diags)
			require.Equal(t, tc.equal, equal)
		})
	}
}
