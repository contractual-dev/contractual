// SPDX-License-Identifier: Apache-2.0

package openapi

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/contractual-dev/contractual/native/packages/differs/core"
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
		examples := list(o.Get("examples"))
		for _, example := range examples {
			index := slices.IndexFunc(examples, func(value any) bool { return core.StrictEqual(value, example) })
			e.validateExample(rule, v.value, v.at, example, v.at.child("examples", fmt.Sprint(index)), "")
		}
		if o.Has("example") && !(o.Get("nullable") == true && o.Get("example") == nil && o.Has("type")) {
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
	example    any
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
			// Redocly's example validator loads the final resolved schema.
			// Intermediate ref-chain siblings are visited by the linter but
			// are absent from the schema AJV compiles for referenced examples.
			uri, err := x.add(resolved.value, resolved.at, forceExtra)
			if err != nil {
				return nil, err
			}
			out[key] = uri
		case "type":
			types := schemaTypes(o)
			if len(types) == 0 || slices.ContainsFunc(types, func(t string) bool {
				return !slices.Contains([]string{"object", "array", "string", "number", "integer", "boolean", "null"}, t)
			}) {
				return nil, exampleSchemaError("type must be JSONType or JSONType[]: " + jsString(v))
			}
			if valueType(v) == "array" {
				distinct := []any{}
				for _, item := range types {
					if !contains(distinct, item) {
						distinct = append(distinct, item)
					}
				}
				out[key] = distinct
			} else {
				out[key] = plain(v)
			}
		case "enum":
			// AJV compiles with validateSchema disabled, including duplicate
			// enum values. Preserve the authored values for diagnostics.
			values := list(v)
			if valueType(v) != "array" {
				return nil, exampleSchemaError("enum value must be [\"array\"]")
			}
			if len(values) == 0 {
				return nil, exampleSchemaError("enum must have non-empty array")
			}
			unique := make([]any, 0, len(values))
			for _, item := range values {
				if !contains(unique, item) {
					unique = append(unique, item)
				}
			}
			out[key] = plain(unique)
		case "minLength", "minItems", "minProperties", "minContains":
			if n, ok := number(v); !ok || n >= 0 {
				out[key] = plain(v)
			}
		case emptyAnyOfMarker, emptyOneOfMarker:
			// Reserved schema-normalization markers cannot be authored.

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
			if valueType(v) == "array" && len(values) == 0 && key != "prefixItems" {
				if key == "anyOf" {
					out[emptyAnyOfMarker] = true
				}
				if key == "oneOf" {
					out[emptyOneOfMarker] = true
				}
				continue
			}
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
		result := make([]any, 0, len(types))
		for _, t := range types {
			if !contains(result, t) {
				result = append(result, t)
			}
		}
		out["type"] = result
	}
	if required := list(o.Get("required")); len(required) > 0 {
		retained := make([]any, 0, len(required))
		for _, name := range required {
			property := obj(obj(o.Get("properties")).Get(str(name)))
			if forbiddenExampleContext(property, x.apiContext) || contains(retained, name) {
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
	registerExampleAssertions(c, e.draft, context)
	c.UseRegexpEngine(compileExampleRegexp)
	x := exampleCompiler{e: e, compiler: c, resources: map[exampleResource]string{}, originals: map[string]any{}, allowExtra: truth(e.option(rule, "allowAdditionalProperties")), apiContext: context, example: example}
	uri, err := x.add(schema, schemaAt, true)
	if err != nil {
		var compileErr exampleSchemaError
		if errors.As(err, &compileErr) {
			parentAt := schemaAt
			if rule == "no-invalid-schema-examples" {
				parentAt = schemaAt.child("schema")
			}
			e.report(rule, parentAt, "Example validation errored: "+compileErr.Error()+".")
		}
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
	// AJV validates explicit additionalProperties before property schemas.
	// Its default unevaluated-property check runs after those schemas.
	// The Go validator also iterates object maps, so restore authored order.
	original := obj(x.originalSchema(err.SchemaURL))
	properties := obj(original.Get("properties")).Keys()
	exampleKeys := obj(valueAt(x.example, err.InstanceLocation)).Keys()
	if len(properties) > 0 || original.Has("additionalProperties") || original.Has("patternProperties") {
		rank := func(cause *validator.ValidationError) int {
			n := len(err.InstanceLocation)
			if len(cause.InstanceLocation) <= n {
				if _, ok := cause.ErrorKind.(*kind.AdditionalProperties); ok && !original.Has("additionalProperties") {
					return len(properties) + len(exampleKeys)
				}
				return -1
			}
			key := cause.InstanceLocation[n]
			if index := slices.Index(properties, key); index >= 0 {
				return index
			}
			if index := slices.Index(exampleKeys, key); index >= 0 {
				return len(properties) + index
			}
			return len(properties) + len(exampleKeys)
		}
		slices.SortStableFunc(causes, func(a, b *validator.ValidationError) int { return rank(a) - rank(b) })
	}
	// The validator may flatten the children of an array or referenced
	// object into the surrounding error group. In that case still place
	// explicit additional-property errors before the object's descendants.
	for i := 1; i < len(causes); i++ {
		cause := causes[i]
		if _, ok := cause.ErrorKind.(*kind.AdditionalProperties); !ok || !obj(x.originalSchema(cause.SchemaURL)).Has("additionalProperties") {
			continue
		}
		path := cause.InstanceLocation
		for j := 0; j < i; j++ {
			other := causes[j].InstanceLocation
			if len(other) > len(path) && slices.Equal(other[:len(path)], path) {
				copy(causes[j+1:i+1], causes[j:i])
				causes[j] = cause
				break
			}
		}
	}
	for _, cause := range causes {
		e.exampleErrors(rule, at, cause, x)
	}
	switch k := err.ErrorKind.(type) {
	case *kind.Schema, *kind.Group, *kind.Reference, *kind.AllOf:
		return
	case *kind.Type:
		wanted := schemaTypes(original)
		if len(wanted) == 0 {
			wanted = k.Want
		}
		report("type must be " + strings.Join(wanted, ","))
		instance := valueAt(x.example, err.InstanceLocation)
		if original.Has("const") && !contains([]any{original.Get("const")}, instance) {
			report("must be equal to constant")
		}
		if values := list(original.Get("enum")); len(values) > 0 && !contains(values, instance) {
			report(exampleEnumMessage(values))
		}
		if forbiddenExampleContext(original, x.apiContext) {
			report(contextMessage(x.apiContext))
		}
	case *kind.Enum:
		if x.e.draft == "3.0" && original.Has("const") && !contains([]any{original.Get("const")}, valueAt(x.example, err.InstanceLocation)) {
			report("must be equal to constant")
		}
		values := list(original.Get("enum"))
		if values == nil {
			values = k.Want
		}
		report(exampleEnumMessage(values))
		if forbiddenExampleContext(original, x.apiContext) {
			report(contextMessage(x.apiContext))
		}
	case *kind.Const:
		report("must be equal to constant")
		if values := list(original.Get("enum")); len(values) > 0 && !contains(values, valueAt(x.example, err.InstanceLocation)) {
			report(exampleEnumMessage(values))
		}
		if forbiddenExampleContext(original, x.apiContext) {
			report(contextMessage(x.apiContext))
		}
	case *kind.Required:
		required := list(original.Get("required"))
		if required == nil {
			for _, key := range k.Missing {
				required = append(required, key)
			}
		}
		for _, item := range required {
			if slices.Contains(k.Missing, str(item)) {
				report(fmt.Sprintf("must have required property '%s'", str(item)))
			}
		}
	case *kind.AdditionalProperties:
		slices.SortStableFunc(k.Properties, func(a, b string) int {
			return slices.Index(exampleKeys, a) - slices.Index(exampleKeys, b)
		})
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
			parentPrefix := ""
			if len(err.InstanceLocation) > 1 {
				parentPrefix = "`" + err.InstanceLocation[len(err.InstanceLocation)-2] + "` property "
			}
			e.report(rule, location, "Example value must conform to the schema: "+parentPrefix+"must NOT have unevaluated properties `"+property+"`.")
		} else {
			report("boolean schema is false")
		}
	case *kind.Format:
		if forbiddenExampleContext(original, x.apiContext) {
			report(contextMessage(x.apiContext))
		}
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
	case *exampleContextAssertion:
		report(contextMessage(k.context))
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

func valueAt(value any, tokens []string) any {
	for _, token := range tokens {
		if object := obj(value); object != nil {
			value = object.Get(token)
			continue
		}
		if array := list(value); array != nil {
			index, err := strconv.Atoi(token)
			if err == nil && index >= 0 && index < len(array) {
				value = array[index]
				continue
			}
		}
		return nil
	}
	return value
}

func forbiddenExampleContext(schema *object, context string) bool {
	return context == "request" && schema.Get("readOnly") == true || context == "response" && schema.Get("writeOnly") == true
}
func contextMessage(context string) string { return "must NOT be present in " + context + " context" }

type exampleContextAssertion struct{ context string }

func (a *exampleContextAssertion) Validate(ctx *validator.ValidatorContext, _ any) { ctx.AddError(a) }
func (a *exampleContextAssertion) KeywordPath() []string {
	if a.context == "request" {
		return []string{"readOnly"}
	}
	return []string{"writeOnly"}
}
func (a *exampleContextAssertion) LocalizedString(*message.Printer) string {
	return contextMessage(a.context)
}

type exampleSchemaError string

func (e exampleSchemaError) Error() string { return string(e) }

const emptyAnyOfMarker = "$contractual-example-empty-any-of"
const emptyOneOfMarker = "$contractual-example-empty-one-of"

type exampleAssertions struct {
	context     string
	constant    any
	hasConstant bool
	emptyAnyOf  bool
	emptyOneOf  bool
}

func (a *exampleAssertions) Validate(ctx *validator.ValidatorContext, value any) {
	if a.hasConstant {
		equal, err := ctx.Equals(value, a.constant)
		if err != nil {
			ctx.AddErr(err)
		} else if !equal {
			ctx.AddError(&kind.Const{Got: value, Want: a.constant})
		}
	}
	if a.emptyAnyOf {
		ctx.AddError(&kind.AnyOf{})
	}
	if a.emptyOneOf {
		ctx.AddError(&kind.OneOf{})
	}
	if a.context != "" {
		ctx.AddError(&exampleContextAssertion{context: a.context})
	}
}

func registerExampleAssertions(compiler *validator.Compiler, draft, context string) {
	compiler.AssertVocabs()
	compiler.RegisterVocabulary(&validator.Vocabulary{
		URL: "urn:contractual:openapi-example-assertions",
		Compile: func(_ *validator.CompilerContext, schema map[string]any) (validator.SchemaExt, error) {
			a := &exampleAssertions{}
			if draft == "3.0" {
				a.constant, a.hasConstant = schema["const"]
			}
			a.emptyAnyOf = schema[emptyAnyOfMarker] == true
			a.emptyOneOf = schema[emptyOneOfMarker] == true
			if forbiddenExampleContext(obj(schema), context) {
				a.context = context
			}
			if a.hasConstant || a.emptyAnyOf || a.emptyOneOf || a.context != "" {
				return a, nil
			}
			return nil, nil
		},
	})
}

func exampleEnumMessage(values []any) string {
	rendered := make([]string, len(values))
	for i, value := range values {
		rendered[i] = "\"" + jsString(value) + "\""
	}
	return "must be equal to one of the allowed values " + strings.Join(rendered, ", ")
}
