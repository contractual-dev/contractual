// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"fmt"

	"github.com/contractual-dev/contractual/native/packages/differs/core"
	"github.com/contractual-dev/contractual/native/packages/differs/jsonschema"
	"github.com/contractual-dev/contractual/native/packages/differs/openapi"
	"github.com/contractual-dev/contractual/native/packages/types"
)

// Use the native ordered JSON representation, retaining property order and
// JavaScript JSON-number semantics. An omitted argument is native Undefined.
func schema(raw json.RawMessage) (any, error) {
	if len(raw) == 0 {
		return core.Undefined, nil
	}
	return core.ParseJSON(raw)
}

func schemaPair(left, right json.RawMessage) (any, any, error) {
	a, err := schema(left)
	if err != nil {
		return nil, nil, err
	}
	b, err := schema(right)
	return a, b, err
}

func object(raw json.RawMessage) (*core.Object, error) {
	s, err := schema(raw)
	if err != nil {
		return nil, err
	}
	obj, ok := core.AsObject(s)
	if !ok {
		return nil, fmt.Errorf("expected a JSON document object")
	}
	return obj, nil
}

type walkParams struct {
	OldSchema json.RawMessage `json:"oldSchema"`
	NewSchema json.RawMessage `json:"newSchema"`
	BasePath  string          `json:"basePath"`
}

func walk(params walkParams) (result, error) {
	old, next, err := schemaPair(params.OldSchema, params.NewSchema)
	if err != nil {
		return result{}, err
	}
	return value(types.Array[types.RawChange](core.Walk(old, next, params.BasePath))), nil
}

type equalityParams struct {
	Left  json.RawMessage `json:"left"`
	Right json.RawMessage `json:"right"`
}

func deepEqual(params equalityParams) (result, error) {
	left, right, err := schemaPair(params.Left, params.Right)
	if err != nil {
		return result{}, err
	}
	return value(core.DeepEqual(left, right)), nil
}

type assembleParams struct {
	Changes   []json.RawMessage `json:"changes"`
	NewSchema json.RawMessage   `json:"newSchema"`
	Contract  string            `json:"contract"`
}

// The raw change DTO contains ordered schema values. Restore the original JSON
// representation of old/new operands so a walk -> assemble round trip retains
// absent vs explicitly null values and nested object member order.
func rawChange(input json.RawMessage) (types.RawChange, error) {
	var wire struct {
		types.RawChange
		OldValue json.RawMessage `json:"oldValue"`
		NewValue json.RawMessage `json:"newValue"`
	}
	if err := json.Unmarshal(input, &wire); err != nil {
		return types.RawChange{}, err
	}
	old, next, err := schemaPair(wire.OldValue, wire.NewValue)
	if err != nil {
		return types.RawChange{}, err
	}
	wire.RawChange.OldValue = core.AsOptional(old)
	wire.RawChange.NewValue = core.AsOptional(next)
	return wire.RawChange, nil
}

func assembleResult(params assembleParams) (result, error) {
	next, err := schema(params.NewSchema)
	if err != nil {
		return result{}, err
	}
	changes := make([]types.RawChange, 0, len(params.Changes))
	for _, input := range params.Changes {
		change, err := rawChange(input)
		if err != nil {
			return result{}, err
		}
		changes = append(changes, change)
	}
	return value(core.AssembleResult(changes, next, core.AssembleOptions{Contract: params.Contract})), nil
}

type openAPIParams struct {
	OldSpec json.RawMessage `json:"oldSpec"`
	NewSpec json.RawMessage `json:"newSpec"`
}

func (params openAPIParams) objects() (*core.Object, *core.Object, error) {
	old, err := object(params.OldSpec)
	if err != nil {
		return nil, nil, err
	}
	next, err := object(params.NewSpec)
	return old, next, err
}

func diffOpenAPIObjects(params openAPIParams) (result, error) {
	old, next, err := params.objects()
	if err != nil {
		return result{}, err
	}
	return value(openapi.DiffOpenAPIObjects(old, next)), nil
}

func diffOpenAPIStructural(params openAPIParams) (result, error) {
	old, next, err := params.objects()
	if err != nil {
		return result{}, err
	}
	return value(types.Array[types.RawChange](openapi.DiffStructural(old, next))), nil
}

type compareParams struct {
	SourceSchema json.RawMessage            `json:"sourceSchema"`
	TargetSchema json.RawMessage            `json:"targetSchema"`
	Options      *jsonschema.CompareOptions `json:"options"`
}

func compareSchemas(params compareParams) (result, error) {
	source, target, err := schemaPair(params.SourceSchema, params.TargetSchema)
	if err != nil {
		return result{}, err
	}
	if params.Options == nil {
		return value(jsonschema.CompareSchemas(source, target)), nil
	}
	return value(jsonschema.CompareSchemas(source, target, *params.Options)), nil
}

func checkCompatibility(params compareParams) (result, error) {
	source, target, err := schemaPair(params.SourceSchema, params.TargetSchema)
	if err != nil {
		return result{}, err
	}
	return value(jsonschema.CheckCompatibility(source, target)), nil
}
