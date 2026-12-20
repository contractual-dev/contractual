// SPDX-License-Identifier: Apache-2.0

package jsonschema

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/contractual-dev/contractual/native/packages/differs/core"
	"github.com/contractual-dev/contractual/native/packages/types"
)

// CompareSchemas compares two schemas and returns a Strands-compatible result.
// Use core.ParseJSON or core.NewObject to preserve authored property order.
func CompareSchemas(sourceSchema, targetSchema any, options ...CompareOptions) CompareResult {
	resolvedSource := core.ResolveRefs(sourceSchema).Schema
	resolvedTarget := core.ResolveRefs(targetSchema).Schema
	rawChanges := core.Walk(resolvedSource, resolvedTarget, "")

	traces := make(types.Array[StrandsTrace], 0, len(rawChanges))
	var summary types.DiffSummary
	for _, change := range rawChanges {
		severity := classifyChange(change, resolvedTarget)
		switch severity {
		case types.SeverityBreaking:
			summary.Breaking++
		case types.SeverityNonBreaking:
			summary.NonBreaking++
		case types.SeverityPatch:
			summary.Patch++
		case types.SeverityUnknown:
			summary.Unknown++
		}
		traces = append(traces, rawChangeToTrace(change, severity))
	}

	version := determineVersion(summary, len(traces))
	var newVersion *SemanticVersion
	if len(options) > 0 && options[0].CurrentVersion != "" {
		newVersion = computeNewVersion(options[0].CurrentVersion, version)
	}

	return CompareResult{
		Version:    version,
		Traces:     traces,
		NewVersion: newVersion,
	}
}

// CheckCompatibility returns incompatible if any trace is incompatible,
// unknown if there are unknown traces and compatible otherwise.
func CheckCompatibility(sourceSchema, targetSchema any) StrandsCompatibility {
	result := CompareSchemas(sourceSchema, targetSchema)
	compatibility := StrandsCompatible
	for _, trace := range result.Traces {
		switch trace.Compatibility {
		case StrandsIncompatible:
			return StrandsIncompatible
		case StrandsUnknown:
			compatibility = StrandsUnknown
		}
	}
	return compatibility
}

func classifyChange(change types.RawChange, newSchema any) types.ChangeSeverity {
	if change.Type == types.ChangeTypePropertyAdded {
		return core.ClassifyPropertyAdded(change, newSchema)
	}
	return core.Classify(change)
}

func rawChangeToTrace(change types.RawChange, severity types.ChangeSeverity) StrandsTrace {
	isAddition := strings.Contains(string(change.Type), "added") ||
		change.Type == types.ChangeTypeTypeWidened ||
		change.Type == types.ChangeTypeConstraintLoosened
	isRemoval := strings.Contains(string(change.Type), "removed") ||
		change.Type == types.ChangeTypeTypeNarrowed ||
		change.Type == types.ChangeTypeConstraintTightened

	leftPath, rightPath := change.Path, change.Path
	left, right := &leftPath, &rightPath
	if isAddition && !change.OldValue.IsSet() {
		left = nil
	}
	if isRemoval && !change.NewValue.IsSet() {
		right = nil
	}

	return StrandsTrace{
		Compatibility: severityToCompatibility(severity),
		Left:          left,
		Right:         right,
	}
}

func severityToCompatibility(severity types.ChangeSeverity) StrandsCompatibility {
	switch severity {
	case types.SeverityBreaking:
		return StrandsIncompatible
	case types.SeverityNonBreaking, types.SeverityPatch:
		return StrandsCompatible
	default:
		return StrandsUnknown
	}
}

func determineVersion(summary types.DiffSummary, traceCount int) *StrandsVersion {
	var version StrandsVersion
	switch {
	case traceCount == 0:
		version = StrandsEqual
	case summary.Breaking > 0:
		version = StrandsMajor
	case summary.NonBreaking > 0:
		version = StrandsMinor
	case summary.Unknown > 0:
		// Unknown changes preclude a bump when the only known changes are patch-level.
		return nil
	case summary.Patch > 0:
		version = StrandsPatch
	default:
		return nil
	}
	return &version
}

func computeNewVersion(currentVersion string, bumpLevel *StrandsVersion) *SemanticVersion {
	if bumpLevel == nil {
		return nil
	}
	parsed := parseVersion(currentVersion)
	if parsed == nil {
		return nil
	}

	switch *bumpLevel {
	case StrandsMajor:
		parsed.Major++
		parsed.Minor, parsed.Patch = 0, 0
	case StrandsMinor:
		parsed.Minor++
		parsed.Patch = 0
	case StrandsPatch:
		parsed.Patch++
	}
	parsed.Version = versionString(parsed.Major, parsed.Minor, parsed.Patch)
	return parsed
}

// The legacy Strands API parses a numeric prefix, allowing leading zeroes
// and ignoring any suffix. It intentionally differs from npm-semver parsing.
var versionPrefix = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)`)

func parseVersion(version string) *SemanticVersion {
	match := versionPrefix.FindStringSubmatch(strings.TrimPrefix(version, "v"))
	if match == nil {
		return nil
	}
	// ParseFloat returns infinity on overflow, matching JS parseInt's Number
	// result for very long digit strings.
	major, _ := strconv.ParseFloat(match[1], 64)
	minor, _ := strconv.ParseFloat(match[2], 64)
	patch, _ := strconv.ParseFloat(match[3], 64)
	return &SemanticVersion{
		Major:   major,
		Minor:   minor,
		Patch:   patch,
		Version: versionString(major, minor, patch),
	}
}

func versionString(major, minor, patch float64) string {
	return core.JSString(major) + "." + core.JSString(minor) + "." + core.JSString(patch)
}
