// SPDX-License-Identifier: Apache-2.0

package core

import (
	"strconv"

	"github.com/contractual-dev/contractual/packages/types"
)

// Walk compares two resolved schemas, visiting changes in the same DFS and
// keyword order as the TypeScript differ. The optional base path is a pointer.
func Walk(oldSchema, newSchema any, basePath ...string) []RawChange {
	path := ""
	if len(basePath) > 0 {
		path = basePath[0]
	}
	changes := []RawChange{}
	return walkInternal(changes, oldSchema, newSchema, path, 0)
}

func raw(path string, category ChangeType, oldValue, newValue any) RawChange {
	return RawChange{Path: path, Type: category, OldValue: AsOptional(oldValue), NewValue: AsOptional(newValue)}
}

func walkInternal(changes []RawChange, oldSchema, newSchema any, path string, depth int) []RawChange {
	if depth > DefaultMaxDepth {
		return changes
	}
	old, oldOK := AsObject(oldSchema)
	newS, newOK := AsObject(newSchema)
	switch {
	case !oldOK && newOK:
		return append(changes, raw(path, types.ChangeTypePropertyAdded, Undefined, newSchema))
	case oldOK && !newOK:
		return append(changes, raw(path, types.ChangeTypePropertyRemoved, oldSchema, Undefined))
	case !oldOK && !newOK:
		if !StrictEqual(oldSchema, newSchema) {
			return append(changes, raw(path, types.ChangeTypeUnknownChange, oldSchema, newSchema))
		}
		return changes
	}
	start := len(changes)
	changes = compareKeywords(changes, old, newS, path, MetadataKeys, metadataTypes, DeepEqual)
	changes = compareKeywords(changes, old, newS, path, AnnotationKeys, annotationTypes, StrictEqual)
	changes = compareContent(changes, old, newS, path, depth)
	changes = compareType(changes, old, newS, path)
	changes = compareEnum(changes, old, newS, path)
	changes = compareFormat(changes, old, newS, path)
	changes = compareConstraints(changes, old, newS, path)
	changes = compareProperties(changes, old, newS, path, depth)
	changes = compareRequired(changes, old.Get("required"), newS.Get("required"), JoinPath(path, "required"), types.ChangeTypeRequiredRemoved, types.ChangeTypeRequiredAdded)
	changes = compareAdditionalProperties(changes, old, newS, path, depth)
	changes = compareKeyword(changes, old, newS, path, "propertyNames", types.ChangeTypePropertyNamesChanged, DeepEqual)
	changes = compareDependentRequired(changes, old, newS, path)
	changes = compareDependentSchemas(changes, old, newS, path)
	changes = compareKeyword(changes, old, newS, path, "unevaluatedProperties", types.ChangeTypeUnevaluatedPropertiesChanged, DeepEqual)
	changes = compareArrayItems(changes, old, newS, path, depth)
	changes = compareKeyword(changes, old, newS, path, "unevaluatedItems", types.ChangeTypeUnevaluatedItemsChanged, DeepEqual)
	changes = compareKeyword(changes, old, newS, path, "minContains", types.ChangeTypeMinContainsChanged, StrictEqual)
	changes = compareKeyword(changes, old, newS, path, "maxContains", types.ChangeTypeMaxContainsChanged, StrictEqual)
	changes = compareComposition(changes, old, newS, path, depth)

	// Preserve the explicitly authored dialects for the consumer's compatibility
	// proof. Inner schemas contribute their dialect before enclosing schemas.
	dialects := types.Array[any]{}
	for _, schema := range []*Object{old, newS} {
		if schema.Has("$schema") {
			dialects = append(dialects, schema.Get("$schema"))
		}
	}
	if len(dialects) > 0 {
		for i := start; i < len(changes); i++ {
			if addition, ok := changes[i].PropertyAddition.Get(); ok {
				addition.SchemaDialects = types.Some(append(addition.SchemaDialects.Or(nil), dialects...))
				changes[i].PropertyAddition = types.Some(addition)
			}
		}
	}
	if old.Has("unevaluatedProperties") || newS.Has("unevaluatedProperties") || old.Has("unevaluatedItems") || newS.Has("unevaluatedItems") {
		uncertainPropertyAdditions(changes[start:])
	}
	return changes
}

var metadataTypes = map[string]ChangeType{
	"description": types.ChangeTypeDescriptionChanged,
	"title":       types.ChangeTypeTitleChanged,
	"default":     types.ChangeTypeDefaultChanged,
	"examples":    types.ChangeTypeExamplesChanged,
}

