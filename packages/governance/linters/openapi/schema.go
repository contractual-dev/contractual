// SPDX-License-Identifier: Apache-2.0

package openapi

import (
	"fmt"
	"slices"
	"strings"

	"github.com/contractual-dev/contractual/packages/differs/core"
	"github.com/contractual-dev/contractual/packages/internal/diagnostic"
)

func schemaTypes(o *object) []string {
	if t, ok := o.Get("type").(string); ok {
		return []string{t}
	}
	var result []string
	for _, t := range list(o.Get("type")) {
		result = append(result, str(t))
	}
	return result
}

func (e *engine) schema(v *visit) {
	o := obj(v.value)
	if o == nil {
		return
	}
	types := schemaTypes(o)
	if e.enabled("no-mixed-number-range-constraints") {
		for _, bound := range []string{"maximum", "minimum"} {
			exclusive := "exclusive" + strings.ToUpper(bound[:1]) + bound[1:]
			_, normalOK := number(o.Get(bound))
			_, exclusiveOK := number(o.Get(exclusive))
			if normalOK && exclusiveOK {
				e.report("no-mixed-number-range-constraints", v.at.child(exclusive), fmt.Sprintf("Schema should not have both `%s` and `%s`. Use one or the other.", bound, exclusive))
			}
		}
	}
	if len(types) > 0 {
		matching := func(value any) bool {
			return slices.ContainsFunc(types, func(t string) bool { return matches(value, t, truth(o.Get("nullable"))) })
		}
		for i, value := range list(o.Get("enum")) {
			if matching(value) {
				continue
			}
			message := fmt.Sprintf("All values of `enum` field must be of the same type as the `type` field: expected %q but received %q.", types[0], valueType(value))
			if valueType(o.Get("type")) == "array" {
				message = fmt.Sprintf("Enum value `%s` must be of allowed types: `%s`.", jsString(value), strings.Join(types, ","))
			}
			e.report("no-enum-type-mismatch", v.at.child("enum", fmt.Sprint(i)), message)
		}
		if o.Has("const") && !matching(o.Get("const")) {
			e.report("no-enum-type-mismatch", v.at.child("const"), fmt.Sprintf("The `const` value must be of the same type as the `type` field: expected \"%s\" but received %q.", strings.Join(types, "\" or \""), valueType(o.Get("const"))))
		}
	}
	e.requiredSchema(v.value, v.at, v)
	if t, ok := o.Get("type").(string); ok {
		for _, constraint := range []struct{ field, typ string }{{"items", "array"}, {"properties", "object"}} {
			if t != constraint.typ && truth(o.Get(constraint.field)) {
				e.report("no-schema-type-mismatch", v.at.child(constraint.field), fmt.Sprintf("Schema type mismatch: '%s' type should not contain '%s' field.", t, constraint.field))
			}
		}
	}
	var seen []any
	for i, value := range list(o.Get("enum")) {
		if contains(seen, value) {
			display := jsString(value)
			if valueType(value) == "object" || valueType(value) == "array" {
				if encoded, err := core.StringifyJSON(value); err == nil {
					display = string(encoded)
				}
			}
			e.report("no-duplicated-enum-values", v.at.child("enum", fmt.Sprint(i)), "Duplicated enum value found: "+diagnostic.Quote(display)+".")
		}
		seen = append(seen, value)
	}
}

func (e *engine) hasSchemaProperty(schema any, at location, name string, visited map[*object]bool) bool {
	o := obj(schema)
	if o == nil || visited[o] {
		return false
	}
	visited[o] = true
	if obj(o.Get("properties")).Has(name) {
		return true
	}
	for _, keyword := range []string{"allOf", "anyOf", "oneOf"} {
		branches := list(o.Get(keyword))
		if len(branches) == 0 {
			continue
		}
		found := 0
		for i, branch := range branches {
			branchVisited := make(map[*object]bool, len(visited))
			for k, v := range visited {
				branchVisited[k] = v
			}
			if e.hasSchemaProperty(branch, at.child(keyword, fmt.Sprint(i)), name, branchVisited) {
				found++
			}
		}
		if keyword == "allOf" && found > 0 || keyword != "allOf" && found == len(branches) {
			return true
		}
	}
	if ref := str(o.Get("$ref")); ref != "" {
		target, err := e.resolve(at, ref)
		if err != nil {
			return false
		}
		for _, hop := range target.chain {
			if e.hasSchemaProperty(hop.value, hop.at, name, visited) {
				return true
			}
		}
		return e.hasSchemaProperty(target.value, target.at, name, visited)
	}
	return false
}

