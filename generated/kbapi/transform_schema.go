//go:build ignore

package main

import (
	"bytes"
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"log"
	"maps"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/google/go-cmp/cmp"
	"gopkg.in/yaml.v3"
)

func main() {
	_inFile := flag.String("i", "", "input file")
	_outFile := flag.String("o", "", "output file")
	flag.Parse()

	inFile := *_inFile
	outFile := *_outFile

	if inFile == "" || outFile == "" {
		flag.Usage()
		os.Exit(1)
	}

	outDir, _ := path.Split(outFile)
	if !pathExists(outDir) {
		if err := os.MkdirAll(outDir, 0755); err != nil {
			log.Fatalf("failed to create directory %q: %v", outDir, err)
		}
	}

	bytes, err := os.ReadFile(inFile)
	if err != nil {
		log.Fatalf("failed to read file %q: %v", inFile, err)
	}

	var schema Schema
	err = yaml.Unmarshal(bytes, &schema)
	if err != nil {
		log.Fatalf("failed to unmarshal schema from %q: %v", inFile, err)
	}

	// Run each transform
	for _, fn := range transformers {
		fn(&schema)
	}

	saveFile(schema, outFile)
}

// pathExists checks if path exists.
func pathExists(path string) bool {
	_, err := os.Stat(path)
	return !errors.Is(err, os.ErrNotExist)
}

// saveFile marshal and writes obj to path.
func saveFile(obj any, path string) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(obj); err != nil {
		log.Fatalf("failed to marshal to file %q: %v", path, err)
	}

	if err := os.WriteFile(path, buf.Bytes(), 0664); err != nil {
		log.Fatalf("failed to write file %q: %v", path, err)
	}
}

// ============================================================================

type Schema struct {
	Paths      map[string]*Path `yaml:"paths"`
	Version    string           `yaml:"openapi"`
	Tags       []Map            `yaml:"tags,omitempty"`
	Servers    []Map            `yaml:"servers,omitempty"`
	Components Map              `yaml:"components,omitempty"`
	Security   []Map            `yaml:"security,omitempty"`
	Info       Map              `yaml:"info"`
}

func (s Schema) GetPath(path string) *Path {
	return s.Paths[path]
}

func (s Schema) MustGetPath(path string) *Path {
	p := s.GetPath(path)
	if p == nil {
		log.Panicf("Path not found: %q", path)
	}
	return p
}

// ============================================================================

type Path struct {
	Parameters []Map `yaml:"parameters,omitempty"`
	Get        Map   `yaml:"get,omitempty"`
	Patch      Map   `yaml:"patch,omitempty"`
	Post       Map   `yaml:"post,omitempty"`
	Put        Map   `yaml:"put,omitempty"`
	Delete     Map   `yaml:"delete,omitempty"`
}

func (p Path) Endpoints(yield func(key string, endpoint Map) bool) {
	if p.Get != nil {
		if !yield("get", p.Get) {
			return
		}
	}
	if p.Post != nil {
		if !yield("post", p.Post) {
			return
		}
	}
	if p.Put != nil {
		if !yield("put", p.Put) {
			return
		}
	}
	if p.Patch != nil {
		if !yield("patch", p.Patch) {
			return
		}
	}
	if p.Delete != nil {
		if !yield("delete", p.Delete) {
			return
		}
	}
}

func (p Path) GetEndpoint(method string) Map {
	switch method {
	case "get":
		return p.Get
	case "post":
		return p.Post
	case "put":
		return p.Put
	case "patch":
		return p.Patch
	case "delete":
		return p.Delete
	default:
		log.Panicf("Unhandled method: %q", method)
	}
	return nil
}

func (p Path) MustGetEndpoint(method string) Map {
	endpoint := p.GetEndpoint(method)
	if endpoint == nil {
		log.Panicf("Method not found: %q", method)
	}
	return endpoint
}

func (p *Path) SetEndpoint(method string, endpoint Map) {
	switch method {
	case "get":
		p.Get = endpoint
	case "post":
		p.Post = endpoint
	case "put":
		p.Put = endpoint
	case "patch":
		p.Patch = endpoint
	case "delete":
		p.Delete = endpoint
	default:
		log.Panicf("Invalid method %q", method)
	}
}

// ============================================================================

type Map map[string]any

func (m Map) Keys() []string {
	keys := slices.Collect(maps.Keys(m))
	slices.Sort(keys)
	return keys
}

func (m Map) Has(key string) bool {
	_, ok := m.Get(key)
	return ok
}

func (m Map) Get(key string) (any, bool) {
	rootKey, subKeys, found := strings.Cut(key, ".")
	if found {
		switch t := m[rootKey].(type) {
		case Map:
			return t.Get(subKeys)
		case map[string]any:
			return Map(t).Get(subKeys)
		case Slice:
			return t.Get(subKeys)
		case []any:
			return Slice(t).Get(subKeys)
		default:
			rootKey = key
		}
	}

	value, ok := m[rootKey]
	return value, ok
}

func (m Map) MustGet(key string) any {
	v, ok := m.Get(key)
	if !ok {
		log.Panicf("%q not found", key)
	}
	return v
}

func (m Map) GetSlice(key string) (Slice, bool) {
	value, ok := m.Get(key)
	if !ok {
		return nil, false
	}

	switch t := value.(type) {
	case Slice:
		return t, true
	case []any:
		return t, true
	}

	log.Panicf("%q is not a slice", key)
	return nil, false
}

func (m Map) MustGetSlice(key string) Slice {
	v, ok := m.GetSlice(key)
	if !ok {
		log.Panicf("%q not found", key)
	}
	return v
}

func (m Map) GetMap(key string) (Map, bool) {
	value, ok := m.Get(key)
	if !ok {
		return nil, false
	}

	switch t := value.(type) {
	case Map:
		return t, true
	case map[string]any:
		return t, true
	}

	log.Panicf("%q is not a map", key)
	return nil, false
}

func (m Map) MustGetMap(key string) Map {
	v, ok := m.GetMap(key)
	if !ok {
		log.Panicf("%q not found", key)
	}
	return v
}

func (m Map) Set(key string, value any) {
	rootKey, subKeys, found := strings.Cut(key, ".")
	if found {
		if v, ok := m[rootKey]; ok {
			switch t := v.(type) {
			case Slice:
				t.Set(subKeys, value)
			case []any:
				Slice(t).Set(subKeys, value)
			case Map:
				t.Set(subKeys, value)
			case map[string]any:
				Map(t).Set(subKeys, value)
			}
		} else {
			subMap := Map{}
			subMap.Set(subKeys, value)
			m[rootKey] = subMap
		}
	} else {
		m[rootKey] = value
	}
}

func (m Map) Move(src string, dst string) {
	value := m.MustGet(src)
	m.Set(dst, value)
	m.Delete(src)
}

func (m Map) Delete(key string) bool {
	rootKey, subKeys, found := strings.Cut(key, ".")
	if found {
		if v, ok := m[rootKey]; ok {
			switch t := v.(type) {
			case Slice:
				return t.Delete(subKeys)
			case []any:
				return Slice(t).Delete(subKeys)
			case Map:
				return t.Delete(subKeys)
			case map[string]any:
				return Map(t).Delete(subKeys)
			}
		}
	} else {
		delete(m, rootKey)
		return true
	}
	return false
}

func (m Map) MustDelete(key string) {
	if !m.Delete(key) {
		log.Panicf("%q not found", key)
	}
}

func normalizeComparableSchemaValue(value any) any {
	switch t := value.(type) {
	case Map:
		normalized := make(map[string]any, len(t))
		for key, value := range t {
			normalized[key] = normalizeComparableSchemaValue(value)
		}
		return normalized
	case map[string]any:
		normalized := make(map[string]any, len(t))
		for key, value := range t {
			normalized[key] = normalizeComparableSchemaValue(value)
		}
		return normalized
	case Slice:
		normalized := make([]any, len(t))
		for i, value := range t {
			normalized[i] = normalizeComparableSchemaValue(value)
		}
		return normalized
	case []any:
		normalized := make([]any, len(t))
		for i, value := range t {
			normalized[i] = normalizeComparableSchemaValue(value)
		}
		return normalized
	default:
		return value
	}
}

func (m Map) CreateRef(schema *Schema, name string, key string) Map {
	refTarget := m.MustGet(key) // Check the full path
	refPath := fmt.Sprintf("schemas.%s", name)
	refValue := Map{"$ref": fmt.Sprintf("#/components/schemas/%s", name)}

	// If the component schema already exists and is not the same, panic
	writeComponent := true
	if existing, ok := schema.Components.Get(refPath); ok {
		if cmp.Equal(normalizeComparableSchemaValue(refTarget), normalizeComparableSchemaValue(existing)) {
			writeComponent = false
		} else {
			log.Printf("Component schema diff for %q (-refTarget +existing):\n%s", refPath, cmp.Diff(normalizeComparableSchemaValue(refTarget), normalizeComparableSchemaValue(existing)))
			log.Panicf("Component schema key already in use and not an exact duplicate: %q", refPath)
			return nil
		}
	}

	var parent any
	var childKey string
	// Get the parent of the refTarget
	i := strings.LastIndex(key, ".")
	if i == -1 {
		parent = m
		childKey = key
	} else {
		parent = m.MustGet(key[:i])
		childKey = key[i+1:]
	}

	doMap := func(target Map, key string) {
		if writeComponent {
			schema.Components.Set(refPath, target.MustGet(key))
		}
		target.Set(key, refValue)
	}

	doSlice := func(target Slice, key string) {
		index := target.atoi(key)
		if writeComponent {
			schema.Components.Set(refPath, target[index])
		}
		target[index] = refValue
	}

	switch t := parent.(type) {
	case map[string]any:
		doMap(Map(t), childKey)
	case Map:
		doMap(t, childKey)
	case []any:
		doSlice(Slice(t), childKey)
	case Slice:
		doSlice(t, childKey)
	default:
		log.Panicf("Cannot create a ref of target type %T at %q", parent, key)
	}

	return refValue
}

