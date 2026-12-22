// SPDX-License-Identifier: Apache-2.0

package openapi

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

var kebabSegment = regexp.MustCompile("^[a-z0-9.-]+$")
var pathHTTPMethods = []string{"get", "head", "post", "put", "patch", "delete", "options", "trace"}
var defaultHTTPOrder = []string{"get", "head", "post", "put", "patch", "delete", "options", "query", "trace"}
var splitCamel = regexp.MustCompile("[A-Z][a-z]+|[-._]")
var splitCapitals = regexp.MustCompile("[A-Z]{2,}")

func (e *engine) optionalPathRules(v *visit) {
	segments := strings.Split(strings.TrimPrefix(v.key, "/"), "/")
	for _, segment := range segments {
		if segment != "" && !wholePathVariable.MatchString(segment) && !kebabSegment.MatchString(segment) {
			e.report("paths-kebab-case", v.at, fmt.Sprintf("`%s` does not use kebab-case.", v.key))
			break
		}
	}
	order := defaultHTTPOrder
	if configured := list(e.option("path-http-verbs-order", "order")); configured != nil {
		order = nil
		for _, method := range configured {
			order = append(order, str(method))
		}
	}
	last := -1
	for _, key := range obj(v.value).Keys() {
		index := slices.Index(order, key)
		if index < 0 {
			continue
		}
		if index < last {
			e.report("path-http-verbs-order", v.at.child(key), "Operation http verbs must be ordered.")
		}
		last = index
	}
	if !strings.HasPrefix(v.key, "/") || contains(list(e.option("no-http-verbs-in-paths", "excludedPaths")), v.key) {
		return
	}
	for _, segment := range segments {
		if segment == "" || strings.HasPrefix(segment, "{") && strings.HasSuffix(segment, "}") {
			continue
		}
		for _, method := range pathHTTPMethods {
			found := strings.Contains(strings.ToLower(segment), method)
			if truth(e.option("no-http-verbs-in-paths", "splitIntoWords")) {
				words := splitCamel.Split(segment, -1)
				for _, word := range splitCamel.FindAllString(segment, -1) {
					words = append(words, word)
				}
				for _, word := range splitCapitals.FindAllString(segment, -1) {
					words = append(words, word)
				}
				found = slices.ContainsFunc(words, func(word string) bool { return strings.EqualFold(word, method) })
			}
			if found {
				e.report("no-http-verbs-in-paths", v.at, fmt.Sprintf("path `%s` should not contain http verb %s", v.key, method))
			}
		}
	}
}

func (e *engine) operationTagDefined(v *visit) {
	o := obj(v.value)
	if !truth(o.Get("tags")) {
		e.report("operation-tag-defined", v.at, "Operation tags should be defined")
	} else {
		tags := list(e.root.Get("tags"))
		for i, tag := range list(o.Get("tags")) {
			if !slices.ContainsFunc(tags, func(item any) bool { return str(obj(item).Get("name")) == str(tag) }) {
				e.report("operation-tag-defined", v.at.child("tags", fmt.Sprint(i)), "Operation tags should be defined in global tags.")
			}
		}
	}
}

func (e *engine) operationSingularTag(v *visit) {
	if len(list(obj(v.value).Get("tags"))) > 1 {
		e.report("operation-singular-tag", v.at.child("tags"), "Operation `tags` object should have only one tag.")
	}
}

func (e *engine) optionalParameter(v *visit) {
	o := obj(v.value)
	if !o.Has("description") {
		e.report("parameter-description", v.at, "Parameter object description must be present.")
	} else if !truth(o.Get("description")) {
		e.report("parameter-description", v.at.child("description"), "Parameter object description must be non-empty string.")
	}
}

