// SPDX-License-Identifier: Apache-2.0

// Package jsonschema implements the JSON Schema governance linter.
package jsonschema

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/contractual-dev/contractual/packages/differs/core"
	"github.com/contractual-dev/contractual/packages/internal/diagnostic"
	"github.com/contractual-dev/contractual/packages/types"
)

// SchemaNode is a JSON Schema value, usually an ordered *core.Object or a boolean.
type SchemaNode = any

// LintRule defines a built-in schema style check.
type LintRule struct {
	ID          string
	Description string
	Severity    types.LintSeverity
	Check       func(schema *core.Object, path string, root *core.Object) []types.LintIssue
}

const (
	warning = types.LintSeverityWarning
	failure = types.LintSeverityError
)

// LintRules is the style-rule registry, in the same order as the legacy linter.
var LintRules = []LintRule{
	{"missing-schema", "Root schema should declare $schema", warning, missingSchema},
	{"schema-not-at-root", "$schema should only appear at resource root (with $id) or document root", warning, schemaNotAtRoot},
	{"missing-title", "Root schema should have a title", warning, missingTitle},
	{"missing-description", "Root schema should have a description", warning, missingDescription},
	{"enum-to-const", "An enum with a single value should use const instead", warning, enumToConst},
	{"enum-with-type", "Using type with enum is redundant when enum values are all the same type", warning, enumWithType},
	{"const-with-type", "Using type with const is redundant when const value determines the type", warning, constWithType},
	{"if-without-then-else", "if without then or else is unnecessary", warning, ifWithoutThenElse},
	{"then-else-without-if", "then or else without if is unnecessary", warning, thenElseWithoutIf},
	{"additional-items-redundant", "additionalItems is ignored when items is a schema (not tuple)", warning, additionalItemsRedundant},
	{"contains-required", "minContains or maxContains without contains is unnecessary", warning, containsRequired},
	{"type-incompatible-keywords", "Validation keywords that do not apply to the declared type", warning, typeIncompatibleKeywords},
	{"invalid-numeric-range", "maximum should be greater than or equal to minimum", failure, invalidNumericRange},
	{"invalid-length-range", "maxLength should be greater than or equal to minLength", failure, rangeCheck("invalid-length-range", "minLength", "maxLength")},
	{"invalid-items-range", "maxItems should be greater than or equal to minItems", failure, rangeCheck("invalid-items-range", "minItems", "maxItems")},
	{"invalid-properties-range", "maxProperties should be greater than or equal to minProperties", failure, rangeCheck("invalid-properties-range", "minProperties", "maxProperties")},
	{"unknown-format", "Unknown format value may not be validated", warning, unknownFormat},
	{"empty-enum", "Empty enum matches nothing and is likely an error", failure, emptyEnum},
	{"empty-required", "Empty required array is unnecessary", warning, emptyRequired},
	{"empty-allof-anyof-oneof", "Empty allOf/anyOf/oneOf is likely an error", failure, emptyComposition},
	{"required-undefined-property", "Required property is not defined in properties", warning, requiredUndefinedProperty},
	{"duplicate-required", "Duplicate entries in required array", warning, duplicateRequired},
}

// GetAvailableRules returns rule IDs in declaration order.
func GetAvailableRules() []string {
	ids := make([]string, 0, len(LintRules))
	for _, rule := range LintRules {
		ids = append(ids, rule.ID)
	}
	return ids
}

// GetRuleDescription returns the rule description and whether the ID was found.
func GetRuleDescription(ruleID string) (string, bool) {
	for _, rule := range LintRules {
		if rule.ID == ruleID {
			return rule.Description, true
		}
	}
	return "", false
}

// RunLintRules walks the authored schema and applies active rules at each node.
// A nil enabled set selects all rules. A non-nil empty set selects none.
// Like the original rule API, a malformed keyword shape can raise a style
// exception. LintJsonSchemaObject exposes those exceptions as Go errors.
func RunLintRules(schema SchemaNode, enabledRules, disabledRules map[string]struct{}) []types.LintIssue {
	return runLintRules(schema, enabledRules, disabledRules, false)
}

