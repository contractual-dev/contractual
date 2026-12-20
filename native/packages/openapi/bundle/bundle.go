// SPDX-License-Identifier: Apache-2.0

package bundle

import (
	"errors"
	"fmt"
	"math"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/contractual-dev/contractual/native/packages/differs/core"
)

// Problem records an issue discovered while bundling. As in Redocly's bundle
// API, unresolved references remain in the returned document with a problem.
type Problem struct {
	Source   string `json:"source"`
	Pointer  string `json:"path"`
	Rule     string `json:"rule"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
}

type Result struct {
	Root     *core.Object
	Problems []Problem
}

// Bundle returns the ordered bundled document before Contractual's own internal
// ref resolver. Missing references are retained just as Redocly's bundle does.
func Bundle(specPath string) (*core.Object, error) {
	result, err := BundleWithDiagnostics(specPath)
	if err != nil {
		return nil, err
	}
	return result.Root, nil
}

// BundleWithDiagnostics also exposes recoverable bundle findings.
func BundleWithDiagnostics(specPath string) (Result, error) {
	config, err := loadConfig()
	if err != nil {
		return Result{}, err
	}
	doc, err := OpenWithOptions(specPath, ResolverOptions(config))
	if err != nil {
		return Result{}, err
	}
	return bundleDocument(doc, config)
}

func bundleDocument(doc *Document, config *core.Object) (Result, error) {
	version, ok := doc.Root.Get("openapi").(string)
	if !ok {
		version, _ = doc.Root.Get("swagger").(string)
	}
	if !strings.HasPrefix(version, "3.0.") && !strings.HasPrefix(version, "3.1.") && !strings.HasPrefix(version, "3.2.") && version != "2.0" {
		return Result{}, fmt.Errorf("unsupported OpenAPI document version %q", version)
	}
	if err := ensureSupportedBundleConfig(config, version); err != nil {
		return Result{}, err
	}
	root := cloneValue(doc.Root).(*core.Object)
	components := root
	if version != "2.0" {
		var ok bool
		components, ok = root.Get("components").(*core.Object)
		if !ok {
			components = core.NewObject()
			root.Set("components", components)
		}
	}
	b := &bundler{doc: doc, root: root, components: components, version: version, nodes: map[string]any{}, seen: map[visitKey]bool{}, active: map[visitKey]bool{}, componentNames: map[componentKey]string{}, componentTargets: map[string]string{}, problems: []Problem{}}
	if _, err := b.walk(root, doc.Source, "#/", rootKind); err != nil {
		return Result{}, err
	}
	return Result{Root: root, Problems: b.problems}, nil
}

type visitKey struct {
	source, pointer string
	kind            nodeKind
}
type componentKey struct{ group, source, pointer string }
type bundler struct {
	doc              *Document
	root, components *core.Object
	version          string
	nodes            map[string]any
	seen, active     map[visitKey]bool
	componentNames   map[componentKey]string
	componentTargets map[string]string
	problems         []Problem
}

func cloneValue(value any) any {
	switch value := value.(type) {
	case *core.Object:
		result := core.NewObject()
		for _, key := range value.Keys() {
			result.Set(key, cloneValue(value.Get(key)))
		}
		return result
	case []any:
		out := make([]any, len(value))
		for i, v := range value {
			out[i] = cloneValue(v)
		}
		return out
	}
	return value
}

func (b *bundler) walk(value any, source, pointer string, kind nodeKind) (any, error) {
	if kind == literalKind || (kind == exampleValueKind && b.doc.resolver.options.DoNotResolveExamples) {
		return value, nil
	}
	if kind == exampleValueKind {
		kind = scalarKind
	}
	id := visitKey{source, pointer, kind}
	if b.active[id] || b.seen[id] {
		return value, nil
	}
	b.active[id] = true
	defer delete(b.active, id)
	b.seen[id] = true
	switch node := value.(type) {
	case *core.Object:
		if ref, ok := node.Get("$ref").(string); ok {
			return b.walkReference(node, source, pointer, kind, ref)
		}
		if kind == scalarKind {
			return node, nil
		}
		// A discriminator mapping's string values are references, not ordinary text.
		if kind == discriminatorKind {
			if mapping, ok := node.Get("mapping").(*core.Object); ok {
				for _, key := range mapping.Keys() {
					ref, ok := mapping.Get(key).(string)
					if !ok || !isMappingRef(ref) {
						continue
					}
					replacement, err := b.mappingRef(ref, source, appendPointer(appendPointer(pointer, "mapping"), key))
					if err != nil {
						return nil, err
					}
					mapping.Set(key, replacement)
				}
			}
			if ref, ok := node.Get("defaultMapping").(string); ok && isMappingRef(ref) {
				replacement, err := b.mappingRef(ref, source, appendPointer(pointer, "defaultMapping"))
				if err != nil {
					return nil, err
				}
				node.Set("defaultMapping", replacement)
			}
			return node, nil
		}
		if kind == exampleKind && !node.Has("value") {
			if ref, ok := node.Get("externalValue").(string); ok {
				target, err := b.doc.Resolve(ref, source)
				if err != nil {
					if err = b.reportRef(err, source, pointer); err != nil {
						return nil, err
					}
				} else {
					node.Delete("externalValue")
					node.Set("value", cloneValue(target.Value))
				}
			}
		}
		if err := b.walkChildren(node, source, pointer, kind); err != nil {
			return nil, err
		}
		return node, nil
	case []any:
		if kind == scalarKind {
			return node, nil
		}
		for i, item := range node {
			child, err := b.walk(item, source, appendPointer(pointer, strconv.Itoa(i)), itemKind(kind))
			if err != nil {
				return nil, err
			}
			node[i] = child
		}
		return node, nil
	}
	return value, nil
}

func (b *bundler) walkChildren(node *core.Object, source, pointer string, kind nodeKind) error {
	for _, key := range orderedKeys(node, kind) {
		if key == "$ref" {
			continue
		}
		child := childKind(kind, key)
		value, err := b.walk(node.Get(key), source, appendPointer(pointer, key), child)
		if err != nil {
			return err
		}
		node.Set(key, value)
	}
	return nil
}
func orderedKeys(node *core.Object, kind nodeKind) []string {
	var primary []string
	switch kind {
	case rootKind:
		primary = []string{"openapi", "swagger", "info", "servers", "security", "tags", "externalDocs", "paths", "webhooks", "components", "definitions", "parameters", "responses", "x-webhooks"}
	case pathKind:
		primary = []string{"servers", "parameters", "summary", "description", "get", "put", "post", "delete", "options", "head", "patch", "trace", "query", "x-query"}
	case operationKind:
		primary = []string{"tags", "summary", "description", "externalDocs", "operationId", "parameters", "security", "servers", "requestBody", "responses", "deprecated", "callbacks"}
	case componentsKind:
		primary = []string{"parameters", "schemas", "responses", "examples", "requestBodies", "headers", "securitySchemes", "links", "callbacks", "pathItems", "mediaTypes"}
	case parameterKind, headerKind:
		primary = []string{"schema", "example", "examples", "content"}
	case responseKind:
		primary = []string{"description", "headers", "content", "links"}
	case requestKind:
		primary = []string{"description", "required", "content"}
	case mediaKind:
		primary = []string{"schema", "example", "examples", "encoding"}
	case schemaKind:
		primary = []string{"externalDocs", "discriminator", "definitions", "$defs", "allOf", "anyOf", "oneOf", "not", "properties", "items", "additionalProperties", "prefixItems", "contains", "patternProperties", "dependentSchemas", "if", "then", "else", "unevaluatedProperties", "unevaluatedItems"}
	}
	if len(primary) == 0 {
		return node.Keys()
	}
	out := []string{}
	seen := map[string]bool{}
	for _, key := range primary {
		if node.Has(key) {
			out = append(out, key)
			seen[key] = true
		}
	}
	for _, key := range node.Keys() {
		if !seen[key] {
			out = append(out, key)
		}
	}
	return out
}

func (b *bundler) walkReference(node *core.Object, source, pointer string, kind nodeKind, ref string) (any, error) {
	target, err := b.doc.Resolve(ref, source)
	if err != nil {
		if err = b.reportRef(err, source, pointer); err != nil {
			return nil, err
		}
		return node, nil
	}
	effective := target.Effective()
	// Walk the ultimate target first, then composition hops and ref siblings. Ref
	// graph cycles are bounded by the canonical source/pointer/type visit keys.
	if _, err = b.bundleTarget(target, kind); err != nil {
		return nil, err
	}
	value, err := b.bundleTarget(effective, kind)
	if err != nil {
		return nil, err
	}
	if err = b.walkChildren(node, source, pointer, kind); err != nil {
		return nil, err
	}
	if effective.Source == b.doc.Source && source == b.doc.Source && kind != scalarKind {
		if !strings.HasPrefix(ref, "#") && ref != effective.Pointer {
			node.Set("$ref", effective.Pointer)
		}
		return node, nil
	}
	group := kind.componentGroup()
	if b.version == "2.0" {
		switch group {
		case "schemas":
			group = "definitions"
		case "parameters", "responses":
		default:
			group = ""
		}
	}
	if group == "" {
		object, ok := value.(*core.Object)
		if !ok {
			return value, nil
		}
		node.Delete("$ref")
		for _, key := range object.Keys() {
			if !node.Has(key) {
				node.Set(key, object.Get(key))
			}
		}
		return node, nil
	}
	node.Set("$ref", b.saveComponent(group, effective, value, source, pointer))
	return node, nil
}

func (b *bundler) bundleTarget(target Target, kind nodeKind) (any, error) {
	id := target.Source + target.Pointer
	value, exists := b.nodes[id]
	if !exists {
		if target.Source == b.doc.Source {
			if v, ok := atPointer(b.root, target.Pointer); ok {
				value = v
			} else {
				value = cloneValue(target.Value)
			}
		} else {
			value = cloneValue(target.Value)
		}
		b.nodes[id] = value
	}
	if b.active[visitKey{target.Source, target.Pointer, kind}] {
		return value, nil
	}
	value, err := b.walk(value, target.Source, target.Pointer, kind)
	if err != nil {
		return nil, err
	}
	b.nodes[id] = value
	return value, nil
}
func atPointer(root any, pointer string) (any, bool) {
	if pointer == "#/" || pointer == "#" {
		return root, true
	}
	if !strings.HasPrefix(pointer, "#/") {
		return nil, false
	}
	value := root
	for _, token := range strings.Split(strings.TrimPrefix(pointer, "#/"), "/") {
		token = strings.ReplaceAll(strings.ReplaceAll(token, "~1", "/"), "~0", "~")
		var ok bool
		value, ok = lookup(value, token)
		if !ok {
			return nil, false
		}
	}
	return value, true
}

func (b *bundler) reportRef(err error, source, pointer string) error {
	var refErr *ReferenceError
	if errors.As(err, &refErr) && refErr.Kind == CircularReference {
		return err
	}
	if errors.As(err, &refErr) && refErr.Kind == ParseDocument {
		b.problems = append(b.problems, Problem{Source: refErr.Source, Rule: "bundler", Severity: "error", Message: "Failed to parse: " + err.Error()})
	}
	message := "Can't resolve $ref"
	if !errors.As(err, &refErr) || refErr.Err != nil {
		message += ": " + err.Error()
	}
	b.problems = append(b.problems, Problem{Source: source, Pointer: pointer, Rule: "bundler", Severity: "error", Message: message})
	return nil
}
func isMappingRef(ref string) bool {
	return strings.HasPrefix(ref, "#") || isHTTP(ref) || strings.Contains(ref, "/") || strings.HasSuffix(ref, ".yaml") || strings.HasSuffix(ref, ".yml") || strings.HasSuffix(ref, ".json")
}
func (b *bundler) mappingRef(ref, source, pointer string) (string, error) {
	target, err := b.doc.Resolve(ref, source)
	if err != nil {
		return ref, b.reportRef(err, source, pointer)
	}
	effective := target.Effective()
	value, err := b.bundleTarget(effective, schemaKind)
	if err != nil {
		return ref, err
	}
	return b.saveComponent("schemas", effective, value, source, pointer), nil
}

func (b *bundler) saveComponent(group string, target Target, value any, source, pointer string) string {
	key := componentKey{group, target.Source, target.Pointer}
	if name, ok := b.componentNames[key]; ok {
		return b.componentRef(group, name)
	}
	groupNode, ok := b.components.Get(group).(*core.Object)
	if !ok {
		groupNode = core.NewObject()
		b.components.Set(group, groupNode)
	}
	name := componentName(target)
	base := name
	canonical := target.Source + target.Pointer
	for i := 2; groupNode.Has(name) && !b.sameComponent(groupNode.Get(name), target, value, group, name); i++ {
		name = base + "-" + strconv.Itoa(i)
	}
	if !groupNode.Has(name) && name != base {
		b.problems = append(b.problems, Problem{Source: source, Pointer: pointer, Rule: "bundler", Severity: "warn", Message: fmt.Sprintf("Two schemas are referenced with the same name but different content. Renamed %s to %s.", base, name)})
	}
	b.componentNames[key] = name
	b.componentTargets[b.componentRef(group, name)] = canonical
	groupNode.Set(name, value)
	return b.componentRef(group, name)
}
func (b *bundler) sameComponent(existing any, target Target, value any, group, name string) bool {
	canonical := target.Source + target.Pointer
	if b.componentTargets[b.componentRef(group, name)] == canonical {
		return true
	}
	if object, ok := existing.(*core.Object); ok {
		if ref, ok := object.Get("$ref").(string); ok {
			if t, err := b.doc.Resolve(ref, b.doc.Source); err == nil {
				effective := t.Effective()
				if effective.Source+effective.Pointer == canonical {
					return true
				}
			}
		}
	}
	return equalValue(existing, value)
}
func componentName(target Target) string {
	pointer := target.Pointer
	name := pointer[strings.LastIndex(pointer, "/")+1:]
	if name != "" && name != "#" {
		return name
	}
	source := target.Source
	if u, err := url.Parse(source); err == nil && u.Scheme != "" {
		source = u.Path
	}
	base := filepath.Base(source)
	return strings.TrimSuffix(base, filepath.Ext(base))
}
func (b *bundler) componentRef(group, name string) string {
	if b.version == "2.0" {
		return "#/" + group + "/" + name
	}
	return "#/components/" + group + "/" + name
}
func equalValue(a, c any) bool {
	if x, ok := a.(*core.Object); ok {
		y, ok := c.(*core.Object)
		if !ok || len(x.Keys()) != len(y.Keys()) {
			return false
		}
		for _, key := range x.Keys() {
			v, ok := y.Lookup(key)
			if !ok || !equalValue(x.Get(key), v) {
				return false
			}
		}
		return true
	}
	if x, ok := a.([]any); ok {
		y, ok := c.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i, v := range x {
			if !equalValue(v, y[i]) {
				return false
			}
		}
		return true
	}
	if x, ok := core.AsNumber(a); ok {
		y, ok := core.AsNumber(c)
		return ok && (x == y || (math.IsNaN(x) && math.IsNaN(y)))
	}
	switch x := a.(type) {
	case nil:
		return c == nil
	case string:
		y, ok := c.(string)
		return ok && x == y
	case bool:
		y, ok := c.(bool)
		return ok && x == y
	}
	return false
}