func (m Map) Iterate(iteratee func(key string, node Map)) {
	joinPath := func(existing string, next string) string {
		if existing == "" {
			return next
		} else {
			return fmt.Sprintf("%s.%s", existing, next)
		}
	}
	joinIndex := func(existing string, next int) string {
		if existing == "" {
			return fmt.Sprintf("%d", next)
		} else {
			return fmt.Sprintf("%s.%d", existing, next)
		}
	}

	var iterate func(key string, val any)
	iterate = func(key string, val any) {
		switch tval := val.(type) {
		case []any:
			iterate(key, Slice(tval))
		case Slice:
			for i, v := range tval {
				iterate(joinIndex(key, i), v)
			}
		case map[string]any:
			iterate(key, Map(tval))
		case Map:
			for _, k := range tval.Keys() {
				iterate(joinPath(key, k), tval[k])
			}
			iteratee(key, tval)
		}
	}

	iterate("", m)
}

// ============================================================================

type Slice []any

func (s Slice) Get(key string) (any, bool) {
	rootKey, subKeys, found := strings.Cut(key, ".")
	index := s.atoi(rootKey)

	if found {
		switch t := s[index].(type) {
		case Slice:
			return t.Get(subKeys)
		case []any:
			return Slice(t).Get(subKeys)
		case Map:
			return t.Get(subKeys)
		case map[string]any:
			return Map(t).Get(subKeys)
		}
	}

	value := s[index]
	return value, true
}

func (s Slice) GetMap(key string) (Map, bool) {
	value, ok := s.Get(key)
	if !ok {
		return nil, false
	}

	switch t := value.(type) {
	case Map:
		return t, true
	case map[string]any:
		return t, true
	}

	log.Panicf("%q is not a map", key)
	return nil, false
}

func (s Slice) MustGetMap(key string) Map {
	v, ok := s.GetMap(key)
	if !ok {
		log.Panicf("%q not found", key)
	}
	return v
}

func (s Slice) Set(key string, value any) {
	rootKey, subKeys, found := strings.Cut(key, ".")
	index := s.atoi(rootKey)
	if found {
		v := s[index]
		switch t := v.(type) {
		case Slice:
			t.Set(subKeys, value)
		case []any:
			Slice(t).Set(subKeys, value)
		case Map:
			t.Set(subKeys, value)
		case map[string]any:
			Map(t).Set(subKeys, value)
		}
	} else {
		s[index] = value
	}
}

func (s Slice) Delete(key string) bool {
	rootKey, subKeys, found := strings.Cut(key, ".")
	index := s.atoi(rootKey)
	if found {
		item := (s)[index]
		switch t := item.(type) {
		case Slice:
			return t.Delete(subKeys)
		case []any:
			return Slice(t).Delete(subKeys)
		case Map:
			return t.Delete(subKeys)
		case map[string]any:
			return Map(t).Delete(subKeys)
		}
	} else {
		log.Panicf("Unable to delete from slice directly")
		return true
	}
	return false
}

func (s Slice) Contains(value string) bool {
	for _, v := range s {
		s, ok := v.(string)
		if !ok {
			continue
		}
		if value == s {
			return true
		}
	}

	return false
}

func (s Slice) atoi(key string) int {
	index, err := strconv.Atoi(key)
	if err != nil {
		log.Panicf("Failed to parse slice index key %q: %v", key, err)
	}
	if index < 0 || index >= len(s) {
		log.Panicf("Slice index is out of bounds (%d, target slice len: %d)", index, len(s))
	}
	return index
}

// ============================================================================

type TransformFunc func(schema *Schema)

var transformers = []TransformFunc{
	injectDashboardAPIPaths,
	transformRemoveKbnXsrf,
	transformRemoveApiVersionParam,
	transformSimplifyContentType,
	transformAddMisingDescriptions,
	transformKibanaPaths,
	transformFleetPaths,
	removeBrokenDiscriminator,
	fixStreamsForkWhere,
	fixPutSecurityRoleName,
	fixGetSpacesParams,
	fixSpaceResponseSchemas,
	fixVisualizationIdParam,
	fixSecurityExceptionListItems,
	removeDuplicateOneOfRefs,
	transformRemoveAnyOfWhenOneOfPresent,
	fixDashboardPanelItemRefs,
	fixVisByValueConfig,
	transformRemoveAllOfObjectDefaults,
	transformCollapseStringEnumAnyOf,
	transformUnwrapSingleBranchAnyOf,
	transformUnwrapAllOfContainingUnion,
	fixControlValuesSourceSchemas,
	fixSyntheticsMonitorModels,
	fixSyntheticsMonitorParams,
	fixAlertingRuleBody,
	fixCasesTemplateTagsQueryParameter,
	fixCasesAttachmentTypeFilterParameter,
	fixSloFloatFormats,
	fixSloSettingsPreventInitialBackfillOptional,
	transformRemoveExamples,
	transformRemoveUnusedComponents,
	transformOmitEmptyNullable,
}

//go:embed dashboard-paths.json
var dashboardPathsJSON string

// injectDashboardAPIPaths merges dashboard HTTP path definitions that are not
// yet fully described in the upstream Kibana OpenAPI export (redirect stubs only).
// Component schemas come from upstream under the Kibana_HTTP_APIs_* prefix.
func injectDashboardAPIPaths(schema *Schema) {
	var dashboardPaths Schema
	if err := yaml.Unmarshal([]byte(dashboardPathsJSON), &dashboardPaths); err != nil {
		log.Fatalf("failed to unmarshal dashboard-paths.json: %v", err)
	}
	for path, pathInfo := range dashboardPaths.Paths {
		schema.Paths[path] = pathInfo
	}
}

// transformRemoveKbnXsrf removes the kbn-xsrf header as it	is already applied
// in the client.
func transformRemoveKbnXsrf(schema *Schema) {
	removeKbnXsrf := func(node any) bool {
		param := node.(Map)
		if v, ok := param["name"]; ok {
			name := v.(string)
			if strings.HasSuffix(name, "kbn_xsrf") || strings.HasSuffix(name, "kbn-xsrf") {
				return true
			}
		}
		// Data_views_kbn_xsrf, Saved_objects_kbn_xsrf, etc
		if v, ok := param["$ref"]; ok {
			ref := v.(string)
			if strings.HasSuffix(ref, "kbn_xsrf") || strings.HasSuffix(ref, "kbn-xsrf") {
				return true
			}
		}
		return false
	}

	for _, pathInfo := range schema.Paths {
		for _, endpoint := range pathInfo.Endpoints {
			if params, ok := endpoint.GetSlice("parameters"); ok {
				params = slices.DeleteFunc(params, removeKbnXsrf)
				endpoint["parameters"] = params
			}
		}
	}
}

// transformRemoveApiVersionParam removes the Elastic API Version query
// parameter header.
func transformRemoveApiVersionParam(schema *Schema) {
	removeApiVersion := func(node any) bool {
		param := node.(Map)
		if name, ok := param["name"]; ok && name == "elastic-api-version" {
			return true
		}
		return false
	}

	for _, pathInfo := range schema.Paths {
		for _, endpoint := range pathInfo.Endpoints {
			if params, ok := endpoint.GetSlice("parameters"); ok {
				params = slices.DeleteFunc(params, removeApiVersion)
				endpoint["parameters"] = params
			}
		}
	}
}

// transformSimplifyContentType simplifies Content-Type headers such as
// 'application/json; Elastic-Api-Version=2023-10-31' by stripping everything
// after the ';'.
func transformSimplifyContentType(schema *Schema) {
	simplifyContentType := func(fields Map) {
		if content, ok := fields.GetMap("content"); ok {
			for key := range content {
				newKey, _, found := strings.Cut(key, ";")
				if found {
					content.Move(key, newKey)
				}
			}
		}
	}

	for _, pathInfo := range schema.Paths {
		for _, endpoint := range pathInfo.Endpoints {
			if req, ok := endpoint.GetMap("requestBody"); ok {
				simplifyContentType(req)
			}
			if resp, ok := endpoint.GetMap("responses"); ok {
				for code := range resp {
					simplifyContentType(resp.MustGetMap(code))
				}
			}
		}
	}

	if responses, ok := schema.Components.GetMap("responses"); ok {
		for key := range responses {
			resp := responses.MustGetMap(key)
			simplifyContentType(resp)
		}
	}
}

// transformAddMisingDescriptions adds descriptions to each path missing one.
func transformAddMisingDescriptions(schema *Schema) {
	for _, pathInfo := range schema.Paths {
		for _, endpoint := range pathInfo.Endpoints {
			responses, ok := endpoint.GetMap("responses")
			if !ok {
				continue
			}

			for code := range responses {
				response := responses.MustGetMap(code)
				if _, ok := response["description"]; !ok {
					response["description"] = ""
				}
			}
		}
	}
}

