// SPDX-License-Identifier: Apache-2.0

package openapi

import (
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/dlclark/regexp2"
	validator "github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

func (e *engine) exampleRules(v *visit) {
	o := obj(v.value)
	if o == nil {
		return
	}
	switch v.kind {
	case "Schema":
		rule := "no-invalid-schema-examples"
		if !e.enabled(rule) {
			return
		}
		for i, example := range list(o.Get("examples")) {
			e.validateExample(rule, v.value, v.at, example, v.at.child("examples", fmt.Sprint(i)), "")
		}
		if o.Has("example") {
			e.validateExample(rule, v.value, v.at, o.Get("example"), v.at.child("example"), "")
		}
	case "Parameter", "MediaType":
		rule := "no-invalid-parameter-examples"
		context := "request"
		if v.kind == "MediaType" {
			rule = "no-invalid-media-type-examples"
			if v.ancestor("Response") != nil {
				context = "response"
			} else if v.ancestor("Parameter") == nil && v.ancestor("RequestBody") == nil {
				return
			}
		}
		if !e.enabled(rule) || !o.Has("schema") {
			return
		}
		schema, at := o.Get("schema"), v.at.child("schema")
		if o.Has("example") {
			example, exampleAt := o.Get("example"), v.at.child("example")
			if v.kind == "MediaType" {
				var err error
				example, exampleAt, err = e.resolveValue(exampleAt, example)
				if err != nil {
					return
				}
			}
			e.validateExample(rule, schema, at, example, exampleAt, context)
			if v.kind == "MediaType" {
				return
			}
		}
		examples := obj(o.Get("examples"))
		for _, key := range examples.Keys() {
			example, exampleAt := examples.Get(key), v.at.child("examples", key)
			if v.kind == "MediaType" {
				var err error
				example, exampleAt, err = e.resolveValue(exampleAt, example)
				if err != nil {
					continue
				}
			}
			x := obj(example)
			for _, field := range []string{"dataValue", "value"} {
				if x.Has(field) {
					e.validateExample(rule, schema, at, x.Get(field), exampleAt.child(field), context)
					break
				}
			}
		}
	}
}

type exampleCompiler struct {
	e          *engine
	compiler   *validator.Compiler
	resources  map[exampleResource]string
	originals  map[string]any
	allowExtra bool
	apiContext string
}

type exampleResource struct {
	at         location
	forceExtra bool
}

func (x *exampleCompiler) add(value any, at location, forceExtra bool) (string, error) {
	key := exampleResource{at, forceExtra}
	if uri, exists := x.resources[key]; exists {
		return uri, nil
	}
	uri := fmt.Sprintf("https://contractual.invalid/lint-schema/%d", len(x.resources))
	x.resources[key] = uri
	x.originals[uri] = value
	schema, err := x.normalize(value, at, forceExtra)
	if err != nil {
		return "", err
	}
	return uri, x.compiler.AddResource(uri, schema)
}

func plain(value any) any {
	if o := obj(value); o != nil {
		result := make(map[string]any)
		for _, k := range o.Keys() {
			result[k] = plain(o.Get(k))
		}
		return result
	}
	if valueType(value) == "array" {
		values := list(value)
		result := make([]any, len(values))
		for i, item := range values {
			result[i] = plain(item)
		}
		return result
	}
	return value
}

func (x *exampleCompiler) normalize(value any, at location, forceExtra bool) (any, error) {
	o := obj(value)
	if o == nil {
		return plain(value), nil
	}
	out := make(map[string]any)
	for _, key := range o.Keys() {
		v := o.Get(key)
		switch key {
		case "$ref":
			resolved, err := x.e.resolve(at, str(v))
			if err != nil {
				return nil, err
			}
			if len(resolved.chain) > 0 {
				resolved = resolved.chain[0]
			}
			uri, err := x.add(resolved.value, resolved.at, forceExtra)
			if err != nil {
				return nil, err
			}
			out[key] = uri
		case "$id", "id", "nullable", "discriminator", "example", "examples":
			// The validator does not need annotations or authored identifiers;
			// refs use the shared source index.
		case "properties", "patternProperties", "$defs", "definitions", "dependentSchemas":
			m := map[string]any{}
			for _, name := range obj(v).Keys() {
				normalized, err := x.normalize(obj(v).Get(name), at.child(key, name), true)
				if err != nil {
					return nil, err
				}
				m[name] = normalized
			}
			out[key] = m
		case "allOf", "oneOf", "anyOf", "prefixItems":
			values := list(v)
			members := make([]any, len(values))
			for i, value := range values {
				normalized, err := x.normalize(value, at.child(key, fmt.Sprint(i)), key == "prefixItems")
				if err != nil {
					return nil, err
				}
				members[i] = normalized
			}
			out[key] = members
		case "items", "not", "if", "then", "else", "additionalProperties", "unevaluatedProperties", "unevaluatedItems", "contains", "propertyNames":
			normalized, err := x.normalize(v, at.child(key), true)
			if err != nil {
				return nil, err
			}
			out[key] = normalized
		default:
			out[key] = plain(v)
		}
	}
	if truth(o.Get("nullable")) && o.Has("type") {
		types := schemaTypes(o)
		if !slices.Contains(types, "null") {
			types = append(types, "null")
		}
		result := make([]any, len(types))
		for i, t := range types {
			result[i] = t
		}
		out["type"] = result
	}
	if required := list(o.Get("required")); len(required) > 0 && x.apiContext != "" {
		var retained []any
		for _, name := range required {
			property := obj(obj(o.Get("properties")).Get(str(name)))
			if x.apiContext == "request" && truth(property.Get("readOnly")) || x.apiContext == "response" && truth(property.Get("writeOnly")) {
				continue
			}
			retained = append(retained, name)
		}
		if len(retained) == 0 {
			delete(out, "required")
		} else {
			out["required"] = retained
		}
	}
	if forceExtra && !x.allowExtra && !o.Has("additionalProperties") && (o.Has("properties") || o.Has("patternProperties")) {
		if x.e.draft == "3.1" {
			if !o.Has("unevaluatedProperties") {
				out["unevaluatedProperties"] = false
			}
		} else if !o.Has("allOf") && !o.Has("oneOf") && !o.Has("anyOf") {
			out["additionalProperties"] = false
		}
	}
	return out, nil
}

func (e *engine) validateExample(rule string, schema any, schemaAt location, example any, at location, context string) {
	if obj(schema) == nil && valueType(schema) != "boolean" {
		return
	}
	c := validator.NewCompiler()
	if e.draft == "3.0" {
		c.DefaultDraft(validator.Draft4)
	} else {
		c.DefaultDraft(validator.Draft2020)
	}
	c.AssertFormat()
	c.UseRegexpEngine(compileExampleRegexp)
	x := exampleCompiler{e: e, compiler: c, resources: map[exampleResource]string{}, originals: map[string]any{}, allowExtra: truth(e.option(rule, "allowAdditionalProperties")), apiContext: context}
	uri, err := x.add(schema, schemaAt, true)
	if err != nil {
		return
	} // unresolved refs are diagnosed by the reference visitor
	compiled, err := c.Compile(uri)
	if err != nil {
		message := err.Error()
		if pattern := str(obj(schema).Get("pattern")); pattern != "" {
			if _, regexErr := compileExampleRegexp(pattern); regexErr != nil {
				message = regexpErrorMessage(pattern, regexErr)
			}
		}
		parentAt := schemaAt
		if rule == "no-invalid-schema-examples" {
			parentAt = schemaAt.child("schema")
		}
		e.report(rule, parentAt, "Example validation errored: "+message+".")
		return
	}
	if err := compiled.Validate(plain(example)); err != nil {
		if validation, ok := err.(*validator.ValidationError); ok {
			e.exampleErrors(rule, at, validation, &x)
		}
	}
}

func (e *engine) exampleErrors(rule string, at location, err *validator.ValidationError, x *exampleCompiler) {
	location := at.child(err.InstanceLocation...)
	prefix := ""
	if len(err.InstanceLocation) > 0 {
		prefix = "`" + err.InstanceLocation[len(err.InstanceLocation)-1] + "` property "
	}
	report := func(message string) {
		e.report(rule, location, "Example value must conform to the schema: "+prefix+message+".")
	}
	causes := slices.Clone(err.Causes)
	// The compiler validates object members through Go maps. Recover the
	// authored property ordering for sibling instance errors.
	properties := obj(obj(x.originalSchema(err.SchemaURL)).Get("properties")).Keys()
	if len(properties) > 0 {
		slices.SortStableFunc(causes, func(a, b *validator.ValidationError) int {
			n := len(err.InstanceLocation)
			if len(a.InstanceLocation) <= n || len(b.InstanceLocation) <= n {
				return 0
			}
			ai, bi := slices.Index(properties, a.InstanceLocation[n]), slices.Index(properties, b.InstanceLocation[n])
			if ai < 0 {
				ai = len(properties)
			}
			if bi < 0 {
				bi = len(properties)
			}
			return ai - bi
		})
	}
	for _, cause := range causes {
		e.exampleErrors(rule, at, cause, x)
	}
	switch k := err.ErrorKind.(type) {
	case *kind.Schema, *kind.Group, *kind.Reference, *kind.AllOf:
		return
	case *kind.Type:
		report("type must be " + strings.Join(k.Want, ","))
	case *kind.Enum:
		values := make([]string, len(k.Want))
		for i, value := range k.Want {
			values[i] = fmt.Sprintf("%q", jsString(value))
		}
		report("must be equal to one of the allowed values " + strings.Join(values, ", "))
	case *kind.Const:
		report("must be equal to constant")
	case *kind.Required:
		for _, key := range k.Missing {
			report(fmt.Sprintf("must have required property '%s'", key))
		}
	case *kind.AdditionalProperties:
		sort.Strings(k.Properties)
		keyword := "additional"
		if !obj(x.originalSchema(err.SchemaURL)).Has("additionalProperties") {
			keyword = "unevaluated"
		}
		for _, property := range k.Properties {
			e.report(rule, location.child(property), "Example value must conform to the schema: "+prefix+"must NOT have "+keyword+" properties `"+property+"`.")
		}
	case *kind.FalseSchema:
		if len(err.InstanceLocation) > 0 && strings.Contains(err.SchemaURL, "unevaluatedProperties") {
			property := err.InstanceLocation[len(err.InstanceLocation)-1]
			e.report(rule, location, "Example value must conform to the schema: must NOT have unevaluated properties `"+property+"`.")
		} else {
			report("boolean schema is false")
		}
	case *kind.Format:
		report(fmt.Sprintf("must match format %q", k.Want))
	case *kind.Pattern:
		report(fmt.Sprintf("must match pattern %q", k.Want))
	case *kind.MinLength:
		report(fmt.Sprintf("must NOT have fewer than %d characters", k.Want))
	case *kind.MaxLength:
		report(fmt.Sprintf("must NOT have more than %d characters", k.Want))
	case *kind.MinItems:
		report(fmt.Sprintf("must NOT have fewer than %d items", k.Want))
	case *kind.MaxItems:
		report(fmt.Sprintf("must NOT have more than %d items", k.Want))
	case *kind.MinProperties:
		report(fmt.Sprintf("must NOT have fewer than %d properties", k.Want))
	case *kind.MaxProperties:
		report(fmt.Sprintf("must NOT have more than %d properties", k.Want))
	case *kind.Minimum:
		n, _ := k.Want.Float64()
		report(fmt.Sprintf("must be >= %g", n))
	case *kind.Maximum:
		n, _ := k.Want.Float64()
		report(fmt.Sprintf("must be <= %g", n))
	case *kind.ExclusiveMinimum:
		n, _ := k.Want.Float64()
		report(fmt.Sprintf("must be > %g", n))
	case *kind.ExclusiveMaximum:
		n, _ := k.Want.Float64()
		report(fmt.Sprintf("must be < %g", n))
	case *kind.MultipleOf:
		n, _ := k.Want.Float64()
		report(fmt.Sprintf("must be multiple of %g", n))
	case *kind.UniqueItems:
		report(fmt.Sprintf("must NOT have duplicate items (items ## %d and %d are identical)", k.Duplicates[1], k.Duplicates[0]))
	case *kind.AnyOf:
		report("must match a schema in anyOf")
	case *kind.OneOf:
		report("must match exactly one schema in oneOf")
	case *kind.Not:
		report("must NOT be valid")
	default:
		report(err.ErrorKind.LocalizedString(message.NewPrinter(language.English)))
	}
}

func (x *exampleCompiler) originalSchema(schemaURL string) any {
	uri, pointer, _ := strings.Cut(schemaURL, "#")
	value := x.originals[uri]
	if pointer == "" || pointer == "/" {
		return value
	}
	for _, raw := range strings.Split(strings.TrimPrefix(pointer, "/"), "/") {
		part, err := url.PathUnescape(raw)
		if err != nil {
			part = raw
		}
		part = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
		if o := obj(value); o != nil {
			value = o.Get(part)
			continue
		}
		if array := list(value); array != nil {
			index, err := strconv.Atoi(part)
			if err == nil && index >= 0 && index < len(array) {
				value = array[index]
				continue
			}
		}
		return nil
	}
	return value
}

type exampleRegexp struct{ *regexp2.Regexp }

func (r exampleRegexp) MatchString(value string) bool {
	matched, _ := r.Regexp.MatchString(value)
	return matched
}
func compileExampleRegexp(pattern string) (validator.Regexp, error) {
	re, err := regexp2.Compile(pattern, regexp2.ECMAScript)
	if err != nil {
		return nil, err
	}
	re.MatchTimeout = 2 * time.Second
	return exampleRegexp{re}, nil
}

func regexpErrorMessage(pattern string, err error) string {
	message := err.Error()
	switch {
	case strings.Contains(message, "unterminated [] set"):
		message = "Unterminated character class"
	case strings.Contains(message, "not enough )"):
		message = "Unterminated group"
	}
	return fmt.Sprintf("Invalid regular expression: /%s/u: %s", pattern, message)
}
