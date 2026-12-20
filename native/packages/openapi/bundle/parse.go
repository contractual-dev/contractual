// SPDX-License-Identifier: Apache-2.0

// Package bundle loads and bundles OpenAPI documents without re-rendering the
// authored data through a high-level OpenAPI model.
package bundle

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/contractual-dev/contractual/native/packages/differs/core"
	yaml "github.com/pb33f/go-yaml"
)

// Parse returns ordered JSON-compatible data from a single YAML or JSON document.
// It preserves explicit nulls, empty collections and JavaScript key order.
func Parse(data []byte) (any, error) {
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	var node yaml.Node
	if err := decoder.Decode(&node); err != nil {
		if err == io.EOF {
			if len(bytes.TrimSpace(data)) == 0 {
				return core.Undefined, nil
			}
			return nil, nil
		}
		return nil, err
	}
	var extra yaml.Node
	if err := decoder.Decode(&extra); err != io.EOF {
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("expected a single document in the stream, but found more")
	}
	return parseNode(&node, make(map[*yaml.Node]bool))
}

// Read parses the document at path without requiring an OpenAPI root object.
func Read(path string) (any, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	value, err := Parse(data)
	if err != nil {
		if absolute, absErr := filepath.Abs(path); absErr == nil {
			path = absolute
		}
		return nil, FormatParseError(path, data, err)
	}
	return value, nil
}

func parseNode(node *yaml.Node, active map[*yaml.Node]bool) (any, error) {
	if node == nil {
		return nil, nil
	}
	if active[node] {
		return nil, fmt.Errorf("circular YAML alias at line %d", node.Line)
	}
	active[node] = true
	defer delete(active, node)
	switch node.Kind {
	case yaml.DocumentNode:
		if len(node.Content) == 0 {
			return nil, nil
		}
		return parseNode(node.Content[0], active)
	case yaml.AliasNode:
		return parseNode(node.Alias, active)
	case yaml.MappingNode:
		return parseMapping(node, active)
	case yaml.SequenceNode:
		result := make([]any, 0, len(node.Content))
		for _, item := range node.Content {
			value, err := parseNode(item, active)
			if err != nil {
				return nil, err
			}
			result = append(result, value)
		}
		return result, nil
	case yaml.ScalarNode:
		return parseScalar(node)
	default:
		return nil, fmt.Errorf("unsupported YAML node at line %d", node.Line)
	}
}

func parseMapping(node *yaml.Node, active map[*yaml.Node]bool) (any, error) {
	result := core.NewObject()
	explicit := map[string]bool{}
	for i := 0; i < len(node.Content); i += 2 {
		keyNode, valueNode := node.Content[i], node.Content[i+1]
		if keyNode.Tag == "!!merge" {
			value, err := parseNode(valueNode, active)
			if err != nil {
				return nil, err
			}
			if err = mergeMapping(result, value); err != nil {
				return nil, err
			}
			continue
		}
		key, err := parseKey(keyNode, active)
		if err != nil {
			return nil, err
		}
		if explicit[key] {
			return nil, &duplicateKeyError{key: key, line: keyNode.Line, column: keyNode.Column}
		}
		explicit[key] = true
		value, err := parseNode(valueNode, active)
		if err != nil {
			return nil, err
		}
		result.Set(key, value)
	}
	return result, nil
}

func mergeMapping(result *core.Object, value any) error {
	if object, ok := value.(*core.Object); ok {
		for _, key := range object.Keys() {
			if !result.Has(key) {
				result.Set(key, object.Get(key))
			}
		}
		return nil
	}
	if list, ok := value.([]any); ok {
		for _, item := range list {
			if _, ok := item.(*core.Object); !ok {
				return fmt.Errorf("invalid YAML merge target")
			}
			if err := mergeMapping(result, item); err != nil {
				return err
			}
		}
		return nil
	}
	return fmt.Errorf("invalid YAML merge target")
}

func parseKey(node *yaml.Node, active map[*yaml.Node]bool) (string, error) {
	if node.Kind == yaml.ScalarNode && (node.Tag == "!!str" || node.Tag == "!!timestamp") {
		return node.Value, nil
	}
	value, err := parseNode(node, active)
	if err != nil {
		return "", err
	}
	switch value := value.(type) {
	case string:
		return value, nil
	case nil:
		return "null", nil
	case bool:
		return strconv.FormatBool(value), nil
	case float64:
		return strconv.FormatFloat(value, 'f', -1, 64), nil
	case core.Number:
		return fmt.Sprint(float64(value)), nil
	default:
		return "", fmt.Errorf("unsupported complex YAML key at line %d", node.Line)
	}
}

func parseScalar(node *yaml.Node) (any, error) {
	switch node.Tag {
	case "!!null":
		return nil, nil
	case "!!str":
		return node.Value, nil
	case "!!timestamp":
		if node.Style&yaml.TaggedStyle != 0 {
			return nil, fmt.Errorf("unknown YAML tag %s at line %d", node.Tag, node.Line)
		}
		return node.Value, nil
	case "!!bool":
		return strings.EqualFold(node.Value, "true"), nil
	case "!!int", "!!float":
		// Redocly uses YAML 1.2 Core: unprefixed leading zeros are decimal
		// and digit separators are ordinary text, unlike yaml.v3 resolution.
		if strings.Contains(node.Value, "_") {
			if node.Style&yaml.TaggedStyle != 0 {
				return nil, fmt.Errorf("invalid numeric scalar %q", node.Value)
			}
			return node.Value, nil
		}
		plain := strings.TrimPrefix(strings.TrimPrefix(node.Value, "+"), "-")
		if node.Tag == "!!int" && len(plain) > 1 && plain[0] == '0' && plain[1] >= '0' && plain[1] <= '9' {
			n, err := strconv.ParseFloat(node.Value, 64)
			if err == nil {
				return n, nil
			}
		}
		var decoded any
		if err := node.Decode(&decoded); err != nil {
			return nil, err
		}
		n, ok := core.AsNumber(decoded)
		if !ok {
			return nil, fmt.Errorf("invalid number %q", node.Value)
		}
		if math.IsInf(n, 0) || math.IsNaN(n) {
			return core.Number(n), nil
		}
		if n == 0 {
			return float64(0), nil
		}
		return n, nil
	case "!!binary":
		var decoded string
		if err := node.Decode(&decoded); err != nil {
			return nil, err
		}
		return decoded, nil
	default:
		return nil, fmt.Errorf("unknown YAML tag %s at line %d", node.Tag, node.Line)
	}
}
