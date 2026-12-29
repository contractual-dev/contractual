// SPDX-License-Identifier: Apache-2.0

// Package openapi provides native OpenAPI lint rules compatible with Contractual's
// Redocly integration.
package openapi

import (
	"errors"
	"math"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/contractual-dev/contractual/packages/differs/core"
	"github.com/contractual-dev/contractual/packages/openapi/bundle"
	"github.com/contractual-dev/contractual/packages/types"
)

type object = core.Object

func obj(value any) *object {
	v, _ := core.AsObject(value)
	return v
}

func list(value any) []any {
	v, _ := core.AsArray(value)
	return v
}

func str(value any) string {
	v, _ := value.(string)
	return v
}

func truth(value any) bool { return core.Truthy(value) }

func jsString(value any) string { return core.JSString(value) }

func child(pointer string, keys ...string) string {
	for _, key := range keys {
		if pointer == "#/" {
			pointer = "#"
		}
		pointer += "/" + strings.ReplaceAll(strings.ReplaceAll(key, "~", "~0"), "/", "~1")
	}
	return pointer
}

func valueType(value any) string {
	if value == core.Undefined {
		return "undefined"
	}
	switch value.(type) {
	case nil:
		return "null"
	case string:
		return "string"
	case bool:
		return "boolean"
	}
	if _, ok := core.AsArray(value); ok {
		return "array"
	}
	if _, ok := core.AsObject(value); ok {
		return "object"
	}
	if number, ok := core.AsNumber(value); ok {
		if math.Trunc(number) == number {
			return "integer"
		}
		return "number"
	}
	return "undefined"
}

func matches(value any, want string, nullable bool) bool {
	got := valueType(value)
	return got == want || (want == "number" && got == "integer") || (nullable && got == "null")
}

func number(value any) (float64, bool) { return core.AsNumber(value) }

func contains(values []any, target any) bool {
	return slices.ContainsFunc(values, func(value any) bool { return core.DeepEqual(value, target) })
}

func jsonString(value any) string {
	data, _ := core.StringifyJSON(value)
	return string(data)
}

type location struct {
	source  string
	pointer string
}

func (l location) child(keys ...string) location {
	return location{l.source, child(l.pointer, keys...)}
}

type resolvedReference struct {
	value any
	at    location
	chain []resolvedReference
}

type referenceResolver func(from location, ref string) (resolvedReference, error)

type visitedNode struct {
	at   location
	kind string
}

type visit struct {
	value  any
	kind   string
	key    string
	at     location
	raw    location
	parent *visit
}

func (v *visit) ancestor(kind string) *visit {
	for p := v.parent; p != nil; p = p.parent {
		if p.kind == kind {
			return p
		}
	}
	return nil
}

func (v *visit) inPaths() bool {
	return v.ancestor("Paths") != nil
}

func (v *visit) inWebhooks() bool {
	return v.ancestor("WebhooksMap") != nil
}

type component struct {
	at            location
	name          string
	used          bool
	discriminator bool
}

type requirement struct {
	name   string
	scopes []any
	at     location
}

type engine struct {
	document             *bundle.Document
	workspaceDir         string
	fatal                error
	doNotResolveExamples bool
	root                 *object
	rootAt               location
	draft                string
	rules                settings
	resolve              referenceResolver
	problems             []types.LintIssue

	active              map[location]bool
	visited             map[visitedNode]bool
	composedRefs        map[visitedNode]bool
	components          []*component
	unique              uniqueComponents
	componentByLocation map[location]*component
	securityComponents  []*component
	usedSchemes         map[string]bool
	schemeDefinitions   map[string]*object
	requirements        []requirement
	schemeOrder         []string
	schemeReferences    map[string][]location
	missingSecurity     []location
	operationIDs        map[string]bool
	tagNames            map[string]bool
	parameterIDs        map[location]map[string]bool
}

func lintDocument(document *bundle.Document, draft string, rules settings, doNotResolveExamples bool, workspaceDir string) ([]types.LintIssue, error) {
	root, at := document.Root, location{document.Source, "#/"}
	e := &engine{
		document: document, workspaceDir: workspaceDir,
		root: root, rootAt: at, draft: draft, rules: rules, resolve: documentResolver(document), doNotResolveExamples: doNotResolveExamples,
		active: make(map[location]bool), visited: make(map[visitedNode]bool), composedRefs: make(map[visitedNode]bool),
		componentByLocation: make(map[location]*component),
		usedSchemes:         make(map[string]bool), schemeDefinitions: make(map[string]*object),
		schemeReferences: make(map[string][]location), operationIDs: make(map[string]bool),
		tagNames: make(map[string]bool), parameterIDs: make(map[location]map[string]bool),
	}
	e.walk(&visit{value: root, kind: "Root", at: at, raw: at})
	return e.problems, e.fatal
}

