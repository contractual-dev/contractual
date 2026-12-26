// SPDX-License-Identifier: Apache-2.0

//go:build beta_integration

package registry

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// I5, registry-classification.feature. Construct one-file archives independent
// of the application. Provisional serialization follows the reviewed Acme
// vectors in acceptance/support/approval.ts (sorted ASCII keys only).
func artifact(t *testing.T, name, version, kind, format, doc string) Package {
	t.Helper()
	encode := func(value any) string {
		b, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	entry := "schema.json"
	if kind == "openapi" {
		entry = "openapi.yaml"
	}
	contract := "inventory-api"
	if kind == "openapi" {
		contract = strings.Split(name, "/")[1]
	}
	metadata := map[string]string{"name": name, "version": version}
	marker := map[string]string{"formatVersion": format, "type": kind, "contract": contract, "entrypoint": entry}
	npm := encode(map[string]any{"name": name, "version": version, "contractual": marker})
	files := []map[string]any{{"path": entry, "role": "entrypoint", "size": len(doc), "sha256": fmt.Sprintf("%x", sha256.Sum256([]byte(doc)))}}
	record := encode(map[string]any{"name": contract, "version": version, "type": kind, "entrypoint": entry, "files": files, "metadata": metadata})
	source := map[string]string{"repository": "acme/contracts", "path": ".contractual/contracts/" + contract, "commit": strings.Repeat("b", 40), "releaseId": "bbbbbbb-green-silver-ocean"}
	manifest := encode(map[string]any{"formatVersion": format, "type": kind, "contract": contract, "entrypoint": entry, "version": version, "files": files, "source": source, "integrity": fmt.Sprintf("%x", sha256.Sum256([]byte(record)))})
	guide := fmt.Sprintf("# %s %s\n\nOpen `%s`. Keep all referenced files together.\n", contract, version, entry)
	return Package{Name: name, Version: version, Manifest: npm, Files: map[string]string{entry: doc, "package.json": npm, "contractual.json": manifest, "README.md": guide}}
}

func TestClassification(t *testing.T) {
	for _, tc := range []struct {
		name, want string
		alter      func(*Package)
	}{
		{"ordinary", "ordinary", func(p *Package) {
			p.Manifest = `{"name":"@acme/catalog","version":"1.0.0"}`
			p.Files = map[string]string{"package.json": p.Manifest}
		}},
		{"marker only", "unverified", func(p *Package) { p.Files = nil; p.ReadDenied = true }},
		{"entrypoint mismatch", "inconsistent", func(p *Package) {
			p.Manifest = strings.Replace(p.Manifest, "schema.json", "other.json", 1)
			p.Files["package.json"] = p.Manifest
		}},
		{"digest mismatch", "integrity-failure", func(p *Package) {
			// Keep every per-file hash intact and alter only the reviewed digest.
			doc := p.Files["contractual.json"]
			start := strings.Index(doc, `"integrity":"`) + len(`"integrity":"`)
			p.Files["contractual.json"] = doc[:start] + strings.Repeat("0", 64) + doc[start+64:]
		}},
		{"version mismatch", "inconsistent", func(p *Package) {
			p.Version = "1.0.1"
			p.Manifest = strings.Replace(p.Manifest, "1.0.0", p.Version, 1)
			p.Files["package.json"] = p.Manifest
		}},
		{"valid", "verified", nil},
		{"unknown format", "unsupported", func(p *Package) {
			for _, file := range []string{"package.json", "contractual.json"} {
				p.Files[file] = strings.Replace(p.Files[file], "0.1.0", "99.0.0", 1)
			}
			p.Manifest = p.Files["package.json"]
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := artifact(t, "@acme/catalog", "1.0.0", "json-schema", "0.1.0", before)
			if tc.alter != nil {
				tc.alter(&p)
			}
			got := Inspect(p)
			if got.Status != tc.want {
				t.Fatalf("classification = %+v, want %s", got, tc.want)
			}
			if tc.want == "verified" && (got.Contract != "inventory-api" || got.Version != "1.0.0" || got.Entrypoint != "schema.json") {
				t.Fatalf("verified the wrong artifact: %+v", got)
			}
		})
	}
}

const api = "openapi: 3.1.0\ninfo: {title: API, version: 1.0.0}\npaths: {}\n"

func TestAccessibleInventory(t *testing.T) {
	openapi := func(name string) Package { return artifact(t, name, "1.0.0", "openapi", "0.1.0", api) }
	pages := []Page{
		{Status: 200, Next: "page-2", Packages: []Package{artifact(t, "@acme/inventory-api", "1.0.0", "json-schema", "0.1.0", before), openapi("@other/payments-api")}},
		{Status: 200, Packages: []Package{openapi("@acme/payments-api"), openapi("@acme/orders-api")}},
	}
	for _, tc := range []struct {
		name string
		want []string
	}{
		{"payments-api", []string{"@acme/payments-api"}},
		{"", []string{"@acme/orders-api", "@acme/payments-api"}},
	} {
		got := Discover(pages, Filter{Owner: "acme", Type: "openapi", Name: tc.name})
		slices.Sort(got.Names)
		if got.Status != "complete" || got.Coverage != "accessible" || !slices.Equal(got.Names, tc.want) {
			t.Fatalf("filter %q returned %+v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestEmptyInventory(t *testing.T) {
	for _, tc := range []struct {
		status     int
		next, want string
	}{
		{200, "", "complete"},
		{403, "", "denied"},
		{501, "", "unsupported"},
		{429, "", "rate-limited"},
		{200, "page-2", "incomplete"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			got := Discover([]Page{{Status: tc.status, Next: tc.next}}, Filter{})
			if got.Status != tc.want || len(got.Names) != 0 {
				t.Fatalf("unexpected empty inventory result: %+v", got)
			}
		})
	}
}

func TestComparisonUnavailable(t *testing.T) {
	for _, tc := range []struct{ kind, format, doc, want string }{
		{"openapi", "0.1.0", api, "incompatible-type"},
		{"json-schema", "99.0.0", before, "unsupported-format"},
		{"json-schema", "0.1.0", after, "unknown-analysis"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			old := artifact(t, "@acme/inventory-api", "1.0.0", "json-schema", "0.1.0", before)
			next := artifact(t, old.Name, "2.0.0", tc.kind, tc.format, tc.doc)
			got := Compare(old, next)
			if got.Reason != tc.want || got.Compatible != nil {
				t.Fatalf("expected %s without compatibility verdict, got %+v", tc.want, got)
			}
		})
	}
}
