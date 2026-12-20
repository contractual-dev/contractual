// SPDX-License-Identifier: Apache-2.0

package utils

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/contractual-dev/contractual/native/packages/internal/yamldiagnostics"
	"go.yaml.in/yaml/v3"
)

// ParseYAML reads a single YAML document using JSON-compatible values. Node
// decoding lets us preserve the legacy YAML core-schema scalar semantics,
// including dates as strings, and avoid YAML 1.1 merge-key behavior.
func ParseYAML(content []byte) (any, error) {
	decoder := yaml.NewDecoder(bytes.NewReader(content))
	var document yaml.Node
	if err := decoder.Decode(&document); err != nil {
		if err == io.EOF {
			return nil, nil
		}
		return nil, yamlParserError(string(content), err)
	}
	var next yaml.Node
	if err := decoder.Decode(&next); err != io.EOF {
		if err != nil {
			return nil, yamlParserError(string(content), err)
		}
		return nil, fmt.Errorf("source contains multiple documents")
	}
	state := yamlState{source: string(content), active: make(map[*yaml.Node]bool)}
	return state.value(&document)
}

func yamlParserError(source string, err error) error {
	if message := yamldiagnostics.UnknownAlias(err); message != "" {
		return errors.New(message)
	}
	if message := yamldiagnostics.CompactMapping(source, err); message != "" {
		return errors.New(message)
	}
	if issue := yamldiagnostics.Incomplete(source); issue != nil {
		return errors.New(issue.Message)
	}
	return err
}

type yamlState struct {
	source  string
	active  map[*yaml.Node]bool
	aliases int
}

func (s *yamlState) value(node *yaml.Node) (any, error) {
	switch node.Kind {
	case yaml.DocumentNode:
		if len(node.Content) == 0 {
			return nil, nil
		}
		return s.value(node.Content[0])
	case yaml.MappingNode:
		result := make(map[string]any, len(node.Content)/2)
		for i := 0; i < len(node.Content); i += 2 {
			key, err := s.value(node.Content[i])
			if err != nil {
				return nil, err
			}
			name := jsString(key)
			if _, exists := result[name]; exists {
				return nil, errors.New(yamldiagnostics.At(s.source, "Map keys must be unique", node.Content[i].Line, node.Content[i].Column))
			}
			value, err := s.value(node.Content[i+1])
			if err != nil {
				return nil, err
			}
			result[name] = value
		}
		return result, nil
	case yaml.SequenceNode:
		result := make([]any, 0, len(node.Content))
		for _, child := range node.Content {
			value, err := s.value(child)
			if err != nil {
				return nil, err
			}
			result = append(result, value)
		}
		return result, nil
	case yaml.AliasNode:
		s.aliases++
		if s.aliases > 100 || s.active[node.Alias] {
			return nil, fmt.Errorf("excessive alias count indicates a resource exhaustion attack")
		}
		s.active[node.Alias] = true
		defer delete(s.active, node.Alias)
		return s.value(node.Alias)
	case yaml.ScalarNode:
		return yamlScalar(node), nil
	}
	return nil, nil
}

func yamlScalar(node *yaml.Node) any {
	switch node.Tag {
	case "!!null":
		return nil
	case "!!bool":
		return strings.EqualFold(node.Value, "true")
	case "!!int", "!!float":
		text := node.Value
		switch strings.ToLower(text) {
		case ".nan":
			return math.NaN()
		case ".inf", "+.inf":
			return math.Inf(1)
		case "-.inf":
			return math.Inf(-1)
		}
		// YAML 1.2 core uses decimal leading zeros, no binary prefix and
		// no numeric underscores.
		if strings.Contains(text, "_") || strings.HasPrefix(text, "0b") || strings.HasPrefix(text, "-0b") || strings.HasPrefix(text, "+0b") {
			return text
		}
		if strings.HasPrefix(text, "0x") || strings.HasPrefix(text, "0o") {
			if n, err := strconv.ParseUint(text, 0, 64); err == nil {
				return float64(n)
			}
		}
		if n, err := strconv.ParseFloat(text, 64); err == nil {
			return n
		}
	}
	return node.Value
}

// jsString models the coercions needed for YAML mapping keys and spec sniffing.
func jsString(value any) string {
	switch v := value.(type) {
	case nil:
		return "null"
	case string:
		return v
	case map[string]any:
		return "[object Object]"
	case []any:
		items := make([]string, len(v))
		for i, item := range v {
			if item != nil {
				items[i] = jsString(item)
			}
		}
		return strings.Join(items, ",")
	default:
		return fmt.Sprint(value)
	}
}
