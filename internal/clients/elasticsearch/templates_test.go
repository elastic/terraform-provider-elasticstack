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

package elasticsearch

import (
	"errors"
	"fmt"
	"testing"

	"github.com/elastic/go-elasticsearch/v8/typedapi/types"
	"github.com/stretchr/testify/assert"
)

func TestIsIndexTemplateAlreadyExistsError(t *testing.T) {
	esError := func(status int, errType, reason string) error {
		return &types.ElasticsearchError{
			Status:     status,
			ErrorCause: types.ErrorCause{Type: errType, Reason: &reason},
		}
	}

	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"already exists", esError(400, "illegal_argument_exception", "index template [repro] already exists"), true},
		{"wrapped already exists", fmt.Errorf("put: %w", esError(400, "illegal_argument_exception", "index template [repro] already exists")), true},
		{"other illegal argument", esError(400, "illegal_argument_exception", "index template [repro] has index patterns [a*] matching patterns from existing templates"), false},
		{"other status", esError(500, "illegal_argument_exception", "index template [repro] already exists"), false},
		{"other type", esError(400, "resource_already_exists_exception", "index [repro] already exists"), false},
		{"not an Elasticsearch error", errors.New("index template [repro] already exists"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, isIndexTemplateAlreadyExistsError(tt.err))
		})
	}
}
