// SPDX-License-Identifier: Apache-2.0

package core

import (
	"strings"

	"github.com/contractual-dev/contractual/packages/types"
)

// ClassificationSets groups the shared category mapping by severity.
// Treat this exported collection as read-only.
var ClassificationSets = groupClassificationSets()

type SeveritySets struct {
	Breaking    map[ChangeType]bool
	NonBreaking map[ChangeType]bool
	Patch       map[ChangeType]bool
	Unknown     map[ChangeType]bool
}

func groupClassificationSets() SeveritySets {
	sets := SeveritySets{map[ChangeType]bool{}, map[ChangeType]bool{}, map[ChangeType]bool{}, map[ChangeType]bool{}}
	for category, severity := range ChangeTypeSeverity {
		switch severity {
		case types.SeverityBreaking:
			sets.Breaking[category] = true
		case types.SeverityNonBreaking:
			sets.NonBreaking[category] = true
		case types.SeverityPatch:
			sets.Patch[category] = true
		case types.SeverityUnknown:
			sets.Unknown[category] = true
		}
	}
	return sets
}

func Classify(change RawChange) ChangeSeverity {
	if change.InCappedContains && change.Type == types.ChangeTypeTypeWidened {
		return types.SeverityBreaking
	}
	if change.EnumConstraintEquivalent.Or(false) {
		return types.SeverityNonBreaking
	}
	if severity, ok := ChangeTypeSeverity[change.Type]; ok {
		return severity
	}
	return types.SeverityUnknown
}

func ClassifyPropertyAdded(change RawChange, newSchema any) ChangeSeverity {
	if change.Type != types.ChangeTypePropertyAdded {
		return Classify(change)
	}
	segments := strings.Split(change.Path, "/")
	n := len(segments)
	if n < 3 || segments[n-2] != "properties" || segments[n-1] == "" {
		return types.SeverityNonBreaking
	}
	name := DecodeJSONPointerSegment(segments[n-1])
	parent, ok := AsObject(newSchema)
	if !ok {
		return types.SeverityNonBreaking
	}
	for _, segment := range segments[:n-2] {
		if segment == "" {
			continue
		}
		parent, ok = AsObject(parent.Get(DecodeJSONPointerSegment(segment)))
		if !ok {
			return types.SeverityNonBreaking
		}
	}
	required, _ := AsArray(parent.Get("required"))
	if includes(required, name, StrictEqual) {
		return types.SeverityBreaking
	}
	return types.SeverityNonBreaking
}

// ClassifyAll returns the severities keyed by input change identity. Pass a
// schema to enable the property-addition context check.
func ClassifyAll(changes []RawChange, newSchema ...any) map[*RawChange]ChangeSeverity {
	result := make(map[*RawChange]ChangeSeverity, len(changes))
	for i := range changes {
		change := &changes[i]
		if len(newSchema) > 0 && newSchema[0] != Undefined && change.Type == types.ChangeTypePropertyAdded {
			result[change] = ClassifyPropertyAdded(*change, newSchema[0])
		} else {
			result[change] = Classify(*change)
		}
	}
	return result
}

func GetChangeMessage(change RawChange, severity ChangeSeverity) string {
	label := "Unknown"
	switch severity {
	case types.SeverityBreaking:
		label = "BREAKING"
	case types.SeverityNonBreaking:
		label = "Non-breaking"
	case types.SeverityPatch:
		label = "Patch"
	}
	words := strings.Split(string(change.Type), "-")
	for i, word := range words {
		if len(word) > 0 {
			words[i] = strings.ToUpper(word[:1]) + word[1:]
		}
	}
	return "[" + label + "] " + strings.Join(words, " ") + " at " + change.Path
}
