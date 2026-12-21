// SPDX-License-Identifier: Apache-2.0

package core

import (
	"errors"
	"os"
	"syscall"
	"testing"
)

// These messages were captured through the legacy file APIs using Node v26.7.0.
func TestJSONParseError(t *testing.T) {
	cases := []struct {
		name, input, want string
	}{
		{"empty", "", "Unexpected end of JSON input"},
		{"whitespace", " \t\r\n", "Unexpected end of JSON input"},
		{"incomplete-value", "{\"type\":", "Unexpected end of JSON input"},
		{"trailing-comma", "{\"a\":1,}", "Expected double-quoted property name in JSON at position 7 (line 1 column 8)"},
		{"not-json", "not json", "Unexpected token 'o', \"not json\" is not valid JSON"},
		{"bad-unicode", "{\"a\":\"\\u12x4\"}", "Bad Unicode escape in JSON at position 10 (line 1 column 11)"},
		{"object-open", "{", "Expected property name or '}' in JSON at position 1 (line 1 column 2)"},
		{"object-key", "{bad}", "Expected property name or '}' in JSON at position 1 (line 1 column 2)"},
		{"colon-missing", "{\"a\"", "Expected ':' after property name in JSON at position 4 (line 1 column 5)"},
		{"object-close-missing", "{\"a\":1", "Expected ',' or '}' after property value in JSON at position 6 (line 1 column 7)"},
		{"object-trailing-comma-eof", "{\"a\":1,", "Expected double-quoted property name in JSON at position 7 (line 1 column 8)"},
		{"object-colon", "{\"a\" 1}", "Expected ':' after property name in JSON at position 5 (line 1 column 6)"},
		{"array-open", "[", "Unexpected end of JSON input"},
		{"array-close-missing", "[1", "Expected ',' or ']' after array element in JSON at position 2 (line 1 column 3)"},
		{"array-comma-eof", "[1,", "Unexpected end of JSON input"},
		{"array-trailing-comma", "[1,]", "Unexpected token ']', \"[1,]\" is not valid JSON"},
		{"array-delimiter", "[1 2]", "Expected ',' or ']' after array element in JSON at position 3 (line 1 column 4)"},
		{"string-open", "\"abc", "Unterminated string in JSON at position 4 (line 1 column 5)"},
		{"string-escape-eof", "\"abc\\", "Unexpected end of JSON input"},
		{"unicode-eof", "\"\\u12", "Bad Unicode escape in JSON at position 5 (line 1 column 6)"},
		{"bad-escape", "\"\\x\"", "Bad escaped character in JSON at position 2 (line 1 column 3)"},
		{"string-control", "\"a\nb\"", "Bad control character in string literal in JSON at position 2 (line 1 column 3)"},
		{"utf16-position", "{\"😀\":\"x\",\"a\":1,}", "Expected double-quoted property name in JSON at position 16 (line 1 column 17)"},
		{"crlf-position", "{\r\n  \"a\":1,\r\n}", "Expected double-quoted property name in JSON at position 13 (line 3 column 1)"},
		{"cr-position", "{\r\"a\":1,\r}", "Expected double-quoted property name in JSON at position 9 (line 3 column 1)"},
		{"line-ascii", "[1,\n?]", "Unexpected token '?', \"[1,\n?]\" is not valid JSON"},
		{"zero", "01", "Unexpected number in JSON at position 1 (line 1 column 2)"},
		{"zero-array", "[01]", "Unexpected number in JSON at position 2 (line 1 column 3)"},
		{"zero-object", "{\"a\":01}", "Unexpected number in JSON at position 6 (line 1 column 7)"},
		{"fraction-eof", "1.", "Unterminated fractional number in JSON at position 2 (line 1 column 3)"},
		{"fraction-invalid", "1.x", "Unterminated fractional number in JSON at position 2 (line 1 column 3)"},
		{"exponent-eof", "1e", "Exponent part is missing a number in JSON at position 2 (line 1 column 3)"},
		{"exponent-sign-eof", "1e+", "Exponent part is missing a number in JSON at position 3 (line 1 column 4)"},
		{"minus-eof", "-", "No number after minus sign in JSON at position 1 (line 1 column 2)"},
		{"minus-invalid", "-x", "No number after minus sign in JSON at position 1 (line 1 column 2)"},
		{"trailing-json", "null true", "Unexpected non-whitespace character after JSON at position 5 (line 1 column 6)"},
		{"trailing-nonwhite", "{}x", "Unexpected non-whitespace character after JSON at position 2 (line 1 column 3)"},
		{"undefined", "undefined", "\"undefined\" is not valid JSON"},
		{"nan", "NaN", "\"NaN\" is not valid JSON"},
		{"infinity", "Infinity", "\"Infinity\" is not valid JSON"},
		{"object-string", "[object Object]", "\"[object Object]\" is not valid JSON"},
		{"bom", "\ufeff{}", "Unexpected token '\ufeff', \"\ufeff{}\" is not valid JSON"},
		{"long-early", "x123456789012345678901234567890", "Unexpected token 'x', \"x123456789\"... is not valid JSON"},
		{"long-middle", "{\"12345678901234567890\":xx,\"rest\":\"more\"}", "Unexpected token 'x', ...\"34567890\":xx,\"rest\":\"... is not valid JSON"},
		{"long-late", "{\"12345678901234567890\":x}", "Unexpected token 'x', ...\"34567890\":x}\" is not valid JSON"},
		{"literal", "truX", "Unexpected token 'X', \"truX\" is not valid JSON"},
		{"literal-eof", "nul", "Unexpected end of JSON input"},
		{"bad-number-exponent", "1e+x", "Exponent part is missing a number in JSON at position 3 (line 1 column 4)"},
		{"bad-utf8", "\x7b\x22\x61\x22\x3a\xe2\x82\x7d", "Unexpected token '�', \"{\"a\":�}\" is not valid JSON"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, cause := ParseJSON([]byte(tc.input))
			if cause == nil {
				t.Fatal("expected a syntax error")
			}
			translated := JSONParseError([]byte(tc.input), cause)
			if got := translated.Error(); got != tc.want {
				t.Errorf("diagnostic = %q, want %q", got, tc.want)
			}
			if !errors.Is(translated, cause) {
				t.Errorf("wrapped error lost its cause: %v", translated)
			}
		})
	}
}

