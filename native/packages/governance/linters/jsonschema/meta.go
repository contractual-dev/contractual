// SPDX-License-Identifier: Apache-2.0

package jsonschema

import (
	"fmt"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"

	engine "github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/contractual-dev/contractual/native/packages/differs/core"
	"github.com/contractual-dev/contractual/native/packages/types"
)

const draft7URI = "http://json-schema.org/draft-07/schema"
const metaResource = "urn:contractual:ajv-draft7-meta"

// The effective AJV 8 default meta-schema is draft-07. AJV registers its
// meta-schema before addFormats, so meta-validation checks types and constraints
// while ignoring the regex and URI formats in that document. writeOnly is also
// absent from AJV's bundled draft-07 document.
//
// Keep the properties in declaration order: AJV emits diagnostics in that order,
// irrespective of the authored schema's keyword order.
const draft7Meta = `{
  "definitions": {
    "schemaArray": {"type":"array","minItems":1,"items":{"$ref":"#"}},
    "nonNegativeInteger": {"type":"integer","minimum":0},
    "nonNegativeIntegerDefault0": {"allOf":[{"$ref":"#/definitions/nonNegativeInteger"},{"default":0}]},
    "simpleTypes": {"enum":["array","boolean","integer","null","number","object","string"]},
    "stringArray": {"type":"array","items":{"type":"string"},"uniqueItems":true,"default":[]}
  },
  "type":["object","boolean"],
  "properties": {
    "$id":{"type":"string"},
    "$schema":{"type":"string"},
    "$ref":{"type":"string"},
    "$comment":{"type":"string"},
    "title":{"type":"string"},
    "description":{"type":"string"},
    "default":true,
    "readOnly":{"type":"boolean","default":false},
    "examples":{"type":"array","items":true},
    "multipleOf":{"type":"number","exclusiveMinimum":0},
    "maximum":{"type":"number"},
    "exclusiveMaximum":{"type":"number"},
    "minimum":{"type":"number"},
    "exclusiveMinimum":{"type":"number"},
    "maxLength":{"$ref":"#/definitions/nonNegativeInteger"},
    "minLength":{"$ref":"#/definitions/nonNegativeIntegerDefault0"},
    "pattern":{"type":"string"},
    "additionalItems":{"$ref":"#"},
    "items":{"anyOf":[{"$ref":"#"},{"$ref":"#/definitions/schemaArray"}],"default":true},
    "maxItems":{"$ref":"#/definitions/nonNegativeInteger"},
    "minItems":{"$ref":"#/definitions/nonNegativeIntegerDefault0"},
    "uniqueItems":{"type":"boolean","default":false},
    "contains":{"$ref":"#"},
    "maxProperties":{"$ref":"#/definitions/nonNegativeInteger"},
    "minProperties":{"$ref":"#/definitions/nonNegativeIntegerDefault0"},
    "required":{"$ref":"#/definitions/stringArray"},
    "additionalProperties":{"$ref":"#"},
    "definitions":{"type":"object","additionalProperties":{"$ref":"#"},"default":{}},
    "properties":{"type":"object","additionalProperties":{"$ref":"#"},"default":{}},
    "patternProperties":{"type":"object","additionalProperties":{"$ref":"#"},"propertyNames":{},"default":{}},
    "dependencies":{"type":"object","additionalProperties":{"anyOf":[{"$ref":"#"},{"$ref":"#/definitions/stringArray"}]}},
    "propertyNames":{"$ref":"#"},
    "const":true,
    "enum":{"type":"array","items":true,"minItems":1,"uniqueItems":true},
    "type":{"anyOf":[{"$ref":"#/definitions/simpleTypes"},{"type":"array","items":{"$ref":"#/definitions/simpleTypes"},"minItems":1,"uniqueItems":true}]},
    "format":{"type":"string"},
    "contentMediaType":{"type":"string"},
    "contentEncoding":{"type":"string"},
    "if":{"$ref":"#"},
    "then":{"$ref":"#"},
    "else":{"$ref":"#"},
    "allOf":{"$ref":"#/definitions/schemaArray"},
    "anyOf":{"$ref":"#/definitions/schemaArray"},
    "oneOf":{"$ref":"#/definitions/schemaArray"},
    "not":{"$ref":"#"}
  },
  "default":true
}`

var metaDocument = sync.OnceValue(func() *core.Object {
	value, err := core.ParseJSON([]byte(draft7Meta))
	if err != nil {
		panic(err)
	}
	return value.(*core.Object)
})

type compiledMeta struct {
	validator *engine.Schema
	document  any
}