func (e *engine) enabled(rule string) bool {
	r, exists := e.rules[rule]
	return exists && r.Severity != "off"
}

func (e *engine) report(rule string, at location, message string) {
	e.reportSeverity(rule, at, message, "")
}

func (e *engine) reportSeverity(rule string, at location, message, override string) {
	if !e.enabled(rule) || override == "off" {
		return
	}
	r := e.rules[rule]
	if override != "" {
		r.Severity = override
	}
	if r.Message != "" {
		message = strings.Replace(r.Message, "{{message}}", message, 1)
	}
	severity := types.LintSeverityWarning
	if r.Severity == "error" {
		severity = types.LintSeverityError
	}
	issue := types.LintIssue{Path: at.pointer, Message: message, Rule: types.Some(rule), Severity: severity}
	if e.workspaceDir != "" {
		if at.source != e.rootAt.source {
			source, err := filepath.Rel(e.workspaceDir, at.source)
			if err != nil || !filepath.IsLocal(source) {
				e.fatal = errors.New("lint diagnostic outside workspace")
				return
			}
			issue.Source = filepath.ToSlash(source)
		}
		issue.Path = e.document.AuthoredPointer(at.source, at.pointer)
	}
	e.problems = append(e.problems, issue)
}

func (e *engine) option(rule, key string) any {
	return e.rules[rule].Options[key]
}

func (e *engine) resolveValue(at location, value any) (any, location, error) {
	ref := str(obj(value).Get("$ref"))
	if ref == "" {
		return value, at, nil
	}
	resolved, err := e.resolve(at, ref)
	return resolved.value, resolved.at, err
}

func (e *engine) walk(v *visit) {
	if e.fatal != nil {
		return
	}
	raw := v.value
	if ref, ok := obj(raw).Get("$ref").(string); ok {
		refKey := visitedNode{v.raw, v.kind}
		composed := len(obj(raw).Keys()) > 1
		seenComposed := composed && e.composedRefs[refKey]
		if composed {
			e.composedRefs[refKey] = true
		}
		target, err := e.resolve(v.at, ref)
		if err == nil {
			if !seenComposed {
				e.markUsed(v.kind, target.at)
				if !slices.Contains([]string{"Schema", "Response", "Parameter", "RequestBody", "Example", "Header", "SecurityScheme", "Link", "Callback", "PathItem"}, v.kind) && v.kind != "scalar" {
					e.report("spec-strict-refs", v.raw.child("$ref"), "Field $ref is not expected here.")
				}
			}
			resolved := *v
			resolved.value, resolved.at = target.value, target.at
			if v.kind != "scalar" && !e.active[target.at] {
				e.walkResolved(&resolved)
			}
			if !seenComposed {
				// Composed references own their sibling keywords in the
				// authored document, including intermediate chain hops.
				for i, hop := range target.chain {
					hopKey := visitedNode{hop.at, v.kind}
					if e.composedRefs[hopKey] {
						continue
					}
					e.composedRefs[hopKey] = true
					sibling := *v
					sibling.value, sibling.at, sibling.raw = hop.value, hop.at, hop.at
					e.walkSiblings(&sibling, target.value)
					e.refSiblings(v.kind, hop.value, hop.at)
					nestedTarget := target
					nestedTarget.chain = target.chain[i+1:]
					e.uniqueReference(v.kind, hop.at, nestedTarget)
					if v.kind == "Schema" {
						e.requiredSchema(hop.value, hop.at, nil)
					}
				}
				if composed {
					e.walkSiblings(v, target.value)
				}
				e.uniqueReference(v.kind, v.raw, target)
			}
		} else if !seenComposed {
			e.referenceFailure(v.raw, err)
		}
		if !seenComposed {
			if v.kind == "Schema" {
				e.requiredSchema(raw, v.raw, nil)
			}
			e.refSiblings(v.kind, raw, v.raw)
		}
		return
	}
	e.walkResolved(v)
}

func (e *engine) walkSiblings(v *visit, target any) {
	descriptor := nodeTypes[e.draft][v.kind]
	if descriptor == nil {
		return
	}
	for _, key := range obj(v.value).Keys() {
		if key == "$ref" {
			continue
		}
		value := obj(v.value).Get(key)
		if core.StrictEqual(value, obj(target).Get(key)) {
			continue
		}
		if field := descriptor.field(key, value); field != nil {
			e.walkChild(v, key, value, field)
		}
	}
}