func (e *engine) arraySerialization(v *visit) {
	o := obj(v.value)
	schema, _, err := e.resolveValue(v.at.child("schema"), o.Get("schema"))
	if err != nil {
		return
	}
	s := obj(schema)
	where := list(e.option("array-parameter-serialization", "in"))
	if (str(s.Get("type")) == "array" || truth(s.Get("items")) || truth(s.Get("prefixItems"))) &&
		(!o.Has("style") || !o.Has("explode")) && (where == nil || contains(where, o.Get("in"))) {
		e.report("array-parameter-serialization", v.at, fmt.Sprintf("Parameter `%s` should have `style` and `explode ` fields", str(o.Get("name"))))
	}
}

func (e *engine) booleanPrefixes(v *visit) {
	p := v.ancestor("Parameter")
	if p == nil || str(obj(v.value).Get("type")) != "boolean" || !e.enabled("boolean-parameter-prefixes") {
		return
	}
	prefixes := []string{"is", "has"}
	if configured := list(e.option("boolean-parameter-prefixes", "prefixes")); configured != nil {
		prefixes = nil
		for _, prefix := range configured {
			prefixes = append(prefixes, str(prefix))
		}
	}
	if len(prefixes) == 0 {
		return
	}
	pattern, err := regexp.Compile("^(" + strings.Join(prefixes, "|") + ")[A-Z-_]")
	if err != nil {
		return
	}
	name := str(obj(p.value).Get("name"))
	if pattern.MatchString(name) {
		return
	}
	wrapped := make([]string, len(prefixes))
	for i, prefix := range prefixes {
		wrapped[i] = "`" + prefix + "`"
	}
	prefix := wrapped[0]
	if len(wrapped) > 1 {
		prefix = strings.Join(wrapped[:len(wrapped)-1], ", ") + " or " + wrapped[len(wrapped)-1]
	}
	e.report("boolean-parameter-prefixes", p.at.child("name"), fmt.Sprintf("Boolean parameter `%s` should have %s prefix.", name, prefix))
}

func (e *engine) scalarExamples(v *visit) {
	o := obj(v.value)
	for _, name := range o.Keys() {
		value, _, err := e.resolveValue(v.at.child(name), o.Get(name))
		if err != nil {
			continue
		}
		s := obj(value)
		types := schemaTypes(s)
		if len(types) == 0 || s.Has("allOf") || s.Has("anyOf") || s.Has("oneOf") || str(s.Get("format")) == "binary" {
			continue
		}
		if slices.ContainsFunc(types, func(t string) bool {
			return !slices.Contains([]string{"string", "integer", "number", "boolean", "null"}, t)
		}) {
			continue
		}
		if !s.Has("example") && !s.Has("examples") {
			msg := "Scalar property should have \"example\""
			if e.draft == "3.1" {
				msg += " or \"examples\""
			}
			e.report("scalar-property-missing-example", v.at.child(name), msg+" defined.")
		}
	}
}

func (e *engine) requiredStringMinLength(v *visit) {
	if v.parent == nil || v.parent.kind != "SchemaProperties" || v.parent.parent == nil {
		return
	}
	if str(obj(v.value).Get("type")) == "string" && contains(list(obj(v.parent.parent.value).Get("required")), v.key) && !truth(obj(v.value).Get("minLength")) {
		e.report("required-string-property-missing-min-length", v.at, "Property minLength is required.")
	}
}

func (e *engine) optionalExample(v *visit) {
	o := obj(v.value)
	rule := "spec-example-values"
	for _, pair := range []struct{ a, b string }{{"value", "externalValue"}, {"serializedValue", "externalValue"}} {
		if o.Has(pair.a) && o.Has(pair.b) {
			e.report(rule, v.at, fmt.Sprintf("The '%s' and '%s' fields of an example object are mutually exclusive.", pair.a, pair.b))
		}
	}
	for _, key := range []string{"dataValue", "serializedValue"} {
		if o.Has("value") && o.Has(key) {
			e.report(rule, v.at.child("value"), fmt.Sprintf("The 'value' filed must be absent if '%s' is present in an example object.", key))
		}
	}
}

