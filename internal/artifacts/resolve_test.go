// SPDX-License-Identifier: Apache-2.0

package artifacts

import (
	"testing"

	"github.com/contractual-dev/contractual/packages/differs/core"
)

func TestResolveDocument(t *testing.T) {
	in := Source{Type: "json-schema", Entrypoint: "schema.json", Files: map[string]string{
		"schema.json":  `{"$ref":"parts/A.json#/$defs/a~1b"}`,
		"parts/A.json": `{"$defs":{"a/b":{"$ref":"../B.json"}}}`,
		"B.json":       `{"type":"integer","minimum":0}`,
	}}
	doc, err := ResolveDocument(in)
	obj, _ := core.AsObject(doc)
	if err != nil || obj.Get("type") != "integer" {
		t.Fatalf("wrong target %v, %v", doc, err)
	}
	for _, bad := range []string{`{"$ref":"schema.json"}`, `{"$ref":"missing.json"}`, `{"$ref":"schema.json","type":"integer"}`} {
		in.Files["B.json"] = bad
		if _, err := ResolveDocument(in); err == nil {
			t.Fatalf("expected unknown reference for %s", bad)
		}
	}
}
