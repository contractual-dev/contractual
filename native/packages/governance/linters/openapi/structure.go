// SPDX-License-Identifier: Apache-2.0

package openapi

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/contractual-dev/contractual/native/packages/differs/core"
)

type fieldType struct {
	Node       string
	Type       string
	Enum       []any
	Minimum    *float64
	Items      *fieldType
	Condition  string
	IsExample  bool
	Resolvable *bool
}

type nodeType struct {
	Required         []string
	RequiredOneOf    []string
	ExtensionsPrefix string
	Order            []string
	Properties       map[string]*fieldType
	Additional       *fieldType
	Items            *fieldType
}

// The declarative type tables describe the OAS 3.0 and OAS 3.1 visitor
// structure and property constraints of @redocly/openapi-core 2.72.1.
//
//go:embed node-types.json
var nodeTypeData []byte

var nodeTypes = decodeNodeTypes()

func decodeNodeTypes() map[string]map[string]*nodeType {
	var data map[string]map[string]*nodeType
	if err := json.Unmarshal(nodeTypeData, &data); err != nil {
		panic(err)
	}
	return data
}

func (d *nodeType) field(key string, value any) *fieldType {
	f := d.Properties[key]
	if f == nil {
		f = d.Additional
	}
	if f == nil {
		return nil
	}
	switch f.Condition {
	case "path":
		if !strings.HasPrefix(key, "/") {
			return nil
		}
	case "response":
		if !responseCode.MatchString(key) {
			return nil
		}
	case "boolean-schema":
		if _, ok := value.(bool); ok {
			return &fieldType{Type: "boolean"}
		}
	case "items-30":
		if valueType(value) == "array" {
			return &fieldType{Node: "SchemaList"}
		}
	case "schema-type":
		choices := []any{"object", "array", "string", "number", "integer", "boolean", "null"}
		if valueType(value) == "array" {
			return &fieldType{Type: "array", Items: &fieldType{Enum: choices}}
		}
		return &fieldType{Enum: choices}
	}
	return f
}

func (e *engine) structure(v *visit) bool {
	if !e.enabled("struct") {
		return true
	}
	descriptor := nodeTypes[e.draft][v.kind]
	if descriptor == nil {
		return true
	}
	got := valueType(v.value)
	if descriptor.Items != nil {
		if got != "array" {
			e.report("struct", v.at, fmt.Sprintf("Expected type `%s` (array) but got `%s`", v.kind, got))
			return false
		}
		return true
	}
	if got != "object" {
		if v.kind == "SpecExtension" {
			return false
		}
		e.report("struct", v.at, fmt.Sprintf("Expected type `%s` (object) but got `%s`", v.kind, got))
		return false
	}
	o := obj(v.value)
	required := descriptor.Required
	var allowed []string
	if v.kind == "SecurityScheme" {
		required, allowed = securitySchemeFields(str(o.Get("type")))
	}
	for _, key := range required {
		if !o.Has(key) {
			e.report("struct", v.at, "The field `"+key+"` must be present on this level.")
		}
	}
	if allowed != nil {
		for _, key := range o.Keys() {
			if descriptor.Properties[key] != nil && !strings.HasPrefix(key, "x-") && !slices.Contains(allowed, key) {
				e.report("struct", v.at.child(key), "The field `"+key+"` is not allowed here.")
			}
		}
	}
	if len(descriptor.RequiredOneOf) > 0 && !slices.ContainsFunc(descriptor.RequiredOneOf, o.Has) {
		e.report("struct", v.at, "Must contain at least one of the following fields: "+strings.Join(descriptor.RequiredOneOf, ", ")+".")
	}
	valid := true
	for _, key := range o.Keys() {
		if key == "$ref" {
			continue
		}
		value := o.Get(key)
		rawValue := value
		field := descriptor.field(key, value)
		at := v.at.child(key)
		if field == nil {
			if !strings.HasPrefix(key, "x-") {
				e.report("struct", at, "Property `"+key+"` is not expected here.")
			}
			continue
		}
		if field.Node != "" {
			continue
		}
		if !(e.doNotResolveExamples && field.IsExample) && (field.Resolvable == nil || *field.Resolvable) {
			resolved, _, err := e.resolveValue(at, value)
			if err == nil {
				value = resolved
			} else {
				value = core.Undefined
			}
		}
		if !e.checkField(field, value, rawValue, key, at) {
			valid = false
		}
	}
	return valid
}

func (e *engine) checkField(field *fieldType, value, rawValue any, key string, at location) bool {
	if field.Items != nil && field.Items.Enum != nil {
		for i, item := range list(value) {
			e.checkField(field.Items, item, item, key, at.child(fmt.Sprint(i)))
		}
	}
	if field.Enum != nil {
		if !contains(field.Enum, value) {
			choices := make([]string, len(field.Enum))
			for i, choice := range field.Enum {
				choices[i] = fmt.Sprintf("%q", jsString(choice))
			}
			message := "`" + key + "` can be one of the following only: " + strings.Join(choices, ", ") + "."
			if len(choices) > 10 {
				message = fmt.Sprintf("`%s` %q is not a valid value.", key, jsString(value))
			}
			e.report("struct", at, message)
		}
	} else if field.Type != "" && !matches(value, field.Type, false) {
		e.report("struct", at, fmt.Sprintf("Expected type `%s` but got `%s`.", field.Type, valueType(rawValue)))
		return false
	} else if valueType(rawValue) == "array" && field.Items != nil && field.Items.Type != "" {
		for i, item := range list(value) {
			if !matches(item, field.Items.Type, false) {
				e.report("struct", at.child(fmt.Sprint(i)), fmt.Sprintf("Expected type `%s` but got `%s`.", field.Items.Type, valueType(item)))
			}
		}
	}
	if field.Minimum != nil {
		if n, ok := number(rawValue); ok && n < *field.Minimum {
			e.report("struct", at, fmt.Sprintf("The value of the %s field must be greater than or equal to %g", key, *field.Minimum))
		}
	}
	return true
}

func securitySchemeFields(kind string) (required, allowed []string) {
	switch kind {
	case "apiKey":
		return []string{"type", "name", "in"}, []string{"type", "name", "in", "description"}
	case "http":
		return []string{"type", "scheme"}, []string{"type", "scheme", "bearerFormat", "description"}
	case "oauth2":
		return []string{"type", "flows"}, []string{"type", "flows", "description"}
	case "openIdConnect":
		return []string{"type", "openIdConnectUrl"}, []string{"type", "openIdConnectUrl", "description"}
	default:
		return []string{"type"}, []string{"type", "description"}
	}
}
