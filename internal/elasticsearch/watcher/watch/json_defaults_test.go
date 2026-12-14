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
	"maps"
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func searchRequest(extras map[string]any) map[string]any {
	req := map[string]any{
		"body": map[string]any{
			"query": map[string]any{
				"match_all": map[string]any{},
			},
		},
	}
	maps.Copy(req, extras)
	return map[string]any{
		"search": map[string]any{
			"request": req,
		},
	}
}

func loggingActionWithSearchTransform(reqDefaults map[string]any, level string) map[string]any {
	logging := map[string]any{
		"text": "watch fired",
	}
	if level != "" {
		logging["level"] = level
	}
	return map[string]any{
		"log": map[string]any{
			"transform": searchRequest(reqDefaults),
			"logging":   logging,
		},
	}
}

func loggingAction(level string) map[string]any {
	logging := map[string]any{
		"text": "watch fired",
	}
	if level != "" {
		logging["level"] = level
	}
	return map[string]any{
		"log": map[string]any{
			"logging": logging,
		},
	}
}

func Test_populateWatcherJSONDefaults(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		input    map[string]any
		expected map[string]any
	}{
		{
			name:  "top-level search.request missing all three keys",
			input: searchRequest(nil),
			expected: searchRequest(map[string]any{
				"rest_total_hits_as_int": true,
				"search_type":            "query_then_fetch",
				"indices":                []any{},
			}),
		},
		{
			name: "missing only rest_total_hits_as_int",
			input: searchRequest(map[string]any{
				"search_type": "query_then_fetch",
				"indices":     []any{".monitoring-es-*"},
			}),
			expected: searchRequest(map[string]any{
				"rest_total_hits_as_int": true,
				"search_type":            "query_then_fetch",
				"indices":                []any{".monitoring-es-*"},
			}),
		},
		{
			name: "explicit non-default search-request keys are preserved",
			input: searchRequest(map[string]any{
				"rest_total_hits_as_int": false,
				"search_type":            "dfs_query_then_fetch",
				"indices":                []any{".monitoring-es-*"},
			}),
			expected: searchRequest(map[string]any{
				"rest_total_hits_as_int": false,
				"search_type":            "dfs_query_then_fetch",
				"indices":                []any{".monitoring-es-*"},
			}),
		},
		{
			name: "chain inputs array defaults each named search independently",
			input: map[string]any{
				"chain": map[string]any{
					"inputs": []any{
						map[string]any{
							"first": searchRequest(nil),
						},
						map[string]any{
							"second": searchRequest(map[string]any{
								"search_type": "query_then_fetch",
							}),
						},
					},
				},
			},
			expected: map[string]any{
				"chain": map[string]any{
					"inputs": []any{
						map[string]any{
							"first": searchRequest(map[string]any{
								"rest_total_hits_as_int": true,
								"search_type":            "query_then_fetch",
								"indices":                []any{},
							}),
						},
						map[string]any{
							"second": searchRequest(map[string]any{
								"rest_total_hits_as_int": true,
								"search_type":            "query_then_fetch",
								"indices":                []any{},
							}),
						},
					},
				},
			},
		},
		{
			name: "http input request is left untouched",
			input: map[string]any{
				"http": map[string]any{
					"request": map[string]any{
						"host": "api.example",
						"path": "/v1/data",
					},
				},
			},
			expected: map[string]any{
				"http": map[string]any{
					"request": map[string]any{
						"host": "api.example",
						"path": "/v1/data",
					},
				},
			},
		},
		{
			name:  "actions nested search transform is defaulted",
			input: loggingActionWithSearchTransform(nil, ""),
			expected: loggingActionWithSearchTransform(map[string]any{
				"rest_total_hits_as_int": true,
				"search_type":            "query_then_fetch",
				"indices":                []any{},
			}, watcherDefaultLoggingLevel),
		},
		{
			name:     "logging action omitting level gets info",
			input:    loggingAction(""),
			expected: loggingAction(watcherDefaultLoggingLevel),
		},
		{
			name:     "explicit non-info logging level is preserved",
			input:    loggingAction("debug"),
			expected: loggingAction("debug"),
		},
		{
			name: "object with level but no logging key is not treated as a logging action",
			input: map[string]any{
				"level": "debug",
				"text":  "not a logging action",
			},
			expected: map[string]any{
				"level": "debug",
				"text":  "not a logging action",
			},
		},
		{
			name: "script object omitting lang gets painless",
			input: map[string]any{
				"script": map[string]any{
					"source": "return true",
				},
			},
			expected: map[string]any{
				"script": map[string]any{
					"source": "return true",
					"lang":   "painless",
				},
			},
		},
		{
			name: "object with source but no script key is not treated as a script",
			input: map[string]any{
				"source": "return true",
				"id":     "not-a-script",
			},
			expected: map[string]any{
				"source": "return true",
				"id":     "not-a-script",
			},
		},
		{
			name: "explicit non-painless lang is preserved",
			input: map[string]any{
				"script": map[string]any{
					"source": "return true",
					"lang":   "mustache",
				},
			},
			expected: map[string]any{
				"script": map[string]any{
					"source": "return true",
					"lang":   "mustache",
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := populateWatcherJSONDefaults(tt.input)
			assert.Equal(t, tt.expected, got)
		})
	}
}

