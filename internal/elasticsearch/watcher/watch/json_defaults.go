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
	"maps"
	"slices"

	"github.com/elastic/terraform-provider-elasticstack/internal/utils/customtypes"
)

const (
	watcherDefaultSearchType   = "query_then_fetch"
	watcherDefaultScriptLang   = "painless"
	watcherDefaultLoggingLevel = "info"
	watcherDefaultBodyLang     = "mustache"
	watcherDefaultBodyType     = "application/json;charset=utf-8"
)

// populateWatcherJSONDefaults copy-on-write walks a Watcher JSON object and
// fills Elasticsearch-injected defaults used for semantic equality:
//
//   - On every object with a "search" key whose value is an object containing a
//     "request" object, absent rest_total_hits_as_int, search_type, and indices
//     are filled on that request only (never on http.request).
//   - On every object with a "script" key whose value is an object, absent lang
//     is filled with "painless".
//   - On every object with a "logging" key whose value is an object, absent
//     level is filled with "info".
//   - On every webhook action and http input request whose "body" is an object
//     with a "source", absent lang is filled with "mustache" and, when the
//     source is an object, absent options.content_type with
//     "application/json;charset=utf-8". This rule is not applied inside a
//     simple input's payload (see populateWatcherInputJSONDefaults).
//
// The input tree is never mutated. Unchanged subtrees are returned as-is.
func populateWatcherJSONDefaults(model map[string]any) map[string]any {
	if model == nil {
		return nil
	}
	out, _ := walkWatcherJSONMap(model, walkGeneric)
	return out
}

// populateWatcherInputJSONDefaults is populateWatcherJSONDefaults for the
// watch input attribute. Only here is a "simple" key an input type whose value
// is literal user data, so only here is the HTTP request body rule suppressed
// inside it.
func populateWatcherInputJSONDefaults(model map[string]any) map[string]any {
	if model == nil {
		return nil
	}
	out, _ := walkWatcherJSONMap(model, walkInputRoot)
	return out
}

// walkContext tracks where the walk is inside a watch input, so that the
// "simple" key is only treated as the literal-payload input type where it
// actually is one. It is not a key-name match: an action id or a chain
// sub-input name of "simple" is not a simple input.
type walkContext int

const (
	// walkGeneric is any position with no special meaning.
	walkGeneric walkContext = iota
	// walkInputRoot is an object whose keys are input types (the input
	// attribute itself, or the value of a named chain sub-input).
	walkInputRoot
	// walkChain is the value of a "chain" input type.
	walkChain
	// walkChainInputs is the "inputs" array of a chain input.
	walkChainInputs
	// walkNamedInputs is an element of a chain's "inputs": an object whose
	// keys are user-chosen sub-input names.
	walkNamedInputs
	// walkLiteral is inside a simple input's payload: user data, not Watcher
	// configuration.
	walkLiteral
)

func childWalkContext(ctx walkContext, key string) walkContext {
	switch ctx {
	case walkLiteral:
		return walkLiteral
	case walkInputRoot:
		switch key {
		case "simple":
			return walkLiteral
		case "chain":
			return walkChain
		}
	case walkChain:
		if key == "inputs" {
			return walkChainInputs
		}
	case walkNamedInputs:
		return walkInputRoot
	}
	return walkGeneric
}

func walkWatcherJSONValue(v any, ctx walkContext) (any, bool) {
	switch t := v.(type) {
	case map[string]any:
		return walkWatcherJSONMap(t, ctx)
	case []any:
		return walkWatcherJSONSlice(t, ctx)
	default:
		return v, false
	}
}

// walkWatcherJSONMap walks m. The HTTP request body rule is not applied when
// ctx is walkLiteral; the other rules apply everywhere.
func walkWatcherJSONMap(m map[string]any, ctx walkContext) (map[string]any, bool) {
	if m == nil {
		return m, false
	}

	var result map[string]any
	changed := false

	current := func() map[string]any {
		if result != nil {
			return result
		}
		return m
	}
	ensure := func() map[string]any {
		if result == nil {
			result = maps.Clone(m)
		}
		return result
	}

	for k, v := range m {
		newV, childChanged := walkWatcherJSONValue(v, childWalkContext(ctx, k))
		if childChanged {
			ensure()[k] = newV
			changed = true
		}
	}

	if search, ok := current()["search"].(map[string]any); ok {
		if request, ok := search["request"].(map[string]any); ok {
			newReq, reqChanged := fillSearchRequestDefaults(request)
			if reqChanged {
				newSearch := maps.Clone(search)
				newSearch["request"] = newReq
				ensure()["search"] = newSearch
				changed = true
			}
		}
	}

	if script, ok := current()["script"].(map[string]any); ok {
		newScript, scriptChanged := fillScriptLangDefault(script)
		if scriptChanged {
			ensure()["script"] = newScript
			changed = true
		}
	}

	if logging, ok := current()["logging"].(map[string]any); ok {
		newLogging, loggingChanged := fillLoggingLevelDefault(logging)
		if loggingChanged {
			ensure()["logging"] = newLogging
			changed = true
		}
	}

	if ctx != walkLiteral {
		if webhook, ok := current()["webhook"].(map[string]any); ok {
			newWebhook, webhookChanged := fillHTTPRequestBodyDefaults(webhook)
			if webhookChanged {
				ensure()["webhook"] = newWebhook
				changed = true
			}
		}

		if httpInput, ok := current()["http"].(map[string]any); ok {
			if request, ok := httpInput["request"].(map[string]any); ok {
				newReq, reqChanged := fillHTTPRequestBodyDefaults(request)
				if reqChanged {
					newHTTP := maps.Clone(httpInput)
					newHTTP["request"] = newReq
					ensure()["http"] = newHTTP
					changed = true
				}
			}
		}
	}

	if !changed {
		return m, false
	}
	return result, true
}