func (e *engine) walkResolved(v *visit) {
	if e.active[v.at] {
		return
	}
	e.active[v.at] = true
	defer delete(e.active, v.at)

	key := visitedNode{v.at, v.kind}
	alreadyVisited := e.visited[key]
	e.visited[key] = true
	if alreadyVisited && v.kind == "Schema" && !e.enabled("boolean-parameter-prefixes") && !e.enabled("required-string-property-missing-min-length") && !e.enabled("response-contains-property") {
		e.registerComponent(v)
		return
	}
	valid := alreadyVisited || e.structure(v)
	if !alreadyVisited && valid {
		e.unsafeMarkdown(v)
	}
	if valid {
		e.enter(v, alreadyVisited)
	}
	descriptor := nodeTypes[e.draft][v.kind]
	if descriptor != nil {
		if descriptor.Items != nil {
			for i, value := range list(v.value) {
				e.walkChild(v, strconv.Itoa(i), value, descriptor.Items)
			}
		} else if value := obj(v.value); value != nil {
			keys := slices.Clone(descriptor.Order)
			for _, key := range value.Keys() {
				if !slices.Contains(keys, key) && (descriptor.Additional != nil || descriptor.ExtensionsPrefix != "" && strings.HasPrefix(key, descriptor.ExtensionsPrefix)) {
					keys = append(keys, key)
				}
			}
			for _, key := range keys {
				if !value.Has(key) {
					continue
				}
				field := descriptor.field(key, value.Get(key))
				if descriptor.ExtensionsPrefix != "" && strings.HasPrefix(key, descriptor.ExtensionsPrefix) && (field == nil || field.Node == "") {
					field = &fieldType{Node: "SpecExtension"}
				}
				if field != nil {
					e.walkChild(v, key, value.Get(key), field)
				}
			}
		}
	}
	if valid {
		e.leave(v, alreadyVisited)
	}
}

func (e *engine) walkChild(parent *visit, key string, value any, field *fieldType) {
	at := parent.at.child(key)
	if e.doNotResolveExamples && field.IsExample {
		return
	}
	if field.Node != "" {
		e.walk(&visit{value: value, kind: field.Node, key: key, at: at, raw: at, parent: parent})
		return
	}
	if field.Condition == "discriminator" && mappingRef(str(value)) {
		target, err := e.resolve(at, str(value))
		if err != nil {
			e.referenceFailure(at, err)
		} else {
			e.markUsed("Schema", target.at)
			e.walk(&visit{value: target.value, kind: "Schema", key: key, at: target.at, raw: at, parent: parent})
			e.uniqueReference("Schema", at, target)
		}
	} else if _, ok := obj(value).Get("$ref").(string); ok && (field.Resolvable == nil || *field.Resolvable) {
		e.walk(&visit{value: value, kind: "scalar", key: key, at: at, raw: at, parent: parent})
	}
}

func (e *engine) refSiblings(kind string, raw any, at location) {
	if kind == "scalar" {
		return
	}
	if kind == "PathItem" || (e.draft == "3.1" && kind == "Schema") {
		return
	}
	for _, key := range obj(raw).Keys() {
		if key == "$ref" || (e.draft == "3.1" && (key == "summary" || key == "description")) {
			continue
		}
		e.report("spec-ref-siblings", at.child(key), "Property `"+key+"` is not expected here because it is defined alongside `$ref`.")
	}
}

var responseCode = regexp.MustCompile("^[0-9][0-9Xx]{2}$")

func mappingRef(value string) bool {
	return strings.HasPrefix(value, "#") || strings.Contains(value, "/") || strings.HasSuffix(strings.ToLower(value), ".yaml") || strings.HasSuffix(strings.ToLower(value), ".yml") || strings.HasSuffix(strings.ToLower(value), ".json")
}

func (e *engine) referenceFailure(at location, err error) {
	var referenceErr *bundle.ReferenceError
	message := "Can't resolve $ref"
	if errors.As(err, &referenceErr) {
		switch referenceErr.Kind {
		case bundle.CircularReference:
			e.fatal = err
			return
		case bundle.MissingPointer:
			e.report("no-unresolved-refs", at, message)
			return
		case bundle.ParseDocument:
			parsed := referenceErr.Err.Error()
			e.report("no-unresolved-refs", location{source: referenceErr.Source}, "Failed to parse: "+parsed)
			e.report("no-unresolved-refs", at, message+": "+parsed)
			return
		}
	}
	e.report("no-unresolved-refs", at, message+": "+err.Error())
}
