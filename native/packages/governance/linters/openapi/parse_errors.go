// SPDX-License-Identifier: Apache-2.0

package openapi

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/contractual-dev/contractual/native/packages/openapi/bundle"
	yaml "github.com/pb33f/go-yaml"
)

var duplicateMappingKey = regexp.MustCompile("^duplicated mapping key .+ at line ([0-9]+)$")

func parseMessage(source string, err error) string {
	var parseErr *yaml.LoadError
	if errors.As(err, &parseErr) {
		line, column := parseErr.Mark.Line, parseErr.Mark.Column
		message := parseErr.Message
		switch {
		case strings.Contains(parseErr.ContextMsg, "flow") && strings.Contains(message, "did not find expected"):
			data, readErr := os.ReadFile(source)
			atEnd := readErr == nil && parseErr.Mark.Index >= len(data)
			switch {
			case atEnd && len(data) > 0 && data[len(data)-1] != '\n':
				message = "unexpected end of the stream within a flow collection"
			case atEnd || message == "did not find expected node content":
				message = "deficient indentation"
			default:
				message = "missed comma between flow collection entries"
			}
		case strings.Contains(message, "did not find expected key"):
			message = "bad indentation of a mapping entry"
		}
		return fmt.Sprintf("%s in %q (%d:%d)", message, source, line, column)
	}
	if match := duplicateMappingKey.FindStringSubmatch(err.Error()); match != nil {
		line, _ := strconv.Atoi(match[1])
		column := 1
		if data, readErr := os.ReadFile(source); readErr == nil {
			lines := strings.Split(string(data), "\n")
			if line > 0 && line <= len(lines) {
				indent := lines[line-1]
				column = len(indent) - len(strings.TrimLeft(indent, " \t")) + 1
			}
		}
		return fmt.Sprintf("duplicated mapping key in %q (%d:%d)", source, line, column)
	}
	return err.Error()
}

func parseFileError(path string, err error) error {
	var referenceErr *bundle.ReferenceError
	if errors.As(err, &referenceErr) && referenceErr.Kind == bundle.ParseDocument {
		return errors.New(parseMessage(referenceErr.Source, referenceErr.Err))
	}
	if _, ok := err.(*yaml.LoadError); ok {
		absolute, absErr := filepath.Abs(path)
		if absErr == nil {
			path = absolute
		}
		return errors.New(parseMessage(path, err))
	}
	return err
}