func walkWatcherJSONSlice(s []any, ctx walkContext) ([]any, bool) {
	if s == nil {
		return s, false
	}

	var result []any
	changed := false

	for i, v := range s {
		elemCtx := ctx
		if ctx == walkChainInputs {
			elemCtx = walkNamedInputs
		}
		newV, childChanged := walkWatcherJSONValue(v, elemCtx)
		if childChanged {
			if result == nil {
				result = slices.Clone(s)
			}
			result[i] = newV
			changed = true
		}
	}

	if !changed {
		return s, false
	}
	return result, true
}

func fillSearchRequestDefaults(request map[string]any) (map[string]any, bool) {
	_, hasTotalHits := request["rest_total_hits_as_int"]
	_, hasSearchType := request["search_type"]
	_, hasIndices := request["indices"]
	if hasTotalHits && hasSearchType && hasIndices {
		return request, false
	}

	out := maps.Clone(request)
	if !hasTotalHits {
		out["rest_total_hits_as_int"] = true
	}
	if !hasSearchType {
		out["search_type"] = watcherDefaultSearchType
	}
	if !hasIndices {
		out["indices"] = []any{}
	}
	return out, true
}

// fillHTTPRequestBodyDefaults fills the defaults Elasticsearch injects into an
// HTTP request template body given as an object with a "source": lang is
// injected for a string or an object source, and options.content_type only for
// an object source (Elasticsearch serialises an object source to a string when
// content_type is set explicitly to a non-default value; that case cannot be
// normalized and is left alone).
func fillHTTPRequestBodyDefaults(request map[string]any) (map[string]any, bool) {
	body, ok := request["body"].(map[string]any)
	if !ok {
		return request, false
	}
	source, hasSource := body["source"]
	if !hasSource {
		return request, false
	}
	_, objectSource := source.(map[string]any)
	if _, stringSource := source.(string); !objectSource && !stringSource {
		return request, false
	}

	_, hasLang := body["lang"]
	rawOptions, hasOptions := body["options"]
	options, optionsIsMap := rawOptions.(map[string]any)
	_, hasContentType := options["content_type"]
	// A non-object options value is invalid (Elasticsearch rejects it); leave it
	// alone rather than replacing the user's value.
	needContentType := objectSource && !hasContentType && (!hasOptions || optionsIsMap)
	if hasLang && !needContentType {
		return request, false
	}

	newBody := maps.Clone(body)
	if !hasLang {
		newBody["lang"] = watcherDefaultBodyLang
	}
	if needContentType {
		newOptions := maps.Clone(options)
		if newOptions == nil {
			newOptions = map[string]any{}
		}
		newOptions["content_type"] = watcherDefaultBodyType
		newBody["options"] = newOptions
	}
	out := maps.Clone(request)
	out["body"] = newBody
	return out, true
}

func fillScriptLangDefault(script map[string]any) (map[string]any, bool) {
	if _, hasLang := script["lang"]; hasLang {
		return script, false
	}
	out := maps.Clone(script)
	out["lang"] = watcherDefaultScriptLang
	return out, true
}

func fillLoggingLevelDefault(logging map[string]any) (map[string]any, bool) {
	if _, hasLevel := logging["level"]; hasLevel {
		return logging, false
	}
	out := maps.Clone(logging)
	out["level"] = watcherDefaultLoggingLevel
	return out, true
}

func watcherJSONType() customtypes.JSONWithDefaultsType[map[string]any] {
	return customtypes.NewJSONWithDefaultsType(populateWatcherJSONDefaults)
}

func watcherInputJSONType() customtypes.JSONWithDefaultsType[map[string]any] {
	return customtypes.NewJSONWithDefaultsType(populateWatcherInputJSONDefaults)
}

func watcherJSONValue(s string) customtypes.JSONWithDefaultsValue[map[string]any] {
	return customtypes.NewJSONWithDefaultsValue(s, populateWatcherJSONDefaults)
}

func watcherInputJSONValue(s string) customtypes.JSONWithDefaultsValue[map[string]any] {
	return customtypes.NewJSONWithDefaultsValue(s, populateWatcherInputJSONDefaults)
}

func watcherJSONNull() customtypes.JSONWithDefaultsValue[map[string]any] {
	return customtypes.NewJSONWithDefaultsNull(populateWatcherJSONDefaults)
}
