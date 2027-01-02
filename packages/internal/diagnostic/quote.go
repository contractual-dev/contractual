// SPDX-License-Identifier: Apache-2.0

// Package diagnostic formats values for human-readable messages.
package diagnostic

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// Quote preserves the CLI's single quotes and literal Windows path separators
// when possible. Use a Go string literal when a delimiter or control needs escaping.
func Quote(value string) string {
	if strings.HasSuffix(value, "\\") {
		return strconv.Quote(value)
	}
	var quoted strings.Builder
	quoted.Grow(len(value) + 2)
	quoted.WriteByte('\'')
	for _, r := range value {
		if r == '\'' || r == utf8.RuneError || !strconv.IsPrint(r) {
			return strconv.Quote(value)
		}
		quoted.WriteRune(r)
	}
	quoted.WriteByte('\'')
	return quoted.String()
}