func runLintRules(schema SchemaNode, enabledRules, disabledRules map[string]struct{}, pointers bool) []types.LintIssue {
	issues := []types.LintIssue{}
	root, ok := core.AsObject(schema)
	if !ok {
		return issues
	}

	activeRules := make([]LintRule, 0, len(LintRules))
	for _, rule := range LintRules {
		if _, disabled := disabledRules[rule.ID]; disabled {
			continue
		}
		if _, enabled := enabledRules[rule.ID]; enabledRules != nil && !enabled {
			continue
		}
		activeRules = append(activeRules, rule)
	}
	if len(activeRules) == 0 {
		return issues
	}

	rootPath := "/"
	if pointers {
		rootPath = ""
	}
	walkSchema(root, rootPath, pointers, func(node *core.Object, path string) {
		for _, rule := range activeRules {
			issues = append(issues, rule.Check(node, path, root)...)
		}
	})
	return issues
}

func issue(path, id string, severity types.LintSeverity, message string) types.LintIssue {
	return types.LintIssue{Path: path, Rule: types.Some(id), Message: message, Severity: severity}
}

func missingSchema(schema *core.Object, path string, root *core.Object) []types.LintIssue {
	if schema == root && !core.Truthy(schema.Get("$schema")) {
		return []types.LintIssue{issue(path, "missing-schema", warning, "No $schema declared. Consider adding \"$schema\": \"https://json-schema.org/draft/2020-12/schema\"")}
	}
	return nil
}

func schemaNotAtRoot(schema *core.Object, path string, root *core.Object) []types.LintIssue {
	if schema != root && core.Truthy(schema.Get("$schema")) && !core.Truthy(schema.Get("$id")) {
		return []types.LintIssue{issue(path, "schema-not-at-root", warning, "$schema without $id in non-root location. $schema should only appear at resource roots.")}
	}
	return nil
}

func missingTitle(schema *core.Object, path string, root *core.Object) []types.LintIssue {
	if schema == root && !core.Truthy(schema.Get("title")) {
		return []types.LintIssue{issue(path, "missing-title", warning, "Root schema has no title. Consider adding one for documentation.")}
	}
	return nil
}

func missingDescription(schema *core.Object, path string, root *core.Object) []types.LintIssue {
	if schema == root && !core.Truthy(schema.Get("description")) {
		return []types.LintIssue{issue(path, "missing-description", warning, "Root schema has no description. Consider adding one for documentation.")}
	}
	return nil
}

func enumToConst(schema *core.Object, path string, _ *core.Object) []types.LintIssue {
	values, ok := core.AsArray(schema.Get("enum"))
	if ok && len(values) == 1 {
		encoded, err := core.StringifyJSON(values[0])
		if err == nil {
			return []types.LintIssue{issue(path, "enum-to-const", warning, "An 'enum' with a single value can be expressed as 'const'. Use: \"const\": "+string(encoded))}
		}
	}
	return nil
}

func enumWithType(schema *core.Object, path string, _ *core.Object) []types.LintIssue {
	values, ok := core.AsArray(schema.Get("enum"))
	declared := schema.Get("type")
	if !ok || len(values) == 0 || !core.Truthy(declared) {
		return nil
	}
	enumTypes := make(map[string]struct{})
	for _, value := range values {
		enumTypes[valueType(value)] = struct{}{}
	}
	declaredTypes, ok := core.AsArray(declared)
	if !ok {
		declaredTypes = []any{declared}
	}
	set := make(map[string]struct{})
	for _, value := range declaredTypes {
		name, ok := value.(string)
		if !ok {
			return nil
		}
		set[name] = struct{}{}
	}
	if len(set) != len(enumTypes) {
		return nil
	}
	for name := range enumTypes {
		if _, ok := set[name]; !ok {
			return nil
		}
	}
	return []types.LintIssue{issue(path, "enum-with-type", warning, "'type' is redundant when 'enum' values already constrain the type")}
}

