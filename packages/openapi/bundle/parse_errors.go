// SPDX-License-Identifier: Apache-2.0

package bundle

import (
	"errors"
	"fmt"
	"strings"

	yaml "github.com/pb33f/go-yaml"
)

type duplicateKeyError struct {
	key          string
	line, column int
}

func (e *duplicateKeyError) Error() string {
	return fmt.Sprintf("duplicated mapping key %q at line %d", e.key, e.line)
}

type parseDiagnosticError struct {
	message string
	cause   error
}

func (e *parseDiagnosticError) Error() string { return e.message }
func (e *parseDiagnosticError) Unwrap() error { return e.cause }

// FormatParseError renders known YAML parser failures using the pinned Redocly
// diagnostic wording and source coordinates. It retains the original cause
// for callers that need to inspect parser marks or classify the failure.
// The supplied bytes are the loaded source, including remote documents.
func FormatParseError(source string, data []byte, err error) error {
	if err == nil {
		return nil
	}
	var formatted *parseDiagnosticError
	if errors.As(err, &formatted) {
		return err
	}
	var duplicate *duplicateKeyError
	if errors.As(err, &duplicate) {
		return &parseDiagnosticError{message: fmt.Sprintf("duplicated mapping key in %q (%d:%d)", source, duplicate.line, duplicate.column), cause: err}
	}
	var parseErr *yaml.LoadError
	if !errors.As(err, &parseErr) {
		return err
	}
	line, column := parseErr.Mark.Line, parseErr.Mark.Column
	message := parseErr.Message
	switch {
	case strings.Contains(parseErr.ContextMsg, "flow") && strings.Contains(message, "did not find expected"):
		atEnd := parseErr.Mark.Index >= len(data)
		switch {
		case atEnd && len(data) > 0 && data[len(data)-1] != '\n':
			message = "unexpected end of the stream within a flow collection"
		case atEnd || message == "did not find expected node content":
			message = "deficient indentation"
		default:
			message = "missed comma between flow collection entries"
		}
	case strings.Contains(message, "did not find expected key"), strings.Contains(message, "mapping values are not allowed in this context"):
		message = "bad indentation of a mapping entry"
	}
	return &parseDiagnosticError{message: fmt.Sprintf("%s in %q (%d:%d)", message, source, line, column), cause: err}
}
