// SPDX-License-Identifier: Apache-2.0

// Package locations maps a differ path to its authored source in one revision.
// The caller retains the original path to identify the affected operation.
package locations

import (
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"strconv"
	"strings"

	"github.com/contractual-dev/contractual/packages/differs/core"
	"go.yaml.in/yaml/v3"
)

type Location struct {
	Path    string `json:"path"`
	Pointer string `json:"pointer"`
	Line    int    `json:"line"`
}

// Document is an immutable view of one YAML or JSON blob.
type Document struct {
	path string
	root *yaml.Node
}

// Parse keeps source coordinates without fetching references or reading files.
// Invalid inputs yield an empty document with no addressable lines.
func Parse(path string, data []byte) Document {
	if !fs.ValidPath(path) || path == "." || strings.ContainsAny(path, "\\\r\n\x00") {
		return Document{}
	}
	if strings.HasSuffix(path, ".json") && !json.Valid(data) {
		return Document{}
	}
	var doc yaml.Node
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	if decoder.Decode(&doc) != nil || len(doc.Content) != 1 || decoder.Decode(&yaml.Node{}) != io.EOF {
		return Document{}
	}
	return Document{path: path, root: doc.Content[0]}
}

// Locate is a convenience for a single finding. Parse once for many findings.
func Locate(path string, data []byte, pointer string) (Location, bool) {
	return Parse(path, data).Locate(pointer)
}

type cursor struct {
	node    *yaml.Node
	pointer string
	line    int
}

// Locate never falls back to a parent line. A deleted route, for example,
// resolves only in the old document and cannot mark a line on the new head.
func (d Document) Locate(pointer string) (Location, bool) {
	if d.root == nil || !strings.HasPrefix(pointer, "/") {
		return Location{}, false
	}
	current := cursor{node: d.root}
	visited := make(map[*yaml.Node]bool)
	for _, part := range strings.Split(pointer[1:], "/") {
		key := core.DecodeJSONPointerSegment(part)
		if core.EscapeJSONPointer(key) != part {
			return Location{}, false
		}
		// A sibling authored next to a $ref takes precedence at that level.
		for current.node.Kind == yaml.MappingNode {
			ref := current.field("$ref").node
			if ref == nil || current.field(key).node != nil {
				break
			}
			if visited[ref] || !strings.HasPrefix(ref.Value, "#/") {
				return Location{}, false
			}
			visited[ref] = true
			current = cursor{node: d.root}
			for _, segment := range strings.Split(ref.Value[2:], "/") {
				part := core.DecodeJSONPointerSegment(segment)
				if core.EscapeJSONPointer(part) != segment {
					return Location{}, false
				}
				current = current.child(part)
				if current.node == nil {
					return Location{}, false
				}
			}
		}

		switch {
		case key == "schema" && strings.HasSuffix(current.pointer, "/content") && current.node.Kind == yaml.MappingNode:
			current = current.mediaSchema()
		case current.node.Kind == yaml.SequenceNode && strings.HasSuffix(current.pointer, "/parameters"):
			current = current.parameter(key)
		default:
			current = current.child(key)
		}
		if current.node == nil {
			return Location{}, false
		}
	}
	return Location{Path: d.path, Pointer: current.pointer, Line: current.line}, true
}

func (c cursor) child(key string) cursor {
	if c.node.Kind != yaml.SequenceNode {
		return c.field(key)
	}
	index, err := strconv.Atoi(key)
	if err != nil || index < 0 || index >= len(c.node.Content) || strconv.Itoa(index) != key {
		return cursor{}
	}
	n := c.node.Content[index]
	return cursor{n, c.pointer + "/" + key, n.Line}
}

func (c cursor) field(key string) cursor {
	if c.node == nil || c.node.Kind != yaml.MappingNode {
		return cursor{}
	}
	var result cursor
	for i := 0; i < len(c.node.Content); i += 2 {
		k := c.node.Content[i]
		if k.Value == key && k.Kind == yaml.ScalarNode {
			if result.node != nil {
				return cursor{}
			}
			result = cursor{c.node.Content[i+1], core.JoinPath(c.pointer, key), k.Line}
		}
	}
	return result
}

// The OpenAPI differ omits the media type and selects application/json,
// otherwise the first authored media type with a schema.
func (c cursor) mediaSchema() cursor {
	var first cursor
	for i := 0; i < len(c.node.Content); i += 2 {
		media := c.node.Content[i].Value
		item := cursor{node: c.node.Content[i+1], pointer: core.JoinPath(c.pointer, media)}
		schema := item.field("schema")
		if schema.node == nil || schema.node.ShortTag() == "!!null" || (schema.node.ShortTag() == "!!bool" && strings.EqualFold(schema.node.Value, "false")) {
			continue
		}
		if media == "application/json" {
			return schema
		}
		if first.node == nil {
			first = schema
		}
	}
	return first
}

// A differ path includes a parameter name but omits its location (query,
// header, etc.). Suppress ambiguous links instead of guessing which one.
func (c cursor) parameter(name string) cursor {
	var result cursor
	for i := range c.node.Content {
		item := c.child(strconv.Itoa(i))
		key := item.field("name").node
		if key != nil && key.Value == name {
			if result.node != nil {
				return cursor{}
			}
			result = item
		}
	}
	return result
}