func Test_populateWatcherJSONDefaults_copyOnWrite(t *testing.T) {
	t.Parallel()

	request := map[string]any{
		"body": map[string]any{
			"query": map[string]any{"match_all": map[string]any{}},
		},
	}
	search := map[string]any{"request": request}
	input := map[string]any{"search": search}

	got := populateWatcherJSONDefaults(input)

	_, hasTotalHits := request["rest_total_hits_as_int"]
	assert.False(t, hasTotalHits, "original request must not be mutated")
	_, hasSearchType := request["search_type"]
	assert.False(t, hasSearchType)
	_, hasIndices := request["indices"]
	assert.False(t, hasIndices)
	assert.Equal(t, search, input["search"])
	assert.Equal(t, request, search["request"])

	got["marker"] = true
	_, leaked := input["marker"]
	assert.False(t, leaked, "result must be a different map than the input")

	gotSearch, ok := got["search"].(map[string]any)
	require.True(t, ok)
	gotSearch["marker"] = true
	_, leaked = search["marker"]
	assert.False(t, leaked, "result search object must be a copy")

	gotRequest, ok := gotSearch["request"].(map[string]any)
	require.True(t, ok)
	gotRequest["marker"] = true
	_, leaked = request["marker"]
	assert.False(t, leaked, "result request object must be a copy")
	assert.Equal(t, true, gotRequest["rest_total_hits_as_int"])
	assert.Equal(t, "query_then_fetch", gotRequest["search_type"])
	assert.Equal(t, []any{}, gotRequest["indices"])
}

func Test_populateWatcherJSONDefaults_unchangedTreeReturnedAsIs(t *testing.T) {
	t.Parallel()

	input := searchRequest(map[string]any{
		"rest_total_hits_as_int": true,
		"search_type":            "query_then_fetch",
		"indices":                []any{},
	})
	got := populateWatcherJSONDefaults(input)
	got["marker"] = true
	_, shared := input["marker"]
	assert.True(t, shared, "unchanged input must be returned as the same map")
}

func TestJSONWithDefaultsValue_StringSemanticEquals_watcherDefaults(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	tests := []struct {
		name  string
		prior string
		next  string
		equal bool
	}{
		{
			name:  "omitted search-request keys including indices equal ES injected defaults",
			prior: `{"search":{"request":{"body":{"query":{"match_all":{}}}}}}`,
			next:  `{"search":{"request":{"body":{"query":{"match_all":{}}},"indices":[],"rest_total_hits_as_int":true,"search_type":"query_then_fetch"}}}`,
			equal: true,
		},
		{
			name:  "genuinely different search_type is unequal",
			prior: `{"search":{"request":{"body":{"query":{"match_all":{}}}}}}`,
			next:  `{"search":{"request":{"body":{"query":{"match_all":{}}},"indices":[],"rest_total_hits_as_int":true,"search_type":"dfs_query_then_fetch"}}}`,
			equal: false,
		},
		{
			name:  "redacted sentinel vs concrete secret is unequal",
			prior: `{"http":{"request":{"auth":{"basic":{"password":"::es_redacted::"}}}}}`,
			next:  `{"http":{"request":{"auth":{"basic":{"password":"super-secret"}}}}}`,
			equal: false,
		},
		{
			name:  "omitted script lang equals ES injected painless",
			prior: `{"script":{"source":"return true"}}`,
			next:  `{"script":{"source":"return true","lang":"painless"}}`,
			equal: true,
		},
		{
			name:  "omitted logging level equals ES injected info",
			prior: `{"log":{"logging":{"text":"watch fired"}}}`,
			next:  `{"log":{"logging":{"text":"watch fired","level":"info"}}}`,
			equal: true,
		},
		{
			name:  "explicit non-info logging level is unequal to omitted default",
			prior: `{"log":{"logging":{"text":"watch fired"}}}`,
			next:  `{"log":{"logging":{"text":"watch fired","level":"debug"}}}`,
			equal: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			prior := watcherJSONValue(tt.prior)
			next := watcherJSONValue(tt.next)
			equal, diags := prior.StringSemanticEquals(ctx, next)
			require.False(t, diags.HasError(), "diags: %v", diags)
			assert.Equal(t, tt.equal, equal)
		})
	}
}

