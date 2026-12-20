// SPDX-License-Identifier: Apache-2.0

package changesets

import (
	"fmt"
	"strings"
	"unicode/utf16"
)

// incompleteYAML recognizes common end-of-input errors for which yaml.v3 and
// the legacy parser use different error codes. It is called after a parser
// failure, so it does not decide whether an otherwise valid document is valid.
func incompleteYAML(source string) (*yamlIssue, string) {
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
		return nil, ""
	}
	lines := strings.Split(source, "\n")
	line := len(lines)
	column := len(utf16.Encode([]rune(lines[line-1]))) + 1
	context := lines[line-1]
	if context == "" && line > 1 {
		context = lines[line-2] + "\n"
	}
	return &yamlIssue{code, line, column}, fmt.Sprintf("%s at line %d, column %d:\n\n%s\n%s^\n", message, line, column, context, strings.Repeat(" ", column-1))
}
