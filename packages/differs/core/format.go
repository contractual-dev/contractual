// SPDX-License-Identifier: Apache-2.0

package core

import (
	"strconv"
	"strings"
)

func FormatChangeMessage(change RawChange) string {
	pathDisplay := decodeJSONPointer(displayRoot(change.Path))
	oldValue, newValue := OptionalValue(change.OldValue), OptionalValue(change.NewValue)
	switch change.Type {
	case "property-added":
		return "Property added at " + pathDisplay

	case "property-removed":
		return "Property removed at " + pathDisplay

	case "required-added":
		return "Field " + strconv.Quote(JSString(newValue)) + " made required at " + pathDisplay

	case "required-removed":
		return "Field " + strconv.Quote(JSString(oldValue)) + " made optional at " + pathDisplay

	case "type-changed":
		return "Type changed from " + formatValue(oldValue) + " to " + formatValue(newValue) + " at " + pathDisplay

	case "type-narrowed":
		return "Type narrowed from " + formatValue(oldValue) + " to " + formatValue(newValue) + " at " + pathDisplay

	case "type-widened":
		return "Type widened from " + formatValue(oldValue) + " to " + formatValue(newValue) + " at " + pathDisplay

	case "enum-value-added":
		return "Enum value " + formatValue(newValue) + " added at " + pathDisplay

	case "enum-value-removed":
		return "Enum value " + formatValue(oldValue) + " removed at " + pathDisplay

	case "enum-added":
		return "Enum constraint added at " + pathDisplay

	case "enum-removed":
		return "Enum constraint removed at " + pathDisplay

	case "constraint-tightened":
		return formatConstraintMessage(change, "tightened", pathDisplay)

	case "constraint-loosened":
		return formatConstraintMessage(change, "loosened", pathDisplay)

	case "format-added":
		return "Format " + strconv.Quote(JSString(newValue)) + " added at " + pathDisplay

	case "format-removed":
		return "Format " + strconv.Quote(JSString(oldValue)) + " removed at " + pathDisplay

	case "format-changed":
		return "Format changed from " + strconv.Quote(JSString(oldValue)) + " to " + strconv.Quote(JSString(newValue)) + " at " + pathDisplay

	case "additional-properties-denied":
		return "Additional properties denied at " + pathDisplay

	case "additional-properties-allowed":
		return "Additional properties allowed at " + pathDisplay

	case "additional-properties-changed":
		return "Additional properties schema changed at " + pathDisplay

	case "items-changed":
		return "Array items schema changed at " + pathDisplay

	case "min-items-increased":
		return "Minimum items increased from " + formatValue(oldValue) + " to " + formatValue(newValue) + " at " + pathDisplay

	case "max-items-decreased":
		return "Maximum items decreased from " + formatValue(oldValue) + " to " + formatValue(newValue) + " at " + pathDisplay

	case "composition-changed":
		return "Composition (allOf/anyOf/oneOf) changed at " + pathDisplay

	case "ref-target-changed":
		return "Reference target changed at " + pathDisplay

	case "description-changed":
		return "Description changed at " + pathDisplay

	case "title-changed":
		return "Title changed at " + pathDisplay

	case "default-changed":
		return "Default value changed at " + pathDisplay

	case "examples-changed":
		return "Examples changed at " + pathDisplay

	case "deprecated-changed":
		if Truthy(newValue) {
			return "Deprecated at " + pathDisplay
		}
		return "No longer deprecated at " + pathDisplay

	case "read-only-changed":
		return "readOnly changed at " + pathDisplay

	case "write-only-changed":
		return "writeOnly changed at " + pathDisplay

	// OpenAPI structural changes
	case "path-added":
		return "New path added: " + displayValue(newValue, pathDisplay)

	case "path-removed":
		return "Path removed: " + displayValue(oldValue, pathDisplay)

	case "operation-added":
		return "New operation added: " + displayValue(newValue, pathDisplay)

	case "operation-removed":
		return "Operation removed: " + displayValue(oldValue, pathDisplay)

	case "parameter-added":
		return "Optional parameter added at " + pathDisplay

	case "parameter-required-added":
		return "Required parameter added at " + pathDisplay

	case "parameter-removed":
		return "Parameter removed at " + pathDisplay

	case "parameter-required-changed":
		return "Parameter required changed from " + formatValue(oldValue) + " to " + formatValue(newValue) + " at " + pathDisplay

	case "parameter-schema-changed":
		return "Parameter schema changed at " + pathDisplay

	case "request-body-added":
		return "Request body added at " + pathDisplay

	case "request-body-removed":
		return "Request body removed at " + pathDisplay

	case "request-body-required-added":
		return "Request body made required at " + pathDisplay

	case "request-body-required-removed":
		return "Request body made optional at " + pathDisplay

	case "media-type-added":
		return "Media type added at " + pathDisplay

	case "media-type-removed":
		return "Media type removed at " + pathDisplay

	case "media-schema-added":
		return "Media schema added at " + pathDisplay

	case "media-schema-removed":
		return "Media schema removed at " + pathDisplay

	case "media-schema-changed":
		return "Media schema changed at " + pathDisplay

	case "response-added":
		return "Response " + formatValue(newValue) + " added at " + pathDisplay

	case "response-removed":
		return "Response " + formatValue(oldValue) + " removed at " + pathDisplay

	case "response-schema-changed":
		return "Response schema changed at " + pathDisplay

	case "security-changed":
		return "Security changed at " + pathDisplay

	case "server-changed":
		return "Server changed at " + pathDisplay

	// Composition changes
	case "anyof-option-added":
		return "anyOf option added at " + pathDisplay

	case "anyof-option-removed":
		return "anyOf option removed at " + pathDisplay

	case "oneof-option-added":
		return "oneOf option added at " + pathDisplay

	case "oneof-option-removed":
		return "oneOf option removed at " + pathDisplay

	case "allof-member-added":
		return "allOf member added at " + pathDisplay

	case "allof-member-removed":
		return "allOf member removed at " + pathDisplay

	case "not-schema-changed":
		return "not schema changed at " + pathDisplay

	case "if-then-else-changed":
		return "Conditional schema (if/then/else) changed at " + pathDisplay

	default:
		return "Unknown change at " + pathDisplay
	}
}

