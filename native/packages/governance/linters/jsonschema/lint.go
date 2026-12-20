// SPDX-License-Identifier: Apache-2.0

package jsonschema

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"syscall"

	"github.com/contractual-dev/contractual/native/packages/differs/core"
	"github.com/contractual-dev/contractual/native/packages/types"
)

// JsonSchemaLintOptions uses the shared linter option map. The keys enabledRules
// and disabledRules accept string sets (or arrays of IDs). skipMetaValidation
// and skipStyleRules accept booleans.
type JsonSchemaLintOptions = types.LintOptions

// LintJsonSchema reads a JSON schema file, lints it, and appends a warning for an
// unrecognized draft URI. Read/parse errors are reported as lint diagnostics.
// A meta-validation exception, such as an unregistered draft, returns an error.
func LintJsonSchema(specPath string, options types.LintOptions) (types.LintResult, error) {
	result := types.LintResult{SpecPath: specPath}
	content, err := os.ReadFile(specPath)
	if err != nil {
		result.Errors = append(result.Errors, issue("/", "parse-error", failure, "Failed to read or parse schema: "+readErrorMessage(specPath, err)))
		return result, nil
	}
	schema, err := core.ParseJSON(content)
	if err != nil {
		result.Errors = append(result.Errors, issue("/", "parse-error", failure, "Failed to read or parse schema: "+parseErrorMessage(content, err)))
		return result, nil
	}

	result, err = LintJsonSchemaObject(schema, options)
	result.SpecPath = specPath
	if err != nil {
		return result, err
	}

	if schema == nil {
		return result, fmt.Errorf("Cannot read properties of null (reading '$schema')")
	}
	if object, ok := core.AsObject(schema); ok {
		if uri, ok := object.Get("$schema").(string); ok && uri != "" && !knownDraft(uri) {
			result.Warnings = append(result.Warnings, issue("/$schema", "unknown-draft", warning, "Unknown schema draft: "+uri+". Validation may be incomplete."))
		}
	}
	return result, nil
}

// LintJsonSchemaObject performs meta-validation followed by the style checks.
// Meta errors precede style errors, with warnings collected independently.
func LintJsonSchemaObject(schema SchemaNode, options types.LintOptions) (result types.LintResult, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			if exception, ok := recovered.(styleException); ok {
				result, err = types.LintResult{}, exception
			} else {
				panic(recovered)
			}
		}
	}()

	if skip, _ := options["skipMetaValidation"].(bool); !skip {
		issues, err := metaValidate(schema)
		if err != nil {
			return result, err
		}
		result.Errors = append(result.Errors, issues...)
	}
	if skip, _ := options["skipStyleRules"].(bool); !skip {
		for _, found := range RunLintRules(schema, ruleSet(options["enabledRules"]), ruleSet(options["disabledRules"])) {
			if found.Severity == failure {
				result.Errors = append(result.Errors, found)
			} else {
				result.Warnings = append(result.Warnings, found)
			}
		}
	}
	return result, nil
}

func ruleSet(value any) map[string]struct{} {
	if set, ok := value.(map[string]struct{}); ok {
		return set
	}
	if values, ok := core.AsArray(value); ok {
		set := make(map[string]struct{})
		for _, item := range values {
			if id, ok := item.(string); ok {
				set[id] = struct{}{}
			}
		}
		return set
	}
	return nil
}

var knownDraftPaths = map[string]struct{}{
	"/draft-04/schema":      {},
	"/draft-06/schema":      {},
	"/draft-07/schema":      {},
	"/draft/2019-09/schema": {},
	"/draft/2020-12/schema": {},
}

// knownDraft mirrors the HTTP(S) URL hostname and pathname check. Normalize
// special-URL slash and dot-segment syntax without ever resolving the URL.
func knownDraft(uri string) bool {
	uri = strings.TrimFunc(uri, func(r rune) bool { return r <= 0x20 })
	uri = strings.NewReplacer("\t", "", "\r", "", "\n", "").Replace(uri)
	scheme, rest, ok := strings.Cut(uri, ":")
	scheme = strings.ToLower(scheme)
	if !ok || scheme != "http" && scheme != "https" {
		return false
	}
	// WHATWG HTTP(S) parsing treats backslashes as slashes in the path/authority.
	i := strings.IndexAny(rest, "?#")
	if i < 0 {
		i = len(rest)
	}
	rest = strings.ReplaceAll(rest[:i], "\\", "/") + rest[i:]
	rest = strings.TrimLeft(rest, "/")
	// The official hostname is ASCII; the URL constructor also accepts
	// percent-encoded ASCII host bytes. Decode only the host, never the path.
	end := strings.IndexAny(rest, "/?#")
	if end < 0 {
		end = len(rest)
	}
	authority := rest[:end]
	userinfo := ""
	if i := strings.LastIndex(authority, "@"); i >= 0 {
		userinfo, authority = authority[:i+1], authority[i+1:]
	}
	hostname, port, hasPort := strings.Cut(authority, ":")
	host, err := url.PathUnescape(hostname)
	if err != nil || strings.ContainsAny(host, ":/\\?#@") {
		return false
	}
	if hasPort {
		host += ":" + port
	}
	u, err := url.Parse(scheme + "://" + userinfo + host + rest[end:])
	if err != nil || !strings.EqualFold(u.Hostname(), "json-schema.org") {
		return false
	}
	if port := u.Port(); port != "" {
		if n, err := strconv.ParseUint(port, 10, 16); err != nil || n > 65535 {
			return false
		}
	}

	path := u.EscapedPath()
	segments := strings.Split(path, "/")
	normalized := make([]string, 0, len(segments))
	for i, segment := range segments {
		dots := strings.ReplaceAll(strings.ToLower(segment), "%2e", ".")
		switch dots {
		case ".":
			if i == len(segments)-1 {
				normalized = append(normalized, "")
			}
		case "..":
			if len(normalized) > 1 {
				normalized = normalized[:len(normalized)-1]
			}
			if i == len(segments)-1 {
				normalized = append(normalized, "")
			}
		default:
			normalized = append(normalized, segment)
		}
	}
	_, known := knownDraftPaths[strings.Join(normalized, "/")]
	return known
}

func readErrorMessage(path string, err error) string {
	switch {
	case errors.Is(err, os.ErrNotExist):
		return "ENOENT: no such file or directory, open '" + path + "'"
	case errors.Is(err, os.ErrPermission):
		return "EACCES: permission denied, open '" + path + "'"
	case errors.Is(err, syscall.EISDIR):
		return "EISDIR: illegal operation on a directory, read"
	default:
		return err.Error()
	}
}
