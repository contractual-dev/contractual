// SPDX-License-Identifier: Apache-2.0

//go:build beta_integration

package artifacts

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
)

// N1, artifact-selection.feature. Provisional serialization vector (decision
// 107A), matching acceptance/support/approval.ts. These records contain only
// ASCII keys, simple strings and small integers. For this restricted domain,
// encoding/json on maps produces RFC 8785 order and escaping. This is not a
// general canonicalizer. Do not add floats, HTML escapes or Unicode keys here.
func referenceDigest(t *testing.T, p Payload) string {
	t.Helper()
	var metadata map[string]string
	if err := json.Unmarshal([]byte(p.Metadata), &metadata); err != nil {
		t.Fatal(err)
	}
	var files []map[string]any
	for _, path := range slices.Sorted(maps.Keys(p.Files)) {
		f := p.Files[path]
		files = append(files, map[string]any{"path": path, "role": f.Role, "size": len(f.Data), "sha256": fmt.Sprintf("%x", sha256.Sum256([]byte(f.Data)))})
	}
	record, err := json.Marshal(map[string]any{"name": p.Name, "version": p.Version, "type": p.Type, "entrypoint": p.Entrypoint, "files": files, "metadata": metadata})
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%x", sha256.Sum256(record))
}

func TestReviewedDigest(t *testing.T) {
	original := Payload{Name: "inventory-api", Version: "1.0.0", Type: "json-schema", Entrypoint: "schema.json", Workspace: "/work/a", Modified: 1,
		Metadata: `{"name":"@acme/inventory-api","description":"Inventory"}`,
		Files: map[string]File{
			"schema.json":     {Role: "entrypoint", Data: `{"$ref":"https://schemas.example.invalid/item"}` + "\n"},
			"parts/item.json": {Role: "reference", Data: `{"$id":"https://schemas.example.invalid/item","type":"object"}` + "\n"},
			"docs/usage.md":   {Role: "documentation", Data: "# v1\n"},
			"LICENSE":         {Role: "license", Data: "MIT\n"},
		}}
	for _, tc := range []struct {
		name      string
		change    func(*Payload)
		different bool
	}{
		{"contract identity", func(p *Payload) { p.Name = "stock-api" }, true},
		{"contract version", func(p *Payload) { p.Version = "1.0.1" }, true},
		{"schema type", func(p *Payload) { p.Type = "openapi" }, true},
		{"entrypoint", func(p *Payload) { p.Entrypoint = "parts/item.json" }, true},
		{"nested path", func(p *Payload) {
			p.Files["nested/item.json"] = p.Files["parts/item.json"]
			delete(p.Files, "parts/item.json")
		}, true},
		{"schema line ending", func(p *Payload) {
			f := p.Files["schema.json"]
			f.Data = strings.ReplaceAll(f.Data, "\n", "\r\n")
			p.Files["schema.json"] = f
		}, true},
		{"one Markdown byte", func(p *Payload) { p.Files["docs/usage.md"] = File{Role: "documentation", Data: "# v2\n"} }, true},
		{"one license byte", func(p *Payload) { p.Files["LICENSE"] = File{Role: "license", Data: "MiT\n"} }, true},
		{"native metadata value", func(p *Payload) { p.Metadata = `{"name":"@acme/inventory-api","description":"Revised"}` }, true},
		{"metadata formatting", func(p *Payload) {
			p.Metadata = `{
    "description": "Inventory",
    "name": "@acme/inventory-api"
  }`
		}, false},
		{"workspace and timestamps", func(p *Payload) { p.Workspace = "/tmp/b"; p.Modified = 884422 }, false},
		{"approval provenance", func(p *Payload) {
			p.Commit = "a83f912111111111111111111111111111111111"
			p.ReleaseID = "a83f912-brave-silver-ocean"
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before, after := original, original
			before.Files = maps.Clone(original.Files)
			after.Files = maps.Clone(original.Files)
			tc.change(&after)
			wantBefore, wantAfter := referenceDigest(t, before), referenceDigest(t, after)
			base, err := ReviewedDigest(before)
			if err != nil || base != wantBefore {
				t.Fatalf("baseline digest = %q, want %s, error %v", base, wantBefore, err)
			}
			got, err := ReviewedDigest(after)
			if err != nil || got != wantAfter || (got != base) != tc.different {
				t.Fatalf("changed digest = %q, want %s, expected different %t, error %v", got, wantAfter, tc.different, err)
			}
		})
	}
}
