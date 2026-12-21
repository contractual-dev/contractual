// SPDX-License-Identifier: Apache-2.0

package config

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

//go:embed schema.json
var schemaJSON []byte

// ValidationError is an AJV-compatible diagnostic using a JSON Pointer.
type ValidationError struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

type ValidationResult struct {
	Valid  bool              `json:"valid"`
	Errors []ValidationError `json:"errors"`
}

// The configuration schema only uses these draft-07 assertions. Compile them
// from the embedded schema to retain AJV's keyword and property evaluation
// order (including branch diagnostics that other validators short circuit).
type schema struct {
	Type                 string     `json:"type"`
	Required             []string   `json:"required"`
	Properties           properties `json:"properties"`
	AdditionalProperties *bool      `json:"additionalProperties"`
	MinItems             int        `json:"minItems"`
	Items                *schema    `json:"items"`
	Pattern              string     `json:"pattern"`
	Enum                 []string   `json:"enum"`
	Const                *bool      `json:"const"`
	OneOf                []schema   `json:"oneOf"`
}

type property struct {
	name   string
	schema schema
}

type properties []property

func (p *properties) UnmarshalJSON(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	if _, err := dec.Token(); err != nil {
		return err
	}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return err
		}
		var s schema
		if err := dec.Decode(&s); err != nil {
			return err
		}
		*p = append(*p, property{key.(string), s})
	}
	_, err := dec.Token()
	return err
}

var configSchema = func() schema {
	var s schema
	if err := json.Unmarshal(schemaJSON, &s); err != nil {
		panic(err)
	}
	return s
}()

// ValidateConfig validates a JSON-shaped value without inserting defaults.
func ValidateConfig(value any) ValidationResult {
	errors := []ValidationError{}
	configSchema.validate(normalize(value), "", &errors)
	return ValidationResult{Valid: len(errors) == 0, Errors: errors}
}

// IsValidConfig reports whether a value satisfies the configuration schema.
func IsValidConfig(value any) bool {
	return ValidateConfig(value).Valid
}

// FormatValidationErrors formats diagnostics as displayed by the CLI.
func FormatValidationErrors(errors []ValidationError) string {
	lines := make([]string, 0, len(errors))
	for _, e := range errors {
		lines = append(lines, "  "+e.Path+": "+e.Message)
	}
	return strings.Join(lines, "\n")
}

// Accept JSON-shaped values as well as Go slices, maps and native DTOs.
func normalize(value any) any {
	switch v := value.(type) {
	case map[string]any:
		result := make(map[string]any, len(v))
		for key, child := range v {
			result[key] = normalize(child)
		}
		return result
	case []any:
		result := make([]any, len(v))
		for i, child := range v {
			result[i] = normalize(child)
		}
		return result
	case nil, string, bool, float64, json.Number:
		return v
	default:
		data, err := json.Marshal(value)
		if err == nil {
			var decoded any
			if json.Unmarshal(data, &decoded) == nil {
				return decoded
			}
		}
		return value
	}
}

func childPath(path, name string) string {
	return path + "/" + strings.NewReplacer("~", "~0", "/", "~1").Replace(name)
}

func (s schema) validate(value any, path string, errors *[]ValidationError) {
	add := func(message string) {
		p := path
		if p == "" {
			p = "/"
		}
		*errors = append(*errors, ValidationError{Path: p, Message: message})
	}

	obj, objectOK := value.(map[string]any)
	list, arrayOK := value.([]any)
	str, stringOK := value.(string)
	b, boolOK := value.(bool)
	matchesType := map[string]bool{"": true, "string": stringOK, "boolean": boolOK, "object": objectOK, "array": arrayOK}
	if !matchesType[s.Type] {
		add("must be " + s.Type)
	}
	if s.Const != nil && (!boolOK || b != *s.Const) {
		add("must be equal to constant")
	}
	if len(s.Enum) > 0 && (!stringOK || !slices.Contains(s.Enum, str)) {
		add("must be equal to one of the allowed values")
	}
	if len(s.OneOf) > 0 {
		branchErrors := []ValidationError{}
		passing := 0
		for _, branch := range s.OneOf {
			before := len(branchErrors)
			branch.validate(value, path, &branchErrors)
			if len(branchErrors) == before {
				passing++
			}
		}
		if passing != 1 {
			*errors = append(*errors, branchErrors...)
			add("must match exactly one schema in oneOf")
		}
	}
	if stringOK && s.Pattern != "" && !regexp.MustCompile(s.Pattern).MatchString(str) {
		add(fmt.Sprintf("must match pattern %q", s.Pattern))
	}
	if arrayOK {
		if len(list) < s.MinItems {
			add(fmt.Sprintf("must NOT have fewer than %d items", s.MinItems))
		}
		if s.Items != nil {
			for i, child := range list {
				s.Items.validate(child, childPath(path, strconv.Itoa(i)), errors)
			}
		}
	}
	if objectOK {
		for _, key := range s.Required {
			if _, exists := obj[key]; !exists {
				add(fmt.Sprintf("must have required property '%s'", key))
			}
		}
		if s.AdditionalProperties != nil && !*s.AdditionalProperties {
			for key := range obj {
				if !slices.ContainsFunc(s.Properties, func(p property) bool { return p.name == key }) {
					add("must NOT have additional properties")
				}
			}
		}
		for _, p := range s.Properties {
			if child, exists := obj[p.name]; exists {
				p.schema.validate(child, childPath(path, p.name), errors)
			}
		}
	}
}