func Test_populateWatcherJSONDefaults_httpRequestBody(t *testing.T) {
	t.Parallel()

	filled := func(extra map[string]any) map[string]any {
		body := map[string]any{
			"source":  map[string]any{"k": "v"},
			"lang":    "mustache",
			"options": map[string]any{"content_type": "application/json;charset=utf-8"},
		}
		maps.Copy(body, extra)
		return body
	}
	webhook := func(body any) map[string]any {
		return map[string]any{"a": map[string]any{"webhook": map[string]any{"host": "h", "body": body}}}
	}

	t.Run("webhook object body gets lang and options", func(t *testing.T) {
		in := webhook(map[string]any{"source": map[string]any{"k": "v"}})
		assert.Equal(t, webhook(filled(nil)), populateWatcherJSONDefaults(in))
		assert.Equal(t, map[string]any{"source": map[string]any{"k": "v"}}, in["a"].(map[string]any)["webhook"].(map[string]any)["body"], "input must not be mutated")
	})

	t.Run("http input request body gets lang and options", func(t *testing.T) {
		in := map[string]any{"http": map[string]any{"request": map[string]any{"body": map[string]any{"source": map[string]any{"k": "v"}}}}}
		want := map[string]any{"http": map[string]any{"request": map[string]any{"body": filled(nil)}}}
		assert.Equal(t, want, populateWatcherJSONDefaults(in))
	})

	t.Run("explicit values are preserved", func(t *testing.T) {
		body := filled(map[string]any{"options": map[string]any{"content_type": "text/plain"}})
		assert.Equal(t, webhook(body), populateWatcherJSONDefaults(webhook(body)))
	})

	t.Run("options siblings are preserved", func(t *testing.T) {
		in := webhook(map[string]any{"source": map[string]any{"k": "v"}, "options": map[string]any{"other": "x"}})
		got := populateWatcherJSONDefaults(in)["a"].(map[string]any)["webhook"].(map[string]any)["body"].(map[string]any)["options"]
		assert.Equal(t, map[string]any{"other": "x", "content_type": "application/json;charset=utf-8"}, got)
	})

	t.Run("string body is untouched", func(t *testing.T) {
		assert.Equal(t, webhook("plain"), populateWatcherJSONDefaults(webhook("plain")))
	})

	t.Run("string source gets lang only", func(t *testing.T) {
		in := webhook(map[string]any{"source": "{}"})
		want := webhook(map[string]any{"source": "{}", "lang": "mustache"})
		assert.Equal(t, want, populateWatcherJSONDefaults(in))
	})

	t.Run("body without source or with non-string non-object source is untouched", func(t *testing.T) {
		for _, body := range []any{
			map[string]any{"id": "stored-template"},
			map[string]any{"source": float64(1)},
			map[string]any{"source": []any{}},
		} {
			assert.Equal(t, webhook(body), populateWatcherJSONDefaults(webhook(body)))
		}
	})

	t.Run("explicit non-default lang is preserved and content_type is still filled", func(t *testing.T) {
		in := webhook(map[string]any{"source": map[string]any{"k": "v"}, "lang": "other"})
		want := webhook(filled(map[string]any{"lang": "other"}))
		assert.Equal(t, want, populateWatcherJSONDefaults(in))
	})

	t.Run("explicit lang with object source still gets content_type", func(t *testing.T) {
		in := webhook(map[string]any{"source": map[string]any{"k": "v"}, "lang": "mustache"})
		want := webhook(filled(nil))
		assert.Equal(t, want, populateWatcherJSONDefaults(in))
	})

	t.Run("simple input payload is untouched, including nested webhook and http keys", func(t *testing.T) {
		src := map[string]any{"source": map[string]any{"k": "v"}}
		for name, in := range map[string]map[string]any{
			"bare body":       {"simple": map[string]any{"body": src}},
			"webhook key":     {"simple": map[string]any{"webhook": map[string]any{"body": src}}},
			"http request":    {"simple": map[string]any{"http": map[string]any{"request": map[string]any{"body": src}}}},
			"two levels deep": {"simple": map[string]any{"x": map[string]any{"webhook": map[string]any{"body": src}}}},
			"inside an array": {"simple": map[string]any{"a": []any{map[string]any{"http": map[string]any{"request": map[string]any{"body": src}}}}}},
			"in chain": {"chain": map[string]any{"inputs": []any{
				map[string]any{"s": map[string]any{"simple": map[string]any{"webhook": map[string]any{"body": src}}}},
			}}},
			"http request in chain": {"chain": map[string]any{"inputs": []any{
				map[string]any{"s": map[string]any{"simple": map[string]any{"http": map[string]any{"request": map[string]any{"body": src}}}}},
			}}},
		} {
			assert.Equal(t, in, populateWatcherInputJSONDefaults(in), name)
		}
	})

	t.Run("a key named simple outside the input type position is not literal", func(t *testing.T) {
		src := map[string]any{"source": map[string]any{"k": "v"}}
		filledBody := filled(nil)

		// An action id named "simple" (actions attribute, generic walk).
		actions := map[string]any{"simple": map[string]any{"webhook": map[string]any{"body": src}}}
		wantActions := map[string]any{"simple": map[string]any{"webhook": map[string]any{"body": filledBody}}}
		assert.Equal(t, wantActions, populateWatcherJSONDefaults(actions))

		// A chain sub-input named "simple" whose value is an http input.
		chain := map[string]any{"chain": map[string]any{"inputs": []any{
			map[string]any{"simple": map[string]any{"http": map[string]any{"request": map[string]any{"body": src}}}},
		}}}
		wantChain := map[string]any{"chain": map[string]any{"inputs": []any{
			map[string]any{"simple": map[string]any{"http": map[string]any{"request": map[string]any{"body": filledBody}}}},
		}}}
		assert.Equal(t, wantChain, populateWatcherInputJSONDefaults(chain))

		// A "simple" key inside an http input's own payload is not an input type.
		httpInput := map[string]any{"http": map[string]any{"request": map[string]any{"body": src, "params": map[string]any{"simple": "x"}}}}
		wantHTTP := map[string]any{"http": map[string]any{"request": map[string]any{"body": filledBody, "params": map[string]any{"simple": "x"}}}}
		assert.Equal(t, wantHTTP, populateWatcherInputJSONDefaults(httpInput))
	})

	t.Run("existing defaults still apply inside a simple payload", func(t *testing.T) {
		in := map[string]any{"simple": map[string]any{"script": map[string]any{"source": "x"}}}
		want := map[string]any{"simple": map[string]any{"script": map[string]any{"source": "x", "lang": "painless"}}}
		assert.Equal(t, want, populateWatcherInputJSONDefaults(in))
	})

	t.Run("non-map options is left alone", func(t *testing.T) {
		for _, opts := range []any{"x", nil, float64(1)} {
			in := webhook(map[string]any{"source": map[string]any{"k": "v"}, "lang": "mustache", "options": opts})
			assert.Equal(t, in, populateWatcherJSONDefaults(in))
		}
	})

	t.Run("input is not mutated and unchanged trees are returned as is", func(t *testing.T) {
		snapshot := func(v map[string]any) string {
			b, err := json.Marshal(v)
			require.NoError(t, err)
			return string(b)
		}

		partial := webhook(map[string]any{
			"source":  map[string]any{"k": "v"},
			"options": map[string]any{"other": "x"},
		})
		before := snapshot(partial)
		_ = populateWatcherJSONDefaults(partial)
		assert.Equal(t, before, snapshot(partial), "input must not be mutated")

		httpIn := map[string]any{"http": map[string]any{"request": map[string]any{"body": map[string]any{"source": map[string]any{"k": "v"}}}}}
		before = snapshot(httpIn)
		_ = populateWatcherInputJSONDefaults(httpIn)
		assert.Equal(t, before, snapshot(httpIn), "input must not be mutated")

		complete := webhook(filled(nil))
		got := populateWatcherJSONDefaults(complete)
		assert.Equal(t, reflect.ValueOf(complete).Pointer(), reflect.ValueOf(got).Pointer(), "unchanged tree must be returned as is")
	})

	t.Run("search request body is untouched", func(t *testing.T) {
		in := map[string]any{"search": map[string]any{"request": map[string]any{
			"indices": []any{}, "search_type": "query_then_fetch", "rest_total_hits_as_int": true,
			"body": map[string]any{"source": map[string]any{"k": "v"}},
		}}}
		assert.Equal(t, in, populateWatcherJSONDefaults(in))
	})
}

