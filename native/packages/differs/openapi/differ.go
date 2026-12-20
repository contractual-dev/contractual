// SPDX-License-Identifier: Apache-2.0

// Package openapi compares resolved or file-backed OpenAPI 3.0 and 3.1 specs.
package openapi

import (
	"regexp"
	"strings"

	"github.com/contractual-dev/contractual/native/packages/differs/core"
	"github.com/contractual-dev/contractual/native/packages/types"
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
	if change.EnumConstraintEquivalent.Or(false) {
		return types.SeverityNonBreaking
	}
	// A oneOf branch change can introduce overlap, so both directions of
	// enum changes are conservatively breaking.
	if strings.HasPrefix(string(change.Type), "enum-") && oneOfPath.MatchString(change.Path) {
		return types.SeverityBreaking
	}
	if change.SchemaDirection.Or("") == types.SchemaDirectionOutput {
		switch change.Type {
		case types.ChangeTypeEnumValueRemoved:
			// Replacing a const can introduce a disjoint value, including null.
			if strings.HasSuffix(change.Path, "/const") && change.NewValue.IsSet() {
				return types.SeverityBreaking
			}
			return types.SeverityNonBreaking
		case types.ChangeTypeEnumValueAdded, types.ChangeTypeEnumRemoved, types.ChangeTypeRequiredRemoved:
			return types.SeverityBreaking
		case types.ChangeTypeEnumAdded, types.ChangeTypeRequiredAdded:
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
