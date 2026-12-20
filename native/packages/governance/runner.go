// SPDX-License-Identifier: Apache-2.0

package governance

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"unicode"

	"github.com/contractual-dev/contractual/native/packages/types"
)

// ParseCustomLintOutput normalizes JSON output from lint tools, falling back
// to line-based parsing when the output is text or malformed JSON.
func ParseCustomLintOutput(output string) types.LintResult {
	trimmed := trimSpace(output)
	if parsed, ok := parseJSONOutput(trimmed); ok {
		return normalizeJSONLintOutput(parsed)
	}
	return parseLineLintOutput(trimmed)
}

// ParseCustomDiffOutput normalizes JSON output from diff tools, falling back
// to line-based parsing when the output is text or malformed JSON.
func ParseCustomDiffOutput(output string) types.DiffResult {
	trimmed := trimSpace(output)
	if parsed, ok := parseJSONOutput(trimmed); ok {
		return normalizeJSONDiffOutput(parsed)
	}
	return parseLineDiffOutput(trimmed)
}

func parseJSONOutput(output string) (any, bool) {
	if !strings.HasPrefix(output, "[") && !strings.HasPrefix(output, "{") {
		return nil, false
	}
	// Validate the entire input, as JSON.parse rejects trailing content.
	if !json.Valid([]byte(output)) {
		return nil, false
	}
	decoder := json.NewDecoder(strings.NewReader(output))
	decoder.UseNumber()
	var parsed any
	err := decoder.Decode(&parsed)
	return parsed, err == nil
}

func normalizeJSONLintOutput(parsed any) types.LintResult {
	result := types.LintResult{}
	addIssue := func(item any) {
		issue := normalizeIssue(item, types.LintSeverityError)
		if issue.Severity == types.LintSeverityError {
			result.Errors = append(result.Errors, issue)
		} else {
			result.Warnings = append(result.Warnings, issue)
		}
	}

	switch value := parsed.(type) {
	case []any:
		for _, item := range value {
			addIssue(item)
		}
	case map[string]any:
		// Explicit errors and warnings retain their original buckets even if
		// an individual item's severity differs.
		if errors, ok := value["errors"].([]any); ok {
			for _, item := range errors {
				result.Errors = append(result.Errors, normalizeIssue(item, types.LintSeverityError))
			}
		}
		if warnings, ok := value["warnings"].([]any); ok {
			for _, item := range warnings {
				result.Warnings = append(result.Warnings, normalizeIssue(item, types.LintSeverityWarning))
			}
		}
		if problems, ok := value["problems"].([]any); ok {
			for _, item := range problems {
				addIssue(item)
			}
		}
	}

	return result
}

func normalizeIssue(item any, defaultSeverity types.LintSeverity) types.LintIssue {
	obj, ok := asObject(item)
	if !ok {
		return types.LintIssue{Message: jsString(item), Severity: defaultSeverity}
	}

	issue := types.LintIssue{
		Path:     jsString(coalesce(obj, "", "path", "location", "pointer", "instancePath")),
		Message:  jsString(coalesce(obj, "", "message", "text", "description", "msg")),
		Severity: normalizeSeverity(coalesce(obj, string(defaultSeverity), "severity", "level")),
	}
	if rule := coalesce(obj, nil, "rule", "ruleId", "code", "id"); jsTruthy(rule) {
		issue.Rule = types.Some(jsString(rule))
	}
	return issue
}

func normalizeSeverity(value any) types.LintSeverity {
	switch v := value.(type) {
	case json.Number:
		if jsNumber(v) <= 1 {
			return types.LintSeverityError
		}
	case string:
		switch strings.ToLower(v) {
		case "error", "err", "fatal":
			return types.LintSeverityError
		}
	}
	return types.LintSeverityWarning
}

