// SPDX-License-Identifier: Apache-2.0

package jsonschema

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/contractual-dev/contractual/native/packages/differs/core"
	"github.com/contractual-dev/contractual/native/packages/types"
)

func parseSchema(t *testing.T, source string) any {
	t.Helper()
	value, err := core.ParseJSON([]byte(source))
	if err != nil {
		t.Fatal(err)
	}
	return value
}

// The first 50 cases use the schemas and options from
// tests/e2e/14-strands-conformance.test.ts. Expected results record the
// TypeScript API's full response, including ordered traces and nullable fields.
func TestStrandsConformance(t *testing.T) {
	cases := []struct {
		name          string
		source        string
		target        string
		options       CompareOptions
		want          string
		compatibility StrandsCompatibility
	}{
		{
			name:          "identical schemas return equal version",
			source:        `{"type":"object","properties":{"name":{"type":"string"}}}`,
			target:        `{"type":"object","properties":{"name":{"type":"string"}}}`,
			options:       CompareOptions{},
			want:          `{"version":"equal","traces":[],"newVersion":null}`,
			compatibility: StrandsCompatible,
		},
		{
			name:          "no changes returns equal with currentVersion",
			source:        `{"type":"string"}`,
			target:        `{"type":"string"}`,
			options:       CompareOptions{CurrentVersion: "1.0.0"},
			want:          `{"version":"equal","traces":[],"newVersion":{"major":1,"minor":0,"patch":0,"version":"1.0.0"}}`,
			compatibility: StrandsCompatible,
		},
		{
			name:          "format-added is patch",
			source:        `{"type":"string"}`,
			target:        `{"type":"string","format":"email"}`,
			options:       CompareOptions{CurrentVersion: "1.0.0"},
			want:          `{"version":"patch","traces":[{"compatibility":"compatible","left":null,"right":"/format"}],"newVersion":{"major":1,"minor":0,"patch":1,"version":"1.0.1"}}`,
			compatibility: StrandsCompatible,
		},
		{
			name:          "format-removed is patch",
			source:        `{"type":"string","format":"email"}`,
			target:        `{"type":"string"}`,
			options:       CompareOptions{CurrentVersion: "1.0.0"},
			want:          `{"version":"patch","traces":[{"compatibility":"compatible","left":"/format","right":null}],"newVersion":{"major":1,"minor":0,"patch":1,"version":"1.0.1"}}`,
			compatibility: StrandsCompatible,
		},
		{
			name:          "format-changed is patch",
			source:        `{"type":"string","format":"email"}`,
			target:        `{"type":"string","format":"uri"}`,
			options:       CompareOptions{CurrentVersion: "1.0.0"},
			want:          `{"version":"patch","traces":[{"compatibility":"compatible","left":"/format","right":"/format"}],"newVersion":{"major":1,"minor":0,"patch":1,"version":"1.0.1"}}`,
			compatibility: StrandsCompatible,
		},
		{
			name:          "type change is breaking (major)",
			source:        `{"type":"string"}`,
			target:        `{"type":"number"}`,
			options:       CompareOptions{CurrentVersion: "1.0.0"},
			want:          `{"version":"major","traces":[{"compatibility":"incompatible","left":"/type","right":"/type"}],"newVersion":{"major":2,"minor":0,"patch":0,"version":"2.0.0"}}`,
			compatibility: StrandsIncompatible,
		},
		{
			name:          "type narrowed is breaking",
			source:        `{"type":["string","number"]}`,
			target:        `{"type":"string"}`,
			options:       CompareOptions{},
			want:          `{"version":"major","traces":[{"compatibility":"incompatible","left":"/type","right":"/type"}],"newVersion":null}`,
			compatibility: StrandsIncompatible,
		},
		{
			name:          "type widened is non-breaking (minor)",
			source:        `{"type":"string"}`,
			target:        `{"type":["string","number"]}`,
			options:       CompareOptions{CurrentVersion: "1.0.0"},
			want:          `{"version":"minor","traces":[{"compatibility":"compatible","left":"/type","right":"/type"}],"newVersion":{"major":1,"minor":1,"patch":0,"version":"1.1.0"}}`,
			compatibility: StrandsCompatible,
		},
		{
			name:          "property-added is non-breaking (minor)",
			source:        `{"type":"object","properties":{"name":{"type":"string"}}}`,
			target:        `{"type":"object","properties":{"name":{"type":"string"},"email":{"type":"string"}}}`,
			options:       CompareOptions{},
			want:          `{"version":"minor","traces":[{"compatibility":"compatible","left":null,"right":"/properties/email"}],"newVersion":null}`,
			compatibility: StrandsCompatible,
		},
		{
			name:          "property-removed is breaking (major)",
			source:        `{"type":"object","properties":{"name":{"type":"string"},"email":{"type":"string"}}}`,
			target:        `{"type":"object","properties":{"name":{"type":"string"}}}`,
			options:       CompareOptions{},
			want:          `{"version":"major","traces":[{"compatibility":"incompatible","left":"/properties/email","right":null}],"newVersion":null}`,
			compatibility: StrandsIncompatible,
		},
		{
			name:          "required-added is breaking",
			source:        `{"type":"object","properties":{"name":{"type":"string"}}}`,
			target:        `{"type":"object","properties":{"name":{"type":"string"}},"required":["name"]}`,
			options:       CompareOptions{},
			want:          `{"version":"major","traces":[{"compatibility":"incompatible","left":null,"right":"/required"}],"newVersion":null}`,
			compatibility: StrandsIncompatible,
		},
		{
			name:          "required-removed is non-breaking",
			source:        `{"type":"object","properties":{"name":{"type":"string"}},"required":["name"]}`,
			target:        `{"type":"object","properties":{"name":{"type":"string"}}}`,
			options:       CompareOptions{},
			want:          `{"version":"minor","traces":[{"compatibility":"compatible","left":"/required","right":null}],"newVersion":null}`,
			compatibility: StrandsCompatible,
		},
		{
			name:          "enum-value-added is non-breaking",
			source:        `{"type":"string","enum":["a","b"]}`,
			target:        `{"type":"string","enum":["a","b","c"]}`,
			options:       CompareOptions{},
			want:          `{"version":"minor","traces":[{"compatibility":"compatible","left":null,"right":"/enum"}],"newVersion":null}`,
			compatibility: StrandsCompatible,
		},
		{
			name:          "enum-value-removed is breaking",
			source:        `{"type":"string","enum":["a","b","c"]}`,
			target:        `{"type":"string","enum":["a","b"]}`,
			options:       CompareOptions{},
			want:          `{"version":"major","traces":[{"compatibility":"incompatible","left":"/enum","right":null}],"newVersion":null}`,
			compatibility: StrandsIncompatible,
		},
		{
			name:          "enum-added is breaking",
			source:        `{"type":"string"}`,
			target:        `{"type":"string","enum":["a","b"]}`,
			options:       CompareOptions{},
			want:          `{"version":"major","traces":[{"compatibility":"incompatible","left":null,"right":"/enum"}],"newVersion":null}`,
			compatibility: StrandsIncompatible,
		},
		{
			name:          "enum-removed is non-breaking",
			source:        `{"type":"string","enum":["a","b"]}`,
			target:        `{"type":"string"}`,
			options:       CompareOptions{},
			want:          `{"version":"minor","traces":[{"compatibility":"compatible","left":"/enum","right":null}],"newVersion":null}`,
			compatibility: StrandsCompatible,
		},
		{
			name:          "constraint-tightened is breaking",
			source:        `{"type":"number","minimum":0}`,
			target:        `{"type":"number","minimum":10}`,
			options:       CompareOptions{},
			want:          `{"version":"major","traces":[{"compatibility":"incompatible","left":"/minimum","right":"/minimum"}],"newVersion":null}`,
			compatibility: StrandsIncompatible,
		},
		{
			name:          "constraint-loosened is non-breaking",
			source:        `{"type":"number","minimum":10}`,
			target:        `{"type":"number","minimum":0}`,
			options:       CompareOptions{},
			want:          `{"version":"minor","traces":[{"compatibility":"compatible","left":"/minimum","right":"/minimum"}],"newVersion":null}`,
			compatibility: StrandsCompatible,
		},
		{
			name:          "minItems-increased is breaking",
			source:        `{"type":"array","items":{"type":"string"},"minItems":1}`,
			target:        `{"type":"array","items":{"type":"string"},"minItems":5}`,
			options:       CompareOptions{},
			want:          `{"version":"major","traces":[{"compatibility":"incompatible","left":"/minItems","right":"/minItems"}],"newVersion":null}`,
			compatibility: StrandsIncompatible,
		},
		{
			name:          "maxItems-decreased is breaking",
			source:        `{"type":"array","items":{"type":"string"},"maxItems":10}`,
			target:        `{"type":"array","items":{"type":"string"},"maxItems":5}`,
			options:       CompareOptions{},
			want:          `{"version":"major","traces":[{"compatibility":"incompatible","left":"/maxItems","right":"/maxItems"}],"newVersion":null}`,
			compatibility: StrandsIncompatible,
		},
		{
			name:          "additionalProperties denied is breaking",
			source:        `{"type":"object","properties":{"name":{"type":"string"}}}`,
			target:        `{"type":"object","properties":{"name":{"type":"string"}},"additionalProperties":false}`,
			options:       CompareOptions{},
			want:          `{"version":"major","traces":[{"compatibility":"incompatible","left":"/additionalProperties","right":"/additionalProperties"}],"newVersion":null}`,
			compatibility: StrandsIncompatible,
		},
		{
			name:          "additionalProperties allowed is non-breaking",
			source:        `{"type":"object","properties":{"name":{"type":"string"}},"additionalProperties":false}`,
			target:        `{"type":"object","properties":{"name":{"type":"string"}}}`,
			options:       CompareOptions{},
			want:          `{"version":"minor","traces":[{"compatibility":"compatible","left":"/additionalProperties","right":"/additionalProperties"}],"newVersion":null}`,
			compatibility: StrandsCompatible,
		},
		{
			name:          "description-changed is patch",
			source:        `{"type":"string","description":"Old description"}`,
			target:        `{"type":"string","description":"New description"}`,
			options:       CompareOptions{},
			want:          `{"version":"patch","traces":[{"compatibility":"compatible","left":"/description","right":"/description"}],"newVersion":null}`,
			compatibility: StrandsCompatible,
		},
		{
			name:          "title-changed is patch",
			source:        `{"type":"string","title":"Old title"}`,
			target:        `{"type":"string","title":"New title"}`,
			options:       CompareOptions{},
			want:          `{"version":"patch","traces":[{"compatibility":"compatible","left":"/title","right":"/title"}],"newVersion":null}`,
			compatibility: StrandsCompatible,
		},
		{
			name:          "default-changed is patch",
			source:        `{"type":"string","default":"old"}`,
			target:        `{"type":"string","default":"new"}`,
			options:       CompareOptions{},
			want:          `{"version":"patch","traces":[{"compatibility":"compatible","left":"/default","right":"/default"}],"newVersion":null}`,
			compatibility: StrandsCompatible,
		},
		{
			name:          "examples-changed is patch",
			source:        `{"type":"string","examples":["old"]}`,
			target:        `{"type":"string","examples":["new"]}`,
			options:       CompareOptions{},
			want:          `{"version":"patch","traces":[{"compatibility":"compatible","left":"/examples","right":"/examples"}],"newVersion":null}`,
			compatibility: StrandsCompatible,
		},
		{
			name:          "deprecated-changed is patch",
			source:        `{"type":"string"}`,
			target:        `{"type":"string","deprecated":true}`,
			options:       CompareOptions{},
			want:          `{"version":"patch","traces":[{"compatibility":"compatible","left":"/deprecated","right":"/deprecated"}],"newVersion":null}`,
			compatibility: StrandsCompatible,
		},
		{
			name:          "readOnly-changed is patch",
			source:        `{"type":"string"}`,
			target:        `{"type":"string","readOnly":true}`,
			options:       CompareOptions{},
			want:          `{"version":"patch","traces":[{"compatibility":"compatible","left":"/readOnly","right":"/readOnly"}],"newVersion":null}`,
			compatibility: StrandsCompatible,
		},
		{
			name:          "writeOnly-changed is patch",
			source:        `{"type":"string"}`,
			target:        `{"type":"string","writeOnly":true}`,
			options:       CompareOptions{},
			want:          `{"version":"patch","traces":[{"compatibility":"compatible","left":"/writeOnly","right":"/writeOnly"}],"newVersion":null}`,
			compatibility: StrandsCompatible,
		},
		{
			name:          "anyOf option added is breaking",
			source:        `{"anyOf":[{"type":"string"},{"type":"number"}]}`,
			target:        `{"anyOf":[{"type":"string"},{"type":"number"},{"type":"boolean"}]}`,
			options:       CompareOptions{},
			want:          `{"version":"major","traces":[{"compatibility":"incompatible","left":null,"right":"/anyOf/2"}],"newVersion":null}`,
			compatibility: StrandsIncompatible,
		},
		{
			name:          "anyOf option removed is non-breaking",
			source:        `{"anyOf":[{"type":"string"},{"type":"number"},{"type":"boolean"}]}`,
			target:        `{"anyOf":[{"type":"string"},{"type":"number"}]}`,
			options:       CompareOptions{},
			want:          `{"version":"minor","traces":[{"compatibility":"compatible","left":"/anyOf/2","right":null}],"newVersion":null}`,
			compatibility: StrandsCompatible,
		},
		{
			name:          "oneOf option added is breaking",
			source:        `{"oneOf":[{"type":"string"},{"type":"number"}]}`,
			target:        `{"oneOf":[{"type":"string"},{"type":"number"},{"type":"boolean"}]}`,
			options:       CompareOptions{},
			want:          `{"version":"major","traces":[{"compatibility":"incompatible","left":null,"right":"/oneOf/2"}],"newVersion":null}`,
			compatibility: StrandsIncompatible,
		},
		{
			name:          "oneOf option removed is non-breaking",
			source:        `{"oneOf":[{"type":"string"},{"type":"number"},{"type":"boolean"}]}`,
			target:        `{"oneOf":[{"type":"string"},{"type":"number"}]}`,
			options:       CompareOptions{},
			want:          `{"version":"minor","traces":[{"compatibility":"compatible","left":"/oneOf/2","right":null}],"newVersion":null}`,
			compatibility: StrandsCompatible,
		},
		{
			name:          "allOf member added is breaking",
			source:        `{"allOf":[{"type":"object","properties":{"a":{"type":"string"}}}]}`,
			target:        `{"allOf":[{"type":"object","properties":{"a":{"type":"string"}}},{"type":"object","properties":{"b":{"type":"number"}}}]}`,
			options:       CompareOptions{},
			want:          `{"version":"major","traces":[{"compatibility":"incompatible","left":null,"right":"/allOf/1"}],"newVersion":null}`,
			compatibility: StrandsIncompatible,
		},
		{
			name:          "allOf member removed is non-breaking",
			source:        `{"allOf":[{"type":"object","properties":{"a":{"type":"string"}}},{"type":"object","properties":{"b":{"type":"number"}}}]}`,
			target:        `{"allOf":[{"type":"object","properties":{"a":{"type":"string"}}}]}`,
			options:       CompareOptions{},
			want:          `{"version":"minor","traces":[{"compatibility":"compatible","left":"/allOf/1","right":null}],"newVersion":null}`,
			compatibility: StrandsCompatible,
		},
		{
			name:          "not schema changed is breaking",
			source:        `{"not":{"type":"string"}}`,
			target:        `{"not":{"type":"number"}}`,
			options:       CompareOptions{},
			want:          `{"version":"major","traces":[{"compatibility":"incompatible","left":"/not","right":"/not"}],"newVersion":null}`,
			compatibility: StrandsIncompatible,
		},
		{
			name:          "dependentRequired-added is breaking",
			source:        `{"type":"object","properties":{"creditCard":{"type":"string"},"billingAddress":{"type":"string"}}}`,
			target:        `{"type":"object","properties":{"creditCard":{"type":"string"},"billingAddress":{"type":"string"}},"dependentRequired":{"creditCard":["billingAddress"]}}`,
			options:       CompareOptions{},
			want:          `{"version":"major","traces":[{"compatibility":"incompatible","left":null,"right":"/dependentRequired/creditCard"}],"newVersion":null}`,
			compatibility: StrandsIncompatible,
		},
		{
			name:          "dependentRequired-removed is non-breaking",
			source:        `{"type":"object","properties":{"creditCard":{"type":"string"},"billingAddress":{"type":"string"}},"dependentRequired":{"creditCard":["billingAddress"]}}`,
			target:        `{"type":"object","properties":{"creditCard":{"type":"string"},"billingAddress":{"type":"string"}}}`,
			options:       CompareOptions{},
			want:          `{"version":"minor","traces":[{"compatibility":"compatible","left":"/dependentRequired/creditCard","right":null}],"newVersion":null}`,
			compatibility: StrandsCompatible,
		},
		{
			name:          "traces have correct format",
			source:        `{"type":"string"}`,
			target:        `{"type":"number"}`,
			options:       CompareOptions{},
			want:          `{"version":"major","traces":[{"compatibility":"incompatible","left":"/type","right":"/type"}],"newVersion":null}`,
			compatibility: StrandsIncompatible,
		},
		{
			name:          "breaking changes have incompatible traces",
			source:        `{"type":"string"}`,
			target:        `{"type":"number"}`,
			options:       CompareOptions{},
			want:          `{"version":"major","traces":[{"compatibility":"incompatible","left":"/type","right":"/type"}],"newVersion":null}`,
			compatibility: StrandsIncompatible,
		},
		{
			name:          "non-breaking changes have compatible traces",
			source:        `{"type":"string"}`,
			target:        `{"type":["string","number"]}`,
			options:       CompareOptions{},
			want:          `{"version":"minor","traces":[{"compatibility":"compatible","left":"/type","right":"/type"}],"newVersion":null}`,
			compatibility: StrandsCompatible,
		},
		{
			name:          "computes newVersion correctly for major bump",
			source:        `{"type":"string"}`,
			target:        `{"type":"number"}`,
			options:       CompareOptions{CurrentVersion: "1.2.3"},
			want:          `{"version":"major","traces":[{"compatibility":"incompatible","left":"/type","right":"/type"}],"newVersion":{"major":2,"minor":0,"patch":0,"version":"2.0.0"}}`,
			compatibility: StrandsIncompatible,
		},
		{
			name:          "computes newVersion correctly for minor bump",
			source:        `{"type":"string"}`,
			target:        `{"type":["string","number"]}`,
			options:       CompareOptions{CurrentVersion: "1.2.3"},
			want:          `{"version":"minor","traces":[{"compatibility":"compatible","left":"/type","right":"/type"}],"newVersion":{"major":1,"minor":3,"patch":0,"version":"1.3.0"}}`,
			compatibility: StrandsCompatible,
		},
		{
			name:          "computes newVersion correctly for patch bump",
			source:        `{"type":"string","description":"old"}`,
			target:        `{"type":"string","description":"new"}`,
			options:       CompareOptions{CurrentVersion: "1.2.3"},
			want:          `{"version":"patch","traces":[{"compatibility":"compatible","left":"/description","right":"/description"}],"newVersion":{"major":1,"minor":2,"patch":4,"version":"1.2.4"}}`,
			compatibility: StrandsCompatible,
		},
		{
			name:          "handles v-prefix in currentVersion",
			source:        `{"type":"string"}`,
			target:        `{"type":"number"}`,
			options:       CompareOptions{CurrentVersion: "v1.2.3"},
			want:          `{"version":"major","traces":[{"compatibility":"incompatible","left":"/type","right":"/type"}],"newVersion":{"major":2,"minor":0,"patch":0,"version":"2.0.0"}}`,
			compatibility: StrandsIncompatible,
		},
		{
			name:          "newVersion is null when currentVersion not provided",
			source:        `{"type":"string"}`,
			target:        `{"type":"number"}`,
			options:       CompareOptions{},
			want:          `{"version":"major","traces":[{"compatibility":"incompatible","left":"/type","right":"/type"}],"newVersion":null}`,
			compatibility: StrandsIncompatible,
		},
		{
			name:          "returns incompatible for breaking changes",
			source:        `{"type":"string"}`,
			target:        `{"type":"number"}`,
			options:       CompareOptions{},
			want:          `{"version":"major","traces":[{"compatibility":"incompatible","left":"/type","right":"/type"}],"newVersion":null}`,
			compatibility: StrandsIncompatible,
		},
		{
			name:          "returns compatible for non-breaking changes",
			source:        `{"type":"string"}`,
			target:        `{"type":["string","number"]}`,
			options:       CompareOptions{},
			want:          `{"version":"minor","traces":[{"compatibility":"compatible","left":"/type","right":"/type"}],"newVersion":null}`,
			compatibility: StrandsCompatible,
		},
		{
			name:          "returns compatible for patch changes",
			source:        `{"type":"string","description":"old"}`,
			target:        `{"type":"string","description":"new"}`,
			options:       CompareOptions{},
			want:          `{"version":"patch","traces":[{"compatibility":"compatible","left":"/description","right":"/description"}],"newVersion":null}`,
			compatibility: StrandsCompatible,
		},
		{
			name:          "returns compatible for identical schemas",
			source:        `{"type":"string"}`,
			target:        `{"type":"string"}`,
			options:       CompareOptions{},
			want:          `{"version":"equal","traces":[],"newVersion":null}`,
			compatibility: StrandsCompatible,
		},
		// Additional boundary cases for the native representation.
		{
			name:          "Unknown only",
			source:        `{"propertyNames":{"type":"string"}}`,
			target:        `{"propertyNames":{"type":"number"}}`,
			options:       CompareOptions{CurrentVersion: "1.2.3"},
			want:          `{"version":null,"traces":[{"compatibility":"unknown","left":"/propertyNames","right":"/propertyNames"}],"newVersion":null}`,
			compatibility: StrandsUnknown,
		},
		{
			name:          "Unknown and patch",
			source:        `{"description":"old","propertyNames":{"type":"string"}}`,
			target:        `{"description":"new","propertyNames":{"type":"number"}}`,
			options:       CompareOptions{CurrentVersion: "1.2.3"},
			want:          `{"version":null,"traces":[{"compatibility":"compatible","left":"/description","right":"/description"},{"compatibility":"unknown","left":"/propertyNames","right":"/propertyNames"}],"newVersion":null}`,
			compatibility: StrandsUnknown,
		},
		{
			name:          "Unknown and minor",
			source:        `{"type":"string","propertyNames":{"type":"string"}}`,
			target:        `{"type":["string","number"],"propertyNames":{"type":"number"}}`,
			options:       CompareOptions{CurrentVersion: "1.2.3"},
			want:          `{"version":"minor","traces":[{"compatibility":"compatible","left":"/type","right":"/type"},{"compatibility":"unknown","left":"/propertyNames","right":"/propertyNames"}],"newVersion":{"major":1,"minor":3,"patch":0,"version":"1.3.0"}}`,
			compatibility: StrandsUnknown,
		},
		{
			name:          "Unknown and breaking",
			source:        `{"type":"string","propertyNames":{"type":"string"}}`,
			target:        `{"type":"number","propertyNames":{"type":"number"}}`,
			options:       CompareOptions{CurrentVersion: "1.2.3"},
			want:          `{"version":"major","traces":[{"compatibility":"incompatible","left":"/type","right":"/type"},{"compatibility":"unknown","left":"/propertyNames","right":"/propertyNames"}],"newVersion":{"major":2,"minor":0,"patch":0,"version":"2.0.0"}}`,
			compatibility: StrandsIncompatible,
		},
		{
			name:          "Property order and pointers",
			source:        `{"properties":{"1":{"type":"number"},"2":{"type":"string"},"a/b~c":{"type":"string"},"z":{"type":"string"}}}`,
			target:        `{"properties":{"1":{"type":"integer"},"2":{"type":"integer"},"a/b~c":{"type":"integer"},"last":{"type":"string"}}}`,
			options:       CompareOptions{CurrentVersion: "1.2.3"},
			want:          `{"version":"major","traces":[{"compatibility":"incompatible","left":"/properties/z","right":null},{"compatibility":"compatible","left":null,"right":"/properties/last"},{"compatibility":"incompatible","left":"/properties/1/type","right":"/properties/1/type"},{"compatibility":"incompatible","left":"/properties/2/type","right":"/properties/2/type"},{"compatibility":"incompatible","left":"/properties/a~1b~0c/type","right":"/properties/a~1b~0c/type"}],"newVersion":{"major":2,"minor":0,"patch":0,"version":"2.0.0"}}`,
			compatibility: StrandsIncompatible,
		},
		{
			name:          "Enum JSON null and object",
			source:        `{"enum":[null,{"z":1,"a":2}]}`,
			target:        `{"enum":[{"a":2,"z":1},false],"description":null}`,
			options:       CompareOptions{CurrentVersion: "1.2.3"},
			want:          `{"version":"major","traces":[{"compatibility":"compatible","left":"/description","right":"/description"},{"compatibility":"incompatible","left":"/enum","right":null},{"compatibility":"compatible","left":null,"right":"/enum"}],"newVersion":{"major":2,"minor":0,"patch":0,"version":"2.0.0"}}`,
			compatibility: StrandsIncompatible,
		},
		{
			name:          "Number rounding",
			source:        `{"minimum":9007199254740992}`,
			target:        `{"minimum":9007199254740992}`,
			options:       CompareOptions{CurrentVersion: "9007199254740993.00.000"},
			want:          `{"version":"equal","traces":[],"newVersion":{"major":9007199254740992,"minor":0,"patch":0,"version":"9007199254740992.0.0"}}`,
			compatibility: StrandsCompatible,
		},
		{
			name:          "Permissive version prefix",
			source:        `{"description":"a"}`,
			target:        `{"description":"b"}`,
			options:       CompareOptions{CurrentVersion: "v001.002.003bad suffix"},
			want:          `{"version":"patch","traces":[{"compatibility":"compatible","left":"/description","right":"/description"}],"newVersion":{"major":1,"minor":2,"patch":4,"version":"1.2.4"}}`,
			compatibility: StrandsCompatible,
		},
		{
			name:          "Invalid version",
			source:        `{"type":"string"}`,
			target:        `{"type":"integer"}`,
			options:       CompareOptions{CurrentVersion: " 1.2.3"},
			want:          `{"version":"major","traces":[{"compatibility":"incompatible","left":"/type","right":"/type"}],"newVersion":null}`,
			compatibility: StrandsIncompatible,
		},
		{
			name:          "Large version",
			source:        `{"description":"a"}`,
			target:        `{"description":"b"}`,
			options:       CompareOptions{CurrentVersion: "1000000000000000000000.2.3"},
			want:          `{"version":"patch","traces":[{"compatibility":"compatible","left":"/description","right":"/description"}],"newVersion":{"major":1e+21,"minor":2,"patch":4,"version":"1e+21.2.4"}}`,
			compatibility: StrandsCompatible,
		},
		{
			name:          "Overflow version",
			source:        `{}`,
			target:        `{}`,
			options:       CompareOptions{CurrentVersion: strings.Repeat("9", 400) + ".2.3"},
			want:          `{"version":"equal","traces":[],"newVersion":{"major":null,"minor":2,"patch":3,"version":"Infinity.2.3"}}`,
			compatibility: StrandsCompatible,
		},
		{
			name:          "Schema draft option",
			source:        `{"type":"string"}`,
			target:        `{"type":"integer"}`,
			options:       CompareOptions{CurrentVersion: "1.2.3", Draft: Draft202012},
			want:          `{"version":"major","traces":[{"compatibility":"incompatible","left":"/type","right":"/type"}],"newVersion":{"major":2,"minor":0,"patch":0,"version":"2.0.0"}}`,
			compatibility: StrandsIncompatible,
		},
		{
			name:          "Reference resolution",
			source:        `{"properties":{"x":{"$ref":"#/$defs/X"}},"$defs":{"X":{"type":"string"}}}`,
			target:        `{"properties":{"x":{"$ref":"#/$defs/X"}},"$defs":{"X":{"type":"number"}}}`,
			options:       CompareOptions{CurrentVersion: "1.2.3"},
			want:          `{"version":"major","traces":[{"compatibility":"incompatible","left":"/properties/x/type","right":"/properties/x/type"}],"newVersion":{"major":2,"minor":0,"patch":0,"version":"2.0.0"}}`,
			compatibility: StrandsIncompatible,
		},
		{
			name:          "Boolean schemas",
			source:        `true`,
			target:        `false`,
			options:       CompareOptions{CurrentVersion: "1.2.3"},
			want:          `{"version":null,"traces":[{"compatibility":"unknown","left":"","right":""}],"newVersion":null}`,
			compatibility: StrandsUnknown,
		},
		{
			name:          "Null schema",
			source:        `null`,
			target:        `{}`,
			options:       CompareOptions{CurrentVersion: "1.2.3"},
			want:          `{"version":"minor","traces":[{"compatibility":"compatible","left":null,"right":""}],"newVersion":{"major":1,"minor":3,"patch":0,"version":"1.3.0"}}`,
			compatibility: StrandsCompatible,
		},
		{
			name:          "Ref target changed",
			source:        `{"$ref":"foo"}`,
			target:        `{"$ref":"bar"}`,
			options:       CompareOptions{CurrentVersion: "1.2.3"},
			want:          `{"version":"equal","traces":[],"newVersion":{"major":1,"minor":2,"patch":3,"version":"1.2.3"}}`,
			compatibility: StrandsCompatible,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			source, target := parseSchema(t, tc.source), parseSchema(t, tc.target)
			result := CompareSchemas(source, target, tc.options)
			data, err := json.Marshal(result)
			if err != nil {
				t.Fatal(err)
			}
			// Compare the complete JSON structures, including trace array order.
			var got, want any
			if err := json.Unmarshal(data, &got); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal([]byte(tc.want), &want); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("CompareSchemas() = %s, want %s", data, tc.want)
			}
			if got := CheckCompatibility(source, target); got != tc.compatibility {
				t.Errorf("CheckCompatibility() = %q, want %q", got, tc.compatibility)
			}
		})
	}
}

