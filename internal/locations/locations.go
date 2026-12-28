// SPDX-License-Identifier: Apache-2.0

// Package locations maps a differ path to its authored source in one revision.
// The caller retains the original path to identify the affected operation.
package locations

import (
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"net/url"
	"strconv"
	"strings"

	"github.com/contractual-dev/contractual/internal/artifacts"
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

// Lookup maps a logical pointer in an expanded document to an authored node.
// Follow a terminal reference for an edit inside the target. For an
// addition or deletion the reference itself is the node being changed.
type Lookup func(pointer string, followTerminal bool) (Location, bool)

// Index follows only references traced by the offline artifact resolver.
// Parse each original file at most once, as findings reach it.
func Index(entry string, selection artifacts.Selection) Lookup {
	docs := map[string]Document{}
	load := func(name string) Document {
		if _, ok := docs[name]; !ok {
			docs[name] = Parse(name, []byte(selection.Files[name]))
		}
		return docs[name]
	}
	return func(pointer string, followTerminal bool) (Location, bool) {
		return load(entry).locate(pointer, followTerminal, func(ref string) Document {
			return load(selection.Resolved[ref])
		})
	}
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
	return d.locate(pointer, false, nil)
}

func (d Document) locate(pointer string, followTerminal bool, target func(string) Document) (Location, bool) {
	if d.root == nil || (pointer != "" && !strings.HasPrefix(pointer, "/")) {
		return Location{}, false
	}
	current := cursor{node: d.root, line: d.root.Line}
	visited := make(map[*yaml.Node]bool)
	// The empty JSON Pointer identifies the root. A slash, by contrast,
	// selects a member whose key is empty.
	parts := strings.Split(pointer, "/")[1:]
	for {
		terminal := len(parts) == 0
		var key string
		if !terminal {
			key = core.DecodeJSONPointerSegment(parts[0])
			if core.EscapeJSONPointer(key) != parts[0] {
				return Location{}, false
			}
			parts = parts[1:]
		}
		// A sibling authored next to a $ref takes precedence at that level.
		for current.node.Kind == yaml.MappingNode {
			ref := current.field("$ref").node
			if ref == nil || (terminal && !followTerminal) || (!terminal && current.field(key).node != nil) {
				break
			}
			uri, err := url.Parse(ref.Value)
			if visited[ref] || err != nil {
				return Location{}, false
			}
			visited[ref] = true
			if target != nil {
				d = target(d.path + "#" + current.pointer + "/$ref")
				if d.root == nil {
					return Location{}, false
				}
			} else if !strings.HasPrefix(ref.Value, "#/") {
				return Location{}, false
			}
			current = cursor{node: d.root, line: d.root.Line}
			if uri.Fragment == "" {
				continue
			}
			fragment, ok := strings.CutPrefix(uri.Fragment, "/")
			if !ok {
				return Location{}, false
			}
			for _, segment := range strings.Split(fragment, "/") {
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

		if terminal {
			return Location{Path: d.path, Pointer: current.pointer, Line: current.line}, true
		}
		if current.node.Kind == yaml.SequenceNode && strings.HasSuffix(current.pointer, "/parameters") {
			current = current.parameter(key)
		} else {
			current = current.child(key)
		}
		if current.node == nil {
			return Location{}, false
		}
	}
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
