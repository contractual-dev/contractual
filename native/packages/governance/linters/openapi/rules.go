// SPDX-License-Identifier: Apache-2.0

package openapi

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

func (e *engine) enter(v *visit, seen bool) {
	// Parameter and reference usage rules are contextual and must run for each
	// authored use even when a referenced target was already inspected.
	if v.kind == "Parameter" && v.ancestor("ParameterList") != nil {
		e.parameter(v)
	}
	e.registerComponent(v)
	if seen {
		return
	}
	o := obj(v.value)
	switch v.kind {
	case "Root":
		e.rootEnter(v)
	case "Info":
		if !truth(o.Get("contact")) {
			e.report("info-contact", v.at.child("contact"), "Info object should contain `contact` field.")
		}
		if !truth(o.Get("license")) {
			e.report("info-license", v.at, "Info object should contain `license` field.")
		}
	case "Paths":
		e.paths(v)
	case "PathItem":
		e.pathItem(v)
		e.optionalPathRules(v)
	case "Operation":
		e.operation(v)
	case "Responses":
		e.responses(v)
	case "Example":
		e.optionalExample(v)
		if truth(o.Get("value")) && truth(o.Get("externalValue")) {
			e.report("no-example-value-and-externalValue", v.at.child("value"), "Example object can have either `value` or `externalValue` fields.")
		}
	case "Schema":
		e.booleanPrefixes(v)
		e.optionalResponseProperties(v)
		e.requiredStringMinLength(v)
		e.schema(v)
	case "SchemaProperties":
		e.scalarExamples(v)
	case "Parameter":
		e.optionalParameter(v)
	case "Response":
		e.optionalResponse(v)
	case "MediaType":
		e.optionalMedia(v)
	case "Server":
		e.server(v)
	case "Tag":
		e.nonEmpty(v, "tag-description", "description")
	case "SecurityScheme":
		e.schemeDefinitions[v.key] = o
	case "SecurityRequirement":
		e.securityRequirement(v)
	case "DiscriminatorMapping":
		for _, name := range o.Keys() {
			target := str(o.Get(name))
			if !mappingRef(target) && !obj(obj(e.root.Get("components")).Get("schemas")).Has(target) {
				e.report("no-unresolved-refs", v.at.child(name), fmt.Sprintf("Discriminator mapping value '%s' does not point to an existing schema component.", target))
			}
		}
	case "AllOf", "AnyOf", "OneOf":
		e.composition(v)
	}
}

func (e *engine) leave(v *visit, seen bool) {
	if seen {
		return
	}
	o := obj(v.value)
	e.exampleRules(v)
	switch v.kind {
	case "Root":
		e.rootLeave()
	case "License":
		if e.draft == "3.0" {
			e.nonEmpty(v, "info-license-strict", "url")
		} else {
			if !o.Has("url") && !o.Has("identifier") {
				e.report("info-license-strict", v.at, "License object should contain one of the fields: `url`, `identifier`.")
			}
			for _, key := range []string{"url", "identifier"} {
				if o.Has(key) && !truth(o.Get(key)) {
					e.nonEmpty(v, "info-license-strict", key)
				}
			}
		}
	case "PathItem":
		e.pluralPaths(v)
	case "Operation":
		e.pathParameters(v)
	case "Parameter":
		e.arraySerialization(v)
	case "RequestBody", "Response":
		e.mimeType(v)
	case "Tag":
		name := str(o.Get("name"))
		key := name
		if truth(e.option("no-duplicated-tag-names", "ignoreCase")) {
			key = strings.ToLower(key)
		}
		if e.tagNames[key] {
			e.report("no-duplicated-tag-names", v.at, fmt.Sprintf("Duplicate tag name found: '%s'.", name))
		}
		e.tagNames[key] = true
	case "Schema":
		if e.draft == "3.0" && o.Has("nullable") && !o.Has("type") {
			e.report("nullable-type-sibling", v.at.child("nullable"), "The `type` field must be defined when the `nullable` field is used.")
		}
	}
}