func constWithType(schema *core.Object, path string, _ *core.Object) []types.LintIssue {
	value := schema.Get("const")
	declared := schema.Get("type")
	if value == core.Undefined || !core.Truthy(declared) {
		return nil
	}
	declaredTypes, ok := core.AsArray(declared)
	if !ok {
		declaredTypes = []any{declared}
	}
	if len(declaredTypes) == 1 && declaredTypes[0] == valueType(value) {
		return []types.LintIssue{issue(path, "const-with-type", warning, "'type' is redundant when 'const' value already determines the type")}
	}
	return nil
}

func ifWithoutThenElse(schema *core.Object, path string, _ *core.Object) []types.LintIssue {
	if core.Truthy(schema.Get("if")) && !core.Truthy(schema.Get("then")) && !core.Truthy(schema.Get("else")) {
		return []types.LintIssue{issue(path, "if-without-then-else", warning, "'if' without 'then' or 'else' has no effect and can be removed")}
	}
	return nil
}

func thenElseWithoutIf(schema *core.Object, path string, _ *core.Object) []types.LintIssue {
	var issues []types.LintIssue
	if !core.Truthy(schema.Get("if")) {
		for _, key := range []string{"then", "else"} {
			if core.Truthy(schema.Get(key)) {
				issues = append(issues, issue(path, "then-else-without-if", warning, "'"+key+"' without 'if' has no effect and can be removed"))
			}
		}
	}
	return issues
}

func additionalItemsRedundant(schema *core.Object, path string, _ *core.Object) []types.LintIssue {
	items := schema.Get("items")
	if _, array := core.AsArray(items); schema.Get("additionalItems") != core.Undefined && core.Truthy(items) && !array {
		return []types.LintIssue{issue(path, "additional-items-redundant", warning, "'additionalItems' is ignored when 'items' is a schema (not a tuple). Remove 'additionalItems' or use tuple validation.")}
	}
	return nil
}

func containsRequired(schema *core.Object, path string, _ *core.Object) []types.LintIssue {
	var issues []types.LintIssue
	if !core.Truthy(schema.Get("contains")) {
		for _, key := range []string{"minContains", "maxContains"} {
			if schema.Get(key) != core.Undefined {
				issues = append(issues, issue(path, "contains-required", warning, "'"+key+"' without 'contains' has no effect"))
			}
		}
	}
	return issues
}

var numericKeywords = []string{"minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum", "multipleOf"}
var typeSpecificKeywords = []struct {
	name     string
	keywords []string
}{
	{"string", []string{"minLength", "maxLength", "pattern", "format"}},
	{"number", numericKeywords},
	{"integer", numericKeywords},
	{"array", []string{"items", "additionalItems", "prefixItems", "contains", "minItems", "maxItems", "uniqueItems", "minContains", "maxContains"}},
	{"object", []string{"properties", "additionalProperties", "required", "minProperties", "maxProperties", "patternProperties", "propertyNames"}},
	{"boolean", nil},
	{"null", nil},
}

type styleException string

func (e styleException) Error() string { return string(e) }

