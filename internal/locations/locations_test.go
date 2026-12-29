// SPDX-License-Identifier: Apache-2.0

package locations

import (
	"strings"
	"testing"

	"github.com/contractual-dev/contractual/packages/differs/core"
	"github.com/contractual-dev/contractual/packages/differs/openapi"
	"github.com/contractual-dev/contractual/packages/openapi/bundle"
)

func TestSharedResponseLocations(t *testing.T) {
	const path = ".contractual/contracts/payments-api/openapi.yaml"
	const source = `openapi: 3.1.0
info: {title: Payments, version: 2.4.0}
paths:
  /payments:
    get:
      responses:
        '200':
          content:
            text/plain: {schema: {type: string}}
            application/json:
              schema:
                type: array
                items: {$ref: '#/components/schemas/Payment'}
  /payments/{id}:
    get:
      responses:
        '200':
          content:
            application/vnd.payment+json:
              schema: {$ref: '#/components/schemas/Payment'}
components:
  schemas:
    Payment:
      type: object
      properties:
        id:
          type: integer
`
	before := []byte(source)
	after := []byte(strings.Replace(source, "type: integer", "# widen\n          type: [integer, string]", 1))
	resolve := func(data []byte) *core.Object {
		t.Helper()
		v, err := bundle.Parse(data)
		if err != nil {
			t.Fatal(err)
		}
		obj, ok := core.AsObject(core.ResolveRefs(v).Schema)
		if !ok {
			t.Fatal("expected a resolved OpenAPI object")
		}
		return obj
	}
	diff := openapi.DiffOpenAPIObjects(resolve(before), resolve(after))
	if len(diff.Changes) != 2 {
		t.Fatalf("expected two uses of Payment.id, got %+v", diff.Changes)
	}
	oldDoc, newDoc := Parse(path, before), Parse(path, after)
	for _, change := range diff.Changes {
		const field = "/components/schemas/Payment/properties/id/type"
		if got, ok := oldDoc.Locate(change.Path); !ok || got != (Location{path, field, 27}) {
			t.Errorf("before %s resolved to %+v", change.Path, got)
		}
		if got, ok := newDoc.Locate(change.Path); !ok || got != (Location{path, field, 28}) {
			t.Errorf("after %s resolved to %+v", change.Path, got)
		}
	}
}

func TestDeletedRouteIsLocatedOnlyAtBase(t *testing.T) {
	const pointer = "/paths/~1legacy-payments"
	data := []byte("paths:\n  /legacy-payments:\n    get: {}\n")
	if got, ok := Locate("api.yaml", data, pointer); !ok || got != (Location{"api.yaml", pointer, 2}) {
		t.Fatalf("expected the line declaring the old route, got %+v", got)
	}
	if got, ok := Locate("api.yaml", []byte("paths: {}"), pointer); ok {
		t.Fatalf("removal incorrectly linked to the head: %+v", got)
	}
}

func TestJSONSchemaPointerAndParameterName(t *testing.T) {
	const schema = `{
  "$defs": {"a/b~": {
    "oneOf": [
      {"type":"integer"},
      {"type":"null"}
    ]
  }},
  "properties": {"id": {"$ref":"#/$defs/a~1b~0"}}
}`
	got, ok := Locate("schema.json", []byte(schema), "/properties/id/oneOf/1/type")
	if !ok || got != (Location{"schema.json", "/$defs/a~1b~0/oneOf/1/type", 5}) {
		t.Fatalf("bad indexed JSON pointer: %+v", got)
	}
	const parameters = "parameters:\n  - {name: q, in: query, required: true}\n"
	got, ok = Locate("api.yaml", []byte(parameters), "/parameters/q/required")
	if !ok || got.Pointer != "/parameters/0/required" || got.Line != 2 {
		t.Fatalf("bad parameter location: %+v", got)
	}
	const referenced = "parameters: [{$ref: '#/filter'}]\nfilter: {name: q, in: query, required: true}"
	if got, ok := Locate("api.yaml", []byte(referenced), "/parameters/q"); !ok || got != (Location{"api.yaml", "/parameters/0", 1}) {
		t.Fatalf("adding a parameter should point to its use: %+v", got)
	}
}

func TestUnavailableSourceHasNoGuessedLocation(t *testing.T) {
	for _, tc := range []struct{ path, source, pointer string }{
		{"../private.yaml", "type: string", "/type"},
		{"api.yaml", "type: string\n---\ntype: number", "/type"},
		{"api.yaml", "type: string\ntype: integer", "/type"},
		{"api.yaml", "parameters: [{name: id, in: path}, {name: id, in: header}]", "/parameters/id"},
		{"api.yaml", "parameters: [{name: id, in: path}, {$ref: '#/header'}]\nheader: {name: id, in: header}", "/parameters/id"},
		{"api.yaml", "parameters: [{name: id, in: path}, {$ref: '#/unresolved'}]", "/parameters/id"},
		{"api.yaml", "a: {$ref: '#/b'}\nb: {$ref: '#/a'}", "/a/type"},
		{"api.yaml", "a: {$ref: other.yaml}", "/a/type"},
		{"schema.json", "type: integer", "/type"},
		{"schema.json", `{"items": []}`, "/items/0"},
		{"schema.json", `{"bad~2key": true}`, "/bad~2key"},
	} {
		if got, ok := Locate(tc.path, []byte(tc.source), tc.pointer); ok || got != (Location{}) {
			t.Errorf("unexpected location for %s in %s: %+v", tc.pointer, tc.path, got)
		}
	}
}