func compileMeta(uri string) (compiledMeta, error) {
	document, ok := metaFragment(uri)
	if !ok {
		return compiledMeta{}, fmt.Errorf("no schema with key or ref \"%s\"", uri)
	}
	// The only compile target is our local meta-schema. The authored schema is
	// passed as instance data, so its $ref and $id values never resolve resources.
	compiler := engine.NewCompiler()
	compiler.DefaultDraft(engine.Draft7)
	if err := compiler.AddResource(metaResource, engineValue(metaDocument())); err != nil {
		return compiledMeta{}, err
	}
	fragment := ""
	if _, suffix, ok := strings.Cut(uri, "#"); ok && suffix != "" && suffix != "/" {
		fragment = "#" + suffix
	}
	validator, err := compiler.Compile(metaResource + fragment)
	if err != nil {
		return compiledMeta{}, err
	}
	return compiledMeta{validator, document}, nil
}

var defaultMeta = sync.OnceValues(func() (compiledMeta, error) {
	return compileMeta(draft7URI)
})

func metaFragment(uri string) (any, bool) {
	base, fragment, _ := strings.Cut(uri, "#")
	if base != draft7URI && base != "http://json-schema.org/schema" {
		return nil, false
	}
	if fragment == "" || fragment == "/" {
		return metaDocument(), true
	}
	decoded, err := url.PathUnescape(fragment)
	if err != nil {
		return nil, false
	}
	value, found := fragmentValue(metaDocument(), decoded)
	if !found {
		return nil, false
	}
	if _, ok := core.AsObject(value); ok {
		return value, true
	}
	_, boolean := value.(bool)
	return value, boolean
}

func fragmentValue(root any, fragment string) (any, bool) {
	if !strings.HasPrefix(fragment, "/") {
		return nil, false
	}
	value := root
	for _, segment := range strings.Split(fragment[1:], "/") {
		key := core.DecodeJSONPointerSegment(segment)
		if object, ok := core.AsObject(value); ok {
			var found bool
			value, found = object.Lookup(key)
			if !found {
				return nil, false
			}
		} else if values, ok := core.AsArray(value); ok {
			index, err := strconv.Atoi(key)
			if err != nil || index < 0 || index >= len(values) {
				return nil, false
			}
			value = values[index]
		} else {
			return nil, false
		}
	}
	return value, true
}

func engineValue(value any) any {
	if object, ok := core.AsObject(value); ok {
		result := make(map[string]any)
		for _, key := range object.Keys() {
			if field := object.Get(key); field != core.Undefined {
				result[key] = engineValue(field)
			}
		}
		return result
	}
	if values, ok := core.AsArray(value); ok {
		result := make([]any, len(values))
		for i, value := range values {
			result[i] = engineValue(value)
		}
		return result
	}
	if number, ok := core.AsNumber(value); ok {
		return number
	}
	return value
}

func metaValidate(schema any) ([]types.LintIssue, error) {
	if schema == nil {
		return nil, fmt.Errorf("Cannot read properties of null (reading '$schema')")
	}
	uri := draft7URI
	if object, ok := core.AsObject(schema); ok {
		if value := object.Get("$schema"); value != core.Undefined {
			declared, ok := value.(string)
			if !ok {
				return nil, fmt.Errorf("$schema must be a string")
			}
			if declared != "" {
				uri = declared
			}
		}
	}
	var meta compiledMeta
	var err error
	switch uri {
	case draft7URI, draft7URI + "#", draft7URI + "#/", "http://json-schema.org/schema", "http://json-schema.org/schema#", "http://json-schema.org/schema#/":
		meta, err = defaultMeta()
	default:
		meta, err = compileMeta(uri)
	}
	if err != nil {
		return nil, err
	}
	if err := meta.validator.Validate(engineValue(schema)); err == nil {
		return nil, nil
	}

	// The native validator's errors are grouped by references and map iteration,
	// and some sibling errors are short-circuited. Replay the constraints of the
	// same meta-schema in AJV's keyword order to recover its stable diagnostics,
	// including all failing branches of anyOf and all type-dependent errors.
	return metaIssues(meta.document, schema, ""), nil
}

func metaIssue(path, keyword, message string) types.LintIssue {
	if path == "" {
		path = "/"
	}
	return issue(path, "meta:"+keyword, failure, keyword+": "+message)
}

func metaPath(path, key string) string {
	return core.JoinPath(path, key)
}

