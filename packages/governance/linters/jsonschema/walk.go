// SPDX-License-Identifier: Apache-2.0

package jsonschema

import (
	"strconv"
	"strings"

	"github.com/contractual-dev/contractual/packages/differs/core"
)

// Workspace diagnostics use JSON Pointers. Legacy style rules used a "/"
// root and URI-encoded pattern names, which existing integrations still read.
func walkSchema(schema *core.Object, path string, pointers bool, visitor func(*core.Object, string)) {
	visitor(schema, path)

	walk := func(value any, childPath string) {
		if object, ok := core.AsObject(value); ok {
			walkSchema(object, childPath, pointers, visitor)
		}
	}
	walkField := func(key string) {
		walk(schema.Get(key), path+"/"+key)
	}
	walkEntries := func(key string, encodeKeys bool) {
		value := schema.Get(key)
		if entries, ok := core.AsObject(value); ok {
			for _, name := range entries.Keys() {
				childName := name
				if pointers {
					childName = core.EscapeJSONPointer(name)
				} else if encodeKeys {
					childName = encodeURIComponent(name)
				}
				walk(entries.Get(name), path+"/"+key+"/"+childName)
			}
		} else if entries, ok := core.AsArray(value); ok {
			for i, entry := range entries {
				walk(entry, path+"/"+key+"/"+strconv.Itoa(i))
			}
		}
	}
	walkArray := func(key string) {
		if values, ok := core.AsArray(schema.Get(key)); ok {
			for i, value := range values {
				walk(value, path+"/"+key+"/"+strconv.Itoa(i))
			}
		}
	}

	walkEntries("properties", false)
	walkField("additionalProperties")
	walkEntries("patternProperties", true)
	walkField("propertyNames")

	if _, ok := core.AsArray(schema.Get("items")); ok {
		walkArray("items")
	} else {
		walkField("items")
	}
	walkArray("prefixItems")
	for _, key := range []string{"contains", "if", "then", "else"} {
		walkField(key)
	}
	for _, key := range []string{"allOf", "anyOf", "oneOf"} {
		walkArray(key)
	}
	walkField("not")
	walkEntries("$defs", false)
}

// encodeURIComponent uses the unescaped character set of JavaScript,
// including the punctuation that net/url's query and path escaping differs on.
func encodeURIComponent(value string) string {
	const hex = "0123456789ABCDEF"
	var result strings.Builder
	for i := 0; i < len(value); i++ {
		char := value[i]
		if char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' ||
			char >= '0' && char <= '9' || strings.ContainsRune("-_.!~*'()", rune(char)) {
			result.WriteByte(char)
			continue
		}
		result.WriteByte('%')
		result.WriteByte(hex[char>>4])
		result.WriteByte(hex[char&15])
	}
	return result.String()
}