var annotationTypes = map[string]ChangeType{
	"deprecated": types.ChangeTypeDeprecatedChanged,
	"readOnly":   types.ChangeTypeReadOnlyChanged,
	"writeOnly":  types.ChangeTypeWriteOnlyChanged,
}

func compareKeyword(changes []RawChange, old, newS *Object, path, key string, category ChangeType, equal func(any, any) bool) []RawChange {
	oldValue, newValue := old.Get(key), newS.Get(key)
	if !equal(oldValue, newValue) {
		changes = append(changes, raw(JoinPath(path, key), category, oldValue, newValue))
	}
	return changes
}

func compareKeywords(changes []RawChange, old, newS *Object, path string, keys []string, categories map[string]ChangeType, equal func(any, any) bool) []RawChange {
	for _, key := range keys {
		changes = compareKeyword(changes, old, newS, path, key, categories[key], equal)
	}
	return changes
}

func compareContent(changes []RawChange, old, newS *Object, path string, depth int) []RawChange {
	changes = compareKeyword(changes, old, newS, path, "contentEncoding", types.ChangeTypeContentEncodingChanged, StrictEqual)
	changes = compareKeyword(changes, old, newS, path, "contentMediaType", types.ChangeTypeContentMediaTypeChanged, StrictEqual)
	a, b := old.Get("contentSchema"), newS.Get("contentSchema")
	contentPath := JoinPath(path, "contentSchema")
	if !DeepEqual(a, b) {
		if !IsSchemaObject(a) || !IsSchemaObject(b) || len(walkInternal(nil, a, b, contentPath, depth+1)) > 0 {
			changes = append(changes, raw(contentPath, types.ChangeTypeContentSchemaChanged, a, b))
		}
	}
	return changes
}

func includes(values []any, target any, equal func(any, any) bool) bool {
	for _, value := range values {
		if equal(value, target) {
			return true
		}
	}
	return false
}

func subset(a, b []any) bool {
	for _, value := range a {
		if !includes(b, value, StrictEqual) {
			return false
		}
	}
	return true
}

func compareType(changes []RawChange, old, newS *Object, path string) []RawChange {
	a, b := NormalizeType(old.Get("type")), NormalizeType(newS.Get("type"))
	if ArraysEqual(a, b) {
		return changes
	}
	category := types.ChangeTypeTypeChanged
	// An omitted type constraint allows every type. Handle omission before
	// comparing the normalized slices, where an empty slice is a subset of any set.
	switch {
	case len(a) == 0:
		category = types.ChangeTypeTypeNarrowed
	case len(b) == 0:
		category = types.ChangeTypeTypeWidened
	default:
		isSubset, isSuperset := subset(b, a), subset(a, b)
		if isSubset && !isSuperset {
			category = types.ChangeTypeTypeNarrowed
		} else if isSuperset && !isSubset {
			category = types.ChangeTypeTypeWidened
		}
	}
	return append(changes, raw(JoinPath(path, "type"), category, old.Get("type"), newS.Get("type")))
}

func compareEnum(changes []RawChange, old, newS *Object, path string) []RawChange {
	start := len(changes)
	a, b := old.Get("enum"), newS.Get("enum")
	aa, _ := AsArray(a)
	bb, _ := AsArray(b)
	enumPath := JoinPath(path, "enum")
	switch {
	case a == Undefined && b != Undefined:
		changes = append(changes, raw(enumPath, types.ChangeTypeEnumAdded, a, b))
	case a != Undefined && b == Undefined:
		changes = append(changes, raw(enumPath, types.ChangeTypeEnumRemoved, a, b))
	case a != Undefined && b != Undefined:
		for _, value := range aa {
			if !includes(bb, value, DeepEqual) {
				changes = append(changes, raw(enumPath, types.ChangeTypeEnumValueRemoved, value, Undefined))
			}
		}
		for _, value := range bb {
			if !includes(aa, value, DeepEqual) {
				changes = append(changes, raw(enumPath, types.ChangeTypeEnumValueAdded, Undefined, value))
			}
		}
	}
	ac, bc := old.Get("const"), newS.Get("const")
	if !DeepEqual(ac, bc) {
		category := types.ChangeTypeEnumValueRemoved
		if ac == Undefined {
			category = types.ChangeTypeEnumAdded
		}
		if bc == Undefined {
			category = types.ChangeTypeEnumRemoved
		}
		changes = append(changes, raw(JoinPath(path, "const"), category, ac, bc))
	}
	constToEnum := a == Undefined && ac != Undefined && bc == Undefined && len(bb) == 1 && DeepEqual(ac, bb[0])
	enumToConst := b == Undefined && bc != Undefined && ac == Undefined && len(aa) == 1 && DeepEqual(aa[0], bc)
	if constToEnum || enumToConst {
		for i := start; i < len(changes); i++ {
			changes[i].EnumConstraintEquivalent = types.Some(true)
		}
	}
	return changes
}

