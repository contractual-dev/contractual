// SPDX-License-Identifier: Apache-2.0

package artifacts

import (
	"errors"
	"net/url"
	"strconv"
	"strings"

	"github.com/contractual-dev/contractual/packages/differs/core"
)

// ResolveDocument expands an in-memory selection for structural comparison.
// Resolve only the exact references traced by Select. Unguarded cycles, ambiguous
// sibling constraints and excessive expansions cannot establish compatibility.
func ResolveDocument(source Source) (any, error) {
	doc, _, err := ResolveWithSelection(source)
	return doc, err
}

// ResolveWithSelection retains the exact offline graph used for expansion so
// reviewers can trace a resolved pointer back to its original file.
func ResolveWithSelection(source Source) (any, Selection, error) {
	s := selectSource(source, nil)
	if s.out.Problem != "" {
		return nil, s.out, errors.New(s.out.Problem)
	}
	root, _ := core.AsObject(s.docs[source.Entrypoint])
	version, _ := root.Get("openapi").(string)
	e := expansion{
		selector: s, remaining: 250000,
		openAPI31: source.Type == "openapi" && strings.HasPrefix(version, "3.1."),
		active:    make(map[string]int),
	}
	doc, err := e.expand(s.docs[source.Entrypoint], source.Entrypoint, "", 0, 0)
	return doc, s.out, err
}

type expansion struct {
	*selector
	remaining int
	openAPI31 bool
	active    map[string]int
}

func (s *expansion) expand(value any, file, pointer string, depth, instanceDepth int) (any, error) {
	s.remaining--
	if depth > 256 || s.remaining < 0 {
		return nil, errors.New("reference expansion limit")
	}
	switch node := value.(type) {
	case *core.Object:
		if raw, ok := node.Get("$ref").(string); ok {
			target := s.out.Resolved[file+"#"+pointer+"/$ref"]
			ref, err := url.Parse(raw)
			if err != nil || target == "" {
				return nil, errors.New("unsupported reference or sibling")
			}
			child, ok := lookupPointer(s.docs[target], ref.Fragment)
			if !ok {
				return nil, errors.New("unresolved reference")
			}
			return s.expandReference(node, file, pointer, child, target, ref.Fragment, depth, instanceDepth)
		}
		out := core.NewObject()
		for _, k := range node.Keys() {
			nextDepth := instanceDepth
			if s.openAPI31 && (k == "properties" || k == "items" || k == "additionalProperties") && schemaPosition(pointer) {
				nextDepth++
			}
			child, err := s.expand(node.Get(k), file, pointer+"/"+core.EscapeJSONPointer(k), depth+1, nextDepth)
			if err != nil {
				return nil, err
			}
			out.Set(k, child)
		}
		return out, nil
	case []any:
		if len(node) > s.remaining {
			return nil, errors.New("array expansion limit")
		}
		out := make([]any, len(node))
		for i, item := range node {
			child, err := s.expand(item, file, pointer+"/"+strconv.Itoa(i), depth+1, instanceDepth)
			if err != nil {
				return nil, err
			}
			out[i] = child
		}
		return out, nil
	default:
		return value, nil
	}
}

// A reference can only terminate expansion at an already active schema if
// following the intervening edges consumes a child of the JSON instance.
// Same-instance loops (including alias and composition-only cycles) still fail.
func (s *expansion) expandReference(node *core.Object, file, pointer string, child any, target, fragment string, depth, instanceDepth int) (any, error) {
	keys := node.Keys()
	schema := s.openAPI31 && file == s.Entrypoint && target == file && schemaPosition(pointer) && schemaPosition(fragment)
	for _, k := range keys {
		if k == "$ref" {
			continue
		}
		if !schema || (k != "description" && k != "default") {
			return nil, errors.New("unsupported reference or sibling")
		}
		if k == "description" {
			if _, ok := node.Get(k).(string); !ok {
				return nil, errors.New("unsupported reference or sibling")
			}
		}
	}
	id := target + "#" + fragment
	var resolved any
	if start, seen := s.active[id]; seen {
		if !schema || instanceDepth <= start {
			return nil, errors.New("reference expansion limit")
		}
		resolved = core.NewObject(core.Member{Key: "$circularRef", Value: recursiveTarget(id)})
	} else {
		s.active[id] = instanceDepth
		var err error
		resolved, err = s.expand(child, target, fragment, depth+1, instanceDepth)
		delete(s.active, id)
		if err != nil {
			return nil, err
		}
	}
	if len(keys) == 1 {
		return resolved, nil
	}
	out, ok := core.AsObject(resolved)
	if !ok {
		return nil, errors.New("unsupported reference or sibling")
	}
	// Each expansion creates a fresh object. Local annotations never change
	// the authored target, its digest, or other uses of the same reference.
	for _, k := range keys {
		if k == "$ref" {
			continue
		}
		annotation, err := s.expand(node.Get(k), file, pointer+"/"+k, depth+1, instanceDepth)
		if err != nil {
			return nil, err
		}
		out.Set(k, annotation)
	}
	return out, nil
}

// Restrict the exception to Schema Objects. For example an object in a
// parameter's example or in a response header isn't itself a schema.
func schemaPosition(pointer string) bool {
	parts := strings.Split(strings.TrimPrefix(pointer, "/"), "/")
	for len(parts) > 0 {
		n := len(parts)
		if n == 3 && parts[0] == "components" && parts[1] == "schemas" {
			return true
		}
		if n >= 2 {
			switch parts[n-2] {
			case "properties", "patternProperties", "$defs", "dependentSchemas", "oneOf", "anyOf", "allOf", "prefixItems":
				parts = parts[:n-2]
				continue
			}
		}
		switch parts[n-1] {
		case "schema":
			if n < 3 || (parts[0] != "paths" && parts[0] != "webhooks" && parts[0] != "components") {
				return false
			}
			switch parts[n-3] {
			case "parameters", "headers", "content":
				return true
			}
			return false
		case "items", "additionalProperties", "not", "if", "then", "else", "contains", "unevaluatedItems", "unevaluatedProperties", "propertyNames":
			parts = parts[:n-1]
		default:
			return false
		}
	}
	return false
}

// Distinguish resolver back-edges from authored extension values.
type recursiveTarget string

// SameRecursiveTargets prevents the structural differ from treating a changed
// recursion boundary as an empty schema. Changes at matching boundaries can
// still be compared using the concrete target already expanded above them.
func SameRecursiveTargets(left, right any) bool {
	a, _ := left.(*core.Object)
	b, _ := right.(*core.Object)
	old, was := a.Get("$circularRef").(recursiveTarget)
	next, now := b.Get("$circularRef").(recursiveTarget)
	if was != now || old != next {
		return false
	}
	if a != nil && b != nil {
		for _, key := range a.Keys() {
			if b.Has(key) && !SameRecursiveTargets(a.Get(key), b.Get(key)) {
				return false
			}
		}
	}
	x, _ := left.([]any)
	y, _ := right.([]any)
	for i := 0; i < min(len(x), len(y)); i++ {
		if !SameRecursiveTargets(x[i], y[i]) {
			return false
		}
	}
	return true
}