// transformKibanaPaths fixes the Kibana paths.
func transformKibanaPaths(schema *Schema) {
	// Convert any paths needing it to /s/{spaceId} variants
	spaceIdPaths := []string{
		"/api/data_views",
		"/api/data_views/data_view",
		"/api/data_views/data_view/{viewId}",
		"/api/maintenance_window",
		"/api/maintenance_window/{id}",
		"/api/actions/connector/{id}",
		"/api/actions/connectors",
		"/api/data_views/default",
		"/api/detection_engine/rules",
		"/api/exception_lists",
		"/api/exception_lists/items",
		"/api/lists",
		"/api/lists/index",
		"/api/lists/items",
	}

	// Add a spaceId parameter if not already present
	if _, ok := schema.Components.Get("parameters.spaceId"); !ok {
		schema.Components.Set("parameters.spaceId", Map{
			"in":          "path",
			"name":        "spaceId",
			"description": "An identifier for the space. If `/s/` and the identifier are omitted from the path, the default space is used.",
			"required":    true,
			"schema":      Map{"type": "string", "example": "default"},
		})
	}

	for _, path := range spaceIdPaths {
		pathInfo := schema.Paths[path]
		schema.Paths[fmt.Sprintf("/s/{spaceId}%s", path)] = pathInfo
		delete(schema.Paths, path)

		// Add the spaceId parameter
		param := Map{"$ref": "#/components/parameters/spaceId"}
		for _, endpoint := range pathInfo.Endpoints {
			if params, ok := endpoint.GetSlice("parameters"); ok {
				params = append(params, param)
				endpoint.Set("parameters", params)
			} else {
				params = Slice{param}
				endpoint.Set("parameters", params)
			}
		}
	}

	sytheticsParamsPath := schema.MustGetPath("/api/synthetics/params")
	sytheticsParamsPath.Post.CreateRef(schema, "create_param_response", "responses.200.content.application/json.schema")

	// Add DELETE /api/synthetics/params which accepts {"ids":[...]} in the request body.
	// This endpoint is supported from Kibana 8.12.0 onwards and is distinct from the
	// documented POST /api/synthetics/params/_bulk_delete which is only available
	// on Kibana >= 8.17.0. The operation id "delete-synthetics-params" is chosen to
	// avoid collision with the existing "delete-parameters" (bulk_delete) operation.
	sytheticsParamsPath.Delete = Map{
		"operationId": "delete-synthetics-params",
		"description": "Delete Synthetics parameters by id. Supported on Kibana >= 8.12.0.",
		"requestBody": Map{
			"required": true,
			"content": Map{
				"application/json": Map{
					"schema": Map{
						"type": "object",
						"properties": Map{
							"ids": Map{
								"type":        "array",
								"description": "An array of parameter IDs to delete.",
								"items":       Map{"type": "string"},
							},
						},
					},
				},
			},
		},
		"responses": Map{
			"200": Map{
				"description": "OK",
				"content": Map{
					"application/json": Map{
						"schema": Map{
							"$ref": "#/components/schemas/SyntheticsDeleteParameterResult",
						},
					},
				},
			},
		},
	}

	schema.Components.Set("schemas.SyntheticsDeleteParameterResult", Map{
		"type": "array",
		"items": Map{
			"type": "object",
			"properties": Map{
				"id":      Map{"type": "string"},
				"deleted": Map{"type": "boolean"},
			},
		},
	})

	// The POST /api/synthetics/private_locations endpoint returns the same schema as
	// Synthetics_getPrivateLocation (already a named component used by the GET endpoints).
	// Point the POST 200 response at that component so the generated client uses the
	// typed struct instead of map[string]interface{}.
	// Upstream no longer publishes that component, so extract it from the inline
	// GET /api/synthetics/private_locations/{id} response schema.
	schema.MustGetPath("/api/synthetics/private_locations/{id}").Get.CreateRef(
		schema, "Synthetics_getPrivateLocation", "responses.200.content.application/json.schema",
	)
	syntheticsPrivateLocationsPath := schema.MustGetPath("/api/synthetics/private_locations")
	syntheticsPrivateLocationsPath.Post.Set(
		"responses.200.content.application/json.schema",
		Map{"$ref": "#/components/schemas/Synthetics_getPrivateLocation"},
	)
	syntheticsPrivateLocationsPath.Post.Set(
		"requestBody.content.application/json.schema.properties.geo.properties.lat.format",
		"double",
	)
	syntheticsPrivateLocationsPath.Post.Set(
		"requestBody.content.application/json.schema.properties.geo.properties.lon.format",
		"double",
	)
	// Upstream inlines the parameter response schemas; extract them as named
	// components so the generated client exposes typed structs.
	schema.Components.CreateRef(schema, "Synthetics_postParameterResponse", "schemas.create_param_response.oneOf.1")
	schema.MustGetPath("/api/synthetics/params/{id}").Get.CreateRef(
		schema, "Synthetics_getParameterResponse", "responses.200.content.application/json.schema",
	)
	schema.Components.Set(
		"schemas.Synthetics_getPrivateLocation.properties.geo.properties.lat.format",
		"double",
	)
	schema.Components.Set(
		"schemas.Synthetics_getPrivateLocation.properties.geo.properties.lon.format",
		"double",
	)

	schema.Components.Set("schemas.Data_views_fieldformats.additionalProperties", Map{
		"$ref": "#/components/schemas/Data_views_fieldformat",
	})
	schema.Components.Set("schemas.Data_views_fieldformat", Map{
		"type": "object",
		"properties": Map{
			"id":     Map{"type": "string"},
			"params": Map{"$ref": "#/components/schemas/Data_views_fieldformat_params"},
		},
	})
	schema.Components.Set("schemas.Data_views_fieldformat_params", Map{
		"type": "object",
		"properties": Map{
			"pattern":                Map{"type": "string"},
			"urlTemplate":            Map{"type": "string"},
			"labelTemplate":          Map{"type": "string"},
			"inputFormat":            Map{"type": "string"},
			"outputFormat":           Map{"type": "string"},
			"outputPrecision":        Map{"type": "integer"},
			"includeSpaceWithSuffix": Map{"type": "boolean"},
			"useShortSuffix":         Map{"type": "boolean"},
			"timezone":               Map{"type": "string"},
			"fieldType":              Map{"type": "string"},
			"colors": Map{
				"type":  "array",
				"items": Map{"$ref": "#/components/schemas/Data_views_fieldformat_params_color"},
			},
			"fieldLength": Map{"type": "integer"},
			"transform":   Map{"type": "string"},
			"lookupEntries": Map{
				"type":  "array",
				"items": Map{"$ref": "#/components/schemas/Data_views_fieldformat_params_lookup"},
			},
			"unknownKeyValue": Map{"type": "string"},
			"type":            Map{"type": "string"},
			"width":           Map{"type": "integer"},
			"height":          Map{"type": "integer"},
		},
	})
	schema.Components.Set("schemas.Data_views_fieldformat_params_color", Map{
		"type": "object",
		"properties": Map{
			"range":      Map{"type": "string"},
			"regex":      Map{"type": "string"},
			"text":       Map{"type": "string"},
			"background": Map{"type": "string"},
		},
	})
	schema.Components.Set("schemas.Data_views_fieldformat_params_lookup", Map{
		"type": "object",
		"properties": Map{
			"key":   Map{"type": "string"},
			"value": Map{"type": "string"},
		},
	})

	schema.Components.CreateRef(schema, "Data_views_create_data_view_request_object_inner", "schemas.Data_views_create_data_view_request_object.properties.data_view")
	schema.Components.CreateRef(schema, "Data_views_update_data_view_request_object_inner", "schemas.Data_views_update_data_view_request_object.properties.data_view")

	schema.Components.Set("schemas.Security_Detections_API_RuleResponse.discriminator", Map{
		"mapping": Map{
			"eql":              "#/components/schemas/Security_Detections_API_EqlRule",
			"esql":             "#/components/schemas/Security_Detections_API_EsqlRule",
			"machine_learning": "#/components/schemas/Security_Detections_API_MachineLearningRule",
			"new_terms":        "#/components/schemas/Security_Detections_API_NewTermsRule",
			"query":            "#/components/schemas/Security_Detections_API_QueryRule",
			"saved_query":      "#/components/schemas/Security_Detections_API_SavedQueryRule",
			"threat_match":     "#/components/schemas/Security_Detections_API_ThreatMatchRule",
			"threshold":        "#/components/schemas/Security_Detections_API_ThresholdRule",
		},
		"propertyName": "type",
	})

	schema.Components.Set("schemas.Security_Detections_API_RuleCreateProps.discriminator", Map{
		"mapping": Map{
			"eql":              "#/components/schemas/Security_Detections_API_EqlRuleCreateProps",
			"esql":             "#/components/schemas/Security_Detections_API_EsqlRuleCreateProps",
			"machine_learning": "#/components/schemas/Security_Detections_API_MachineLearningRuleCreateProps",
			"new_terms":        "#/components/schemas/Security_Detections_API_NewTermsRuleCreateProps",
			"query":            "#/components/schemas/Security_Detections_API_QueryRuleCreateProps",
			"saved_query":      "#/components/schemas/Security_Detections_API_SavedQueryRuleCreateProps",
			"threat_match":     "#/components/schemas/Security_Detections_API_ThreatMatchRuleCreateProps",
			"threshold":        "#/components/schemas/Security_Detections_API_ThresholdRuleCreateProps",
		},
		"propertyName": "type",
	})

	schema.Components.Set("schemas.Security_Detections_API_RuleUpdateProps.discriminator", Map{
		"mapping": Map{
			"eql":              "#/components/schemas/Security_Detections_API_EqlRuleUpdateProps",
			"esql":             "#/components/schemas/Security_Detections_API_EsqlRuleUpdateProps",
			"machine_learning": "#/components/schemas/Security_Detections_API_MachineLearningRuleUpdateProps",
			"new_terms":        "#/components/schemas/Security_Detections_API_NewTermsRuleUpdateProps",
			"query":            "#/components/schemas/Security_Detections_API_QueryRuleUpdateProps",
			"saved_query":      "#/components/schemas/Security_Detections_API_SavedQueryRuleUpdateProps",
			"threat_match":     "#/components/schemas/Security_Detections_API_ThreatMatchRuleUpdateProps",
			"threshold":        "#/components/schemas/Security_Detections_API_ThresholdRuleUpdateProps",
		},
		"propertyName": "type",
	})

	schema.Components.Set("schemas.Security_Detections_API_ResponseAction.discriminator", Map{
		"mapping": Map{
			".osquery":  "#/components/schemas/Security_Detections_API_OsqueryResponseAction",
			".endpoint": "#/components/schemas/Security_Detections_API_EndpointResponseAction",
		},
		"propertyName": "action_type_id",
	})
	schema.Components.Delete("schemas.Security_Exceptions_API_ExceptionListItemExpireTime.format")
}