func parseLineLintOutput(output string) types.LintResult {
	result := types.LintResult{}
	for _, line := range strings.Split(output, "\n") {
		message := trimSpace(line)
		if message == "" {
			continue
		}
		lower := strings.ToLower(line)
		isError := strings.Contains(lower, "error") || strings.Contains(lower, "[err]") || strings.HasPrefix(lower, "e ")
		isWarning := strings.Contains(lower, "warning") || strings.Contains(lower, "[warn]") || strings.HasPrefix(lower, "w ")
		if isError {
			result.Errors = append(result.Errors, types.LintIssue{Message: message, Severity: types.LintSeverityError})
		} else if isWarning || strings.Contains(line, ":") {
			result.Warnings = append(result.Warnings, types.LintIssue{Message: message, Severity: types.LintSeverityWarning})
		}
	}
	return result
}

func normalizeJSONDiffOutput(parsed any) types.DiffResult {
	var changes types.Array[types.Change]
	var items []any
	switch value := parsed.(type) {
	case []any:
		items = value
	case map[string]any:
		items, _ = coalesce(value, nil, "changes", "items", "differences").([]any)
	}
	for _, item := range items {
		changes = append(changes, normalizeChange(item))
	}
	return summarizeDiff(changes)
}

func normalizeChange(item any) types.Change {
	change := types.Change{Severity: types.SeverityUnknown, Category: string(types.ChangeTypeUnknownChange)}
	obj, ok := asObject(item)
	if !ok {
		change.Message = jsString(item)
		return change
	}

	change.Path = jsString(coalesce(obj, "", "path", "location", "pointer"))
	change.Message = jsString(coalesce(obj, "", "message", "text", "description"))
	change.Category = jsString(coalesce(obj, string(types.ChangeTypeUnknownChange), "category", "code", "id"))

	if severity := obj["severity"]; jsTruthy(severity) {
		switch strings.ToLower(jsString(severity)) {
		case "breaking", "major":
			change.Severity = types.SeverityBreaking
		case "non-breaking", "minor":
			change.Severity = types.SeverityNonBreaking
		case "patch":
			change.Severity = types.SeverityPatch
		}
	} else if level, ok := obj["level"]; ok {
		switch jsNumber(level) {
		case 3:
			change.Severity = types.SeverityBreaking
		case 2:
			change.Severity = types.SeverityNonBreaking
		case 1:
			change.Severity = types.SeverityPatch
		}
	} else if obj["breaking"] == true {
		change.Severity = types.SeverityBreaking
	}

	change.OldValue = changeValue(obj, "oldValue", "old", "from")
	change.NewValue = changeValue(obj, "newValue", "new", "to")
	return change
}

// Nullish coalescing skips null values except for the final operand, where an
// explicit null remains distinct from a missing (undefined) property.
func changeValue(obj map[string]any, first, second, last string) types.Optional[any] {
	if value := coalesce(obj, nil, first, second); value != nil {
		return types.Some(jsonValue(value))
	}
	if value, ok := obj[last]; ok {
		return types.Some(jsonValue(value))
	}
	return types.Optional[any]{}
}

func parseLineDiffOutput(output string) types.DiffResult {
	var changes types.Array[types.Change]
	for _, line := range strings.Split(output, "\n") {
		message := trimSpace(line)
		if message == "" {
			continue
		}
		lower := strings.ToLower(line)
		severity := types.SeverityUnknown
		if strings.Contains(lower, "breaking") || strings.Contains(lower, "removed") || strings.Contains(lower, "major") {
			severity = types.SeverityBreaking
		}
		changes = append(changes, types.Change{
			Message:  message,
			Severity: severity,
			Category: string(types.ChangeTypeUnknownChange),
		})
	}
	return summarizeDiff(changes)
}

func summarizeDiff(changes types.Array[types.Change]) types.DiffResult {
	result := types.DiffResult{Changes: changes}
	for _, change := range changes {
		switch change.Severity {
		case types.SeverityBreaking:
			result.Summary.Breaking++
		case types.SeverityNonBreaking:
			result.Summary.NonBreaking++
		case types.SeverityPatch:
			result.Summary.Patch++
		case types.SeverityUnknown:
			result.Summary.Unknown++
		}
	}
	switch {
	case result.Summary.Breaking > 0:
		result.SuggestedBump = types.SuggestedBumpMajor
	case result.Summary.NonBreaking > 0:
		result.SuggestedBump = types.SuggestedBumpMinor
	case result.Summary.Patch > 0:
		result.SuggestedBump = types.SuggestedBumpPatch
	default:
		result.SuggestedBump = types.SuggestedBumpNone
	}
	return result
}

