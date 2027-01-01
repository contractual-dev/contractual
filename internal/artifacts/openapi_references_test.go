// SPDX-License-Identifier: Apache-2.0

package artifacts

import (
	"strings"
	"testing"

	"github.com/contractual-dev/contractual/packages/differs/core"
)

func api31(schemas string) Source {
	return Source{Type: "openapi", Entrypoint: "api.json", Files: map[string]string{
		"api.json": `{"openapi":"3.1.0","info":{"title":"Example","version":"1.0.0"},"paths":{},"components":{"schemas":{` + schemas + `}}}`,
	}}
}

func TestOpenAPISchemaReferenceAnnotationsStayLocal(t *testing.T) {
	in := api31(`"Id":{"type":"string","description":"shared","default":"id"},
        "Order":{"type":"object","properties":{
           "first":{"$ref":"#/components/schemas/Id","description":"bill","default":null},
           "second":{"$ref":"#/components/schemas/Id"}
        }}`)
	original := in.Files[in.Entrypoint]
	doc, selected, err := ResolveWithSelection(in)
	if err != nil {
		t.Fatal(err)
	}
	if selected.Files[in.Entrypoint] != original || len(selected.Resolved) != 2 {
		t.Fatal("changed source or reference graph")
	}
	obj := func(v any) *core.Object {
		t.Helper()
		o, ok := core.AsObject(v)
		if !ok {
			t.Fatal("object expected")
		}
		return o
	}
	schemas := obj(obj(obj(doc).Get("components")).Get("schemas"))
	props := obj(obj(schemas.Get("Order")).Get("properties"))
	first := obj(props.Get("first"))
	if first.Get("type") != "string" || first.Get("description") != "bill" || first.Get("default") != nil || first.Has("$ref") {
		t.Fatal("missing annotation or target")
	}
	for _, v := range []any{props.Get("second"), schemas.Get("Id")} {
		if obj(v).Get("description") != "shared" || obj(v).Get("default") != "id" {
			t.Fatal("annotation leaked into another use")
		}
	}
}

func TestOpenAPIReferenceLimitsRemainConservative(t *testing.T) {
	for _, bad := range []string{
		`{"$ref":"#/components/schemas/B","minimum":1}`,
		`{"$ref":"#/components/schemas/B","description":false}`,
		`{"$ref":"#/components/schemas/Nonexistent","description":"missing"}`,
		`{"$ref":"#/components/schemas/A"}`,
		`{"allOf":[{"$ref":"#/components/schemas/A"}]}`,
		`{"default":{"$ref":"#/components/schemas/B","description":"data"}}`,
	} {
		in := api31(`"A":` + bad + `,"B":{"type":"integer"}`)
		if _, err := ResolveDocument(in); err == nil {
			t.Errorf("unexpected support for %s", bad)
		}
	}
	old := api31(`"A":{"$ref":"#/components/schemas/B","description":"text"},"B":{"type":"integer"}`)
	old.Files[old.Entrypoint] = strings.Replace(old.Files[old.Entrypoint], "3.1.0", "3.0.3", 1)
	if _, err := ResolveDocument(old); err == nil {
		t.Fatal("3.0 sibling accepted")
	}
}

func TestOpenAPIRecursiveSchemasKeepFiniteBoundaries(t *testing.T) {
	for _, schema := range []string{
		`{"type":"object","properties":{"child":{"$ref":"#/components/schemas/Node","description":"next"}}}`,
		`{"anyOf":[{"type":"string"},{"type":"array","items":{"$ref":"#/components/schemas/Node"}}]}`,
		`{"type":"object","additionalProperties":{"$ref":"#/components/schemas/Node"}}`,
	} {
		doc, err := ResolveDocument(api31(`"Node":` + schema))
		if err != nil {
			t.Fatal(err)
		}
		data, err := core.StringifyJSON(doc)
		if err != nil || !strings.Contains(string(data), "$circularRef") || len(data) > 4096 {
			t.Fatalf("bad recursive document: %s, %v", data, err)
		}
	}
	// A wide acyclic graph still exhausts the existing expansion budget.
	in := api31(`"Item":{"type":"string"},"Many":{"oneOf":[` + strings.Repeat(`{"$ref":"#/components/schemas/Item"},`, 180) + `true]},"Fanout":{"allOf":[` + strings.Repeat(`{"$ref":"#/components/schemas/Many"},`, 500) + `true]}`)
	if _, err := ResolveDocument(in); err == nil || !strings.Contains(err.Error(), "expansion limit") {
		t.Fatalf("unbounded expansion: %v", err)
	}
}
