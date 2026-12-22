// SPDX-License-Identifier: Apache-2.0

package changesets

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
)

// jsonObject preserves member order independently of the wire DTOs. Using
// encoding/json's map representation would sort keys on every registry write.
type jsonObject struct {
	names  []string
	values map[string]any
}

func newObject() *jsonObject { return &jsonObject{values: make(map[string]any)} }

func (o *jsonObject) set(name string, value any) {
	if _, present := o.values[name]; !present {
		o.names = append(o.names, name)
	}
	o.values[name] = value
}

func (o *jsonObject) get(name string) any { return o.values[name] }

func (o *jsonObject) keys() []string { return jsKeyOrder(o.names) }

// JavaScript enumerates canonical array-index keys before other object keys.
func jsKeyOrder(names []string) []string {
	numeric := make([]string, 0)
	other := make([]string, 0, len(names))
	for _, name := range names {
		number, err := strconv.ParseUint(name, 10, 32)
		if err == nil && number < 4294967295 && strconv.FormatUint(number, 10) == name {
			numeric = append(numeric, name)
		} else {
			other = append(other, name)
		}
	}
	sort.Slice(numeric, func(i, j int) bool {
		if len(numeric[i]) != len(numeric[j]) {
			return len(numeric[i]) < len(numeric[j])
		}
		return numeric[i] < numeric[j]
	})
	return append(numeric, other...)
}

func decodeJSON(content []byte) (any, error) {
	if !json.Valid(content) {
		var raw json.RawMessage
		err := json.Unmarshal(content, &raw)
		return nil, legacyJSONError(content, err)
	}
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.UseNumber()
	value, err := readJSONValue(decoder)
	if err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); err != io.EOF {
		if err == nil {
			err = fmt.Errorf("unexpected data after JSON value")
		}
		return nil, err
	}
	return value, nil
}

func readJSONValue(decoder *json.Decoder) (any, error) {
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	switch token {
	case json.Delim('{'):
		object := newObject()
		for decoder.More() {
			key, err := decoder.Token()
			if err != nil {
				return nil, err
			}
			name, ok := key.(string)
			if !ok {
				return nil, fmt.Errorf("expected JSON object key")
			}
			value, err := readJSONValue(decoder)
			if err != nil {
				return nil, err
			}
			object.set(name, value)
		}
		_, err = decoder.Token()
		return object, err
	case json.Delim('['):
		values := make([]any, 0)
		for decoder.More() {
			value, err := readJSONValue(decoder)
			if err != nil {
				return nil, err
			}
			values = append(values, value)
		}
		_, err = decoder.Token()
		return values, err
	default:
		return token, nil
	}
}

func jsonString(value string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range value {
		switch r {
		case '"', '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 {
				fmt.Fprintf(&b, "\\u%04x", r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

// Match the legacy JSON parser's common syntax diagnostics. Positions are
// reported in UTF-16 code units, as in the previous Node implementation.
func legacyJSONError(content []byte, err error) error {
	syntax, ok := err.(*json.SyntaxError)
	if !ok {
		return err
	}
	offset := int(syntax.Offset) - 1
	message := syntax.Error()
	if message == "unexpected end of JSON input" {
		trimmed := strings.TrimSpace(string(content))
		if strings.HasSuffix(trimmed, "{") {
			return jsonPositionError("Expected property name or '}' in JSON", content, len(content))
		}
		return fmt.Errorf("Unexpected end of JSON input")
	}
	offset = max(0, min(offset, len(content)))
	switch {
	case strings.Contains(message, "object key string"):
		kind := "Expected property name or '}' in JSON"
		if strings.HasSuffix(strings.TrimSpace(string(content[:offset])), ",") {
			kind = "Expected double-quoted property name in JSON"
		}
		return jsonPositionError(kind, content, offset)
	case strings.Contains(message, "after object key") && !strings.Contains(message, "key:value"):
		return jsonPositionError("Expected ':' after property name in JSON", content, offset)
	case strings.Contains(message, "after object key:value pair"):
		return jsonPositionError("Expected ',' or '}' after property value in JSON", content, offset)
	case strings.Contains(message, "after array element"):
		return jsonPositionError("Expected ',' or ']' after array element in JSON", content, offset)
	case strings.Contains(message, "after top-level value"):
		return jsonPositionError("Unexpected non-whitespace character after JSON", content, offset)
	case strings.Contains(message, "in string escape code"):
		return jsonPositionError("Bad escaped character in JSON", content, offset)
	}
	if offset < len(content) && len(content) <= 20 {
		if bytes.Equal(content, []byte("undefined")) {
			return fmt.Errorf("\"undefined\" is not valid JSON")
		}
		return fmt.Errorf("Unexpected token '%s', \"%s\" is not valid JSON", string(content[offset:offset+1]), string(content))
	}
	return err
}

func jsonPositionError(message string, content []byte, offset int) error {
	prefix := string(content[:offset])
	position := len(utf16.Encode([]rune(prefix)))
	line := strings.Count(prefix, "\n") + 1
	column := len(utf16.Encode([]rune(prefix[strings.LastIndex(prefix, "\n")+1:]))) + 1
	return fmt.Errorf("%s at position %d (line %d column %d)", message, position, line, column)
}

func writeJSON(b *strings.Builder, value any, normalizeNumbers bool) {
	switch value := value.(type) {
	case *jsonObject:
		b.WriteByte('{')
		for i, name := range value.keys() {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString(jsonString(name))
			b.WriteByte(':')
			writeJSON(b, value.get(name), normalizeNumbers)
		}
		b.WriteByte('}')
	case []any:
		b.WriteByte('[')
		for i, item := range value {
			if i > 0 {
				b.WriteByte(',')
			}
			writeJSON(b, item, normalizeNumbers)
		}
		b.WriteByte(']')
	case string:
		b.WriteString(jsonString(value))
	case json.Number:
		if normalizeNumbers {
			number, _ := value.Float64()
			if number == 0 {
				b.WriteByte('0')
			} else if data, err := json.Marshal(number); err == nil {
				b.Write(data)
			} else {
				b.WriteString("null")
			}
		} else {
			b.WriteString(value.String())
		}
	case bool:
		b.WriteString(strconv.FormatBool(value))
	default:
		b.WriteString("null")
	}
}

func formatJSON(value any, indent int, normalizeNumbers bool) []byte {
	var compact strings.Builder
	writeJSON(&compact, value, normalizeNumbers)
	var output bytes.Buffer
	_ = json.Indent(&output, []byte(compact.String()), "", strings.Repeat(" ", min(indent, 10)))
	return output.Bytes()
}