func TestJSONReadError(t *testing.T) {
	const path = "/schema/old.json"
	cases := []struct {
		cause error
		want  string
	}{
		{os.ErrNotExist, "ENOENT: no such file or directory, open '/schema/old.json'"},
		{os.ErrPermission, "EACCES: permission denied, open '/schema/old.json'"},
		{syscall.EISDIR, "EISDIR: illegal operation on a directory, read"},
		{syscall.ENOTDIR, "ENOTDIR: not a directory, open '/schema/old.json'"},
	}
	for _, tc := range cases {
		t.Run(tc.want, func(t *testing.T) {
			cause := &os.PathError{Op: "open", Path: path, Err: tc.cause}
			translated := JSONReadError(path, cause)
			if got := translated.Error(); got != tc.want {
				t.Errorf("diagnostic = %q, want %q", got, tc.want)
			}
			var pathError *os.PathError
			if !errors.Is(translated, tc.cause) || !errors.As(translated, &pathError) || pathError != cause {
				t.Errorf("wrapped error lost its cause: %v", translated)
			}
		})
	}
}

func TestJSONDiagnosticsFallback(t *testing.T) {
	cause := errors.New("native failure")
	for _, got := range []error{JSONReadError("schema.json", cause), JSONParseError([]byte("{}"), cause)} {
		if got.Error() != cause.Error() || !errors.Is(got, cause) {
			t.Errorf("fallback error = %v", got)
		}
	}
	if JSONReadError("schema.json", nil) != nil || JSONParseError(nil, nil) != nil {
		t.Error("nil failures must remain nil")
	}
}
