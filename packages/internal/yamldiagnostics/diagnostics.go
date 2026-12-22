// SPDX-License-Identifier: Apache-2.0

package yamldiagnostics

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Issue describes a legacy parse diagnostic.
type Issue struct {
	Code         string
	Line, Column int
	Message      string
}

// Incomplete recognizes common end-of-input errors for which yaml.v3 and
// the legacy parser use different error codes. It is called after a parser
// failure, so it does not decide whether an otherwise valid document is valid.
func Incomplete(source string) *Issue {
	var stack []byte
	var quote byte
	tokenStart := true
	for i := 0; i < len(source); i++ {
		ch := source[i]
		if quote != 0 {
			if quote == '"' && ch == '\\' {
				i++
				continue
			}
			if ch == quote {
				if quote == '\'' && i+1 < len(source) && source[i+1] == quote {
					i++
				} else {
					quote = 0
				}
			}
			continue
		}
		if ch == '#' && (i == 0 || strings.ContainsRune(" \t\r\n", rune(source[i-1]))) {
			if offset := strings.IndexByte(source[i:], '\n'); offset >= 0 {
				i += offset
				tokenStart = true
				continue
			}
			break
		}
		switch ch {
		case '"', '\'':
			if tokenStart {
				quote = ch
			}
		case '[', '{':
			if tokenStart || len(stack) > 0 {
				stack = append(stack, ch)
			}
		case ']', '}':
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
		tokenStart = strings.ContainsRune(" \t\r\n:,[{", rune(ch))
	}
	code, message := "", ""
	if quote != 0 {
		code, message = "MISSING_CHAR", fmt.Sprintf("Missing closing %cquote", quote)
	} else if len(stack) > 0 {
		code = "BAD_INDENT"
		if stack[len(stack)-1] == '[' {
			message = "Flow sequence in block collection must be sufficiently indented and end with a ]"
		} else {
			message = "Flow map in block collection must be sufficiently indented and end with a }"
		}
	}
	if code == "" {
		return nil
	}
	lines := strings.Split(source, "\n")
	line := len(lines)
	column := len(utf16.Encode([]rune(lines[line-1]))) + 1
	context := lines[line-1]
	if context == "" && line > 1 {
		context = lines[line-2] + "\n"
	}
	return &Issue{code, line, column, fmt.Sprintf("%s at line %d, column %d:\n\n%s\n%s^\n", message, line, column, context, strings.Repeat(" ", column-1))}
}

var unknownAlias = regexp.MustCompile(`unknown anchor '(.+)' referenced$`)

// UnknownAlias returns the legacy alias diagnostic for a recognized parser
// error, or an empty string for other failures.
func UnknownAlias(err error) string {
	if match := unknownAlias.FindStringSubmatch(err.Error()); len(match) == 2 {
		return "Unresolved alias (the anchor must be set before the alias): " + match[1]
	}
	return ""
}

// At formats a source position reported by yaml.v3. The legacy YAML parser
// counts UTF-16 columns and includes the preceding line when the position
// follows only indentation on the current line.
func At(source, message string, line, column int) string {
	lines := strings.Split(source, "\n")
	if line < 1 || line > len(lines) {
		return message
	}
	current := strings.TrimSuffix(lines[line-1], "\r")
	runes := []rune(current)
	offset := max(0, min(column-1, len(runes)))
	prefix := string(runes[:offset])
	column = len(utf16.Encode([]rune(prefix))) + 1
	context := current
	if line > 1 && strings.TrimSpace(prefix) == "" {
		context = lines[line-2] + "\n" + current
	}
	return fmt.Sprintf("%s at line %d, column %d:\n\n%s\n%s^\n", message, line, column, context, strings.Repeat(" ", column-1))
}

var mappingErrorLine = regexp.MustCompile(`yaml: line ([0-9]+): mapping values are not allowed in this context$`)

// CompactMapping recognizes yaml.v3's failure on an over-indented block
// mapping following an inline plain value. The legacy parser reports the
// start of the preceding value as the erroneous nested mapping.
func CompactMapping(source string, err error) string {
	match := mappingErrorLine.FindStringSubmatch(err.Error())
	if len(match) != 2 {
		return ""
	}
	line, _ := strconv.Atoi(match[1])
	lines := strings.Split(source, "\n")
	if line < 2 || line > len(lines) {
		return ""
	}
	current := strings.TrimSuffix(lines[line-1], "\r")
	currentKey, _ := mappingOffsets(current)
	if currentKey < 0 {
		return ""
	}
	for previous := line - 2; previous >= 0; previous-- {
		text := strings.TrimSuffix(lines[previous], "\r")
		if strings.TrimSpace(text) == "" {
			continue
		}
		key, value := mappingOffsets(text)
		if key < 0 || value < 0 || currentKey <= key {
			return ""
		}
		// Quoted, flow, block and decorated values have other parsing
		// rules; leave their parser diagnostics undisturbed.
		if strings.ContainsRune("'\"[{|>&*!#", rune(text[value])) {
			return ""
		}
		column := utf8.RuneCountInString(text[:value]) + 1
		return At(source, "Nested mappings are not allowed in compact mappings", previous+1, column)
	}
	return ""
}

// mappingOffsets identifies a mapping key and its same-line value. It only
// handles the block simple-key forms needed to locate this parser failure.
func mappingOffsets(line string) (key, value int) {
	key = len(line) - len(strings.TrimLeft(line, " "))
	if key+1 < len(line) && line[key] == '-' && line[key+1] == ' ' {
		key++
		key += len(line[key:]) - len(strings.TrimLeft(line[key:], " "))
	}
	if key == len(line) || line[key] == '#' {
		return -1, -1
	}
	var quote byte
	for i := key; i < len(line); i++ {
		ch := line[i]
		if quote != 0 {
			if quote == '"' && ch == '\\' {
				i++
				continue
			}
			if ch == quote {
				if quote == '\'' && i+1 < len(line) && line[i+1] == quote {
					i++
				} else {
					quote = 0
				}
			}
			continue
		}
		if i == key && (ch == '"' || ch == '\'') {
			quote = ch
			continue
		}
		if ch == ':' && (i+1 == len(line) || line[i+1] == ' ' || line[i+1] == '\t') {
			value = i + 1
			value += len(line[value:]) - len(strings.TrimLeft(line[value:], " \t"))
			if value == len(line) {
				value = -1
			}
			return key, value
		}
	}
	return -1, -1
}