// Trace nullability is based on missing values, not on whether a value
// happens to be the JSON literal null.
func TestTraceMissingAndExplicitNull(t *testing.T) {
	const path = "/enum"
	addition := types.RawChange{
		Type:     types.ChangeTypeEnumValueAdded,
		Path:     path,
		NewValue: types.Null[any](),
	}
	trace := rawChangeToTrace(addition, types.SeverityNonBreaking)
	if trace.Left != nil || trace.Right == nil || *trace.Right != path {
		t.Fatalf("trace for added null = %+v", trace)
	}
	addition.OldValue = types.Null[any]()
	trace = rawChangeToTrace(addition, types.SeverityNonBreaking)
	if trace.Left == nil || *trace.Left != path || trace.Right == nil || *trace.Right != path {
		t.Fatalf("trace for existing null = %+v", trace)
	}

	removal := types.RawChange{
		Type:     types.ChangeTypeEnumValueRemoved,
		Path:     path,
		OldValue: types.Null[any](),
	}
	trace = rawChangeToTrace(removal, types.SeverityBreaking)
	if trace.Left == nil || *trace.Left != path || trace.Right != nil {
		t.Fatalf("trace for removed null = %+v", trace)
	}
	removal.NewValue = types.Null[any]()
	trace = rawChangeToTrace(removal, types.SeverityBreaking)
	if trace.Left == nil || *trace.Left != path || trace.Right == nil || *trace.Right != path {
		t.Fatalf("trace for remaining null = %+v", trace)
	}
}