func removeBrokenDiscriminator(schema *Schema) {
	brokenDiscriminatorPaths := map[string]string{
		"/api/detection_engine/rules/preview": "post",
		"/api/synthetics/monitors":            "post",
		"/api/synthetics/monitors/{id}":       "put",
	}

	brokenDiscriminatorComponents := []string{
		"Security_AI_Assistant_API_KnowledgeBaseEntryCreateProps",
		"Security_AI_Assistant_API_KnowledgeBaseEntryResponse",
		"Security_AI_Assistant_API_KnowledgeBaseEntryUpdateProps",
		"Security_AI_Assistant_API_KnowledgeBaseEntryUpdateRouteProps",
		"Security_Detections_API_RuleSource",
		"Security_Endpoint_Exceptions_API_ExceptionListItemEntry",
		"Security_Exceptions_API_ExceptionListItemEntry",
		"Security_Endpoint_Management_API_ActionDetailsResponse",
		"Kibana_HTTP_APIs_data_visualizer_field_stats",
	}

	for _, component := range brokenDiscriminatorComponents {
		schema.Components.Delete(fmt.Sprintf("schemas.%s.discriminator", component))
	}

	for path, method := range brokenDiscriminatorPaths {
		schema.MustGetPath(path).MustGetEndpoint(method).Delete("requestBody.content.application/json.schema.discriminator")
	}

	// The discriminators on the color and url format params have no mapping
	// and their oneOf branches are inline schemas, which oapi-codegen rejects.
	schema.Components.Delete("schemas.Kibana_HTTP_APIs_kbn-field-format-color.properties.params.discriminator")
	schema.Components.Delete("schemas.Kibana_HTTP_APIs_kbn-field-format-url.properties.params.discriminator")

	// The datatable visualization schemas carry discriminators that oapi-codegen
	// cannot honour: some have inline oneOf branches with no mapping, others
	// discriminate on a property (apply_color_to, fill_mode) that not every
	// branch declares, which generates uncompilable union helpers. Several sit
	// nested inside array items, so strip every discriminator under these
	// components. The provider does not use the datatable panel types.
	datatableComponents := []string{
		"Kibana_HTTP_APIs_datatableLibItemNoESQL",
		"Kibana_HTTP_APIs_visDatatableESQL",
		"Kibana_HTTP_APIs_visDatatableESQLMetricProgressBar",
		"Kibana_HTTP_APIs_visDatatableESQLRowProgressBar",
		"Kibana_HTTP_APIs_visDatatableNoESQL",
		"Kibana_HTTP_APIs_visDatatableProgressBar",
		"Kibana_HTTP_APIs_visDatatableProgressBarValueRange",
	}
	componentSchemas := schema.Components.MustGetMap("schemas")
	for _, name := range datatableComponents {
		component, ok := componentSchemas.GetMap(name)
		if !ok {
			continue
		}
		component.Iterate(func(_ string, node Map) {
			delete(node, "discriminator")
		})
	}
}

// fixStreamsForkWhere collapses the recursive `where` condition on the streams
// fork request body to a free-form value. Upstream inlines the and/or/not
// condition tree instead of referencing a component, and oapi-codegen expands
// that into ~23k generated types (a ~3x larger kibana.gen.go that lint cannot
// process). The provider does not use this endpoint.
func fixStreamsForkWhere(schema *Schema) {
	const whereKey = "requestBody.content.application/json.schema.properties.where"
	path, ok := schema.Paths["/api/streams/{name}/_fork"]
	if !ok || path == nil || path.Post == nil || !path.Post.Has(whereKey) {
		return
	}
	path.Post.Set(whereKey, Map{"description": "Condition that selects the documents routed to the forked stream."})
}

func fixPutSecurityRoleName(schema *Schema) {
	schema.Components.Delete("schemas.Kibana_HTTP_APIs_security_role_kibana_privilege.properties.base.anyOf")
	schema.Components.Move("schemas.Kibana_HTTP_APIs_security_role_kibana_privilege.properties.spaces.anyOf.1", "schemas.Kibana_HTTP_APIs_security_role_kibana_privilege.properties.spaces")
	schema.Components.Move("schemas.Kibana_HTTP_APIs_security_roles_bulk_create_or_update_payload.properties.roles.additionalProperties", "schemas.Kibana_HTTP_APIs_security_roles_bulk_create_or_update_payload.properties.roles")
}

func fixGetSpacesParams(schema *Schema) {
	schema.MustGetPath("/api/spaces/space").MustGetEndpoint("get").Delete("parameters.1.schema.anyOf")
}

// fixSpaceResponseSchemas defines strongly typed response schemas for the Kibana Spaces API.
// The Kibana OAS does not include response body schemas for space endpoints; we add them here
// so that oapi-codegen generates typed JSON200 fields on the response structs, making
// the generated client usable without manual JSON unmarshalling.
func fixSpaceResponseSchemas(schema *Schema) {
	// Define a reusable space_response component schema matching the legacy KibanaSpace shape.
	schema.Components.Set("schemas.space_response", Map{
		"type": "object",
		"properties": Map{
			"id":          Map{"type": "string"},
			"name":        Map{"type": "string"},
			"description": Map{"type": "string"},
			"disabledFeatures": Map{
				"type":  "array",
				"items": Map{"type": "string"},
			},
			"initials":  Map{"type": "string"},
			"color":     Map{"type": "string"},
			"imageUrl":  Map{"type": "string"},
			"solution":  Map{"type": "string"},
			"_reserved": Map{"type": "boolean"},
		},
		"required": Slice{"id", "name"},
	})

	spaceRef := Map{"$ref": "#/components/schemas/space_response"}

	// GET /api/spaces/space — returns array of spaces
	getAll := schema.MustGetPath("/api/spaces/space").MustGetEndpoint("get")
	getAll.Set("responses.200.content.application/json.schema", Map{
		"type":  "array",
		"items": spaceRef,
	})

	// POST /api/spaces/space — returns the created space
	post := schema.MustGetPath("/api/spaces/space").MustGetEndpoint("post")
	post.Set("responses.200.content.application/json.schema", spaceRef)

	// GET /api/spaces/space/{id} — returns a single space
	getOne := schema.MustGetPath("/api/spaces/space/{id}").MustGetEndpoint("get")
	getOne.Set("responses.200.content.application/json.schema", spaceRef)

	// PUT /api/spaces/space/{id} — returns the updated space
	put := schema.MustGetPath("/api/spaces/space/{id}").MustGetEndpoint("put")
	put.Set("responses.200.content.application/json.schema", spaceRef)
}

// fixVisualizationIdParam injects the missing {id} path parameter for
// /api/visualizations/{id} redirect stubs in the upstream Kibana OpenAPI export.
func fixVisualizationIdParam(schema *Schema) {
	path := schema.GetPath("/api/visualizations/{id}")
	if path == nil {
		return
	}
	idParam := Map{
		"in":       "path",
		"name":     "id",
		"required": true,
		"schema":   Map{"type": "string"},
	}
	for _, method := range []string{"get", "put", "post", "patch", "delete"} {
		endpoint := path.GetEndpoint(method)
		if endpoint == nil {
			continue
		}
		if params, ok := endpoint.GetSlice("parameters"); ok {
			params = append(params, idParam)
			endpoint.Set("parameters", params)
		} else {
			endpoint.Set("parameters", Slice{idParam})
		}
	}
}

// fixDashboardPanelItemRefs extracts reusable dashboard panel/filter components from
// the upstream Kibana spec. Upstream already emits the panel-type union as oneOf
// with a type discriminator; this transform only lifts those nested schemas so
// oapi-codegen can generate shared Go types (DashboardPanelItem, DashboardPanels, etc.).
func fixDashboardPanelItemRefs(schema *Schema) {
	const (
		dashboardDataSchema    = "schemas.Kibana_HTTP_APIs_kbn-dashboard-data"
		dashboardSectionSchema = "schemas.Kibana_HTTP_APIs_kbn-dashboard-section"
	)

	schema.Components.CreateRef(schema, "dashboard_panel_item", dashboardDataSchema+".properties.panels.items.anyOf.0")
	schema.Components.Set(dashboardSectionSchema+".properties.panels.items", Map{"$ref": "#/components/schemas/dashboard_panel_item"})
	schema.Components.CreateRef(schema, "dashboard_panels", dashboardDataSchema+".properties.panels")
	schema.Components.CreateRef(schema, "dashboard_filters", dashboardDataSchema+".properties.filters")
	schema.Components.CreateRef(schema, "dashboard_pinned_panels", dashboardDataSchema+".properties.pinned_panels")

	dashboardIDPath := schema.MustGetPath("/api/dashboards/{id}")
	const putProps = "requestBody.content.application/json.schema.properties"
	for _, name := range []string{"panels", "filters", "pinned_panels"} {
		key := putProps + "." + name
		if dashboardIDPath.Put.Has(key) {
			dashboardIDPath.Put.Set(key, Map{"$ref": "#/components/schemas/dashboard_" + name})
		}
	}
}