func metaIssues(meta, value any, path string) []types.LintIssue {
	if boolean, ok := meta.(bool); ok {
		if boolean {
			return nil
		}
		return []types.LintIssue{metaIssue(path, "false schema", "boolean schema is false")}
	}
	object, ok := core.AsObject(meta)
	if !ok {
		return nil
	}
	if ref, ok := object.Get("$ref").(string); ok {
		target := any(metaDocument())
		if ref != "#" {
			target, _ = fragmentValue(metaDocument(), strings.TrimPrefix(ref, "#"))
		}
		return metaIssues(target, value, path)
	}

	var issues []types.LintIssue
	if expected := object.Get("type"); expected != core.Undefined && !matchesType(value, expected) {
		issues = append(issues, metaIssue(path, "type", "must be "+core.JSString(expected)))
	}
	if values, ok := core.AsArray(object.Get("enum")); ok {
		if !slices.ContainsFunc(values, func(candidate any) bool { return core.DeepEqual(candidate, value) }) {
			issues = append(issues, metaIssue(path, "enum", "must be equal to one of the allowed values"))
		}
	}
	if branches, ok := core.AsArray(object.Get("allOf")); ok {
		for _, branch := range branches {
			issues = append(issues, metaIssues(branch, value, path)...)
		}
	}
	if branches, ok := core.AsArray(object.Get("anyOf")); ok {
		var branchIssues []types.LintIssue
		valid := false
		for _, branch := range branches {
			failed := metaIssues(branch, value, path)
			if len(failed) == 0 {
				valid = true
				break
			}
			branchIssues = append(branchIssues, failed...)
		}
		if !valid {
			issues = append(issues, branchIssues...)
			issues = append(issues, metaIssue(path, "anyOf", "must match a schema in anyOf"))
		}
	}

	if number, ok := core.AsNumber(value); ok {
		if limit, ok := core.AsNumber(object.Get("minimum")); ok && (number < limit || math.IsNaN(number)) {
			issues = append(issues, metaIssue(path, "minimum", "must be >= "+core.JSString(limit)))
		}
		if limit, ok := core.AsNumber(object.Get("exclusiveMinimum")); ok && (number <= limit || math.IsNaN(number)) {
			issues = append(issues, metaIssue(path, "exclusiveMinimum", "must be > "+core.JSString(limit)))
		}
	}
	if array, ok := core.AsArray(value); ok {
		if limit, ok := core.AsNumber(object.Get("minItems")); ok && float64(len(array)) < limit {
			issues = append(issues, metaIssue(path, "minItems", fmt.Sprintf("must NOT have fewer than %s items", core.JSString(limit))))
		}
		if item := object.Get("items"); item != core.Undefined {
			for i, element := range array {
				issues = append(issues, metaIssues(item, element, metaPath(path, strconv.Itoa(i)))...)
			}
		}
		if object.Get("uniqueItems") == true {
			if first, second, duplicated := duplicateItems(array, object.Get("items")); duplicated {
				message := fmt.Sprintf("must NOT have duplicate items (items ## %d and %d are identical)", first, second)
				issues = append(issues, metaIssue(path, "uniqueItems", message))
			}
		}
	}

	if instance, ok := core.AsObject(value); ok {
		properties, _ := core.AsObject(object.Get("properties"))
		if additional := object.Get("additionalProperties"); additional != core.Undefined {
			for _, key := range instance.Keys() {
				if properties == nil || !properties.Has(key) {
					issues = append(issues, metaIssues(additional, instance.Get(key), metaPath(path, key))...)
				}
			}
		}
		if properties != nil {
			for _, key := range properties.Keys() {
				if field := instance.Get(key); field != core.Undefined {
					issues = append(issues, metaIssues(properties.Get(key), field, metaPath(path, key))...)
				}
			}
		}
	}
	return issues
}

func matchesType(value, expected any) bool {
	if names, ok := core.AsArray(expected); ok {
		return slices.ContainsFunc(names, func(name any) bool { return matchesType(value, name) })
	}
	if expected == "integer" {
		number, ok := core.AsNumber(value)
		return ok && !math.IsInf(number, 0) && !math.IsNaN(number) && math.Trunc(number) == number
	}
	return expected == valueType(value)
}

// AJV's uniqueItems checks typed string arrays from the tail with an index map.
// Untyped arrays use reverse pairwise equality, including object and array values.
func duplicateItems(values []any, itemMeta any) (int, int, bool) {
	if object, ok := core.AsObject(itemMeta); ok && object.Get("type") == "string" {
		indices := make(map[string]int)
		for i := len(values) - 1; i >= 0; i-- {
			if str, ok := values[i].(string); ok && str != "__proto__" {
				// AJV uses a plain object for this index. Its inherited
				// __proto__ setter ignores number assignments.
				if j, seen := indices[str]; seen {
					return j, i, true
				}
				indices[str] = i
			}
		}
		return 0, 0, false
	}
	for i := len(values) - 1; i >= 0; i-- {
		for j := i - 1; j >= 0; j-- {
			if core.DeepEqual(values[i], values[j]) {
				return j, i, true
			}
		}
	}
	return 0, 0, false
}