func (e *engine) nonEmpty(v *visit, rule, key string) {
	o := obj(v.value)
	if o == nil {
		return
	}
	if !o.Has(key) {
		e.report(rule, v.at.child(key), fmt.Sprintf("%s object should contain `%s` field.", v.kind, key))
	} else if !truth(o.Get(key)) {
		e.report(rule, v.at.child(key), fmt.Sprintf("%s object `%s` must be non-empty string.", v.kind, key))
	}
}

func (e *engine) rootEnter(v *visit) {
	o := obj(v.value)
	if !o.Has("servers") {
		e.report("no-empty-servers", v.at.child("openapi"), "Servers must be present.")
	} else if len(list(o.Get("servers"))) == 0 {
		e.report("no-empty-servers", v.at.child("servers"), "Servers must be a non-empty array.")
	}
	e.alphabeticalTags(v)
	servers := list(o.Get("servers"))
	if valueType(o.Get("servers")) == "object" {
		servers = []any{o.Get("servers")}
	}
	for _, server := range servers {
		vars := obj(obj(server).Get("variables"))
		for _, key := range vars.Keys() {
			variable := obj(vars.Get(key))
			enum := variable.Get("enum")
			if !truth(enum) {
				continue
			}
			if valueType(enum) == "array" && len(list(enum)) == 0 {
				e.report("no-server-variables-empty-enum", v.at.child("servers"), "Server variable with `enum` must be a non-empty array.")
			}
			if truth(variable.Get("default")) && !contains(list(enum), variable.Get("default")) {
				e.report("no-server-variables-empty-enum", v.at.child("servers"), "Server variable define `enum` and `default`. `enum` must include default value")
			}
		}
	}
}

func (e *engine) rootLeave() {
	for _, c := range e.components {
		if !c.used && !c.discriminator {
			e.report("no-unused-components", c.at, fmt.Sprintf("Component: %q is never used.", c.name))
		}
	}
	for _, c := range e.securityComponents {
		if !e.usedSchemes[c.name] {
			e.report("no-unused-components", c.at, fmt.Sprintf("Security scheme: %q is never used.", c.name))
		}
	}
	for _, name := range e.schemeOrder {
		if _, ok := e.schemeDefinitions[name]; ok {
			continue
		}
		for _, at := range e.schemeReferences[name] {
			e.report("security-defined", at, fmt.Sprintf("There is no `%s` security scheme defined.", name))
		}
	}
	if !truth(e.root.Get("security")) {
		for _, at := range e.missingSecurity {
			e.report("security-defined", at, "Every operation should have security defined on it or on the root level.")
		}
	}
	for _, req := range e.requirements {
		scheme := e.schemeDefinitions[req.name]
		if str(scheme.Get("type")) != "oauth2" {
			continue
		}
		if truth(e.option("security-scopes-defined", "requireScopes")) && len(req.scopes) == 0 {
			e.report("security-scopes-defined", req.at, fmt.Sprintf("The %q security requirement must list at least one scope.", req.name))
			continue
		}
		defined := map[string]bool{}
		flows, flowAt, _ := e.resolveValue(e.rootAt.child("components", "securitySchemes", req.name, "flows"), scheme.Get("flows"))
		for _, key := range obj(flows).Keys() {
			flow, _, _ := e.resolveValue(flowAt.child(key), obj(flows).Get(key))
			for _, scope := range obj(obj(flow).Get("scopes")).Keys() {
				defined[scope] = true
			}
		}
		for i, scope := range req.scopes {
			if !defined[str(scope)] {
				e.report("security-scopes-defined", req.at.child(fmt.Sprint(i)), fmt.Sprintf("The %q scope is not defined in the %q security scheme.", str(scope), req.name))
			}
		}
	}
	e.reportUniqueComponents()
}

func (e *engine) securityRequirement(v *visit) {
	o := obj(v.value)
	for _, name := range o.Keys() {
		at := v.at.child(name)
		e.usedSchemes[name] = true
		e.requirements = append(e.requirements, requirement{name, list(o.Get(name)), at})
		if _, ok := e.schemeReferences[name]; !ok {
			e.schemeOrder = append(e.schemeOrder, name)
		}
		e.schemeReferences[name] = append(e.schemeReferences[name], at)
	}
}

var componentKinds = map[string]string{
	"NamedSchemas": "schemas", "NamedParameters": "parameters", "NamedResponses": "responses",
	"NamedExamples": "examples", "NamedRequestBodies": "requestBodies", "NamedHeaders": "headers",
	"NamedSecuritySchemes": "securitySchemes", "NamedLinks": "links", "NamedCallbacks": "callbacks",
}

