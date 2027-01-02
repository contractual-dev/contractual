// SPDX-License-Identifier: Apache-2.0

package openapi

import (
	"strings"

	"github.com/contractual-dev/contractual/packages/differs/core"
	"github.com/contractual-dev/contractual/packages/types"
)

var httpMethods = [...]string{"get", "put", "post", "delete", "patch", "options", "head", "trace"}

// DiffStructural compares paths, operations, parameters, bodies and responses
// in resolved OpenAPI documents. Schema-level changes use the shared walker.
func DiffStructural(oldSpec, newSpec *core.Object) []types.RawChange {
	changes := []types.RawChange{}
	oldInfo := object(oldSpec.Get("info"))
	newInfo := object(newSpec.Get("info"))
	changes = diffMetadata(changes, oldInfo, newInfo, "/info/description", "description", types.ChangeTypeDescriptionChanged)
	changes = diffMetadata(changes, oldInfo, newInfo, "/info/title", "title", types.ChangeTypeTitleChanged)

	oldPaths := object(oldSpec.Get("paths"))
	newPaths := object(newSpec.Get("paths"))
	for _, path := range oldPaths.Keys() {
		basePath := "/paths/" + core.EscapeJSONPointer(path)
		if !newPaths.Has(path) {
			changes = append(changes, removed(basePath, types.ChangeTypePathRemoved, path))
			continue
		}
		changes = append(changes, diffOperations(object(oldPaths.Get(path)), object(newPaths.Get(path)), path, basePath)...)
	}
	for _, path := range newPaths.Keys() {
		if !oldPaths.Has(path) {
			changes = append(changes, added("/paths/"+core.EscapeJSONPointer(path), types.ChangeTypePathAdded, path))
		}
	}
	return changes
}

func diffOperations(oldPath, newPath *core.Object, apiPath, basePath string) []types.RawChange {
	var changes []types.RawChange
	for _, method := range httpMethods {
		oldOp := object(oldPath.Get(method))
		newOp := object(newPath.Get(method))
		path := basePath + "/" + method
		switch {
		case oldOp != nil && newOp == nil:
			changes = append(changes, removed(path, types.ChangeTypeOperationRemoved, strings.ToUpper(method)+" "+apiPath))
		case oldOp == nil && newOp != nil:
			changes = append(changes, added(path, types.ChangeTypeOperationAdded, strings.ToUpper(method)+" "+apiPath))
		case oldOp != nil && newOp != nil:
			changes = diffMetadata(changes, oldOp, newOp, path+"/description", "description", types.ChangeTypeDescriptionChanged)
			changes = diffMetadata(changes, oldOp, newOp, path+"/summary", "summary", types.ChangeTypeTitleChanged)
			changes = diffMetadata(changes, oldOp, newOp, path+"/deprecated", "deprecated", types.ChangeTypeDeprecatedChanged)
			changes = append(changes, diffParameters(oldOp, newOp, path)...)
			changes = append(changes, diffRequestBody(oldOp, newOp, path)...)
			changes = append(changes, diffResponses(oldOp, newOp, path)...)
		}
	}
	return changes
}

func diffMetadata(changes []types.RawChange, old, next *core.Object, path, key string, kind types.ChangeType) []types.RawChange {
	oldValue, newValue := old.Get(key), next.Get(key)
	if !core.StrictEqual(oldValue, newValue) {
		changes = append(changes, changed(path, kind, oldValue, newValue))
	}
	return changes
}

func diffParameters(oldOp, newOp *core.Object, basePath string) []types.RawChange {
	var changes []types.RawChange
	oldByKey := indexParameters(oldOp.Get("parameters"))
	newByKey := indexParameters(newOp.Get("parameters"))
	for _, key := range oldByKey.Keys() {
		oldParam := object(oldByKey.Get(key))
		path := basePath + "/parameters/" + core.EscapeJSONPointer(core.JSString(oldParam.Get("name")))
		if !newByKey.Has(key) {
			changes = append(changes, removed(path, types.ChangeTypeParameterRemoved, key))
			continue
		}
		newParam := object(newByKey.Get(key))
		changes = diffMetadata(changes, oldParam, newParam, path+"/required", "required", types.ChangeTypeParameterRequiredChanged)
		oldSchema, newSchema := oldParam.Get("schema"), newParam.Get("schema")
		if core.Truthy(oldSchema) && core.Truthy(newSchema) {
			changes = append(changes, diffSchema(oldSchema, newSchema, path+"/schema", types.SchemaDirectionInput)...)
		}
	}

	for _, key := range newByKey.Keys() {
		if oldByKey.Has(key) {
			continue
		}
		newParam := object(newByKey.Get(key))
		kind := types.ChangeTypeParameterAdded
		if core.Truthy(newParam.Get("required")) {
			kind = types.ChangeTypeParameterRequiredAdded
		}
		path := basePath + "/parameters/" + core.EscapeJSONPointer(core.JSString(newParam.Get("name")))
		changes = append(changes, added(path, kind, key))
	}
	return changes
}

// Preserve the authored order of the first occurrence of a key, even when a
// duplicate parameter replaces its value. Query and header names are distinct.
func indexParameters(value any) *core.Object {
	parameters, _ := core.AsArray(value)
	index := core.NewObject()
	for _, item := range parameters {
		if param := object(item); param != nil {
			key := core.JSString(param.Get("in")) + ":" + core.JSString(param.Get("name"))
			index.Set(key, param)
		}
	}
	return index
}