func (e *engine) requiredSchema(schema any, at location, v *visit) {
	if !e.enabled("no-required-schema-properties-undefined") {
		return
	}
	o := obj(schema)
	if o == nil {
		return
	}
	var compositionRoot *visit
	for current := v; current != nil && current.parent != nil && slices.Contains([]string{"AllOf", "AnyOf", "OneOf"}, current.parent.kind); current = current.parent.parent {
		compositionRoot = current.parent.parent
	}
	for i, value := range list(o.Get("required")) {
		name := str(value)
		if e.hasSchemaProperty(schema, at, name, make(map[*object]bool)) {
			continue
		}
		if compositionRoot != nil && e.hasSchemaProperty(compositionRoot.value, compositionRoot.at, name, make(map[*object]bool)) {
			continue
		}
		e.report("no-required-schema-properties-undefined", at.child("required", fmt.Sprint(i)), fmt.Sprintf("Required property '%s' is not defined.", name))
	}
}

const compositionRule = "no-illogical-composition-keywords"

func (e *engine) composition(v *visit) {
	if !e.enabled(compositionRule) || v.parent == nil {
		return
	}
	parent := obj(v.parent.value)
	members := list(v.value)
	keyword := v.key
	hasDiscriminator := obj(parent.Get("discriminator")) != nil
	if len(members) < 2 && !hasDiscriminator {
		single := true
		if keyword == "allOf" && len(members) == 1 {
			resolved, _, _ := e.resolveValue(v.at.child("0"), members[0])
			single = len(parent.Keys()) == 1 && obj(obj(resolved).Get("discriminator")) == nil
		}
		if single {
			message := "`" + keyword + "` should have at least two schemas."
			if len(members) == 1 {
				message += " Use the schema directly instead."
			}
			e.report(compositionRule, v.at, message)
		}
	}
	for i, member := range members {
		if o := obj(member); o != nil && len(o.Keys()) == 0 {
			e.report(compositionRule, v.at.child(fmt.Sprint(i)), fmt.Sprintf("Schema in `%s` is empty, so it matches any value.", keyword))
		}
	}
	for i, member := range members {
		for j := 0; j < i; j++ {
			if core.DeepEqual(member, members[j]) {
				e.report(compositionRule, v.at.child(fmt.Sprint(i)), fmt.Sprintf("Schema in `%s` duplicates the schema at position %d.", keyword, j+1))
				break
			}
		}
	}
	if hasDiscriminator && keyword != "allOf" {
		for i, member := range members {
			o := obj(member)
			if !o.Has("$ref") && !o.Has("$id") {
				e.report(compositionRule, v.at.child(fmt.Sprint(i)), fmt.Sprintf("Schema in `%s` is inline, so the `discriminator` cannot select it. Use a `$ref` to a named schema.", keyword))
			}
		}
	}
	if keyword != "oneOf" {
		return
	}
	resolved := make([]*object, len(members))
	for i, m := range members {
		value, _, err := e.resolveValue(v.at.child(fmt.Sprint(i)), m)
		if err == nil {
			resolved[i] = obj(value)
		}
	}
	if allowsNull(parent) && slices.ContainsFunc(resolved, allowsNull) {
		e.report(compositionRule, v.at, "The schema and a schema in `oneOf` both accept `null`, so nothing decides which one applies to a null value.")
	}
	for i, left := range resolved {
		for j := i + 1; j < len(resolved); j++ {
			right := resolved[j]
			if left == nil || right == nil || core.DeepEqual(members[i], members[j]) {
				continue
			}
			reason := overlapReason(left, right, obj(parent.Get("discriminator")))
			if reason == "" {
				continue
			}
			e.report(compositionRule, v.at, fmt.Sprintf("Schemas in `oneOf` must be mutually exclusive. Found overlapping schemas: %s and %s. %s", describeMember(members[i], i), describeMember(members[j], j), reason))
		}
	}
}

func allowsNull(o *object) bool {
	return truth(o.Get("nullable")) || slices.Contains(schemaTypes(o), "null")
}

func describeMember(value any, index int) string {
	o := obj(value)
	for _, key := range []string{"$ref", "title"} {
		if s := str(o.Get(key)); s != "" {
			return "`" + s + "`"
		}
	}
	return fmt.Sprintf("schema at position %d", index+1)
}

var understood = strings.Fields("type format enum const nullable properties required additionalProperties discriminator $ref $id $schema $anchor $comment title description default example examples deprecated readOnly writeOnly externalDocs xml")

func allowedValues(o *object) []any {
	if values := list(o.Get("enum")); values != nil {
		return values
	}
	if o.Has("const") {
		return []any{o.Get("const")}
	}
	return nil
}

