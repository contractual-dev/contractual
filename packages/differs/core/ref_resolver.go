// SPDX-License-Identifier: Apache-2.0

package core

import (
	"strconv"
	"strings"
	"unicode"
)

type ResolveResult struct {
	Schema   any      `json:"schema"`
	Warnings []string `json:"warnings"`
}

type resolveContext struct {
	root      any
	warnings  []string
	resolving map[string]bool
	cache     map[string]any
}

// ResolveRefs inlines internal pointers without modifying the authored document.
// Circular references become placeholders and external references are retained.
func ResolveRefs(schema any) ResolveResult {
	context := resolveContext{root: schema, warnings: []string{}, resolving: make(map[string]bool), cache: make(map[string]any)}
	resolved := context.resolveNode(schema, "")
	return ResolveResult{Schema: resolved, Warnings: context.warnings}
}

func displayRoot(path string) string {
	if path == "" {
		return "/"
	}
	return path
}

func (c *resolveContext) resolveNode(node any, path string) any {
	object, ok := AsObject(node)
	if !ok {
		return node
	}
	if ref, ok := object.Get("$ref").(string); ok {
		return c.resolveRef(ref, object, path)
	}
	resolved := NewObject()
	for _, key := range object.Keys() {
		value := object.Get(key)
		childPath := JoinPath(path, key)
		if array, ok := AsArray(value); ok {
			items := make([]any, len(array))
			for i, item := range array {
				items[i] = c.resolveNode(item, JoinPath(childPath, strconv.Itoa(i)))
			}
			resolved.Set(key, items)
		} else {
			resolved.Set(key, c.resolveNode(value, childPath))
		}
	}
	return resolved
}

func (c *resolveContext) resolveRef(ref string, node *Object, path string) any {
	if isExternalRef(ref) {
		c.warnings = append(c.warnings, "External reference not resolved: "+ref+" at "+displayRoot(path))
		return node
	}
	if c.resolving[ref] {
		c.warnings = append(c.warnings, "Circular reference detected: "+ref+" at "+displayRoot(path))
		return NewObject(Member{"$circularRef", ref}, Member{"$comment", "Circular reference - see original location"})
	}
	if cached, ok := c.cache[ref]; ok {
		return cached
	}
	c.resolving[ref] = true
	defer delete(c.resolving, ref)
	target := resolvePointer(ref, c.root)
	if target == Undefined {
		c.warnings = append(c.warnings, "Reference not found: "+ref+" at "+displayRoot(path))
		return node
	}
	resolved := c.resolveNode(target, path)
	siblings := NewObject()
	for _, key := range node.Keys() {
		if key != "$ref" {
			siblings.Set(key, node.Get(key))
		}
	}
	merged := mergeSiblings(resolved, siblings)
	c.cache[ref] = merged
	return merged
}

func isExternalRef(ref string) bool {
	return strings.HasPrefix(ref, "http://") || strings.HasPrefix(ref, "https://") || strings.HasPrefix(ref, "file://") ||
		(!strings.HasPrefix(ref, "#") && (strings.HasSuffix(ref, ".json") || strings.HasSuffix(ref, ".yaml") || strings.HasSuffix(ref, ".yml")))
}

func resolvePointer(pointer string, root any) any {
	path := strings.TrimPrefix(strings.TrimPrefix(pointer, "#"), "/")
	if path == "" {
		return root
	}
	current := root
	for _, segment := range strings.Split(path, "/") {
		key := DecodeJSONPointerSegment(segment)
		if array, ok := AsArray(current); ok {
			index, ok := parseArrayIndex(key)
			if !ok || index < 0 || index >= len(array) {
				return Undefined
			}
			current = array[index]
		} else if obj, ok := AsObject(current); ok {
			current = obj.Get(key)
		} else {
			return Undefined
		}
	}
	return current
}

// parseInt(segment, 10) accepts an initial signed decimal prefix, including
// whitespace and suffixes. Match the legacy resolver's pointer interpretation.
func parseArrayIndex(segment string) (int, bool) {
	segment = strings.TrimLeftFunc(segment, func(r rune) bool { return unicode.IsSpace(r) || r == '\ufeff' })
	if segment == "" {
		return 0, false
	}
	end := 0
	if segment[0] == '+' || segment[0] == '-' {
		end++
	}
	start := end
	for end < len(segment) && segment[end] >= '0' && segment[end] <= '9' {
		end++
	}
	if end == start {
		return 0, false
	}
	index, err := strconv.Atoi(segment[:end])
	return index, err == nil
}

func mergeSiblings(resolved any, siblings *Object) any {
	if len(siblings.Keys()) == 0 {
		return resolved
	}
	obj, ok := AsObject(resolved)
	if !ok {
		return NewObject(Member{"allOf", []any{resolved, siblings}})
	}
	result := NewObject()
	for _, source := range []*Object{obj, siblings} {
		for _, key := range source.Keys() {
			result.Set(key, source.Get(key))
		}
	}
	return result
}

type Reference struct {
	Pointer string `json:"pointer"`
	Path    string `json:"path"`
}

// ExtractRefs visits all reference objects in source enumeration order.
func ExtractRefs(schema any) []Reference {
	refs := []Reference{}
	collectRefs(schema, "", &refs)
	return refs
}

func collectRefs(node any, path string, refs *[]Reference) {
	obj, ok := AsObject(node)
	if !ok {
		return
	}
	if ref, ok := obj.Get("$ref").(string); ok {
		*refs = append(*refs, Reference{Pointer: ref, Path: displayRoot(path)})
	}
	for _, key := range obj.Keys() {
		at := JoinPath(path, key)
		value := obj.Get(key)
		if array, ok := AsArray(value); ok {
			for i, item := range array {
				collectRefs(item, JoinPath(at, strconv.Itoa(i)), refs)
			}
		} else {
			collectRefs(value, at, refs)
		}
	}
}

func HasUnresolvedRefs(schema any) bool {
	obj, ok := AsObject(schema)
	if !ok {
		return false
	}
	if _, ok := obj.Get("$ref").(string); ok && !Truthy(obj.Get("$circularRef")) {
		return true
	}
	for _, key := range obj.Keys() {
		value := obj.Get(key)
		if array, ok := AsArray(value); ok {
			for _, item := range array {
				if HasUnresolvedRefs(item) {
					return true
				}
			}
		} else if HasUnresolvedRefs(value) {
			return true
		}
	}
	return false
}

type ValidateRefsResult struct {
	Valid  bool     `json:"valid"`
	Errors []string `json:"errors"`
}

func ValidateRefs(schema any) ValidateRefsResult {
	errors := []string{}
	for _, ref := range ExtractRefs(schema) {
		if !isExternalRef(ref.Pointer) && resolvePointer(ref.Pointer, schema) == Undefined {
			errors = append(errors, "Invalid reference at "+ref.Path+": "+ref.Pointer+" not found")
		}
	}
	return ValidateRefsResult{Valid: len(errors) == 0, Errors: errors}
}