// fixVisByValueConfig restores the previous by-value vis config shape that
// oapi-codegen and the dashboard Lens converters expect.
//
// Upstream now emits vis config.anyOf.0 as allOf(visApiConfig, chrome).
// oapi-codegen drops the chart union and keeps only chrome, so generated
// VisConfig0 has no As*ByValuePanel helpers and leaf charts lose
// drilldowns/time_range/hide_*. This transform:
//  1. copies chrome properties onto each leaf chart schema
//  2. flattens visApiConfig.anyOf to those leaves
//  3. renames leaves to *ByValuePanel (the names the provider already uses)
//  4. inlines that leaf union as vis config.anyOf.0 (so VisConfig0 keeps As* helpers)
func fixVisByValueConfig(schema *Schema) {
	const (
		visByValueKey = "schemas.Kibana_HTTP_APIs_kbn-dashboard-panel-type-vis.properties.config.anyOf.0"
		lensKey       = "schemas.Kibana_HTTP_APIs_visApiConfig"
	)

	byValue, ok := schema.Components.GetMap(visByValueKey)
	if !ok {
		return
	}
	allOf, ok := byValue.GetSlice("allOf")
	if !ok {
		return
	}
	var chromeProps Map
	for _, item := range allOf {
		member, ok := asSchemaMap(item)
		if !ok {
			continue
		}
		if _, isRef := member["$ref"]; isRef {
			continue
		}
		props, ok := member.GetMap("properties")
		if ok {
			chromeProps = props
		}
	}
	if chromeProps == nil {
		return
	}

	lens, ok := schema.Components.GetMap(lensKey)
	if !ok {
		return
	}
	chartRefs, ok := lens.GetSlice("anyOf")
	if !ok {
		return
	}

	seen := map[string]bool{}
	leaves := make([]string, 0, len(chartRefs))
	for _, item := range chartRefs {
		member, ok := asSchemaMap(item)
		if !ok {
			continue
		}
		ref, _ := member["$ref"].(string)
		if ref == "" {
			continue
		}
		for _, leaf := range collectLeafSchemaRefs(schema, ref) {
			if seen[leaf] {
				continue
			}
			seen[leaf] = true
			leaves = append(leaves, leaf)
		}
	}
	if len(leaves) == 0 {
		return
	}

	renamed := make([]string, 0, len(leaves))
	for _, ref := range leaves {
		name := strings.TrimPrefix(ref, "#/components/schemas/")
		mergeChromeIntoSchema(schema, name, chromeProps)
		newName := name
		if !strings.HasSuffix(name, "ByValuePanel") {
			newName = name + "ByValuePanel"
			renameComponentSchema(schema, name, newName)
		}
		renamed = append(renamed, newName)
	}

	newAnyOf := make(Slice, 0, len(renamed))
	for _, name := range renamed {
		newAnyOf = append(newAnyOf, Map{"$ref": "#/components/schemas/" + name})
	}
	lens.Set("anyOf", newAnyOf)
	// Inline the leaf union so oapi-codegen emits VisConfig0 with As*ByValuePanel
	// methods. A $ref to visApiConfig would alias the type away.
	schema.Components.Set(visByValueKey, Map{"anyOf": cloneSchemaValue(newAnyOf)})
}

func collectLeafSchemaRefs(schema *Schema, ref string) []string {
	name := strings.TrimPrefix(ref, "#/components/schemas/")
	if name == "" || name == ref {
		return nil
	}
	node, ok := schema.Components.GetMap("schemas." + name)
	if !ok {
		return []string{ref}
	}
	// Follow pure alias schemas ({$ref: ...} with only annotations such as title
	// or description) to the schema they point at, so presentation properties are
	// merged into the real chart schema rather than the alias.
	if target, _ := node["$ref"].(string); target != "" && !node.Has("anyOf") && !node.Has("oneOf") && !node.Has("properties") {
		return collectLeafSchemaRefs(schema, target)
	}
	for _, key := range []string{"anyOf", "oneOf"} {
		items, ok := node.GetSlice(key)
		if !ok || len(items) == 0 {
			continue
		}
		var leaves []string
		for _, item := range items {
			member, ok := asSchemaMap(item)
			if !ok {
				continue
			}
			child, _ := member["$ref"].(string)
			if child == "" {
				continue
			}
			leaves = append(leaves, collectLeafSchemaRefs(schema, child)...)
		}
		if len(leaves) > 0 {
			return leaves
		}
	}
	return []string{ref}
}

func mergeChromeIntoSchema(schema *Schema, name string, chromeProps Map) {
	propsKey := "schemas." + name + ".properties"
	props, ok := schema.Components.GetMap(propsKey)
	if !ok {
		schema.Components.Set(propsKey, Map{})
		props = schema.Components.MustGetMap(propsKey)
	}
	for key, value := range chromeProps {
		if _, exists := props[key]; exists {
			continue
		}
		props[key] = cloneSchemaValue(value)
	}
}

func renameComponentSchema(schema *Schema, oldName, newName string) {
	schemas := schema.Components.MustGetMap("schemas")
	if _, exists := schemas[newName]; exists {
		log.Panicf("cannot rename %q to %q: target already exists", oldName, newName)
	}
	node, ok := schemas[oldName]
	if !ok {
		log.Panicf("cannot rename missing schema %q", oldName)
	}
	schemas[newName] = node
	delete(schemas, oldName)

	oldRef := "#/components/schemas/" + oldName
	newRef := "#/components/schemas/" + newName
	rewriteRef := func(_ string, node Map) {
		if ref, ok := node["$ref"].(string); ok && ref == oldRef {
			node["$ref"] = newRef
		}
	}
	schema.Components.Iterate(rewriteRef)
	for _, p := range schema.Paths {
		if p == nil {
			continue
		}
		for _, ep := range p.Endpoints {
			ep.Iterate(rewriteRef)
		}
	}
}

func cloneSchemaValue(v any) any {
	switch val := v.(type) {
	case Map:
		out := make(Map, len(val))
		for k, item := range val {
			out[k] = cloneSchemaValue(item)
		}
		return out
	case map[string]any:
		return cloneSchemaValue(Map(val))
	case Slice:
		out := make(Slice, len(val))
		for i, item := range val {
			out[i] = cloneSchemaValue(item)
		}
		return out
	case []any:
		return cloneSchemaValue(Slice(val))
	default:
		return v
	}
}

// transformUnwrapSingleBranchAnyOf replaces `anyOf: [single schema]` with that
// schema. Kibana wraps URL-only drilldowns in a one-item anyOf of allOf
// members; oapi-codegen then emits a union item (`*_Drilldowns_Item`) instead
// of the previous inline struct with Url/Label/Trigger/Type fields.
func transformUnwrapSingleBranchAnyOf(schema *Schema) {
	schema.Components.Iterate(func(key string, node Map) {
		if !strings.HasSuffix(key, "drilldowns.items") {
			return
		}
		anyOf, ok := node.GetSlice("anyOf")
		if !ok || len(anyOf) != 1 {
			return
		}
		branch, ok := asSchemaMap(anyOf[0])
		if !ok {
			return
		}
		delete(node, "anyOf")
		for k, v := range branch {
			if _, exists := node[k]; !exists {
				node[k] = v
			}
		}
	})
}

// transformUnwrapAllOfContainingUnion replaces `allOf: [anyOf|oneOf union, extra
// object]` with the inner union. Kibana wraps Lens metric/group-by operation
// unions in allOf to add color/collapse_by; oapi-codegen then keeps only the
// extra object and drops the union, so generated items lose field/operation and
// the provider's *_Item types disappear.
func transformUnwrapAllOfContainingUnion(schema *Schema) {
	schema.Components.Iterate(func(_ string, node Map) {
		allOf, ok := node.GetSlice("allOf")
		if !ok || len(allOf) < 2 {
			return
		}
		var union Slice
		unionKey := ""
		for _, item := range allOf {
			member, ok := asSchemaMap(item)
			if !ok {
				return
			}
			if u, ok := member.GetSlice("anyOf"); ok {
				union, unionKey = u, "anyOf"
				continue
			}
			if u, ok := member.GetSlice("oneOf"); ok {
				union, unionKey = u, "oneOf"
				continue
			}
		}
		if union == nil {
			return
		}
		delete(node, "allOf")
		node.Set(unionKey, union)
	})
}

// transformRemoveAllOfObjectDefaults strips object-valued `default` keys from
// allOf members. oapi-codegen refuses to merge allOf schemas when more than one
// default is present ("merging two sets of defaults is undefined"), which Kibana
// now emits on dashboard drilldown configs (object default plus per-property defaults).
func transformRemoveAllOfObjectDefaults(schema *Schema) {
	schema.Components.Iterate(func(_ string, node Map) {
		allOf, ok := node.GetSlice("allOf")
		if !ok {
			return
		}
		for _, item := range allOf {
			itemMap, ok := asSchemaMap(item)
			if !ok {
				continue
			}
			def, exists := itemMap["default"]
			if !exists {
				continue
			}
			switch def.(type) {
			case Map, map[string]any:
				delete(itemMap, "default")
			}
		}
	})
}

// transformCollapseStringEnumAnyOf merges anyOf unions whose branches are all
// string enums into a single string enum. Kibana often emits
// `anyOf: [{enum:[a]}, {enum:[b]}]` instead of `enum: [a, b]`, which makes
// oapi-codegen generate union types for what should be a simple string enum
// (time range mode, control values_source, etc.).
func transformCollapseStringEnumAnyOf(schema *Schema) {
	schema.Components.Iterate(func(_ string, node Map) {
		anyOf, ok := node.GetSlice("anyOf")
		if !ok || len(anyOf) == 0 {
			return
		}
		enums := make(Slice, 0, len(anyOf))
		for _, item := range anyOf {
			branch, ok := asSchemaMap(item)
			if !ok {
				return
			}
			if t, _ := branch["type"].(string); t != "string" {
				return
			}
			vals, ok := branch.GetSlice("enum")
			if !ok || len(vals) == 0 {
				return
			}
			enums = append(enums, vals...)
		}
		node.Set("type", "string")
		node.Set("enum", enums)
		node.Delete("anyOf")
	})
}

func asSchemaMap(v any) (Map, bool) {
	switch t := v.(type) {
	case Map:
		return t, true
	case map[string]any:
		return t, true
	default:
		return nil, false
	}
}

// fixControlValuesSourceSchemas drops values_source discriminators. Upstream's
// mapping is incomplete (no `field` entry), which makes oapi-codegen emit
// invalid assignments. Completing the mapping also forces From* helpers to
// write `values_source: field`, which older Kibana rejects. oneOf remains;
// As/From still work without the discriminator.
func fixControlValuesSourceSchemas(schema *Schema) {
	schema.Components.Iterate(func(_ string, node Map) {
		disc, ok := node.GetMap("discriminator")
		if !ok {
			return
		}
		prop, _ := disc["propertyName"].(string)
		if prop != "values_source" {
			return
		}
		delete(node, "discriminator")
	})
}

func fixSecurityExceptionListItems(schema *Schema) {
	exceptionListItems := schema.MustGetPath("/s/{spaceId}/api/exception_lists/items")

	putExceptionListItem := exceptionListItems.MustGetEndpoint("put")
	putExceptionListItem.CreateRef(schema, "Security_Exceptions_API_UpdateExceptionListItem", "requestBody.content.application/json.schema")

	postExceptionListItem := exceptionListItems.MustGetEndpoint("post")
	postExceptionListItem.CreateRef(schema, "Security_Exceptions_API_CreateExceptionListItem", "requestBody.content.application/json.schema")
}

