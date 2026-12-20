// SPDX-License-Identifier: Apache-2.0

package openapi

import (
	"slices"
	"strings"
	"time"

	"github.com/contractual-dev/contractual/native/packages/differs/core"
	"github.com/contractual-dev/contractual/native/packages/types"
	"github.com/dlclark/regexp2"
)

// These keywords are annotations under the existing differ policy.
var annotations = []string{
	"title", "description", "default", "examples", "$comment", "deprecated",
	"readOnly", "writeOnly", "format", "contentEncoding", "contentMediaType", "contentSchema",
}

// Independent assertions can be retained alongside extra constraints.
// Object applicators such as additionalProperties have a context-dependent scope.
var independentAssertions = []string{
	"type", "enum", "const", "minimum", "maximum", "exclusiveMinimum",
	"exclusiveMaximum", "multipleOf", "minLength", "maxLength", "pattern",
	"minItems", "maxItems", "uniqueItems", "minProperties", "maxProperties", "required",
}

var unsupportedParentKeys = []string{
	"$ref", "propertyNames", "dependentSchemas", "dependentRequired",
	"dependencies", "unevaluatedProperties", "unevaluatedItems",
}

// Prove named property compatibility using the actual parents recorded by the
// walker. Implications outside this bounded proof are conservatively breaking.
func classifyPropertyAddition(change types.RawChange, oldUsesNullable, newUsesNullable, supportedDocumentDialects, bothOpenAPI31 bool) types.ChangeSeverity {
	context, ok := change.PropertyAddition.Get()
	direction, hasDirection := change.SchemaDirection.Get()
	if !ok || !hasDirection {
		return types.SeverityBreaking
	}
	if !supportedDocumentDialects || oldUsesNullable != newUsesNullable {
		return types.SeverityBreaking
	}
	if context.DisjointOneOf.Or(false) && !bothOpenAPI31 {
		return types.SeverityBreaking
	}
	for _, dialect := range context.SchemaDialects.Or(nil) {
		if oldUsesNullable || !supportedDialect(dialect) {
			return types.SeverityBreaking
		}
	}
	if context.Uncertain.Or(false) {
		return types.SeverityBreaking
	}
	oldParent := object(context.OldParent)
	newParent := object(context.NewParent)
	for _, key := range unsupportedParentKeys {
		if oldParent.Has(key) || newParent.Has(key) {
			return types.SeverityBreaking
		}
	}

	name := context.Name
	oldRequired, _ := core.AsArray(oldParent.Get("required"))
	newRequired, _ := core.AsArray(newParent.Get("required"))
	if direction == types.SchemaDirectionInput && slices.Contains(newRequired, any(name)) && !slices.Contains(oldRequired, any(name)) {
		return types.SeverityBreaking
	}
	oldConstraints, ok := matchingPatterns(oldParent.Get("patternProperties"), name)
	if !ok {
		return types.SeverityBreaking
	}
	newConstraints, ok := matchingPatterns(newParent.Get("patternProperties"), name)
	if !ok {
		return types.SeverityBreaking
	}
	// Matching patterns always apply to the name. additionalProperties only
	// applies when no pattern or named property matches it.
	if len(oldConstraints) == 0 {
		additional := oldParent.Get("additionalProperties")
		if additional == core.Undefined || additional == nil {
			additional = true
		}
		oldConstraints = append(oldConstraints, additional)
	}
	newConstraints = append(newConstraints, core.OptionalValue(change.NewValue))

	for _, constraints := range [][]any{oldConstraints, newConstraints} {
		for _, schema := range constraints {
			if containsUnsupportedDialect(schema, oldUsesNullable, make(map[*core.Object]bool)) {
				return types.SeverityBreaking
			}
		}
	}

	if direction == types.SchemaDirectionInput {
		if implies(oldConstraints, newConstraints, oldUsesNullable) {
			return types.SeverityNonBreaking
		}
	} else if implies(newConstraints, oldConstraints, oldUsesNullable) {
		return types.SeverityNonBreaking
	}
	return types.SeverityBreaking
}

func matchingPatterns(patterns any, name string) ([]any, bool) {
	if patterns == core.Undefined {
		return nil, true
	}
	obj := object(patterns)
	if obj == nil {
		return nil, false
	}
	var result []any
	for _, pattern := range obj.Keys() {
		re, err := regexp2.Compile(pattern, regexp2.ECMAScript|regexp2.Unicode)
		if err != nil {
			return nil, false
		}
		re.MatchTimeout = 100 * time.Millisecond
		match, err := re.MatchString(name)
		if err != nil {
			return nil, false
		}
		if match {
			result = append(result, obj.Get(pattern))
		}
	}
	return result, true
}

func assertions(schema any, usesNullable bool) any {
	obj := object(schema)
	if obj == nil {
		return schema
	}
	result := core.NewObject()
	for _, key := range obj.Keys() {
		if !slices.Contains(annotations, key) && key != "nullable" && key != "$schema" {
			result.Set(key, obj.Get(key))
		}
	}
	// OpenAPI 3.0 adds null only to an explicit local type. Other assertions
	// still apply, and in 3.1 nullable is an annotation.
	if schemaType, ok := obj.Get("type").(string); usesNullable && obj.Get("nullable") == true && ok {
		result.Set("type", []any{schemaType, "null"})
	}
	return result
}

