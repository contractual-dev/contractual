// SPDX-License-Identifier: Apache-2.0

package jsonschema

import (
	"fmt"
	"os"

	"github.com/contractual-dev/contractual/packages/differs/core"
	"github.com/contractual-dev/contractual/packages/types"
)

// DiffJSONSchema compares two schema files and reports classified changes and
// a suggested semantic version bump. The files are read before either is
// parsed to preserve the legacy order of error reporting.
func DiffJSONSchema(oldPath, newPath string) (types.DiffResult, error) {
	oldContent, err := os.ReadFile(oldPath)
	if err != nil {
		return types.DiffResult{}, fmt.Errorf("Failed to read old schema file \"%s\": %w", oldPath, core.JSONReadError(oldPath, err))
	}
	newContent, err := os.ReadFile(newPath)
	if err != nil {
		return types.DiffResult{}, fmt.Errorf("Failed to read new schema file \"%s\": %w", newPath, core.JSONReadError(newPath, err))
	}
	oldSchema, err := core.ParseJSON(oldContent)
	if err != nil {
		return types.DiffResult{}, fmt.Errorf("Failed to parse old schema as JSON \"%s\": %w", oldPath, core.JSONParseError(oldContent, err))
	}
	newSchema, err := core.ParseJSON(newContent)
	if err != nil {
		return types.DiffResult{}, fmt.Errorf("Failed to parse new schema as JSON \"%s\": %w", newPath, core.JSONParseError(newContent, err))
	}
	return DiffJSONSchemaObjects(oldSchema, newSchema), nil
}

// DiffJSONSchemaObjects compares in-memory JSON Schemas. Use core.ParseJSON
// or core.NewObject to retain source property order.
func DiffJSONSchemaObjects(oldSchema, newSchema any) types.DiffResult {
	resolvedOld := core.ResolveRefs(oldSchema).Schema
	resolvedNew := core.ResolveRefs(newSchema).Schema
	// A boolean root describes the whole instance set. The generic walker
	// interprets object-to-scalar transitions as changes to a property.
	old, wasBool := resolvedOld.(bool)
	next, isBool := resolvedNew.(bool)
	if wasBool || isBool {
		empty := func(v any) bool {
			obj, ok := core.AsObject(v)
			return ok && len(obj.Keys()) == 0
		}
		if (wasBool && isBool && old == next) || (old && empty(resolvedNew)) || (next && empty(resolvedOld)) {
			return core.AssembleResult(nil, resolvedNew)
		}
		category := types.ChangeTypeConstraintTightened
		if (wasBool && !old) || (isBool && next) {
			category = types.ChangeTypeConstraintLoosened
		}
		return core.AssembleResult([]core.RawChange{{
			Type: category, OldValue: core.AsOptional(resolvedOld), NewValue: core.AsOptional(resolvedNew),
		}}, resolvedNew)
	}
	rawChanges := core.Walk(resolvedOld, resolvedNew, "")
	return core.AssembleResult(rawChanges, resolvedNew)
}