var componentName = regexp.MustCompile("^[a-zA-Z0-9._-]+$")

func (e *engine) registerComponent(v *visit) {
	e.uniqueNamedComponent(v)
	if v.parent == nil {
		return
	}
	category := componentKinds[v.parent.kind]
	if category == "" {
		return
	}
	if category == "securitySchemes" {
		e.securityComponents = append(e.securityComponents, &component{at: v.raw, name: v.key})
	} else if category != "links" && category != "callbacks" {
		c := e.componentByLocation[v.at]
		if c == nil {
			c = &component{}
			e.componentByLocation[v.at] = c
			e.components = append(e.components, c)
		}
		c.at, c.name = v.at, v.key
		if category == "schemas" {
			for i, member := range list(obj(v.value).Get("allOf")) {
				if str(obj(member).Get("$ref")) == "" {
					continue
				}
				resolved, _, _ := e.resolveValue(v.at.child("allOf", fmt.Sprint(i)), member)
				if truth(obj(resolved).Get("discriminator")) {
					c.discriminator = true
					break
				}
			}
		}
	}
	if !componentName.MatchString(v.key) {
		e.report("spec-components-invalid-map-name", v.at, fmt.Sprintf("The map key in %s %q does not match the regular expression \"%s\"", category, v.key, "^[a-zA-Z0-9\\.\\-_]+$"))
	}
}

func (e *engine) markUsed(kind string, at location) {
	if !slices.Contains([]string{"Schema", "Header", "Parameter", "Response", "Example", "RequestBody", "MediaTypesMap"}, kind) {
		return
	}
	c := e.componentByLocation[at]
	if c == nil {
		c = &component{at: at, used: true}
		e.componentByLocation[at] = c
		e.components = append(e.components, c)
	}
	c.used = true
}

var serverExample = regexp.MustCompile("^(.*[/.])?(example\\.com|localhost)([/:?].*|$)")
var serverVariable = regexp.MustCompile("\\{[^}]+\\}")

func (e *engine) server(v *visit) {
	o := obj(v.value)
	url := str(o.Get("url"))
	if serverExample.MatchString(url) {
		e.report("no-server-example.com", v.at.child("url"), "Server `url` should not point to example.com or localhost.")
	}
	if strings.HasSuffix(url, "/") && url != "/" {
		e.report("no-server-trailing-slash", v.at.child("url"), "Server `url` should not have a trailing slash.")
	}
	if url == "" {
		return
	}
	defined := obj(o.Get("variables"))
	var used []string
	for _, matched := range serverVariable.FindAllString(url, -1) {
		name := matched[1 : len(matched)-1]
		used = append(used, name)
		if !defined.Has(name) {
			e.report("no-undefined-server-variable", v.at.child("url"), fmt.Sprintf("The `%s` variable is not defined in the `variables` objects.", name))
		}
	}
	for _, name := range defined.Keys() {
		if !slices.Contains(used, name) {
			e.report("no-undefined-server-variable", v.at.child("variables", name), fmt.Sprintf("The `%s` variable is not used in the server's `url` field.", name))
		}
	}
}

var scriptTag = regexp.MustCompile("(?i)<script\\b")
var eventAttribute = regexp.MustCompile("(?i)<[a-z][^>]*\\bon[a-z]+\\s*=")
var javascriptURL = regexp.MustCompile("(?i)(?:\\]\\(\\s*|\\b(?:href|src)\\s*=\\s*[\"']?\\s*)javascript:")

func (e *engine) unsafeMarkdown(v *visit) {
	description := str(obj(v.value).Get("description"))
	for _, check := range []struct {
		pattern *regexp.Regexp
		message string
	}{
		{scriptTag, "Markdown descriptions must not contain '<script>' tags."},
		{eventAttribute, "Markdown descriptions must not contain HTML event handler attributes."},
		{javascriptURL, "Markdown descriptions must not contain 'javascript:' URLs."},
	} {
		if check.pattern.MatchString(description) {
			e.report("no-unsafe-markdown", v.at.child("description"), check.message)
		}
	}
}
