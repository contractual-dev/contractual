// SPDX-License-Identifier: Apache-2.0

package presentation

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/contractual-dev/contractual/native/packages/types"
)

// JSON serializes a CLI result without escaping HTML characters. The string
// returned is ready to print as one JSON value on standard output.
func JSON(value any, pretty bool) (string, error) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	if pretty {
		encoder.SetIndent("", "  ")
	}
	if err := encoder.Encode(value); err != nil {
		return "", err
	}
	return jsJSONSeparators(strings.TrimSuffix(buffer.String(), "\n")), nil
}

// JSON.stringify emits these two valid Unicode characters literally, while
// encoding/json escapes them regardless of SetEscapeHTML. Respect escaped
// backslashes so a literal string containing \u2028 stays unchanged.
func jsJSONSeparators(value string) string {
	if !strings.Contains(value, "\\u202") {
		return value
	}
	var output strings.Builder
	for i := 0; i < len(value); {
		if value[i] == '\\' && i+1 < len(value) {
			if strings.HasPrefix(value[i:], "\\u2028") {
				output.WriteRune('\u2028')
				i += 6
				continue
			}
			if strings.HasPrefix(value[i:], "\\u2029") {
				output.WriteRune('\u2029')
				i += 6
				continue
			}
			output.WriteString(value[i : i+2])
			i += 2
			continue
		}
		output.WriteByte(value[i])
		i++
	}
	return output.String()
}

// FormatDiffText prints the summary and changes for each contract.
func (o Output) FormatDiffText(results []types.DiffResult, verbose bool) {
	if len(results) == 0 {
		o.Println(o.Dim("No contracts to diff."))
		return
	}
	for _, result := range results {
		if len(result.Changes) == 0 {
			o.Println(o.Cyan(result.Contract) + ": " + o.Dim("no changes"))
			o.Println()
			continue
		}

		parts := make([]string, 0, 4)
		for _, count := range []struct {
			number int
			label  string
		}{
			{result.Summary.Breaking, "breaking"},
			{result.Summary.NonBreaking, "non-breaking"},
			{result.Summary.Patch, "patch"},
			{result.Summary.Unknown, "unknown"},
		} {
			if count.number > 0 {
				parts = append(parts, fmt.Sprintf("%d %s", count.number, count.label))
			}
		}
		bump := string(result.SuggestedBump)
		switch result.SuggestedBump {
		case types.SuggestedBumpMajor:
			bump = o.Red(bump)
		case types.SuggestedBumpMinor:
			bump = o.Yellow(bump)
		default:
			bump = o.Green(bump)
		}
		o.Println(fmt.Sprintf("%s: %d change(s) (%s) — suggested bump: %s",
			o.Cyan(result.Contract), len(result.Changes), strings.Join(parts, ", "), bump))
		o.Println()
		for _, change := range result.Changes {
			o.Println("  " + o.diffSeverityLabel(change.Severity) + " " + change.Message)
			if verbose && change.Path != "" {
				o.Println(strings.Repeat(" ", 14) + "path: " + o.Dim(change.Path))
			}
		}
		o.Println()
	}
}

func (o Output) diffSeverityLabel(severity types.ChangeSeverity) string {
	switch severity {
	case types.SeverityBreaking:
		return o.Red(o.Bold(padEnd("BREAKING", 12)))
	case types.SeverityNonBreaking:
		return o.Yellow("non-breaking")
	case types.SeverityPatch:
		return o.Green(padEnd("patch", 12))
	default:
		return o.Gray(padEnd(string(severity), 12))
	}
}

// A result entry has the original DiffResult fields except the contract name,
// which is used as the key in the command's JSON output.
type diffEntry struct {
	Changes       types.Array[types.Change] `json:"changes"`
	Summary       types.DiffSummary         `json:"summary"`
	SuggestedBump types.SuggestedBump       `json:"suggestedBump"`
}

type orderedDiffContracts []types.DiffResult

func (contracts orderedDiffContracts) MarshalJSON() ([]byte, error) {
	// Contract names are valid config identifiers (starting with a letter).
	// Preserve the order in which contracts were encountered, keeping the
	// latest result for a duplicate name, as JSON.stringify(object) does.
	names := make([]string, 0, len(contracts))
	byName := make(map[string]diffEntry, len(contracts))
	for _, result := range contracts {
		if _, exists := byName[result.Contract]; !exists {
			names = append(names, result.Contract)
		}
		byName[result.Contract] = diffEntry{
			Changes: result.Changes, Summary: result.Summary, SuggestedBump: result.SuggestedBump,
		}
	}
	var buffer bytes.Buffer
	buffer.WriteByte('{')
	for i, name := range names {
		if i > 0 {
			buffer.WriteByte(',')
		}
		key, err := JSON(name, false)
		if err != nil {
			return nil, err
		}
		value, err := JSON(byName[name], false)
		if err != nil {
			return nil, err
		}
		buffer.WriteString(key)
		buffer.WriteByte(':')
		buffer.WriteString(value)
	}
	buffer.WriteByte('}')
	return buffer.Bytes(), nil
}

// FormatDiffJSON preserves the legacy command envelope and contract ordering.
func FormatDiffJSON(results []types.DiffResult) (string, error) {
	return JSON(struct {
		Contracts orderedDiffContracts `json:"contracts"`
	}{Contracts: results}, true)
}

// FilterBySeverity filters each contract independently and recalculates the
// summary and suggested bump using only the visible changes.
func FilterBySeverity(results []types.DiffResult, severity string) []types.DiffResult {
	if severity == "all" {
		return results
	}
	filtered := make([]types.DiffResult, 0, len(results))
	for _, result := range results {
		changes := result.Changes
		result.Changes = make(types.Array[types.Change], 0)
		result.Summary = types.DiffSummary{}
		result.SuggestedBump = types.SuggestedBumpNone
		for _, change := range changes {
			if string(change.Severity) != severity {
				continue
			}
			result.Changes = append(result.Changes, change)
			switch change.Severity {
			case types.SeverityBreaking:
				result.Summary.Breaking++
				result.SuggestedBump = types.SuggestedBumpMajor
			case types.SeverityNonBreaking:
				result.Summary.NonBreaking++
				if result.SuggestedBump != types.SuggestedBumpMajor {
					result.SuggestedBump = types.SuggestedBumpMinor
				}
			case types.SeverityPatch:
				result.Summary.Patch++
				if result.SuggestedBump == types.SuggestedBumpNone {
					result.SuggestedBump = types.SuggestedBumpPatch
				}
			case types.SeverityUnknown:
				result.Summary.Unknown++
			}
		}
		filtered = append(filtered, result)
	}
	return filtered
}
