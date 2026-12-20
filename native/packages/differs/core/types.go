// SPDX-License-Identifier: Apache-2.0

package core

import (
	"math"
	"reflect"
	"slices"
	"strings"

	"github.com/contractual-dev/contractual/native/packages/types"
)

// Governance aliases retain the shared native wire representation.
type (
	ChangeType          = types.ChangeType
	ChangeSeverity      = types.ChangeSeverity
	RawChange           = types.RawChange
	Change              = types.Change
	DiffResult          = types.DiffResult
	DiffSummary         = types.DiffSummary
	SuggestedBump       = types.SuggestedBump
	JSONSchemaType      = string
	NormalizedType      = []any
	ConstraintKey       = string
	ConstraintDirection = string
	CompositionKeyword  = string
	MetadataKey         = string
	AnnotationKey       = string
	ContentKey          = string
)

var ChangeTypeSeverity = types.ChangeTypeSeverity

type ConstraintMeta struct {
	Key       ConstraintKey
	Direction ConstraintDirection
}

const (
	DirectionMin    ConstraintDirection = "min"
	DirectionMax    ConstraintDirection = "max"
	DirectionExact  ConstraintDirection = "exact"
	DefaultMaxDepth                     = 100
)

var ConstraintDirectionByKey = map[ConstraintKey]ConstraintDirection{
	"minimum": DirectionMin, "maximum": DirectionMax,
	"exclusiveMinimum": DirectionMin, "exclusiveMaximum": DirectionMax,
	"minLength": DirectionMin, "maxLength": DirectionMax,
	"minItems": DirectionMin, "maxItems": DirectionMax,
	"minProperties": DirectionMin, "maxProperties": DirectionMax,
	"minContains": DirectionMin, "maxContains": DirectionMax,
	"pattern": DirectionExact, "multipleOf": DirectionExact, "uniqueItems": DirectionExact,
}

var (
	ConstraintKeys = []ConstraintKey{
		"minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum", "minLength", "maxLength",
		"minItems", "maxItems", "minProperties", "maxProperties", "minContains", "maxContains",
		"pattern", "multipleOf", "uniqueItems",
	}
	CompositionKeywords = []CompositionKeyword{"anyOf", "oneOf", "allOf", "if", "then", "else", "not"}
	MetadataKeys        = []MetadataKey{"description", "title", "default", "examples"}
	AnnotationKeys      = []AnnotationKey{"deprecated", "readOnly", "writeOnly"}
	ContentKeys         = []ContentKey{"contentEncoding", "contentMediaType", "contentSchema"}
)

type WalkerContext struct {
	Path     string
	Depth    int
	MaxDepth int
}

// NormalizeType returns a copy sorted in JavaScript string order.
func NormalizeType(value any) NormalizedType {
	if value == Undefined {
		return []any{}
	}
	if array, ok := AsArray(value); ok {
		result := slices.Clone(array)
		sortJS(result)
		return result
	}
	return []any{value}
}

func sortJS(values []any) {
	slices.SortStableFunc(values, func(a, b any) int {
		return compareUTF16(JSString(a), JSString(b))
	})
}

// ArraysEqual compares sorted copies using the TypeScript strict equality rules.
func ArraysEqual[T any](a, b []T) bool {
	if len(a) != len(b) {
		return false
	}
	left, right := make([]any, len(a)), make([]any, len(b))
	for i := range a {
		left[i], right[i] = a[i], b[i]
	}
	sortJS(left)
	sortJS(right)
	for i := range left {
		if !StrictEqual(left[i], right[i]) {
			return false
		}
	}
	return true
}