func (e *engine) alphabeticalTags(v *visit) {
	tags := list(obj(v.value).Get("tags"))
	name := func(i int) string {
		n := str(obj(tags[i]).Get("name"))
		if truth(e.option("tags-alphabetical", "ignoreCase")) {
			n = strings.ToLower(n)
		}
		return n
	}
	for i := 0; i+1 < len(tags); i++ {
		if name(i) > name(i+1) {
			e.report("tags-alphabetical", v.at.child("tags", fmt.Sprint(i)), "The `tags` array should be in alphabetical order.")
		}
	}
}

func (e *engine) expectedResponseNames(rule, key string) []any {
	names := obj(e.option(rule, "names"))
	if names.Has(key) {
		return list(names.Get(key))
	}
	if len(key) == 3 {
		rangeKey := key[:1] + "XX"
		if names.Has(rangeKey) {
			return list(names.Get(rangeKey))
		}
		return list(names.Get(strings.ToLower(rangeKey)))
	}
	return nil
}

func (e *engine) optionalResponse(v *visit) {
	o := obj(v.value)
	if strings.HasPrefix(v.key, "4") && responseCode.MatchString(v.key) && !obj(o.Get("content")).Has("application/problem+json") {
		e.report("operation-4xx-problem-details-rfc7807", v.at, "Response `4xx` must have content-type `application/problem+json`.")
	}
	if v.ancestor("Operation") == nil {
		return
	}
	for _, expected := range e.expectedResponseNames("response-contains-header", v.key) {
		if !slices.ContainsFunc(obj(o.Get("headers")).Keys(), func(header string) bool { return strings.EqualFold(header, str(expected)) }) {
			e.report("response-contains-header", v.at.child("headers"), fmt.Sprintf("Response object must contain a %q header.", str(expected)))
		}
	}
}

func (e *engine) optionalMedia(v *visit) {
	response := v.ancestor("Response")
	if response == nil || v.key != "application/problem+json" || !strings.HasPrefix(response.key, "4") || !responseCode.MatchString(response.key) {
		return
	}
	e.nonEmpty(v, "operation-4xx-problem-details-rfc7807", "schema")
	value, at, err := e.resolveValue(v.at.child("schema"), obj(v.value).Get("schema"))
	if err != nil || obj(value) == nil {
		return
	}
	for _, field := range []string{"type", "title"} {
		if !e.hasSchemaProperty(value, at, field, map[*object]bool{}) {
			target := at
			if obj(value).Has("properties") {
				target = at.child("properties", field)
			}
			e.report("operation-4xx-problem-details-rfc7807", target, fmt.Sprintf("SchemaProperties object should contain `%s` field.", field))
		}
	}
}

func (e *engine) optionalResponseProperties(v *visit) {
	response := v.ancestor("Response")
	if response == nil || v.ancestor("Operation") == nil || v.ancestor("MediaType") == nil || response.key == "204" || str(obj(v.value).Get("type")) != "object" {
		return
	}
	for _, name := range e.expectedResponseNames("response-contains-property", response.key) {
		if !truth(obj(obj(v.value).Get("properties")).Get(str(name))) {
			e.report("response-contains-property", v.at.child("properties"), fmt.Sprintf("Response object must contain a top-level %q property.", str(name)))
		}
	}
}

func (e *engine) mimeType(v *visit) {
	if !v.inPaths() && !v.inWebhooks() {
		return
	}
	callback := v.ancestor("Callback") != nil || v.inWebhooks()
	rule := "request-mime-type"
	if (v.kind == "Response" && !callback) || (v.kind == "RequestBody" && callback) {
		rule = "response-mime-type"
	}
	if !e.enabled(rule) {
		return
	}
	allowed := list(e.option(rule, "allowedValues"))
	for _, mime := range obj(obj(v.value).Get("content")).Keys() {
		if !contains(allowed, mime) {
			e.report(rule, v.at.child("content", mime), fmt.Sprintf("Mime type %q is not allowed", mime))
		}
	}
}
