// SPDX-License-Identifier: Apache-2.0

package jsonschema

import (
	"github.com/contractual-dev/contractual/native/packages/differs/core"
	"github.com/contractual-dev/contractual/native/packages/types"
)

// Core schema types remain available through this package for compatibility
// with the legacy JSON Schema differ.
type (
	ResolvedSchema      = core.ResolvedSchema
	JSONSchemaType      = core.JSONSchemaType
	NormalizedType      = core.NormalizedType
	ConstraintKey       = core.ConstraintKey
	ConstraintDirection = core.ConstraintDirection
	CompositionKeyword  = core.CompositionKeyword
	MetadataKey         = core.MetadataKey
	AnnotationKey       = core.AnnotationKey
	ContentKey          = core.ContentKey
	WalkerContext       = core.WalkerContext
	ResolveResult       = core.ResolveResult
	AssembleOptions     = core.AssembleOptions
	Reference           = core.Reference
	ValidateRefsResult  = core.ValidateRefsResult
)

const DefaultMaxDepth = core.DefaultMaxDepth

// These tables are shared with core and are read-only for callers.
var (
	ClassificationSets       = core.ClassificationSets
	ConstraintKeys           = core.ConstraintKeys
	ConstraintDirectionByKey = core.ConstraintDirectionByKey
	CompositionKeywords      = core.CompositionKeywords
	MetadataKeys             = core.MetadataKeys
	AnnotationKeys           = core.AnnotationKeys
	ContentKeys              = core.ContentKeys
)

func Classify(change types.RawChange) types.ChangeSeverity {
	return core.Classify(change)
}

func ClassifyPropertyAdded(change types.RawChange, newSchema any) types.ChangeSeverity {
	return core.ClassifyPropertyAdded(change, newSchema)
}

func ClassifyAll(changes []types.RawChange, newSchema ...any) map[*types.RawChange]types.ChangeSeverity {
	return core.ClassifyAll(changes, newSchema...)
}

func ExtractRefs(schema any) []Reference {
	return core.ExtractRefs(schema)
}

func ValidateRefs(schema any) ValidateRefsResult {
	return core.ValidateRefs(schema)
}

func HasUnresolvedRefs(schema any) bool {
	return core.HasUnresolvedRefs(schema)
}

func ResolveRefs(schema any) ResolveResult {
	return core.ResolveRefs(schema)
}

func Walk(oldSchema, newSchema any, basePath ...string) []types.RawChange {
	return core.Walk(oldSchema, newSchema, basePath...)
}

func AssembleResult(rawChanges []types.RawChange, resolvedNewSchema any, options ...AssembleOptions) types.DiffResult {
	return core.AssembleResult(rawChanges, resolvedNewSchema, options...)
}

func FormatChangeMessage(change types.RawChange) string {
	return core.FormatChangeMessage(change)
}

func IsSchemaObject(value any) bool {
	return core.IsSchemaObject(value)
}

func IsSchemaArray(value any) bool {
	return core.IsSchemaArray(value)
}

func NormalizeType(value any) NormalizedType {
	return core.NormalizeType(value)
}

func ArraysEqual[T any](a, b []T) bool {
	return core.ArraysEqual(a, b)
}

func DeepEqual(a, b any) bool {
	return core.DeepEqual(a, b)
}

func EscapeJSONPointer(segment string) string {
	return core.EscapeJSONPointer(segment)
}

func JoinPath(basePath string, segments ...string) string {
	return core.JoinPath(basePath, segments...)
}
