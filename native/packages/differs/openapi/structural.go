// SPDX-License-Identifier: Apache-2.0

package openapi

import (
	"strings"

	"github.com/contractual-dev/contractual/native/packages/differs/core"
	"github.com/contractual-dev/contractual/native/packages/types"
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
		changes = append(changes, diffSchema(oldParam.Get("schema"), newParam.Get("schema"), path+"/schema", types.SchemaDirectionInput)...)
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

func extractSchema(content *core.Object) any {
	// The legacy differ prefers JSON then the first other media type containing
	// a truthy schema, preserving the authored enumeration order.
	if schema := object(content.Get("application/json")).Get("schema"); core.Truthy(schema) {
		return schema
	}
	for _, key := range content.Keys() {
		if schema := object(content.Get(key)).Get("schema"); core.Truthy(schema) {
			return schema
		}
	}
	return core.Undefined
}

func diffRequestBody(oldOp, newOp *core.Object, basePath string) []types.RawChange {
	oldBody := object(oldOp.Get("requestBody"))
	newBody := object(newOp.Get("requestBody"))
	path := basePath + "/requestBody"
	switch {
	case oldBody != nil && newBody == nil:
		return []types.RawChange{{Path: path, Type: types.ChangeTypeRequestBodyRemoved}}
	case oldBody == nil && newBody != nil:
		return []types.RawChange{{Path: path, Type: types.ChangeTypeRequestBodyAdded}}
	case oldBody != nil && newBody != nil:
		oldSchema := extractSchema(object(oldBody.Get("content")))
		newSchema := extractSchema(object(newBody.Get("content")))
		return diffSchema(oldSchema, newSchema, path+"/content/schema", types.SchemaDirectionInput)
	default:
		return nil
	}
}

func diffResponses(oldOp, newOp *core.Object, basePath string) []types.RawChange {
	var changes []types.RawChange
	oldResponses := object(oldOp.Get("responses"))
	newResponses := object(newOp.Get("responses"))
	for _, status := range oldResponses.Keys() {
		path := basePath + "/responses/" + status
		if !newResponses.Has(status) {
			changes = append(changes, removed(path, types.ChangeTypeResponseRemoved, status))
			continue
		}
		oldSchema := extractSchema(object(object(oldResponses.Get(status)).Get("content")))
		newSchema := extractSchema(object(object(newResponses.Get(status)).Get("content")))
		changes = append(changes, diffSchema(oldSchema, newSchema, path+"/content/schema", types.SchemaDirectionOutput)...)
	}
	for _, status := range newResponses.Keys() {
		if !oldResponses.Has(status) {
			changes = append(changes, added(basePath+"/responses/"+status, types.ChangeTypeResponseAdded, status))
		}
	}
	return changes
}

func diffSchema(oldSchema, newSchema any, path string, direction types.SchemaDirection) []types.RawChange {
	if !core.Truthy(oldSchema) || !core.Truthy(newSchema) {
		return nil
	}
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