func removeDuplicateOneOfRefs(schema *Schema) {
	componentSchemas := schema.Components.MustGetMap("schemas")
	componentSchemas.Iterate(removeDuplicateOneOfRefsFromNode)
}

// https://github.com/elastic/kibana/issues/244264
func removeDuplicateOneOfRefsFromNode(key string, node Map) {
	maybeOneOf, hasOneOf := node.GetSlice("oneOf")
	if hasOneOf {
		// Check for duplicate $ref entries
		seenRefs := map[string]bool{}
		newOneOf := Slice{}
		for _, item := range maybeOneOf {
			itemMap, ok := item.(Map)
			if !ok {
				newOneOf = append(newOneOf, item)
				continue
			}
			refValue, hasRef := itemMap["$ref"]
			if hasRef {
				refStr, ok := refValue.(string)
				if !ok {
					newOneOf = append(newOneOf, item)
					continue
				}
				if _, seen := seenRefs[refStr]; seen {
					// Duplicate found, skip it
					continue
				}
				seenRefs[refStr] = true
			}
			newOneOf = append(newOneOf, item)
		}
		node["oneOf"] = newOneOf
	}

	properties, hasProperties := node.GetMap("properties")
	if !hasProperties {
		return
	}

	properties.Iterate(removeDuplicateOneOfRefsFromNode)
}

// transformFleetPaths fixes the fleet paths.
func transformFleetPaths(schema *Schema) {
	// Agent policies
	// https://github.com/elastic/kibana/blob/main/x-pack/plugins/fleet/common/types/models/agent_policy.ts
	// https://github.com/elastic/kibana/blob/main/x-pack/plugins/fleet/common/types/rest_spec/agent_policy.ts

	// The agent_policy response is already a named component
	// (Kibana_HTTP_APIs_agent_policy_response) so we don't alias it here;
	// callers use that name directly. Lift the global_data_tags item out of
	// that schema so it becomes a named component (anonymous nested struct
	// otherwise), and point the new_agent_policy request body at it.
	schema.Components.CreateRef(schema, "agent_policy_global_data_tags_item", "schemas.Kibana_HTTP_APIs_agent_policy_response.properties.global_data_tags.items")
	schema.Components.Set("schemas.Kibana_HTTP_APIs_new_agent_policy.properties.global_data_tags.items", Map{
		"$ref": "#/components/schemas/agent_policy_global_data_tags_item",
	})

	// Server hosts
	// https://github.com/elastic/kibana/blob/main/x-pack/plugins/fleet/common/types/models/fleet_server_policy_config.ts
	// https://github.com/elastic/kibana/blob/main/x-pack/plugins/fleet/common/types/rest_spec/fleet_server_hosts.ts

	hostsPath := schema.MustGetPath("/api/fleet/fleet_server_hosts")
	hostPath := schema.MustGetPath("/api/fleet/fleet_server_hosts/{itemId}")

	hostsPath.Get.CreateRef(schema, "server_host", "responses.200.content.application/json.schema.properties.items.items")
	hostsPath.Post.CreateRef(schema, "server_host", "responses.200.content.application/json.schema.properties.item")
	hostPath.Get.CreateRef(schema, "server_host", "responses.200.content.application/json.schema.properties.item")
	hostPath.Put.CreateRef(schema, "server_host", "responses.200.content.application/json.schema.properties.item")

	// Proxies
	// https://github.com/elastic/kibana/blob/main/x-pack/plugins/fleet/common/types/models/fleet_proxy.ts
	// https://github.com/elastic/kibana/blob/main/x-pack/plugins/fleet/common/types/rest_spec/fleet_proxies.ts

	proxiesPath := schema.MustGetPath("/api/fleet/proxies")
	proxyPath := schema.MustGetPath("/api/fleet/proxies/{itemId}")

	// Lift the response item into a reusable named component (mirrors
	// server_host above). This gives us a single FleetProxyItem Go type
	// instead of one anonymous struct per endpoint.
	proxiesPath.Get.CreateRef(schema, "fleet_proxy_item", "responses.200.content.application/json.schema.properties.items.items")
	proxiesPath.Post.CreateRef(schema, "fleet_proxy_item", "responses.200.content.application/json.schema.properties.item")
	proxyPath.Get.CreateRef(schema, "fleet_proxy_item", "responses.200.content.application/json.schema.properties.item")
	proxyPath.Put.CreateRef(schema, "fleet_proxy_item", "responses.200.content.application/json.schema.properties.item")

	// proxy_headers values are a string|boolean|number union. oapi-codegen
	// only emits the typed AsX/FromX/MergeX/Marshal/Unmarshal helpers on a
	// union when each anyOf branch is itself a $ref to a named component;
	// when the branches are primitive inline types it emits an unusable
	// struct with an unexported `union json.RawMessage` field. Define
	// trivial named components for each primitive branch and a
	// fleet_proxy_header_value union that refs them, then point every
	// proxy_headers.additionalProperties at that union.
	schema.Components.Set("schemas.fleet_proxy_header_value_string", Map{"type": "string"})
	schema.Components.Set("schemas.fleet_proxy_header_value_boolean", Map{"type": "boolean"})
	schema.Components.Set("schemas.fleet_proxy_header_value_number", Map{"type": "number"})
	schema.Components.Set("schemas.fleet_proxy_header_value", Map{
		"anyOf": Slice{
			Map{"$ref": "#/components/schemas/fleet_proxy_header_value_string"},
			Map{"$ref": "#/components/schemas/fleet_proxy_header_value_boolean"},
			Map{"$ref": "#/components/schemas/fleet_proxy_header_value_number"},
		},
	})

	headerValueRef := Map{"$ref": "#/components/schemas/fleet_proxy_header_value"}
	schema.Components.Set("schemas.fleet_proxy_item.properties.proxy_headers.additionalProperties", headerValueRef)
	proxiesPath.Post.Set("requestBody.content.application/json.schema.properties.proxy_headers.additionalProperties", headerValueRef)
	proxyPath.Put.Set("requestBody.content.application/json.schema.properties.proxy_headers.additionalProperties", headerValueRef)

	// Outputs
	// https://github.com/elastic/kibana/blob/main/x-pack/plugins/fleet/common/types/models/output.ts
	// https://github.com/elastic/kibana/blob/main/x-pack/plugins/fleet/common/types/rest_spec/output.ts

	// The 4 output sub-types are already named components
	// (Kibana_HTTP_APIs_{new_,update_,}output_{elasticsearch,kafka,logstash,remote_elasticsearch}).
	// However the read/write unions are inlined at every endpoint with a
	// oneOf + discriminator. Lift them into named components so consumers
	// can refer to a single OutputUnion / NewOutputUnion / UpdateOutputUnion
	// type. CreateRef de-duplicates identical inline schemas across the
	// endpoints so subsequent calls just replace the inline schema with a
	// $ref to the existing component.
	outputsPath := schema.MustGetPath("/api/fleet/outputs")
	outputByIdPath := schema.MustGetPath("/api/fleet/outputs/{outputId}")

	outputsPath.Post.CreateRef(schema, "new_output_union", "requestBody.content.application/json.schema")
	outputByIdPath.Put.CreateRef(schema, "update_output_union", "requestBody.content.application/json.schema")
	outputsPath.Get.CreateRef(schema, "output_union", "responses.200.content.application/json.schema.properties.items.items")
	outputByIdPath.Get.CreateRef(schema, "output_union", "responses.200.content.application/json.schema.properties.item")
	outputsPath.Post.CreateRef(schema, "output_union", "responses.200.content.application/json.schema.properties.item")
	outputByIdPath.Put.CreateRef(schema, "output_union", "responses.200.content.application/json.schema.properties.item")

	// The previous kafka cleanups (compression_level/connection_type/
	// password/username oneOf wrappers) are no longer needed - those
	// properties are now plain typed fields in the upstream spec.

	// Package policies
	// https://github.com/elastic/kibana/blob/main/x-pack/plugins/fleet/common/types/models/package_policy.ts
	// https://github.com/elastic/kibana/blob/main/x-pack/plugins/fleet/common/types/rest_spec/package_policy.ts

	epmPoliciesPath := schema.MustGetPath("/api/fleet/package_policies")
	epmPolicyPath := schema.MustGetPath("/api/fleet/package_policies/{packagePolicyId}")

	epmPoliciesPath.Get.CreateRef(schema, "package_policy", "responses.200.content.application/json.schema.properties.items.items")

	epmPolicyPath.Put.CreateRef(schema, "package_policy_update_request_typed_inputs", "requestBody.content.application/json.schema.anyOf.0")
	epmPolicyPath.Put.CreateRef(schema, "package_policy_request_mapped_inputs", "requestBody.content.application/json.schema.anyOf.1")
	epmPolicyPath.Put.CreateRef(schema, "package_policy_update_request", "requestBody.content.application/json.schema")

	epmPoliciesPath.Post.CreateRef(schema, "package_policy_create_request_typed_inputs", "requestBody.content.application/json.schema.anyOf.0")
	epmPoliciesPath.Post.CreateRef(schema, "package_policy_request_mapped_inputs", "requestBody.content.application/json.schema.anyOf.1")
	epmPoliciesPath.Post.CreateRef(schema, "package_policy_create_request", "requestBody.content.application/json.schema")

	epmPolicyPath.Get.CreateRef(schema, "package_policy", "responses.200.content.application/json.schema.properties.item")
	epmPolicyPath.Put.CreateRef(schema, "package_policy", "responses.200.content.application/json.schema.properties.item")

	// Lift the deeply nested package_policy response sub-schemas into named
	// components so consumers can refer to them by name. The path-based
	// CreateRefs above made `package_policy` and `package_policy_request*`
	// chain-aliases of the underlying Kibana_HTTP_APIs_* components, so we
	// must source these CreateRefs from the underlying component paths -
	// CreateRef does not follow $refs.
	schema.Components.CreateRef(schema, "package_policy_secret_ref", "schemas.Kibana_HTTP_APIs_package_policy_response.properties.secret_references.items")
	schema.Components.CreateRef(schema, "package_policy_typed_inputs", "schemas.Kibana_HTTP_APIs_package_policy_response.properties.inputs.anyOf.0")
	schema.Components.CreateRef(schema, "package_policy_mapped_inputs", "schemas.Kibana_HTTP_APIs_package_policy_response.properties.inputs.anyOf.1")
	schema.Components.CreateRef(schema, "package_policy_typed_input", "schemas.package_policy_typed_inputs.items")
	schema.Components.CreateRef(schema, "package_policy_mapped_input", "schemas.package_policy_mapped_inputs.additionalProperties")
	schema.Components.CreateRef(schema, "package_policy_typed_input_stream", "schemas.package_policy_typed_input.properties.streams.items")
	schema.Components.CreateRef(schema, "package_policy_mapped_input_stream", "schemas.package_policy_mapped_input.properties.streams.additionalProperties")

	// The package field on package policy requests is already named upstream
	// (Kibana_HTTP_APIs_package_policy_package), but consumers expect the
	// shorter package_policy_request_package alias. Set both request bodies
	// to point at a single short-named ref via CreateRef.
	schema.Components.CreateRef(schema, "package_policy_request_package", "schemas.Kibana_HTTP_APIs_simplified_create_package_policy_request.properties.package")
	schema.Components.CreateRef(schema, "package_policy_request_package", "schemas.Kibana_HTTP_APIs_update_package_policy_request.properties.package")
	schema.Components.CreateRef(schema, "package_policy_request_package", "schemas.Kibana_HTTP_APIs_create_package_policy_request.properties.package")

	// Request-side mapped (simplified) inputs/streams
	schema.Components.CreateRef(schema, "package_policy_request_mapped_input", "schemas.Kibana_HTTP_APIs_simplified_create_package_policy_request.properties.inputs.additionalProperties")
	schema.Components.CreateRef(schema, "package_policy_request_mapped_input_stream", "schemas.package_policy_request_mapped_input.properties.streams.additionalProperties")

	// Request-side typed inputs/streams (sourced from the underlying
	// update_package_policy_request component for the same chain-ref reason).
	schema.Components.CreateRef(schema, "package_policy_request_typed_input", "schemas.Kibana_HTTP_APIs_update_package_policy_request.properties.inputs.items")
	schema.Components.CreateRef(schema, "package_policy_request_typed_input", "schemas.Kibana_HTTP_APIs_create_package_policy_request.properties.inputs.items")
	schema.Components.CreateRef(schema, "package_policy_request_typed_input_stream", "schemas.package_policy_request_typed_input.properties.streams.items")
}

