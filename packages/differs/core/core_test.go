// SPDX-License-Identifier: Apache-2.0

package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/contractual-dev/contractual/packages/types"
)

func parse(t *testing.T, input string) any {
	t.Helper()
	document, err := ParseJSON([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	return document
}

func marshal(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// These core-level cases exercise the structural classifications in
// tests/e2e/14-strands-conformance.test.ts without invoking the CLI.
func TestConformanceChanges(t *testing.T) {
	tests := []struct {
		name, old, candidate string
		category             ChangeType
		bump                 SuggestedBump
	}{
		{"format-added", `{"type":"string"}`, `{"type":"string","format":"email"}`, "format-added", "patch"},
		{"format-removed", `{"type":"string","format":"email"}`, `{"type":"string"}`, "format-removed", "patch"},
		{"format-changed", `{"format":"email"}`, `{"format":"uri"}`, "format-changed", "patch"},
		{"type-changed", `{"type":"string"}`, `{"type":"number"}`, "type-changed", "major"},
		{"type-narrowed", `{"type":["string","number"]}`, `{"type":"string"}`, "type-narrowed", "major"},
		{"type-widened", `{"type":"string"}`, `{"type":["string","number"]}`, "type-widened", "minor"},
		{"type-constraint-added", `{}`, `{"type":"string"}`, "type-narrowed", "major"},
		{"type-constraint-removed", `{"type":"string"}`, `{}`, "type-widened", "minor"},
		{"type-constraint-union-added", `{}`, `{"type":["string","null"]}`, "type-narrowed", "major"},
		{"type-constraint-union-removed", `{"type":["string","null"]}`, `{}`, "type-widened", "minor"},
		{"property-added", `{"properties":{"name":{"type":"string"}}}`, `{"properties":{"name":{"type":"string"},"email":{"type":"string"}}}`, "property-added", "minor"},
		{"property-removed", `{"properties":{"name":{},"email":{}}}`, `{"properties":{"name":{}}}`, "property-removed", "major"},
		{"required-added", `{"properties":{"name":{}}}`, `{"properties":{"name":{}},"required":["name"]}`, "required-added", "major"},
		{"required-removed", `{"required":["name"]}`, `{}`, "required-removed", "minor"},
		{"enum-value-added", `{"enum":["a","b"]}`, `{"enum":["a","b","c"]}`, "enum-value-added", "minor"},
		{"enum-value-removed", `{"enum":["a","b","c"]}`, `{"enum":["a","b"]}`, "enum-value-removed", "major"},
		{"enum-added", `{"type":"string"}`, `{"type":"string","enum":["a","b"]}`, "enum-added", "major"},
		{"enum-removed", `{"type":"string","enum":["a","b"]}`, `{"type":"string"}`, "enum-removed", "minor"},
		{"constraint-tightened", `{"minimum":0}`, `{"minimum":10}`, "constraint-tightened", "major"},
		{"constraint-loosened", `{"minimum":10}`, `{"minimum":0}`, "constraint-loosened", "minor"},
		{"minItems", `{"minItems":1}`, `{"minItems":2}`, "min-items-increased", "major"},
		{"maxItems", `{"maxItems":10}`, `{"maxItems":9}`, "max-items-decreased", "major"},
		{"additionalProperties-denied", `{"additionalProperties":true}`, `{"additionalProperties":false}`, "additional-properties-denied", "major"},
		{"additionalProperties-allowed", `{"additionalProperties":false}`, `{"additionalProperties":true}`, "additional-properties-allowed", "minor"},
		{"description", `{"description":"a"}`, `{"description":"b"}`, "description-changed", "patch"},
		{"title", `{"title":"a"}`, `{"title":"b"}`, "title-changed", "patch"},
		{"default", `{"default":1}`, `{"default":2}`, "default-changed", "patch"},
		{"examples", `{"examples":[1]}`, `{"examples":[2]}`, "examples-changed", "patch"},
		{"deprecated", `{"deprecated":false}`, `{"deprecated":true}`, "deprecated-changed", "patch"},
		{"readOnly", `{}`, `{"readOnly":true}`, "read-only-changed", "patch"},
		{"writeOnly", `{}`, `{"writeOnly":true}`, "write-only-changed", "patch"},
		{"anyOf-added", `{"anyOf":[{"type":"string"}]}`, `{"anyOf":[{"type":"string"},{"type":"null"}]}`, "anyof-option-added", "major"},
		{"anyOf-removed", `{"anyOf":[{"type":"string"},{"type":"null"}]}`, `{"anyOf":[{"type":"string"}]}`, "anyof-option-removed", "minor"},
		{"oneOf-added", `{"oneOf":[{"type":"string"}]}`, `{"oneOf":[{"type":"string"},{"type":"null"}]}`, "oneof-option-added", "major"},
		{"oneOf-removed", `{"oneOf":[{"type":"string"},{"type":"null"}]}`, `{"oneOf":[{"type":"string"}]}`, "oneof-option-removed", "minor"},
		{"allOf-added", `{"allOf":[{"type":"object"}]}`, `{"allOf":[{"type":"object"},{"required":["name"]}]}`, "allof-member-added", "major"},
		{"allOf-removed", `{"allOf":[{"type":"object"},{"required":["name"]}]}`, `{"allOf":[{"type":"object"}]}`, "allof-member-removed", "minor"},
		{"not", `{"not":{"type":"string"}}`, `{"not":{"type":"number"}}`, "not-schema-changed", "major"},
		{"dependentRequired-added", `{"dependentRequired":{"name":["email"]}}`, `{"dependentRequired":{"name":["email","phone"]}}`, "dependent-required-added", "major"},
		{"dependentRequired-removed", `{"dependentRequired":{"name":["email","phone"]}}`, `{"dependentRequired":{"name":["email"]}}`, "dependent-required-removed", "minor"},
		{"unknown", `{}`, `{"propertyNames":{"pattern":"x"}}`, "property-names-changed", "none"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			old, candidate := parse(t, test.old), parse(t, test.candidate)
			result := AssembleResult(Walk(old, candidate), candidate)
			if result.SuggestedBump != test.bump || len(result.Changes) != 1 || result.Changes[0].Category != string(test.category) {
				t.Fatalf("unexpected result %s", marshal(t, result))
			}
		})
	}
}

func TestOrderedValuesAndMissing(t *testing.T) {
	value := parse(t, `{"z":0,"10":10,"1":1,"b":2,"01":1,"4294967295":3,"4294967294":4,"z":9,"null":null}`).(*Object)
	expected := []string{"1", "10", "4294967294", "z", "b", "01", "4294967295", "null"}
	if !slices.Equal(value.Keys(), expected) || value.Get("null") != nil || value.Get("missing") != Undefined || value.Get("z") != float64(9) {
		t.Fatalf("unexpected keys or values %s", marshal(t, value))
	}
	value.Delete("z")
	value.Set("z", 1)
	if value.Keys()[len(expected)-1] != "z" {
		t.Fatal("reinserted key order was not preserved")
	}
	old := parse(t, `{"properties":{"b":{"type":"string"},"1":{},"a":{},"10":{}},"default":null}`)
	candidate := parse(t, `{"properties":{"z":{},"b":{"type":"number"},"2":{},"a":{}}}`)
	changes := Walk(old, candidate)
	paths := []string{"/default", "/properties/1", "/properties/10", "/properties/2", "/properties/z", "/properties/b/type"}
	if len(changes) != len(paths) {
		t.Fatalf("unexpected changes %s", marshal(t, changes))
	}
	for i, change := range changes {
		if change.Path != paths[i] {
			t.Fatalf("change %d path = %q, want %q", i, change.Path, paths[i])
		}
	}
	if !changes[0].OldValue.IsNull() || changes[0].NewValue.IsSet() {
		t.Fatal("lost explicit null/omission")
	}
	data, err := StringifyJSON(parse(t, `{"b":"<a>\u2028","1":9007199254740993,"a":1.0,"z":-0}`))
	if err != nil || string(data) != "{\"1\":9007199254740992,\"b\":\"<a>\u2028\",\"a\":1,\"z\":0}" {
		t.Fatalf("unexpected stringify %s (%v)", data, err)
	}
	if !DeepEqual(parse(t, `{"enum":[9007199254740993,1,-0]}`), parse(t, `{"enum":[9007199254740992,1.0,0.0]}`)) {
		t.Fatal("number equality differs from JavaScript")
	}
}

func TestRefResolutionAndWarnings(t *testing.T) {
	schema := parse(t, `{"properties":{"a":{"$ref":"#/$defs/A","title":"first"},"b":{"$ref":"#/$defs/A","title":"later"},"missing":{"$ref":"#/bad"},"external":{"$ref":"https://example.test/s.json"}},"$defs":{"A":{"type":"object","properties":{"child":{"$ref":"#/$defs/A"}}}}}`)
	before := marshal(t, schema)
	refs := ExtractRefs(schema)
	if len(refs) != 5 || refs[0].Path != "/properties/a" || refs[4].Path != "/$defs/A/properties/child" {
		t.Fatalf("refs: %v", refs)
	}
	result := ResolveRefs(schema)
	expectedWarnings := []string{
		"Circular reference detected: #/$defs/A at /properties/a/properties/child",
		"Reference not found: #/bad at /properties/missing",
		"External reference not resolved: https://example.test/s.json at /properties/external",
	}
	if !slices.Equal(result.Warnings, expectedWarnings) {
		t.Fatalf("warnings = %v", result.Warnings)
	}
	resolved := result.Schema.(*Object).Get("properties").(*Object)
	if resolved.Get("a") != resolved.Get("b") || resolved.Get("b").(*Object).Get("title") != "first" {
		t.Fatal("resolver cache precedence differs")
	}
	if !HasUnresolvedRefs(result.Schema) || marshal(t, schema) != before {
		t.Fatal("resolver changed source or lost unresolved references")
	}
	validation := ValidateRefs(schema)
	if validation.Valid || !slices.Equal(validation.Errors, []string{"Invalid reference at /properties/missing: #/bad not found"}) {
		t.Fatalf("validation: %#v", validation)
	}
}

func TestCompositionContextAndFormatting(t *testing.T) {
	old := parse(t, `{"$schema":"outer","oneOf":[{"type":"object","properties":{"tag":{"const":"a"}},"required":["tag"]},{"type":"object","properties":{"tag":{"const":"b"}},"required":["tag"]}]}`)
	candidate := parse(t, `{"$schema":"outer","oneOf":[{"type":"object","properties":{"tag":{"const":"a"},"a/b~c":{}},"required":["tag"]},{"type":"object","properties":{"tag":{"const":"b"}},"required":["tag"]}]}`)
	changes := Walk(old, candidate)
	if len(changes) != 1 {
		t.Fatalf("changes: %s", marshal(t, changes))
	}
	change := changes[0]
	addition, ok := change.PropertyAddition.Get()
	if !ok || !addition.DisjointOneOf.Or(false) || addition.Uncertain.IsSet() || addition.Name != "a/b~c" ||
		!slices.Equal(addition.SchemaDialects.Or(nil), types.Array[any]{"outer", "outer"}) {
		t.Fatalf("property context: %s", marshal(t, change))
	}
	if change.Path != "/oneOf/0/properties/a~1b~0c" || FormatChangeMessage(change) != "Property added at /oneOf/0/properties/[a/b~c]" {
		t.Fatalf("change %s", marshal(t, change))
	}
	old = parse(t, `{"oneOf":[{"properties":{}},{}],"unevaluatedProperties":false}`)
	candidate = parse(t, `{"oneOf":[{"properties":{"x":{}}},{}],"unevaluatedProperties":false}`)
	change = Walk(old, candidate)[0]
	addition, ok = change.PropertyAddition.Get()
	if !ok || !addition.Uncertain.Or(false) {
		t.Fatalf("uncertain context missing from %s", marshal(t, change))
	}
	enumChanges := Walk(parse(t, `{"const":null}`), parse(t, `{"enum":[null]}`))
	if len(enumChanges) != 2 {
		t.Fatal(enumChanges)
	}
	for _, change := range enumChanges {
		if !change.EnumConstraintEquivalent.Or(false) || Classify(change) != types.SeverityNonBreaking {
			t.Fatalf("equivalence: %s", marshal(t, change))
		}
	}
}

func TestFixtureBumps(t *testing.T) {
	read := func(name string) any {
		t.Helper()
		data, err := os.ReadFile(filepath.Join("..", "..", "..", "tests", "fixtures", "json-schema", "order-"+name+".json"))
		if err != nil {
			t.Fatal(err)
		}
		return ResolveRefs(parse(t, string(data))).Schema
	}
	old := read("base")
	for _, test := range []struct {
		name string
		bump SuggestedBump
	}{
		{"identical", "none"}, {"type-changed", "major"}, {"field-removed", "major"}, {"required-added", "major"}, {"enum-value-removed", "major"},
		{"constraint-tightened", "major"}, {"additional-props-denied", "major"}, {"optional-field-added", "minor"}, {"enum-value-added", "minor"}, {"description-changed", "patch"},
	} {
		t.Run(test.name, func(t *testing.T) {
			candidate := read(test.name)
			result := AssembleResult(Walk(old, candidate), candidate)
			if result.SuggestedBump != test.bump {
				t.Fatalf("result: %s", marshal(t, result))
			}
		})
	}
}

func TestDepthLimitAndClassificationHook(t *testing.T) {
	old, candidate := NewObject(), NewObject(Member{"type", "string"})
	for range DefaultMaxDepth + 1 {
		old = NewObject(Member{"items", old})
		candidate = NewObject(Member{"items", candidate})
	}
	if changes := Walk(old, candidate); len(changes) != 0 {
		t.Fatalf("depth limit: %s", marshal(t, changes))
	}
	candidate = parse(t, `{"properties":{"name":{}},"required":["name"]}`).(*Object)
	changes := Walk(NewObject(), candidate)
	defaultResult := AssembleResult(changes, candidate)
	if defaultResult.Summary.Breaking != 2 {
		t.Fatal(defaultResult)
	}
	custom := AssembleResult(changes, candidate, AssembleOptions{
		Contract: "schema", ClassifyFn: func(change RawChange, schema any) ChangeSeverity {
			if schema != candidate {
				t.Fatal("schema context lost")
			}
			return types.SeverityUnknown
		},
	})
	if custom.Contract != "schema" || custom.Summary.Unknown != 2 || custom.SuggestedBump != types.SuggestedBumpNone {
		t.Fatal(custom)
	}
	if !strings.Contains(marshal(t, AssembleResult(nil, candidate)), `"changes":[]`) {
		t.Fatal("empty results must serialize as arrays")
	}
}

func TestSharedUtilities(t *testing.T) {
	a, b := parse(t, `[]`), parse(t, `[]`)
	if !StrictEqual(a, a) || StrictEqual(a, b) || !DeepEqual(a, b) {
		t.Fatal("array identity and structural equality must differ")
	}
	if !ArraysEqual([]string{"string", "null"}, []string{"null", "string"}) ||
		!ArraysEqual([]any{1, 2.0}, []any{2, 1.0}) ||
		ArraysEqual([]string{"string", "string"}, []string{"string", "null"}) {
		t.Fatal("type array comparison failed")
	}
	if JoinPath("/root", "a/b~c", "") != "/root/a~1b~0c/" ||
		DecodeJSONPointerSegment("a~1b~0c") != "a/b~c" {
		t.Fatal("pointer escaping failed")
	}
	schema := parse(t, `{"properties":{"a/b~c":{}},"required":["a/b~c"]}`)
	changes := Walk(NewObject(), schema)
	batch := ClassifyAll(changes, schema)
	if len(batch) != 2 || batch[&changes[0]] != types.SeverityBreaking ||
		batch[&changes[1]] != types.SeverityBreaking {
		t.Fatalf("batch classification: %v", batch)
	}
	if ClassifyAll(changes)[&changes[0]] != types.SeverityNonBreaking ||
		!ClassificationSets.Breaking[types.ChangeTypeRequiredAdded] {
		t.Fatal("default classification changed")
	}
}

func TestReferenceNonObjectSiblingsAndArrayPointers(t *testing.T) {
	document := parse(t, `{"items":[false,{"type":"string"}],"properties":{"x":{"$ref":"#/items/0","title":"x"},"y":{"$ref":"#/items/1suffix"},"z":{"$ref":"#/items/-1"}}}`)
	resolved := ResolveRefs(document)
	if !slices.Equal(resolved.Warnings, []string{"Reference not found: #/items/-1 at /properties/z"}) {
		t.Fatalf("warnings: %v", resolved.Warnings)
	}
	properties := resolved.Schema.(*Object).Get("properties").(*Object)
	if !DeepEqual(properties.Get("x"), parse(t, `{"allOf":[false,{"title":"x"}]}`)) ||
		!DeepEqual(properties.Get("y"), parse(t, `{"type":"string"}`)) {
		t.Fatalf("resolved properties: %s", marshal(t, properties))
	}
}

func TestQuotedChangeMessages(t *testing.T) {
	const value = "a\"b\\c\nline"
	for _, tc := range []struct {
		category ChangeType
		want     string
	}{
		{"required-added", `Field "a\"b\\c\nline" made required`},
		{"required-removed", `Field "a\"b\\c\nline" made optional`},
		{"format-added", `Format "a\"b\\c\nline" added`},
		{"format-removed", `Format "a\"b\\c\nline" removed`},
		{"format-changed", `Format changed from "a\"b\\c\nline" to "a\"b\\c\nline"`},
		{"enum-value-added", `Enum value "a\"b\\c\nline" added`},
	} {
		got := FormatChangeMessage(raw("/field", tc.category, value, value))
		if want := tc.want + " at /field"; got != want {
			t.Errorf("%s: got %q, want %q", tc.category, got, want)
		}
	}
	got := FormatChangeMessage(raw(`/max"Size`, "constraint-tightened", 2, 1))
	if want := `Constraint "max\"Size" tightened from 2 to 1 at /max"Size`; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
