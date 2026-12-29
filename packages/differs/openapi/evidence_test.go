// SPDX-License-Identifier: Apache-2.0

package openapi

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/contractual-dev/contractual/packages/types"
	validator "github.com/santhosh-tekuri/jsonschema/v6"
)

func TestResponseEvidence(t *testing.T) {
	const base = `{"type":"object","required":["id","items"],"properties":{"id":{"type":"string","example":"customer data"},"items":{"type":"array","items":{"type":"string"}}}}`
	proposed := strings.Replace(base, `"id","items"`, `"id"`, 1)
	media := func(s string) string { return `"application/json":{"schema":` + s + `}` }
	before := ordersDocument(t, false, media(base))
	after := ordersDocument(t, false, media(proposed))
	change := DiffOpenAPIObjects(before, after).Changes[0]
	got := ExplainRequirement(before, after, change)
	if got == nil || got.Level != "demonstrated" || got.Property != "items" || got.MediaType != "application/json" || got.StatusCode != "201" {
		t.Fatalf("finding: %#v", got)
	}
	data, _ := json.Marshal(got.Example)
	if string(data) != `{"id":"example"}` {
		t.Fatalf("unexpected or copied sample %s", data)
	}
	// Independently replay the emitted example against the authored schemas.
	for _, tc := range []struct {
		schema  string
		accepts bool
	}{{base, false}, {proposed, true}} {
		var document any
		if err := json.Unmarshal([]byte(tc.schema), &document); err != nil {
			t.Fatal(err)
		}
		c := validator.NewCompiler()
		if err := c.AddResource("urn:contractual:test", document); err != nil {
			t.Fatal(err)
		}
		compiled, err := c.Compile("urn:contractual:test")
		if err != nil {
			t.Fatal(err)
		}
		if err := compiled.Validate(got.Example); (err == nil) != tc.accepts {
			t.Fatalf("expected acceptance %v, got %v", tc.accepts, err)
		}
	}
	for _, tc := range []struct{ name, replace, with string }{
		{"hidden requirement", `"type":"object"`, `"type":"object","allOf":[{"required":["items"]}]`},
		{"incompatible candidate", `"type":"string"`, `"type":"string","maxLength":0`},
		{"write-only", `"type":"array"`, `"type":"array","writeOnly":true`},
		{"undeclared dialect", `"type":"object"`, `"type":"object","$schema":"https://private.invalid/test"`},
		{"sensitive example", `"type":"string"`, `"type":"string","pattern":"private"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			next := ordersDocument(t, false, media(strings.Replace(proposed, tc.replace, tc.with, 1)))
			f := ExplainRequirement(before, next, change)
			if f == nil || f.Level != "detected" || f.Example != nil || strings.Contains(f.Message("POST /orders"), "without") {
				t.Fatalf("overstated evidence %#v", f)
			}
		})
	}
	for _, path := range []string{"/paths/~1orders/post/requestBody/content/application~1json/schema/required", change.Path + "/properties/x/required", strings.Replace(change.Path, "201", "default", 1)} {
		input := change
		input.Path = path
		if ExplainRequirement(before, after, input) != nil {
			t.Fatalf("misattributed change %s", path)
		}
	}
	if ExplainRequirement(before, after, types.Change{Category: "required-added", Path: change.Path}) != nil {
		t.Fatal("wrong category")
	}
}

func TestResponseProofIsSpecificToTheRemovedField(t *testing.T) {
	const declared = `"application/json":{"schema":{"type":"object","required":["id","items"],"properties":{"id":{"type":"string"},"items":{"type":"array"}}}}`
	before := ordersDocument(t, false, declared)
	after := ordersDocument(t, false, strings.Replace(declared, `"required":["id","items"],`, "", 1))
	changes := DiffOpenAPIObjects(before, after).Changes
	if len(changes) != 2 {
		t.Fatal(changes)
	}
	for _, change := range changes {
		f := ExplainRequirement(before, after, change)
		if f == nil || f.Level != "demonstrated" || len(f.Example) != 1 {
			t.Fatal(f)
		}
		if _, included := f.Example[f.Property]; included {
			t.Fatal("example includes removed field")
		}
	}
}