func setAllXOmitEmpty(key string, node Map) {
	maybeNullable, hasNullable := node.Get("nullable")
	isNullable, ok := maybeNullable.(bool)
	if hasNullable && ok && isNullable {
		node.Set("x-omitempty", true)
	}

	properties, hasProperties := node.GetMap("properties")
	if !hasProperties {
		return
	}

	properties.Iterate(setAllXOmitEmpty)
}

func transformOmitEmptyNullable(schema *Schema) {
	componentSchemas := schema.Components.MustGetMap("schemas")
	componentSchemas.Iterate(setAllXOmitEmpty)

	for _, pathInfo := range schema.Paths {
		for _, methInfo := range pathInfo.Endpoints {
			requestBody, ok := methInfo.GetMap("requestBody.content.application/json.schema.properties")
			if ok {
				requestBody.Iterate(setAllXOmitEmpty)
			}
		}
	}
}

func removeAnyOfWhenOneOfPresent(key string, node Map) {
	if node.Has("anyOf") && node.Has("oneOf") {
		delete(node, "anyOf")
	}
}

func transformRemoveAnyOfWhenOneOfPresent(schema *Schema) {
	componentSchemas := schema.Components.MustGetMap("schemas")
	componentSchemas.Iterate(removeAnyOfWhenOneOfPresent)
}

// transformRemoveExamples removes all examples.
// fixCasesTemplateTagsQueryParameter prevents oapi-codegen from assigning the
// same Go type name to the Cases template tags query parameter and schema.
func fixCasesTemplateTagsQueryParameter(schema *Schema) {
	schema.Components.Set("parameters.Cases_template_tags.x-go-name", "CasesTemplateTagsQueryParameter")
}

// fixCasesAttachmentTypeFilterParameter replaces the inline string/array oneOf
// of the Cases attachment type query parameter with component schema refs.
// oapi-codegen cannot name inline primitive union members and emits undefined
// N0/N1 types for them.
func fixCasesAttachmentTypeFilterParameter(schema *Schema) {
	if _, ok := schema.Components.Get("parameters.Cases_attachment_type_filter"); !ok {
		return
	}
	schema.Components.Set("parameters.Cases_attachment_type_filter.schema.oneOf", Slice{
		Map{"$ref": "#/components/schemas/Cases_string"},
		Map{"$ref": "#/components/schemas/Cases_string_array"},
	})
}

func transformRemoveExamples(schema *Schema) {
	deleteExampleFn := func(key string, node Map) {
		if node.Has("example") {
			delete(node, "example")
		}
		if node.Has("examples") {
			delete(node, "examples")
		}
	}

	for _, pathInfo := range schema.Paths {
		for _, methInfo := range pathInfo.Endpoints {
			methInfo.Iterate(deleteExampleFn)
		}
	}
	schema.Components.Iterate(deleteExampleFn)
	schema.Components.Set("examples", Map{})
}

// transformRemoveUnusedComponents removes all unused schema components.
func transformRemoveUnusedComponents(schema *Schema) {
	var refs map[string]any
	collectRefsFn := func(key string, node Map) {
		if ref, ok := node["$ref"].(string); ok {
			i := strings.LastIndex(ref, "/")
			ref = ref[i+1:]
			refs[ref] = nil
		}
	}

	componentParams := schema.Components.MustGetMap("parameters")
	componentSchemas := schema.Components.MustGetMap("schemas")

	for {
		// Collect refs
		refs = make(map[string]any)
		for _, pathInfo := range schema.Paths {
			for _, methInfo := range pathInfo.Endpoints {
				methInfo.Iterate(collectRefsFn)
			}
		}
		schema.Components.Iterate(collectRefsFn)

		loop := false
		for key := range componentSchemas {
			if _, ok := refs[key]; !ok {
				delete(componentSchemas, key)
				loop = true
			}
		}
		for key := range componentParams {
			if _, ok := refs[key]; !ok {
				delete(componentParams, key)
				loop = true
			}
		}
		if !loop {
			break
		}
	}
}

func fixAlertingRuleBody(schema *Schema) {
	postEndpoint := schema.MustGetPath("/api/alerting/rule/{id}").MustGetEndpoint("post")
	postEndpoint.CreateRef(schema, "Alerting_Rule_API_Body", "requestBody.content.application/json.schema.anyOf.0")
	postEndpoint.CreateRef(schema, "Alerting_Rule_API_Body_Generic", "requestBody.content.application/json.schema.anyOf.1")
	postEndpoint.CreateRef(schema, "Alerting_Rule_API_Body_Union", "requestBody.content.application/json.schema")
}

// fixSloSettingsPreventInitialBackfillOptional drops preventInitialBackfill from the required
// properties of the SLO settings schema. Stacks older than 8.15 do not return it, and as a
// required field it would decode as a known false instead of being absent, which the provider
// would then send back on update.
func fixSloSettingsPreventInitialBackfillOptional(schema *Schema) {
	settings, ok := schema.Components.GetMap("schemas.Kibana_HTTP_APIs_SLOSettings")
	if !ok {
		return
	}
	required, ok := settings.GetSlice("required")
	if !ok {
		return
	}
	kept := make(Slice, 0, len(required))
	for _, name := range required {
		if name != "preventInitialBackfill" {
			kept = append(kept, name)
		}
	}
	settings.Set("required", kept)
}

// sloFloatSchemaPrefixes lists the SLO component schemas whose numeric fields
// are user-provided floating point values (objective targets, thresholds,
// percentiles, histogram ranges).
var sloFloatSchemaPrefixes = []string{
	"Kibana_HTTP_APIs_SLOObjective",
	"Kibana_HTTP_APIs_SLOIndicatorProperties",
	"Kibana_HTTP_APIs_SLOTimesliceMetric",
}

// fixSloFloatFormats marks every untyped `number` in the SLO request-side
// schemas as `double`. Without a format oapi-codegen emits float32, which loses
// precision on values such as 0.999 (issue #2396).
func fixSloFloatFormats(schema *Schema) {
	schemas, ok := schema.Components["schemas"].(Map)
	if !ok {
		return
	}

	for name, def := range schemas {
		if !slices.ContainsFunc(sloFloatSchemaPrefixes, func(prefix string) bool { return strings.HasPrefix(name, prefix) }) {
			continue
		}
		node, ok := def.(Map)
		if !ok {
			continue
		}
		node.Iterate(func(_ string, n Map) {
			if n["type"] == "number" && !n.Has("format") {
				n["format"] = "double"
			}
		})
	}
}