func compareFormat(changes []RawChange, old, newS *Object, path string) []RawChange {
	a, b := old.Get("format"), newS.Get("format")
	if StrictEqual(a, b) {
		return changes
	}
	category := types.ChangeTypeFormatChanged
	if a == Undefined {
		category = types.ChangeTypeFormatAdded
	}
	if b == Undefined {
		category = types.ChangeTypeFormatRemoved
	}
	return append(changes, raw(JoinPath(path, "format"), category, a, b))
}

func compareConstraints(changes []RawChange, old, newS *Object, path string) []RawChange {
	for _, key := range ConstraintKeys {
		a, b := old.Get(key), newS.Get(key)
		if !DeepEqual(a, b) {
			changes = append(changes, raw(JoinPath(path, key), constraintChange(key, a, b), a, b))
		}
	}
	return changes
}

func constraintChange(key string, a, b any) ChangeType {
	oldN, oldOK := AsNumber(a)
	newN, newOK := AsNumber(b)
	if key == "minItems" || key == "maxItems" {
		tight := types.ChangeTypeMinItemsIncreased
		increases := newN > oldN
		if key == "maxItems" {
			tight = types.ChangeTypeMaxItemsDecreased
			increases = newN < oldN
		}
		if newOK && (a == Undefined || (oldOK && increases)) {
			return tight
		}
		if oldOK && (b == Undefined || newOK) {
			return types.ChangeTypeConstraintLoosened
		}
	}
	direction := ConstraintDirectionByKey[key]
	// Exact constraints, including uniqueItems, are conservatively tightened
	// even on removal, as in the legacy direction-first algorithm.
	if direction != DirectionExact {
		if b == Undefined {
			return types.ChangeTypeConstraintLoosened
		}
		if oldOK && newOK && ((direction == DirectionMin && newN < oldN) || (direction == DirectionMax && newN > oldN)) {
			return types.ChangeTypeConstraintLoosened
		}
	}
	return types.ChangeTypeConstraintTightened
}

func compareProperties(changes []RawChange, old, newS *Object, path string, depth int) []RawChange {
	for _, key := range []string{"properties", "patternProperties"} {
		a, _ := AsObject(old.Get(key))
		b, _ := AsObject(newS.Get(key))
		for _, name := range a.Keys() {
			if !b.Has(name) {
				changes = append(changes, raw(JoinPath(path, key, name), types.ChangeTypePropertyRemoved, a.Get(name), Undefined))
			}
		}
		for _, name := range b.Keys() {
			if !a.Has(name) {
				change := raw(JoinPath(path, key, name), types.ChangeTypePropertyAdded, Undefined, b.Get(name))
				if key == "properties" {
					change.PropertyAddition = types.Some(types.PropertyAddition{Name: name, OldParent: old.ToMap(), NewParent: newS.ToMap()})
				}
				changes = append(changes, change)
			}
		}
		for _, name := range a.Keys() {
			if b.Has(name) {
				changes = walkInternal(changes, a.Get(name), b.Get(name), JoinPath(path, key, name), depth+1)
			}
		}
	}
	return changes
}

func unique(values []any) []any {
	result := make([]any, 0, len(values))
	for _, value := range values {
		if !includes(result, value, StrictEqual) {
			result = append(result, value)
		}
	}
	return result
}

func compareRequired(changes []RawChange, old, newS any, path string, removed, added ChangeType) []RawChange {
	a, _ := AsArray(old)
	b, _ := AsArray(newS)
	for _, value := range unique(a) {
		if !includes(b, value, StrictEqual) {
			changes = append(changes, raw(path, removed, value, Undefined))
		}
	}
	for _, value := range unique(b) {
		if !includes(a, value, StrictEqual) {
			changes = append(changes, raw(path, added, Undefined, value))
		}
	}
	return changes
}