func sharedTypes(a, b *object) []string {
	left, right := schemaTypes(a), schemaTypes(b)
	if len(left) == 0 || len(right) == 0 {
		return nil
	}
	if allowsNull(a) && !slices.Contains(left, "null") {
		left = append(left, "null")
	}
	if allowsNull(b) && !slices.Contains(right, "null") {
		right = append(right, "null")
	}
	result := make([]string, 0)
	for _, t := range left {
		if slices.Contains(right, t) {
			result = append(result, t)
		}
	}
	if len(result) == 0 && (slices.Contains(left, "integer") && slices.Contains(right, "number") || slices.Contains(left, "number") && slices.Contains(right, "integer")) {
		return []string{"integer"}
	}
	return result
}

func overlapReason(left, right, discriminator *object) string {
	for _, o := range []*object{left, right} {
		for _, key := range o.Keys() {
			if !slices.Contains(understood, key) && !strings.HasPrefix(key, "x-") {
				return ""
			}
		}
	}
	lv, rv := allowedValues(left), allowedValues(right)
	var shared []any
	if lv != nil && rv != nil {
		for _, v := range lv {
			if contains(rv, v) {
				shared = append(shared, v)
			}
		}
		if len(shared) == 0 {
			return ""
		}
	} else if common := sharedTypes(left, right); common != nil && len(common) == 0 {
		return ""
	}
	if allowsNull(left) && allowsNull(right) {
		return "Both schemas accept `null`."
	}
	if shared != nil {
		return "Both schemas allow the values " + jsonString(shared) + "."
	}
	if discriminator != nil {
		property := str(discriminator.Get("propertyName"))
		if property == "" || contains(list(left.Get("required")), property) && contains(list(right.Get("required")), property) {
			return ""
		}
		if !obj(left.Get("properties")).Has(property) || !obj(right.Get("properties")).Has(property) {
			return fmt.Sprintf("Declare `%s` in every schema and add it to `required`; the `discriminator` cannot read a property a value may omit.", property)
		}
		return fmt.Sprintf("Add `%s` to `required` in every schema; the `discriminator` cannot read a property a value may omit.", property)
	}
	if reason := propertyOverlap(left, right); reason != "" {
		return reason
	}
	if !left.Has("properties") && !right.Has("properties") {
		common := sharedTypes(left, right)
		if len(common) > 0 {
			return "Both schemas accept `" + strings.Join(common, "`, `") + "`."
		}
	}
	return ""
}

func exclusive(left, right *object) bool {
	lv, rv := allowedValues(left), allowedValues(right)
	if lv != nil && rv != nil {
		return !slices.ContainsFunc(lv, func(value any) bool { return contains(rv, value) })
	}
	common := sharedTypes(left, right)
	return common != nil && len(common) == 0
}

func hasUnsupportedConstraint(schema *object) bool {
	for _, key := range schema.Keys() {
		if !slices.Contains(understood, key) && !strings.HasPrefix(key, "x-") {
			return true
		}
	}
	return false
}

func propertyOverlap(left, right *object) string {
	lp, rp := obj(left.Get("properties")), obj(right.Get("properties"))
	if lp == nil || rp == nil {
		return ""
	}
	lr, rr := list(left.Get("required")), list(right.Get("required"))
	if left.Get("additionalProperties") == false && slices.ContainsFunc(rr, func(name any) bool { return !lp.Has(str(name)) }) || right.Get("additionalProperties") == false && slices.ContainsFunc(lr, func(name any) bool { return !rp.Has(str(name)) }) {
		return ""
	}
	leftUnknown := slices.ContainsFunc(lr, func(name any) bool { return !rp.Has(str(name)) && !contains(rr, name) })
	rightUnknown := slices.ContainsFunc(rr, func(name any) bool { return !lp.Has(str(name)) && !contains(lr, name) })
	if leftUnknown && rightUnknown {
		return ""
	}
	var optional, ambiguous []string
	for _, name := range lp.Keys() {
		if !rp.Has(name) {
			continue
		}
		l, r := obj(lp.Get(name)), obj(rp.Get(name))
		if l == nil || r == nil || l.Has("$ref") || r.Has("$ref") || hasUnsupportedConstraint(l) || hasUnsupportedConstraint(r) {
			continue
		}
		if exclusive(l, r) {
			if contains(lr, name) && contains(rr, name) {
				return ""
			}
			optional = append(optional, name)
		} else {
			ambiguous = append(ambiguous, name)
		}
	}
	quote := func(names []string) string { return "`" + strings.Join(names, "`, `") + "`" }
	if len(optional) > 0 {
		text := "Add " + quote(optional) + " to `required` in every schema; an optional property cannot distinguish the schemas."
		if len(ambiguous) > 0 {
			text += " Other shared properties: " + quote(ambiguous) + "."
		}
		return text
	}
	if len(ambiguous) > 0 {
		return "Both schemas define " + quote(ambiguous) + " without constraints that exclude each other. Add a discriminator, or constrain the shared properties to different values."
	}
	return ""
}