func fixSyntheticsMonitorModels(schema *Schema) {
	monitorsPath := schema.MustGetPath("/api/synthetics/monitors")
	monitorPath := schema.MustGetPath("/api/synthetics/monitors/{id}")
	requestDescription := "The request body should contain monitor attributes. The required and default fields differ depending on the monitor type."

	// Upstream now publishes separate create/edit request schemas (the edit one
	// is a flat partial object). The provider shares one union request type for
	// both operations, so point PUT at the create schema.
	monitorPath.Put.Set("requestBody.content.application/json.schema", monitorsPath.Post.MustGet("requestBody.content.application/json.schema"))

	monitorsPath.Post.Set("requestBody.content.application/json.schema.description", requestDescription)
	monitorPath.Put.Set("requestBody.content.application/json.schema.description", requestDescription)
	monitorsPath.Post.Set("requestBody.content.application/json.schema.type", "object")
	monitorPath.Put.Set("requestBody.content.application/json.schema.type", "object")
	monitorsPath.Post.CreateRef(schema, "synthetics_monitor_request", "requestBody.content.application/json.schema")
	monitorPath.Put.CreateRef(schema, "synthetics_monitor_request", "requestBody.content.application/json.schema")

	schema.Components.Set("schemas.synthetics_monitor_alert_status", Map{
		"additionalProperties": false,
		"properties": Map{
			"enabled": Map{"type": "boolean"},
		},
		"type": "object",
	})
	schema.Components.Set("schemas.synthetics_monitor_alert", Map{
		"additionalProperties": false,
		"properties": Map{
			"status": Map{"$ref": "#/components/schemas/synthetics_monitor_alert_status"},
			"tls":    Map{"$ref": "#/components/schemas/synthetics_monitor_alert_status"},
		},
		"type": "object",
	})
	schema.Components.Set("schemas.synthetics_ssl_config", Map{
		"additionalProperties": false,
		"properties": Map{
			"certificate": Map{"type": "string"},
			"certificate_authorities": Map{
				"items": Map{"type": "string"},
				"type":  "array",
			},
			"key":            Map{"type": "string"},
			"key_passphrase": Map{"type": "string"},
			"supported_protocols": Map{
				"items": Map{"type": "string"},
				"type":  "array",
			},
			"verification_mode": Map{"type": "string"},
		},
		"type": "object",
	})
	schema.Components.Set("schemas.synthetics_monitor_schedule", Map{
		"additionalProperties": false,
		"properties": Map{
			"number": Map{"type": "string"},
			"unit":   Map{"type": "string"},
		},
		"type": "object",
	})
	schema.Components.Set("schemas.geo_pos", Map{
		"additionalProperties": false,
		"properties": Map{
			"lat": Map{"format": "double", "type": "number"},
			"lon": Map{"format": "double", "type": "number"},
		},
		"type": "object",
	})
	schema.Components.Set("schemas.synthetics_location_config", Map{
		"additionalProperties": false,
		"properties": Map{
			"geo":              Map{"$ref": "#/components/schemas/geo_pos"},
			"id":               Map{"type": "string"},
			"isServiceManaged": Map{"type": "boolean"},
			"label":            Map{"type": "string"},
		},
		"type": "object",
	})
	schema.Components.Set("schemas.synthetics_monitor", Map{
		"additionalProperties": true,
		"properties": Map{
			"alert":               Map{"$ref": "#/components/schemas/synthetics_monitor_alert"},
			"check":               Map{"type": "object"},
			"check.receive":       Map{"type": "string"},
			"check.send":          Map{"type": "string"},
			"config_id":           Map{"type": "string"},
			"enabled":             Map{"type": "boolean"},
			"host":                Map{"type": "string"},
			"id":                  Map{"type": "string"},
			"ignore_https_errors": Map{"type": "boolean"},
			"inline_script":       Map{"type": "string"},
			"ipv4":                Map{"type": "boolean"},
			"ipv6":                Map{"type": "boolean"},
			"labels": Map{
				"additionalProperties": Map{"type": "string"},
				"type":                 "object",
			},
			"locations": Map{
				"items": Map{"$ref": "#/components/schemas/synthetics_location_config"},
				"type":  "array",
			},
			"max_redirects": Map{"oneOf": Slice{Map{"type": "string"}, Map{"type": "number"}}},
			"mode":          Map{"type": "string"},
			"name":          Map{"type": "string"},
			"namespace":     Map{"type": "string"},
			"params":        Map{"type": "object"},
			"password":      Map{"type": "string"},
			"playwright_options": Map{
				"type": "object",
			},
			"proxy_headers":            Map{"type": "object"},
			"proxy_url":                Map{"type": "string"},
			"proxy_use_local_resolver": Map{"type": "boolean"},
			"response":                 Map{"type": "object"},
			"retest_on_failure":        Map{"type": "boolean"},
			"schedule":                 Map{"$ref": "#/components/schemas/synthetics_monitor_schedule"},
			"screenshots":              Map{"type": "string"},
			"service.name":             Map{"type": "string"},
			"ssl.certificate":          Map{"type": "string"},
			"ssl.certificate_authorities": Map{
				"items": Map{"type": "string"},
				"type":  "array",
			},
			"ssl.key":            Map{"type": "string"},
			"ssl.key_passphrase": Map{"type": "string"},
			"ssl.supported_protocols": Map{
				"items": Map{"type": "string"},
				"type":  "array",
			},
			"ssl.verification_mode": Map{"type": "string"},
			"synthetics_args": Map{
				"items": Map{"type": "string"},
				"type":  "array",
			},
			"tags": Map{
				"items": Map{"type": "string"},
				"type":  "array",
			},
			"timeout": Map{"oneOf": Slice{Map{"type": "string"}, Map{"type": "number"}}},
			"type": Map{
				"enum": Slice{"http", "tcp", "icmp", "browser"},
				"type": "string",
			},
			"url":      Map{"type": "string"},
			"username": Map{"type": "string"},
			"wait":     Map{"oneOf": Slice{Map{"type": "string"}, Map{"type": "number"}}},
		},
		"type": "object",
	})

	// Upstream publishes monitor fields as flat Kibana_HTTP_APIs_*MonitorFields
	// components with loosely typed ("any JSON value" / anyOf) properties. Narrow
	// them to the concrete types the provider works with.
	numberOrString := Map{"oneOf": Slice{Map{"type": "string"}, Map{"type": "number"}}}
	for _, monitorType := range []string{"http", "tcp", "icmp", "browser"} {
		props := fmt.Sprintf("schemas.Kibana_HTTP_APIs_%sMonitorFields.properties", monitorType)
		schema.Components.Set(props+".alert", Map{"$ref": "#/components/schemas/synthetics_monitor_alert"})
		schema.Components.Set(props+".params", Map{"type": "object"})
		schema.Components.Set(props+".schedule", Map{"type": "number"})
		schema.Components.Set(props+".timeout", Map{"type": "number"})
		if _, ok := schema.Components.Get(props + ".ssl"); ok {
			schema.Components.Set(props+".ssl", Map{"$ref": "#/components/schemas/synthetics_ssl_config"})
		}
		for _, objectProp := range []string{"check", "proxy_headers", "response", "playwright_options"} {
			if _, ok := schema.Components.Get(props + "." + objectProp); ok {
				schema.Components.Set(props+"."+objectProp, Map{"type": "object"})
			}
		}
	}
	stringArray := Map{"type": "array", "items": Map{"type": "string"}}
	narrowed := map[string]map[string]Map{
		"http": {
			"password": {"type": "string"}, "proxy_url": {"type": "string"},
			"service.name": {"type": "string"}, "username": {"type": "string"},
		},
		"tcp": {
			"proxy_url": {"type": "string"}, "service.name": {"type": "string"},
			"proxy_use_local_resolver": {"type": "boolean"},
			"check.send":               {"type": "string"}, "check.receive": {"type": "string"},
		},
		"icmp": {"service.name": {"type": "string"}},
		"browser": {
			"service.name": {"type": "string"}, "ignore_https_errors": {"type": "boolean"},
			"synthetics_args": stringArray,
			"screenshots":     {"type": "string", "enum": Slice{"on", "off", "only-on-failure"}},
		},
	}
	requiredFields := map[string]Slice{
		"http":    {"name", "url", "type"},
		"tcp":     {"name", "host", "type"},
		"icmp":    {"name", "host", "type"},
		"browser": {"name", "inline_script", "type"},
	}
	for monitorType, overrides := range narrowed {
		base := fmt.Sprintf("schemas.Kibana_HTTP_APIs_%sMonitorFields", monitorType)
		// Property names such as "service.name" contain dots, so write them
		// straight into the properties map rather than via a dotted path.
		properties := schema.Components.MustGetMap(base + ".properties")
		for prop, def := range overrides {
			properties[prop] = def
		}
		for _, prop := range []string{"locations", "private_locations", "tags"} {
			schema.Components.Set(base+".properties."+prop, stringArray)
		}
		schema.Components.Set(base+".required", requiredFields[monitorType])
	}
	schema.Components.Set("schemas.Kibana_HTTP_APIs_icmpMonitorFields.properties.wait", numberOrString)
	schema.Components.Set("schemas.Kibana_HTTP_APIs_httpMonitorFields.properties.max_redirects", numberOrString)

	responseRef := Map{"$ref": "#/components/schemas/synthetics_monitor"}
	monitorsPath.Post.Set("responses.200.content.application/json.schema", responseRef)
	monitorPath.Get.Set("responses.200.content.application/json.schema", responseRef)
}

func fixSyntheticsMonitorParams(schema *Schema) {
	getEndpoint := schema.MustGetPath("/api/synthetics/monitors").MustGetEndpoint("get")
	// Collapse query parameters whose oneOf union mixes a string-enum
	// branch with an array-of-the-same-enum branch. oapi-codegen generates
	// duplicate type names for the inner enum in that case (e.g. two
	// declarations of GetSyntheticMonitorsParamsMonitorTypes1), which
	// breaks the build. Picking the first oneOf branch (the scalar enum)
	// matches the prior behaviour of these parameters and is what the
	// rest of the generated client expected.
	collapseToFirstOneOf := func(paramIndex int) {
		key := fmt.Sprintf("parameters.%d.schema", paramIndex)
		oneOfKey := fmt.Sprintf("%s.oneOf.0", key)
		// Newer upstream specs already publish these as plain arrays.
		if _, ok := getEndpoint.Get(oneOfKey); !ok {
			return
		}
		getEndpoint.Set(key, getEndpoint.MustGetMap(oneOfKey))
	}

	// monitorTypes (parameters.2) and useLogicalAndFor (parameters.12).
	collapseToFirstOneOf(2)
	collapseToFirstOneOf(12)
}
