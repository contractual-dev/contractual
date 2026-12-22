// SPDX-License-Identifier: Apache-2.0

package core

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
	"unicode/utf16"
	"unicode/utf8"
)

// jsonDiagnosticError preserves the native cause for Go error inspection while
// exposing the corresponding JavaScript diagnostic as its message.
type jsonDiagnosticError struct {
	message string
	cause   error
}

func (err jsonDiagnosticError) Error() string { return err.message }
func (err jsonDiagnosticError) Unwrap() error { return err.cause }

// JSONReadError translates a file read failure into the message from Node's
// filesystem API. The native error remains available via errors.Is/As.
func JSONReadError(path string, err error) error {
	if err == nil {
		return nil
	}
	message := err.Error()
	switch {
	case errors.Is(err, os.ErrNotExist):
		message = "ENOENT: no such file or directory, open '" + path + "'"
	case errors.Is(err, syscall.ENOTDIR):
		message = "ENOTDIR: not a directory, open '" + path + "'"
	case errors.Is(err, os.ErrPermission):
		message = "EACCES: permission denied, open '" + path + "'"
	case errors.Is(err, syscall.EISDIR):
		message = "EISDIR: illegal operation on a directory, read"
	}
	return jsonDiagnosticError{message: message, cause: err}
}

// JSONParseError translates an error returned by ParseJSON into the message
// from JSON.parse. The original parse error remains available as its cause.
func JSONParseError(content []byte, err error) error {
	if err == nil {
		return nil
	}
	return jsonDiagnosticError{message: parseErrorMessage(content, err), cause: err}
}

// parseErrorMessage translates syntax errors into the legacy JSON.parse
// diagnostics. Go locations are byte offsets; JSON.parse locations count UTF-16
// code units, including in a schema containing non-ASCII strings.
func parseErrorMessage(content []byte, fallback error) string {
	// Node reads the file as UTF-8 before JSON.parse. Decode ill-formed
	// sequences the same way when deriving syntax offsets and context.
	content = diagnosticUTF8(content)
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
	if eof || syntax.Offset == int64(len(content)) && strings.HasPrefix(message, "invalid character ' '") {
		// Go's scanner may report a synthetic space at EOF for an incomplete
		// number, literal or string escape. A sentinel distinguishes that
		// from an actual invalid space and reveals the parser state.
		probe := append(append([]byte(nil), content...), '?')
		if probeError, ok := json.Unmarshal(probe, &value).(*json.SyntaxError); ok && probeError.Offset > int64(len(content)) {
			eof = true
			message = probeError.Error()
		}
		if eof {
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
		if leadingZero(source, offset) {
			return jsonPosition("Unexpected number", source, offset)
		}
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

// diagnosticUTF8 replaces each maximal ill-formed UTF-8 subsequence with
// one replacement character, matching the UTF-8 decoder used by readFile.
func diagnosticUTF8(content []byte) []byte {
	if utf8.Valid(content) {
		return content
	}
	var decoded bytes.Buffer
	for len(content) > 0 {
		r, size := utf8.DecodeRune(content)
		if r == utf8.RuneError && size == 1 {
			for size < len(content) && !utf8.FullRune(content[:size+1]) {
				size++
			}
		}
		decoded.WriteRune(r)
		content = content[size:]
	}
	return decoded.Bytes()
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
