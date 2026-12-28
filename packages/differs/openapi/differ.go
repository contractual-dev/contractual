// SPDX-License-Identifier: Apache-2.0

// Package openapi compares resolved or file-backed OpenAPI 3.0 and 3.1 specs.
package openapi

import (
	"regexp"
	"strings"

	"github.com/contractual-dev/contractual/packages/differs/core"
	"github.com/contractual-dev/contractual/packages/types"
)

var oneOfPath = regexp.MustCompile(`/oneOf/[0-9]+/`)

// DiffOpenAPIObjects compares two fully resolved OpenAPI documents.
func DiffOpenAPIObjects(oldSpec, newSpec *core.Object) types.DiffResult {
	oldVersion, _ := oldSpec.Get("openapi").(string)
	newVersion, _ := newSpec.Get("openapi").(string)
	oldUsesNullable := strings.HasPrefix(oldVersion, "3.0.")
	newUsesNullable := strings.HasPrefix(newVersion, "3.0.")
	supportedDocumentDialects := (!oldSpec.Has("jsonSchemaDialect") || supportedDialect(oldSpec.Get("jsonSchemaDialect"))) &&
		(!newSpec.Has("jsonSchemaDialect") || supportedDialect(newSpec.Get("jsonSchemaDialect")))
	bothOpenAPI31 := strings.HasPrefix(oldVersion, "3.1.") && strings.HasPrefix(newVersion, "3.1.")
	return core.AssembleResult(DiffStructural(oldSpec, newSpec), newSpec, core.AssembleOptions{
		ClassifyFn: func(change types.RawChange, schema any) types.ChangeSeverity {
			return classifyOpenAPIChange(change, schema, oldUsesNullable, newUsesNullable, supportedDocumentDialects, bothOpenAPI31)
		},
	})
}

func classifyOpenAPIChange(change types.RawChange, newSpec any, oldUsesNullable, newUsesNullable, supportedDocumentDialects, bothOpenAPI31 bool) types.ChangeSeverity {
	switch change.Type {
	case types.ChangeTypeMediaSchemaAdded, types.ChangeTypeMediaSchemaRemoved, types.ChangeTypeMediaSchemaChanged:
		// An omitted schema places no constraint on a representation. An
		// explicit false accepts no payloads. Compare accepted requests and
		// guaranteed responses in opposite directions.
		old := assertions(change.OldValue.Or(true), oldUsesNullable)
		next := assertions(change.NewValue.Or(true), newUsesNullable)
		if unconstrained(old) && unconstrained(next) {
			return types.SeverityPatch
		}
		if change.SchemaDirection.Or("") == types.SchemaDirectionOutput {
			old, next = next, old
		}
		if old == false || unconstrained(next) {
			return types.SeverityNonBreaking
		}
		return types.SeverityBreaking
	}
	if change.EnumConstraintEquivalent.Or(false) {
		return types.SeverityNonBreaking
	}
	// A value must match exactly one branch. Adding or removing a type
	// or enum value can make a previously overlapping value valid or vice versa.
	typeSetChanged := change.Type == types.ChangeTypeTypeWidened || change.Type == types.ChangeTypeTypeNarrowed
	if change.InCappedContains {
		// A bound changes how many items match. Either direction can cross
		// maxContains, even if the predicate alone is more permissive.
		switch change.Type {
		case types.ChangeTypeTypeWidened, types.ChangeTypeTypeNarrowed,
			types.ChangeTypeConstraintTightened, types.ChangeTypeConstraintLoosened,
			types.ChangeTypeMinItemsIncreased, types.ChangeTypeMaxItemsDecreased:
			return types.SeverityBreaking
		}
	}
	if (typeSetChanged || strings.HasPrefix(string(change.Type), "enum-")) && oneOfPath.MatchString(change.Path) {
		return types.SeverityBreaking
	}
	// Responses must stay within the types existing clients accept.
	// Request schemas retain the core input compatibility rules.
	if change.SchemaDirection.Or("") == types.SchemaDirectionOutput {
		switch change.Type {
		case types.ChangeTypeConstraintLoosened:
			return types.SeverityBreaking
		case types.ChangeTypeConstraintTightened, types.ChangeTypeMinItemsIncreased, types.ChangeTypeMaxItemsDecreased:
			// Only ordered bounds prove a narrower result. The shared walker
			// also calls incomparable edits (for example a new regex) tighter.
			key := change.Path[strings.LastIndexByte(change.Path, '/')+1:]
			bound := core.ConstraintDirectionByKey[key]
			if (bound == core.DirectionMin || bound == core.DirectionMax) && !oneOfPath.MatchString(change.Path) {
				if _, numeric := core.AsNumber(change.NewValue.Or(nil)); numeric {
					return types.SeverityNonBreaking
				}
			}
			return types.SeverityBreaking
		case types.ChangeTypeEnumValueRemoved:
			// Replacing a const can introduce a disjoint value, including null.
			if strings.HasSuffix(change.Path, "/const") && change.NewValue.IsSet() {
				return types.SeverityBreaking
			}
			return types.SeverityNonBreaking
		case types.ChangeTypeTypeWidened, types.ChangeTypeEnumValueAdded, types.ChangeTypeEnumRemoved, types.ChangeTypeRequiredRemoved:
			return types.SeverityBreaking
		case types.ChangeTypeTypeNarrowed, types.ChangeTypeEnumAdded, types.ChangeTypeRequiredAdded:
			return types.SeverityNonBreaking
		}
	}
	if change.Type == types.ChangeTypePropertyAdded {
		if change.PropertyAddition.IsSet() {
			return classifyPropertyAddition(change, oldUsesNullable, newUsesNullable, supportedDocumentDialects, bothOpenAPI31)
		}
		return core.ClassifyPropertyAdded(change, newSpec)
	}
	return core.Classify(change)
}