func unconstrained(schema any) bool {
	if schema == true {
		return true
	}
	obj := object(schema)
	return obj != nil && len(obj.Keys()) == 0
}

func implies(source, target []any, usesNullable bool) bool {
	from := make([]any, 0, len(source))
	for _, schema := range source {
		assertion := assertions(schema, usesNullable)
		if assertion == false {
			return true
		}
		from = append(from, assertion)
	}
	for _, schema := range target {
		constraint := assertions(schema, usesNullable)
		if !constraintImplied(from, constraint) {
			return false
		}
	}
	return true
}

func constraintImplied(from []any, constraint any) bool {
	if unconstrained(constraint) {
		return true
	}
	obj := object(constraint)
	if obj == nil {
		return slices.ContainsFunc(from, func(item any) bool { return core.DeepEqual(item, constraint) })
	}
	if containsReference(constraint, make(map[*core.Object]bool)) {
		return false
	}
	for _, item := range from {
		if containsReference(item, make(map[*core.Object]bool)) {
			return false
		}
	}
	if slices.ContainsFunc(from, func(item any) bool { return core.DeepEqual(item, constraint) }) {
		return true
	}
	// Each independent target assertion must follow from a source
	// constraint. Matching patterns can contribute different assertions.
	for _, key := range obj.Keys() {
		if !slices.Contains(independentAssertions, key) {
			return false
		}
		implied := slices.ContainsFunc(from, func(item any) bool {
			source := object(item)
			if !source.Has(key) {
				return false
			}
			if key == "type" {
				return typeImplies(source.Get(key), obj.Get(key))
			}
			return core.DeepEqual(source.Get(key), obj.Get(key))
		})
		if !implied {
			return false
		}
	}
	return true
}

func typeImplies(source, target any) bool {
	from, ok := core.AsArray(source)
	if !ok {
		from = []any{source}
	}
	to, ok := core.AsArray(target)
	if !ok {
		to = []any{target}
	}
	for _, typ := range from {
		if !slices.ContainsFunc(to, func(candidate any) bool {
			return core.StrictEqual(typ, candidate) || (typ == "integer" && candidate == "number")
		}) {
			return false
		}
	}
	return true
}

// Equal unresolved references can denote different schemas in the two documents.
func containsReference(value any, seen map[*core.Object]bool) bool {
	if obj := object(value); obj != nil {
		if seen[obj] {
			return true
		}
		seen[obj] = true
		defer delete(seen, obj)
		for _, key := range obj.Keys() {
			if key == "$ref" || key == "$dynamicRef" || containsReference(obj.Get(key), seen) {
				return true
			}
		}
	} else if array, ok := core.AsArray(value); ok {
		for _, child := range array {
			if containsReference(child, seen) {
				return true
			}
		}
	}
	return false
}

func supportedDialect(dialect any) bool {
	str, ok := dialect.(string)
	if !ok {
		return false
	}
	switch strings.TrimSuffix(str, "#") {
	case "https://spec.openapis.org/oas/3.1/dialect/base", "https://json-schema.org/draft/2020-12/schema":
		return true
	default:
		return false
	}
}

// Traverse schema positions only. Annotations, enum and const values, and
// names in property maps may contain arbitrary JSON such as a literal "$schema".
func containsUnsupportedDialect(value any, usesNullable bool, seen map[*core.Object]bool) bool {
	obj := object(value)
	if obj == nil {
		return false
	}
	if seen[obj] || (obj.Has("$schema") && (usesNullable || !supportedDialect(obj.Get("$schema")))) {
		return true
	}
	seen[obj] = true
	defer delete(seen, obj)
	singleSchemas := []string{
		"additionalProperties", "unevaluatedProperties", "propertyNames", "items",
		"contains", "additionalItems", "unevaluatedItems", "not", "if", "then", "else",
	}
	for _, key := range singleSchemas {
		child := obj.Get(key)
		if array, ok := core.AsArray(child); ok {
			for _, item := range array {
				if containsUnsupportedDialect(item, usesNullable, seen) {
					return true
				}
			}
		} else if containsUnsupportedDialect(child, usesNullable, seen) {
			return true
		}
	}
	for _, key := range []string{"allOf", "anyOf", "oneOf", "prefixItems"} {
		array, _ := core.AsArray(obj.Get(key))
		for _, item := range array {
			if containsUnsupportedDialect(item, usesNullable, seen) {
				return true
			}
		}
	}
	for _, key := range []string{"properties", "patternProperties", "$defs", "definitions", "dependentSchemas", "dependencies"} {
		children := object(obj.Get(key))
		for _, name := range children.Keys() {
			if containsUnsupportedDialect(children.Get(name), usesNullable, seen) {
				return true
			}
		}
	}
	return false
}
