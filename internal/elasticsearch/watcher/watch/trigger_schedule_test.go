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

package watch

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCanonicalizeWatchTrigger(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		config   string
		expected string
	}{
		{
			name:     "cron is unchanged",
			config:   `{"schedule":{"cron":"0 0/1 * * * ?"}}`,
			expected: `{"schedule":{"cron":"0 0/1 * * * ?"}}`,
		},
		{
			name:     "interval is unchanged",
			config:   `{"schedule":{"interval":"10s"}}`,
			expected: `{"schedule":{"interval":"10s"}}`,
		},
		{
			name:     "non-schedule trigger is unchanged",
			config:   `{"manual":{}}`,
			expected: `{"manual":{}}`,
		},
		{
			name:     "daily at string becomes array",
			config:   `{"schedule":{"daily":{"at":"00:30"}}}`,
			expected: `{"schedule":{"daily":{"at":[{"hour":[0],"minute":[30]}]}}}`,
		},
		{
			name:     "daily at array is parsed, sorted and de-duplicated",
			config:   `{"schedule":{"daily":{"at":["17:00","noon","17:00","midnight"]}}}`,
			expected: `{"schedule":{"daily":{"at":[{"hour":[0],"minute":[0]},{"hour":[12],"minute":[0]},{"hour":[17],"minute":[0]}]}}}`,
		},
		{
			name:     "daily at object gets hour and minute arrays",
			config:   `{"schedule":{"daily":{"at":{"hour":[18,0],"minute":"30"}}}}`,
			expected: `{"schedule":{"daily":{"at":[{"hour":[0,18],"minute":[30]}]}}}`,
		},
		{
			name:     "object day time without minute defaults to 0",
			config:   `{"schedule":{"daily":{"at":{"hour":7}}}}`,
			expected: `{"schedule":{"daily":{"at":[{"hour":[7],"minute":[0]}]}}}`,
		},
		{
			name:     "hourly minute number becomes array",
			config:   `{"schedule":{"hourly":{"minute":30}}}`,
			expected: `{"schedule":{"hourly":{"minute":[30]}}}`,
		},
		{
			name:     "weekly object becomes array with cron day keys",
			config:   `{"schedule":{"weekly":{"on":"friday","at":"17:00"}}}`,
			expected: `{"schedule":{"weekly":[{"on":["FRI"],"at":[{"hour":[17],"minute":[0]}]}]}}`,
		},
		{
			name:     "weekly days are sorted in week order",
			config:   `{"schedule":{"weekly":[{"on":["fri","Monday",1],"at":["noon"]}]}}`,
			expected: `{"schedule":{"weekly":[{"on":["SUN","MON","FRI"],"at":[{"hour":[12],"minute":[0]}]}]}}`,
		},
		{
			name:     "weekly alias times collapse into one",
			config:   `{"schedule":{"weekly":{"on":"friday","at":["noon","12:00"]}}}`,
			expected: `{"schedule":{"weekly":[{"on":["FRI"],"at":[{"hour":[12],"minute":[0]}]}]}}`,
		},
		{
			name:     "weekly string and object times collapse into one",
			config:   `{"schedule":{"weekly":{"on":"friday","at":["12:00",{"hour":12}]}}}`,
			expected: `{"schedule":{"weekly":[{"on":["FRI"],"at":[{"hour":[12],"minute":[0]}]}]}}`,
		},
		{
			name:     "monthly object becomes array with numeric days",
			config:   `{"schedule":{"monthly":{"on":"last_day","at":"noon"}}}`,
			expected: `{"schedule":{"monthly":[{"on":[32],"at":[{"hour":[12],"minute":[0]}]}]}}`,
		},
		{
			name:     "monthly days are sorted and alias times collapse",
			config:   `{"schedule":{"monthly":[{"on":[15,"first_day","10"],"at":["09:00","9:00"]}]}}`,
			expected: `{"schedule":{"monthly":[{"on":[1,10,15],"at":[{"hour":[9],"minute":[0]}]}]}}`,
		},
		{
			name:     "yearly object becomes array with cron month keys",
			config:   `{"schedule":{"yearly":{"in":["march","january"],"on":10,"at":["noon",{"hour":[12],"minute":[0]}]}}}`,
			expected: `{"schedule":{"yearly":[{"in":["JAN","MAR"],"on":[10],"at":[{"hour":[12],"minute":[0]}]}]}}`,
		},
		{
			name:     "timezone is kept",
			config:   `{"schedule":{"daily":{"at":"00:30"},"timezone":"Europe/Berlin"}}`,
			expected: `{"schedule":{"daily":{"at":[{"hour":[0],"minute":[30]}]},"timezone":"Europe/Berlin"}}`,
		},
		{
			name:     "unknown day names are kept",
			config:   `{"schedule":{"weekly":{"on":"someday","at":"noon"}}}`,
			expected: `{"schedule":{"weekly":[{"on":["someday"],"at":[{"hour":[12],"minute":[0]}]}]}}`,
		},
		{
			name:     "invalid times are kept as written",
			config:   `{"schedule":{"daily":{"at":["25:00","Noon","1:5","12:00:00"]}}}`,
			expected: `{"schedule":{"daily":{"at":["12:00:00","1:5","25:00","Noon"]}}}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var config map[string]any
			require.NoError(t, json.Unmarshal([]byte(tt.config), &config))
			original, err := json.Marshal(config)
			require.NoError(t, err)

			got, err := json.Marshal(canonicalizeWatchTrigger(config))
			require.NoError(t, err)
			assert.JSONEq(t, tt.expected, string(got))

			after, err := json.Marshal(config)
			require.NoError(t, err)
			assert.JSONEq(t, string(original), string(after), "input must not be mutated")
		})
	}
}

func TestCanonicalizeWatchTrigger_nil(t *testing.T) {
	t.Parallel()
	assert.Nil(t, canonicalizeWatchTrigger(nil))
}

func TestWatchTriggerSemanticEquals(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		config string
		stored string
		equal  bool
	}{
		{
			name:   "daily at string matches stored array",
			config: `{"schedule":{"daily":{"at":"00:30"}}}`,
			stored: `{"schedule":{"daily":{"at":["00:30"]}}}`,
			equal:  true,
		},
		{
			name:   "weekly shorthand matches stored form",
			config: `{"schedule":{"weekly":{"on":"friday","at":"17:00"}}}`,
			stored: `{"schedule":{"weekly":[{"on":["FRI"],"at":["17:00"]}]}}`,
			equal:  true,
		},
		{
			name:   "hourly minute matches stored array",
			config: `{"schedule":{"hourly":{"minute":[45,15]}}}`,
			stored: `{"schedule":{"hourly":{"minute":[15,45]}}}`,
			equal:  true,
		},
		{
			name:   "weekly alias time duplicates match stored single time",
			config: `{"schedule":{"weekly":{"on":"friday","at":["noon","12:00"]}}}`,
			stored: `{"schedule":{"weekly":[{"on":["FRI"],"at":["noon"]}]}}`,
			equal:  true,
		},
		{
			name:   "monthly string and object duplicates match stored single time",
			config: `{"schedule":{"monthly":{"on":1,"at":["09:00",{"hour":9,"minute":0}]}}}`,
			stored: `{"schedule":{"monthly":[{"on":[1],"at":["09:00"]}]}}`,
			equal:  true,
		},
		{
			name:   "different daily time is a diff",
			config: `{"schedule":{"daily":{"at":"00:30"}}}`,
			stored: `{"schedule":{"daily":{"at":["01:30"]}}}`,
			equal:  false,
		},
		{
			name:   "different week day is a diff",
			config: `{"schedule":{"weekly":{"on":"monday","at":"17:00"}}}`,
			stored: `{"schedule":{"weekly":[{"on":["FRI"],"at":["17:00"]}]}}`,
			equal:  false,
		},
		{
			name:   "schedule type change is a diff",
			config: `{"schedule":{"daily":{"at":"00:30"}}}`,
			stored: `{"schedule":{"cron":"0 30 0 * * ?"}}`,
			equal:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			equal, diags := watchTriggerValue(tt.config).StringSemanticEquals(context.Background(), watchTriggerValue(tt.stored))
			require.False(t, diags.HasError(), "%v", diags)
			assert.Equal(t, tt.equal, equal)
		})
	}
}