func typeIncompatibleKeywords(schema *core.Object, path string, _ *core.Object) []types.LintIssue {
	declared := schema.Get("type")
	if _, array := core.AsArray(declared); !core.Truthy(declared) || array {
		return nil
	}
	declaredName := core.JSString(declared)
	var applicable []string
	for _, entry := range typeSpecificKeywords {
		if entry.name == declaredName {
			applicable = entry.keywords
			break
		}
	}
	var issues []types.LintIssue
	for _, entry := range typeSpecificKeywords {
		if entry.name == declared {
			continue
		}
		for _, key := range entry.keywords {
			if schema.Get(key) != core.Undefined && !slices.Contains(applicable, key) {
				// The legacy keyword table is a plain JavaScript object. A
				// prototype member as the declared type is truthy but lacks
				// Array.includes and triggered an exception at this point.
				switch declaredName {
				case "__proto__", "constructor", "toString", "valueOf", "toLocaleString", "hasOwnProperty", "isPrototypeOf", "propertyIsEnumerable", "__defineGetter__", "__defineSetter__", "__lookupGetter__", "__lookupSetter__":
					panic(styleException("applicableKeywords.includes is not a function"))
				}
				message := fmt.Sprintf("%s applies to type %s but schema declares type %s", diagnostic.Quote(key), diagnostic.Quote(entry.name), diagnostic.Quote(declaredName))
				issues = append(issues, issue(path, "type-incompatible-keywords", warning, message))
			}
		}
	}
	return issues
}

func numericBound(key string, value float64) string {
	return fmt.Sprintf("%s (%s)", diagnostic.Quote(key), core.JSString(value))
}

func invalidNumericRange(schema *core.Object, path string, root *core.Object) []types.LintIssue {
	issues := rangeCheck("invalid-numeric-range", "minimum", "maximum")(schema, path, root)
	minimum, minOK := core.AsNumber(schema.Get("exclusiveMinimum"))
	maximum, maxOK := core.AsNumber(schema.Get("exclusiveMaximum"))
	if minOK && maxOK && maximum <= minimum {
		message := numericBound("exclusiveMaximum", maximum) + " is not greater than " + numericBound("exclusiveMinimum", minimum)
		issues = append(issues, issue(path, "invalid-numeric-range", failure, message))
	}
	return issues
}

func rangeCheck(id, minKey, maxKey string) func(*core.Object, string, *core.Object) []types.LintIssue {
	return func(schema *core.Object, path string, _ *core.Object) []types.LintIssue {
		minimum, minOK := core.AsNumber(schema.Get(minKey))
		maximum, maxOK := core.AsNumber(schema.Get(maxKey))
		if minOK && maxOK && maximum < minimum {
			message := numericBound(maxKey, maximum) + " is less than " + numericBound(minKey, minimum)
			return []types.LintIssue{issue(path, id, failure, message)}
		}
		return nil
	}
}

var knownFormats = []string{
	"date-time", "date", "time", "duration", "email", "idn-email", "hostname",
	"idn-hostname", "ipv4", "ipv6", "uri", "uri-reference", "iri", "iri-reference",
	"uri-template", "json-pointer", "relative-json-pointer", "regex", "uuid",
}

func unknownFormat(schema *core.Object, path string, _ *core.Object) []types.LintIssue {
	format, ok := schema.Get("format").(string)
	if ok && !slices.Contains(knownFormats, format) {
		return []types.LintIssue{issue(path, "unknown-format", warning, "Unknown format '"+format+"'. Custom formats may not be validated by all implementations.")}
	}
	return nil
}

func emptyEnum(schema *core.Object, path string, _ *core.Object) []types.LintIssue {
	if values, ok := core.AsArray(schema.Get("enum")); ok && len(values) == 0 {
		return []types.LintIssue{issue(path, "empty-enum", failure, "Empty 'enum' array will never validate any value")}
	}
	return nil
}

func emptyRequired(schema *core.Object, path string, _ *core.Object) []types.LintIssue {
	if values, ok := core.AsArray(schema.Get("required")); ok && len(values) == 0 {
		return []types.LintIssue{issue(path, "empty-required", warning, "Empty 'required' array can be removed")}
	}
	return nil
}