func TestJSONWithDefaultsValue_StringSemanticEquals_webhookBodyDefaults(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	const (
		bodyBare     = `{"webhook":{"body":{"source":{"x":1}}}}`
		bodyFilled   = `{"webhook":{"body":{"source":{"x":1},"lang":"mustache","options":{"content_type":"application/json;charset=utf-8"}}}}`
		bodyOther    = `{"webhook":{"body":{"source":{"x":1},"lang":"other","options":{"content_type":"application/json;charset=utf-8"}}}}`
		stringBare   = `{"webhook":{"body":{"source":"{}"}}}`
		stringLang   = `{"webhook":{"body":{"source":"{}","lang":"mustache"}}}`
		stringOpts   = `{"webhook":{"body":{"source":"{}","lang":"mustache","options":{"content_type":"application/json;charset=utf-8"}}}}`
		simpleBare   = `{"simple":{"webhook":{"body":{"source":{"x":1}}}}}`
		simpleLang   = `{"simple":{"webhook":{"body":{"source":{"x":1},"lang":"mustache"}}}}`
		simpleBody   = `{"simple":{"body":{"source":{"x":1}}}}`
		simpleBodyL  = `{"simple":{"body":{"source":{"x":1},"lang":"mustache"}}}`
		chainSimple  = `{"chain":{"inputs":[{"s":{"simple":{"webhook":{"body":{"source":{"x":1}}}}}}]}}`
		chainSimpleL = `{"chain":{"inputs":[{"s":{"simple":{"webhook":{"body":{"source":{"x":1},"lang":"mustache"}}}}}]}}`
		chainNamed   = `{"chain":{"inputs":[{"simple":{"http":{"request":{"body":{"source":{"x":1}}}}}}]}}`
		chainNamedF  = `{"chain":{"inputs":[{"simple":{"http":{"request":{"body":{"source":{"x":1},"lang":"mustache","options":{"content_type":"application/json;charset=utf-8"}}}}}}]}}`
	)

	tests := []struct {
		name      string
		prior     string
		next      string
		isInput   bool
		wantEqual bool
	}{
		{name: "webhook object body omitting defaults equals injected defaults", prior: bodyBare, next: bodyFilled, wantEqual: true},
		{name: "a different explicit lang is unequal", prior: bodyBare, next: bodyOther, wantEqual: false},
		{name: "explicit lang change is unequal", prior: bodyFilled, next: bodyOther, wantEqual: false},
		{name: "string source equals injected lang", prior: stringBare, next: stringLang, wantEqual: true},
		{name: "string source does not equal injected options", prior: stringBare, next: stringOpts, wantEqual: false},
		{name: "simple payload with a webhook key: adding lang is a real change on input", prior: simpleBare, next: simpleLang, isInput: true, wantEqual: false},
		{name: "simple payload with a bare body: adding lang is a real change on input", prior: simpleBody, next: simpleBodyL, isInput: true, wantEqual: false},
		{name: "chain-nested simple payload: adding lang is a real change on input", prior: chainSimple, next: chainSimpleL, isInput: true, wantEqual: false},
		{name: "chain sub-input named simple holding http: injected defaults are equal on input", prior: chainNamed, next: chainNamedF, isInput: true, wantEqual: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			mk := watcherJSONValue
			if tt.isInput {
				mk = watcherInputJSONValue
			}
			equal, diags := mk(tt.prior).StringSemanticEquals(ctx, mk(tt.next))
			require.False(t, diags.HasError(), "diags: %v", diags)
			assert.Equal(t, tt.wantEqual, equal)
		})
	}

	t.Run("action id simple: injected defaults are equal under the generic walk", func(t *testing.T) {
		t.Parallel()
		actionsBare := `{"simple":{"webhook":{"body":{"source":{"x":1}}}}}`
		actionsFilled := `{"simple":{"webhook":{"body":{"source":{"x":1},"lang":"mustache","options":{"content_type":"application/json;charset=utf-8"}}}}}`
		equal, diags := watcherJSONValue(actionsBare).StringSemanticEquals(ctx, watcherJSONValue(actionsFilled))
		require.False(t, diags.HasError(), "diags: %v", diags)
		assert.True(t, equal)
	})
}