func compareAdditionalProperties(changes []RawChange, old, newS *Object, path string, depth int) []RawChange {
	a, b := old.Get("additionalProperties"), newS.Get("additionalProperties")
	if DeepEqual(a, b) {
		return changes
	}
	at := JoinPath(path, "additionalProperties")
	switch {
	case a != false && b == false:
		return append(changes, raw(at, types.ChangeTypeAdditionalPropertiesDenied, a, b))
	case a == false && b != false:
		return append(changes, raw(at, types.ChangeTypeAdditionalPropertiesAllowed, a, b))
	case IsSchemaObject(a) && IsSchemaObject(b):
		return walkInternal(changes, a, b, at, depth+1)
	default:
		return append(changes, raw(at, types.ChangeTypeAdditionalPropertiesChanged, a, b))
	}
}

func compareDependentRequired(changes []RawChange, old, newS *Object, path string) []RawChange {
	a, _ := AsObject(old.Get("dependentRequired"))
	b, _ := AsObject(newS.Get("dependentRequired"))
	for _, key := range a.Keys() {
		if !b.Has(key) {
			changes = append(changes, raw(JoinPath(path, "dependentRequired", key), types.ChangeTypeDependentRequiredRemoved, a.Get(key), Undefined))
		}
	}
	for _, key := range b.Keys() {
		if !a.Has(key) {
			changes = append(changes, raw(JoinPath(path, "dependentRequired", key), types.ChangeTypeDependentRequiredAdded, Undefined, b.Get(key)))
		}
	}
	for _, key := range a.Keys() {
		if b.Has(key) {
			changes = compareRequired(changes, a.Get(key), b.Get(key), JoinPath(path, "dependentRequired", key), types.ChangeTypeDependentRequiredRemoved, types.ChangeTypeDependentRequiredAdded)
		}
	}
	return changes
}

func compareDependentSchemas(changes []RawChange, old, newS *Object, path string) []RawChange {
	a, _ := AsObject(old.Get("dependentSchemas"))
	b, _ := AsObject(newS.Get("dependentSchemas"))
	keys := a.Keys()
	for _, key := range b.Keys() {
		if !a.Has(key) {
			keys = append(keys, key)
		}
	}
	for _, key := range keys {
		if !DeepEqual(a.Get(key), b.Get(key)) {
			changes = append(changes, raw(JoinPath(path, "dependentSchemas", key), types.ChangeTypeDependentSchemasChanged, a.Get(key), b.Get(key)))
		}
	}
	return changes
}

func atIndex(items []any, i int) any {
	if i >= len(items) {
		return Undefined
	}
	return items[i]
}

func walkTuple(changes []RawChange, old, newS []any, path string, depth int) []RawChange {
	for i := 0; i < max(len(old), len(newS)); i++ {
		changes = walkInternal(changes, atIndex(old, i), atIndex(newS, i), JoinPath(path, strconv.Itoa(i)), depth+1)
	}
	return changes
}

func compareArrayItems(changes []RawChange, old, newS *Object, path string, depth int) []RawChange {
	a, b := old.Get("items"), newS.Get("items")
	at := JoinPath(path, "items")
	if IsSchemaObject(a) && IsSchemaObject(b) {
		changes = walkInternal(changes, a, b, at, depth+1)
	} else if !DeepEqual(a, b) {
		aa, aok := AsArray(a)
		bb, bok := AsArray(b)
		switch {
		case aok && bok:
			changes = walkTuple(changes, aa, bb, at, depth)
		case aok != bok || a == Undefined || b == Undefined:
			changes = append(changes, raw(at, types.ChangeTypeItemsChanged, a, b))
		}
	}
	aa, aok := AsArray(old.Get("prefixItems"))
	bb, bok := AsArray(newS.Get("prefixItems"))
	if aok || bok {
		changes = walkTuple(changes, aa, bb, JoinPath(path, "prefixItems"), depth)
	}
	a, b = old.Get("contains"), newS.Get("contains")
	at = JoinPath(path, "contains")
	if !DeepEqual(a, b) {
		if IsSchemaObject(a) && IsSchemaObject(b) {
			start := len(changes)
			changes = walkInternal(changes, a, b, at, depth+1)
			if old.Has("maxContains") || newS.Has("maxContains") {
				uncertainPropertyAdditions(changes[start:])
				// A tighter match can bring an array below the cap, while
				// a looser one can take it over the cap.
				for i := start; i < len(changes); i++ {
					changes[i].InCappedContains = true
				}
			}
		} else {
			changes = append(changes, raw(at, types.ChangeTypeItemsChanged, a, b))
		}
	}
	return changes
}
