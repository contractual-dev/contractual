// SPDX-License-Identifier: Apache-2.0

package core

import "github.com/contractual-dev/contractual/native/packages/types"

type AssembleOptions struct {
	Contract   string
	ClassifyFn func(RawChange, any) ChangeSeverity
}

func AssembleResult(rawChanges []RawChange, resolvedNewSchema any, options ...AssembleOptions) DiffResult {
	var opts AssembleOptions
	if len(options) > 0 {
		opts = options[0]
	}
	classifier := opts.ClassifyFn
	if classifier == nil {
		classifier = ClassifyPropertyAdded
	}
	result := DiffResult{Contract: opts.Contract, Changes: make(types.Array[Change], 0, len(rawChanges)), SuggestedBump: types.SuggestedBumpNone}
	for _, raw := range rawChanges {
		severity := classifier(raw, resolvedNewSchema)
		result.Changes = append(result.Changes, Change{
			Path: raw.Path, Severity: severity, Category: string(raw.Type), Message: FormatChangeMessage(raw), OldValue: raw.OldValue, NewValue: raw.NewValue,
		})
		switch severity {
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
	}
	return result
}