func decodeJSONPointer(path string) string {
	if !strings.HasPrefix(path, "/") {
		return path
	}
	segments := strings.Split(path, "/")
	for i := 1; i < len(segments); i++ {
		value := DecodeJSONPointerSegment(segments[i])
		if strings.Contains(value, "/") {
			value = "[" + value + "]"
		}
		segments[i] = value
	}
	return strings.Join(segments, "/")
}

func formatValue(value any) string {
	if str, ok := value.(string); ok {
		return strconv.Quote(str)
	}
	if IsSchemaObject(value) {
		data, _ := StringifyJSON(value)
		return string(data)
	}
	if _, ok := AsArray(value); ok {
		data, _ := StringifyJSON(value)
		return string(data)
	}
	return JSString(value)
}

func displayValue(value any, fallback string) string {
	if value == Undefined || value == nil {
		return fallback
	}
	return JSString(value)
}

func formatConstraintMessage(change RawChange, direction, pathDisplay string) string {
	prefix := "Constraint"
	segments := strings.Split(change.Path, "/")
	if name := segments[len(segments)-1]; name != "" {
		prefix += " " + strconv.Quote(name)
	}
	oldValue, newValue := "none", "none"
	if change.OldValue.IsSet() {
		oldValue = formatValue(OptionalValue(change.OldValue))
	}
	if change.NewValue.IsSet() {
		newValue = formatValue(OptionalValue(change.NewValue))
	}
	return prefix + " " + direction + " from " + oldValue + " to " + newValue + " at " + pathDisplay
}