// A newly offered representation is an opt-in choice: clients can still send
// or request every previous type. Removing a choice breaks clients using it,
// even if the same schema is now available under another media type.
func diffContent(before, after *core.Object, path string, direction types.SchemaDirection) []types.RawChange {
	var changes []types.RawChange
	for _, key := range before.Keys() {
		at := core.JoinPath(path, key)
		if !after.Has(key) {
			changes = append(changes, removed(at, types.ChangeTypeMediaTypeRemoved, key))
			continue
		}
		oldSchema := object(before.Get(key)).Get("schema")
		newSchema := object(after.Get(key)).Get("schema")
		changes = append(changes, diffMediaSchema(oldSchema, newSchema, at+"/schema", direction)...)
	}
	for _, key := range after.Keys() {
		if !before.Has(key) {
			changes = append(changes, added(core.JoinPath(path, key), types.ChangeTypeMediaTypeAdded, key))
		}
	}
	return changes
}

func diffRequestBody(oldOp, newOp *core.Object, basePath string) []types.RawChange {
	oldBody := object(oldOp.Get("requestBody"))
	newBody := object(newOp.Get("requestBody"))
	path := basePath + "/requestBody"
	switch {
	case oldBody != nil && newBody == nil:
		return []types.RawChange{{Path: path, Type: types.ChangeTypeRequestBodyRemoved}}
	case oldBody == nil && newBody != nil:
		kind := types.ChangeTypeRequestBodyAdded
		if newBody.Get("required") == true {
			kind = types.ChangeTypeRequestBodyRequiredAdded
		}
		return []types.RawChange{{Path: path, Type: kind}}
	case oldBody != nil && newBody != nil:
		var changes []types.RawChange
		wasRequired, nowRequired := oldBody.Get("required") == true, newBody.Get("required") == true
		if wasRequired != nowRequired {
			kind := types.ChangeTypeRequestBodyRequiredAdded
			if wasRequired {
				kind = types.ChangeTypeRequestBodyRequiredRemoved
			}
			changes = append(changes, changed(path+"/required", kind, oldBody.Get("required"), newBody.Get("required")))
		}
		return append(changes, diffContent(object(oldBody.Get("content")), object(newBody.Get("content")), path+"/content", types.SchemaDirectionInput)...)
	default:
		return nil
	}
}

func diffResponses(oldOp, newOp *core.Object, basePath string) []types.RawChange {
	var changes []types.RawChange
	oldResponses := object(oldOp.Get("responses"))
	newResponses := object(newOp.Get("responses"))
	for _, status := range oldResponses.Keys() {
		path := core.JoinPath(basePath, "responses", status)
		if !newResponses.Has(status) {
			changes = append(changes, removed(path, types.ChangeTypeResponseRemoved, status))
			continue
		}
		before := object(object(oldResponses.Get(status)).Get("content"))
		after := object(object(newResponses.Get(status)).Get("content"))
		changes = append(changes, diffContent(before, after, path+"/content", types.SchemaDirectionOutput)...)
	}
	for _, status := range newResponses.Keys() {
		if !oldResponses.Has(status) {
			changes = append(changes, added(core.JoinPath(basePath, "responses", status), types.ChangeTypeResponseAdded, status))
		}
	}
	return changes
}

func diffMediaSchema(oldSchema, newSchema any, path string, direction types.SchemaDirection) []types.RawChange {
	// The object walker treats absent or boolean schemas as property edits.
	// At the media boundary these describe the entire permitted payload.
	if object(oldSchema) == nil || object(newSchema) == nil || unconstrained(oldSchema) || unconstrained(newSchema) {
		if core.DeepEqual(oldSchema, newSchema) {
			return nil
		}
		kind := types.ChangeTypeMediaSchemaChanged
		if oldSchema == core.Undefined {
			kind = types.ChangeTypeMediaSchemaAdded
		} else if newSchema == core.Undefined {
			kind = types.ChangeTypeMediaSchemaRemoved
		}
		change := changed(path, kind, oldSchema, newSchema)
		change.SchemaDirection = types.Some(direction)
		return []types.RawChange{change}
	}
	return diffSchema(oldSchema, newSchema, path, direction)
}

func diffSchema(oldSchema, newSchema any, path string, direction types.SchemaDirection) []types.RawChange {
	changes := core.Walk(oldSchema, newSchema, path)
	for i := range changes {
		changes[i].SchemaDirection = types.Some(direction)
	}
	return changes
}

func object(value any) *core.Object {
	obj, _ := core.AsObject(value)
	return obj
}

func changed(path string, kind types.ChangeType, oldValue, newValue any) types.RawChange {
	return types.RawChange{Path: path, Type: kind, OldValue: core.AsOptional(oldValue), NewValue: core.AsOptional(newValue)}
}

func added(path string, kind types.ChangeType, newValue any) types.RawChange {
	return changed(path, kind, core.Undefined, newValue)
}

func removed(path string, kind types.ChangeType, oldValue any) types.RawChange {
	return changed(path, kind, oldValue, core.Undefined)
}