// Arrays also have typeof "object" in the legacy normalizer. They lack the
// named fields being read and therefore produce the default object fields.
func asObject(value any) (map[string]any, bool) {
	switch v := value.(type) {
	case map[string]any:
		return v, true
	case []any:
		return nil, true
	default:
		return nil, false
	}
}

func coalesce(obj map[string]any, fallback any, keys ...string) any {
	for _, key := range keys {
		if value := obj[key]; value != nil {
			return value
		}
	}
	return fallback
}

// Match the JavaScript truthiness rules used by the normalizers.
func jsTruthy(value any) bool {
	switch v := value.(type) {
	case nil:
		return false
	case bool:
		return v
	case string:
		return v != ""
	case json.Number:
		return jsNumber(v) != 0
	default:
		return true
	}
}

func jsString(value any) string {
	switch v := value.(type) {
	case nil:
		return "null"
	case string:
		return v
	case bool:
		return strconv.FormatBool(v)
	case json.Number:
		number := jsNumber(v)
		if math.IsInf(number, 1) {
			return "Infinity"
		}
		if math.IsInf(number, -1) {
			return "-Infinity"
		}
		if number == 0 {
			return "0"
		}
		// JSON's float64 serialization uses the same decimal/exponent
		// thresholds as JavaScript Number.toString.
		data, _ := json.Marshal(number)
		return string(data)
	case []any:
		parts := make([]string, len(v))
		for i, item := range v {
			if item != nil {
				parts[i] = jsString(item)
			}
		}
		return strings.Join(parts, ",")
	default:
		return "[object Object]"
	}
}

// Convert values to JavaScript numbers for the oasdiff level comparison.
func jsNumber(value any) float64 {
	switch v := value.(type) {
	case json.Number:
		number, _ := strconv.ParseFloat(string(v), 64)
		return number
	case nil:
		return 0
	case bool:
		if v {
			return 1
		}
		return 0
	case []any:
		return jsNumber(jsString(v))
	case string:
		v = trimSpace(v)
		if v == "" {
			return 0
		}
		if strings.Contains(v, "_") {
			return math.NaN()
		}
		if len(v) > 2 && v[0] == '0' && strings.ContainsAny(v[1:2], "xXbBoO") {
			if number, err := strconv.ParseUint(v, 0, 64); err == nil {
				return float64(number)
			}
		}
		// ParseFloat also accepts Go-specific numeric forms (hex floats,
		// underscores); these are not JavaScript Number string syntax.
		if strings.ContainsAny(v, "xXpP") {
			return math.NaN()
		}
		if number, err := strconv.ParseFloat(v, 64); err == nil {
			return number
		}
	}
	return math.NaN()
}

// JSON.parse uses IEEE-754 numbers; JSON.stringify emits null for infinities.
// Preserve those value semantics for custom diff old/new data.
func jsonValue(value any) any {
	switch v := value.(type) {
	case json.Number:
		number := jsNumber(v)
		if math.IsInf(number, 0) {
			return nil
		}
		if number == 0 {
			return float64(0)
		}
		return number
	case []any:
		for i, item := range v {
			v[i] = jsonValue(item)
		}
	case map[string]any:
		for key, item := range v {
			v[key] = jsonValue(item)
		}
	}
	return value
}

// String.trim recognizes the ECMAScript space characters, including a BOM
// and excluding U+0085, which Go's strings.TrimSpace treats as whitespace.
func trimSpace(value string) string {
	return strings.TrimFunc(value, func(r rune) bool {
		return unicode.Is(unicode.Zs, r) || strings.ContainsRune("\t\n\v\f\r\u2028\u2029\uFEFF", r)
	})
}