// StrictEqual compares values as JavaScript strict equality does for JSON data.
func StrictEqual(a, b any) bool {
	if x, ok := AsNumber(a); ok {
		y, ok := AsNumber(b)
		return ok && x == y
	}
	switch a := a.(type) {
	case nil:
		return b == nil
	case undefinedValue:
		return b == Undefined
	case string:
		y, ok := b.(string)
		return ok && a == y
	case bool:
		y, ok := b.(bool)
		return ok && a == y
	case *Object:
		y, ok := b.(*Object)
		return ok && a == y
	default:
		left, right := reflect.ValueOf(a), reflect.ValueOf(b)
		if !left.IsValid() || !right.IsValid() || left.Kind() != right.Kind() {
			return false
		}
		// Direct callers may provide ordinary maps and slices. Ordered Object
		// pointers are preferred because slices have no independent identity
		// when they have no backing storage.
		switch left.Kind() {
		case reflect.Map:
			return !left.IsNil() && !right.IsNil() && left.Pointer() == right.Pointer()
		case reflect.Slice:
			return left.Cap() > 0 && right.Cap() > 0 && left.Type() == right.Type() &&
				left.Len() == right.Len() && left.Pointer() == right.Pointer()
		default:
			return false
		}
	}
}

// DeepEqual compares JSON values independent of object order, preserving array
// order, member presence, and JavaScript Number equality.
func DeepEqual(a, b any) bool {
	if StrictEqual(a, b) {
		return true
	}
	leftArray, leftIsArray := AsArray(a)
	rightArray, rightIsArray := AsArray(b)
	if leftIsArray || rightIsArray {
		if !leftIsArray || !rightIsArray || len(leftArray) != len(rightArray) {
			return false
		}
		for i, item := range leftArray {
			if !DeepEqual(item, rightArray[i]) {
				return false
			}
		}
		return true
	}
	left, leftIsObject := AsObject(a)
	right, rightIsObject := AsObject(b)
	if !leftIsObject || !rightIsObject || len(left.Keys()) != len(right.Keys()) {
		return false
	}
	for _, key := range left.Keys() {
		if !right.Has(key) || !DeepEqual(left.Get(key), right.Get(key)) {
			return false
		}
	}
	return true
}

func EscapeJSONPointer(segment string) string {
	return strings.ReplaceAll(strings.ReplaceAll(segment, "~", "~0"), "/", "~1")
}

func DecodeJSONPointerSegment(segment string) string {
	return strings.ReplaceAll(strings.ReplaceAll(segment, "~1", "/"), "~0", "~")
}

func JoinPath(basePath string, segments ...string) string {
	escaped := make([]string, len(segments))
	for i, segment := range segments {
		escaped[i] = EscapeJSONPointer(segment)
	}
	if basePath == "" && len(segments) == 0 {
		return ""
	}
	return basePath + "/" + strings.Join(escaped, "/")
}

// AsOptional converts an authored value to its shared DTO, retaining omission.
func AsOptional(value any) types.Optional[any] {
	if value == Undefined {
		return types.Optional[any]{}
	}
	return types.Some(value)
}

// OptionalValue unwraps the shared DTO while retaining null and missing values.
func OptionalValue(value types.Optional[any]) any {
	if !value.IsSet() {
		return Undefined
	}
	return value.Or(nil)
}

// Truthy applies JavaScript boolean coercion to JSON values.
func Truthy(value any) bool {
	if n, ok := AsNumber(value); ok {
		return n != 0 && !math.IsNaN(n)
	}
	switch v := value.(type) {
	case nil, undefinedValue:
		return false
	case bool:
		return v
	case string:
		return v != ""
	default:
		return true
	}
}

// JSString applies JavaScript string coercion to JSON values.
func JSString(value any) string {
	if n, ok := AsNumber(value); ok {
		switch {
		case math.IsNaN(n):
			return "NaN"
		case math.IsInf(n, 1):
			return "Infinity"
		case math.IsInf(n, -1):
			return "-Infinity"
		default:
			data, _ := StringifyJSON(n)
			return string(data)
		}
	}
	switch v := value.(type) {
	case undefinedValue:
		return "undefined"
	case nil:
		return "null"
	case string:
		return v
	case bool:
		if v {
			return "true"
		}
		return "false"
	}
	if array, ok := AsArray(value); ok {
		items := make([]string, len(array))
		for i, item := range array {
			if item != nil && item != Undefined {
				items[i] = JSString(item)
			}
		}
		return strings.Join(items, ",")
	}
	return "[object Object]"
}