func emptyComposition(schema *core.Object, path string, _ *core.Object) []types.LintIssue {
	var issues []types.LintIssue
	for _, key := range []string{"allOf", "anyOf", "oneOf"} {
		if values, ok := core.AsArray(schema.Get(key)); ok && len(values) == 0 {
			severity, message := failure, "will never validate"
			if key == "allOf" {
				severity, message = warning, "is redundant"
			}
			issues = append(issues, issue(path, "empty-allof-anyof-oneof", severity, "Empty '"+key+"' array "+message))
		}
	}
	return issues
}

func requiredUndefinedProperty(schema *core.Object, path string, _ *core.Object) []types.LintIssue {
	required, properties := schema.Get("required"), schema.Get("properties")
	if !core.Truthy(required) || !core.Truthy(properties) {
		return nil
	}
	var issues []types.LintIssue
	keys := make(map[string]struct{})
	for _, key := range objectKeys(properties) {
		keys[key] = struct{}{}
	}
	values, ok := core.AsArray(required)
	if !ok {
		if str, ok := required.(string); ok {
			for _, r := range str {
				values = append(values, string(r))
			}
		} else {
			panic(styleException("schema.required is not iterable"))
		}
	}
	for _, value := range values {
		name, isString := value.(string)
		_, defined := keys[name]
		if !isString || !defined {
			message := "Required property " + diagnostic.Quote(core.JSString(value)) + " is not defined in 'properties'"
			issues = append(issues, issue(path, "required-undefined-property", warning, message))
		}
	}
	return issues
}

func duplicateRequired(schema *core.Object, path string, _ *core.Object) []types.LintIssue {
	values, ok := core.AsArray(schema.Get("required"))
	if !ok {
		return nil
	}
	var seen, duplicates []any
	seenStrings, repeatedStrings := make(map[string]struct{}), make(map[string]struct{})
	for _, value := range values {
		if str, ok := value.(string); ok {
			if _, exists := seenStrings[str]; exists {
				if _, repeated := repeatedStrings[str]; !repeated {
					duplicates = append(duplicates, str)
					repeatedStrings[str] = struct{}{}
				}
			}
			seenStrings[str] = struct{}{}
			continue
		}
		if slices.ContainsFunc(seen, func(other any) bool { return sameValue(value, other) }) {
			if !slices.ContainsFunc(duplicates, func(other any) bool { return sameValue(value, other) }) {
				duplicates = append(duplicates, value)
			}
		}
		seen = append(seen, value)
	}
	if len(duplicates) == 0 {
		return nil
	}
	names := make([]string, len(duplicates))
	for i, value := range duplicates {
		if value != nil && value != core.Undefined {
			names[i] = core.JSString(value)
		}
	}
	return []types.LintIssue{issue(path, "duplicate-required", warning, "Duplicate entries in 'required': "+strings.Join(names, ", "))}
}

func valueType(value any) string {
	switch value {
	case nil:
		return "null"
	case core.Undefined:
		return "undefined"
	}
	switch value.(type) {
	case string:
		return "string"
	case bool:
		return "boolean"
	}
	if _, ok := core.AsNumber(value); ok {
		return "number"
	}
	if _, ok := core.AsArray(value); ok {
		return "array"
	}
	return "object"
}

func sameValue(a, b any) bool {
	if core.StrictEqual(a, b) {
		return true
	}
	x, xOK := core.AsNumber(a)
	y, yOK := core.AsNumber(b)
	return xOK && yOK && math.IsNaN(x) && math.IsNaN(y)
}

func objectKeys(value any) []string {
	if object, ok := core.AsObject(value); ok {
		return object.Keys()
	}
	if values, ok := core.AsArray(value); ok {
		keys := make([]string, len(values))
		for i := range values {
			keys[i] = strconv.Itoa(i)
		}
		return keys
	}
	if str, ok := value.(string); ok {
		var keys []string
		for _, r := range str {
			keys = append(keys, strconv.Itoa(len(keys)))
			if r > 0xffff {
				keys = append(keys, strconv.Itoa(len(keys)))
			}
		}
		return keys
	}
	return nil
}
