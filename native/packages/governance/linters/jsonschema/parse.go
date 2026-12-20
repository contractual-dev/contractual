// SPDX-License-Identifier: Apache-2.0

package jsonschema

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// parseErrorMessage translates syntax errors into the legacy JSON.parse
// diagnostics. Go locations are byte offsets; JSON.parse locations count UTF-16
// code units, including in a schema containing non-ASCII strings.
func parseErrorMessage(content []byte, fallback error) string {
	var value any
	err := json.Unmarshal(content, &value)
	syntax, ok := err.(*json.SyntaxError)
	if !ok {
		return fallback.Error()
	}

	source := string(content)
	message := syntax.Error()
	eof := message == "unexpected end of JSON input"
	offset := int(syntax.Offset) - 1
	if eof || strings.Contains(message, "numeric literal") && offset == len(content)-1 {
		if eof {
			offset = len(content)
			// A sentinel reveals the parser state when an incomplete container
			// ended at a point where a property name or delimiter was required.
			probe := append(append([]byte(nil), content...), '?')
			if e, ok := json.Unmarshal(probe, &value).(*json.SyntaxError); ok {
				message = e.Error()
			}
		} else if content[offset] == '.' || content[offset] == 'e' || content[offset] == 'E' || content[offset] == '-' {
			offset = len(content)
		}
	}
	offset = max(0, min(offset, len(content)))
	before := strings.TrimSpace(source[:offset])
	switch {
	case strings.Contains(message, "looking for beginning of object key string"):
		if strings.HasSuffix(before, ",") {
			return jsonPosition("Expected double-quoted property name", source, offset)
		}
		return jsonPosition("Expected property name or '}'", source, offset)
	case strings.Contains(message, "after object key:value pair"):
		return jsonPosition("Expected ',' or '}' after property value", source, offset)
	case strings.Contains(message, "after object key"):
		return jsonPosition("Expected ':' after property name", source, offset)
	case strings.Contains(message, "after array element"):
		if leadingZero(source, offset) {
			return jsonPosition("Unexpected number", source, offset)
		}
		return jsonPosition("Expected ',' or ']' after array element", source, offset)
	case strings.Contains(message, "after top-level value"):
		if leadingZero(source, offset) {
			return jsonPosition("Unexpected number", source, offset)
		}
		return jsonPosition("Unexpected non-whitespace character after JSON", source, offset)
	case strings.Contains(message, "in string literal"):
		return jsonPosition("Bad control character in string literal", source, offset)
	case strings.Contains(message, "in string escape code") && !eof:
		return jsonPosition("Bad escaped character", source, offset)
	case strings.Contains(message, "hexadecimal character escape"):
		return jsonPosition("Bad Unicode escape", source, offset)
	case strings.Contains(message, "after decimal point"):
		return jsonPosition("Unterminated fractional number", source, offset)
	case strings.Contains(message, "in exponent"):
		return jsonPosition("Exponent part is missing a number", source, offset)
	case strings.Contains(message, "in numeric literal"):
		return jsonPosition("No number after minus sign", source, offset)
	}

	if eof {
		if insideString(source) && !strings.Contains(message, "escape code") {
			return jsonPosition("Unterminated string", source, offset)
		}
		return "Unexpected end of JSON input"
	}

	return unexpectedJSONToken(source, offset)
}

func jsonPosition(message, source string, offset int) string {
	prefix := source[:offset]
	position := len(utf16.Encode([]rune(prefix)))
	line, column := 1, 1
	var previous rune
	for _, r := range prefix {
		if r == '\r' || r == '\n' && previous != '\r' {
			line++
			column = 1
		} else if r != '\n' {
			column++
			if r > 0xffff {
				column++
			}
		}
		previous = r
	}
	suffix := " in JSON"
	if strings.HasSuffix(message, "after JSON") {
		suffix = ""
	}
	return fmt.Sprintf("%s%s at position %d (line %d column %d)", message, suffix, position, line, column)
}

func leadingZero(source string, offset int) bool {
	return offset > 0 && offset < len(source) && source[offset-1] == '0' && source[offset] >= '0' && source[offset] <= '9'
}

func insideString(source string) bool {
	inside, escaped := false, false
	for _, char := range source {
		if escaped {
			escaped = false
		} else if inside && char == '\\' {
			escaped = true
		} else if char == '"' {
			inside = !inside
		}
	}
	return inside && !escaped
}

func unexpectedJSONToken(source string, offset int) string {
	if offset >= len(source) {
		return "Unexpected end of JSON input"
	}
	for _, special := range []string{"undefined", "NaN", "Infinity", "[object Object]"} {
		if source == special {
			return "\"" + special + "\" is not valid JSON"
		}
	}
	token, _ := utf8.DecodeRuneInString(source[offset:])
	position := len(utf16.Encode([]rune(source[:offset])))
	units := utf16.Encode([]rune(source))
	context := "\"" + source + "\""
	if len(units) > 20 {
		start, end := max(0, position-10), min(len(units), position+10)
		context = "\"" + string(utf16.Decode(units[start:end])) + "\""
		if start > 0 {
			context = "..." + context
		}
		if end < len(units) {
			context += "..."
		}
	}
	return fmt.Sprintf("Unexpected token '%c', %s is not valid JSON", token, context)
}
