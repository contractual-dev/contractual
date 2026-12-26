// SPDX-License-Identifier: Apache-2.0

//go:build beta_integration

package artifacts

import (
	"fmt"
	"maps"
	"slices"
	"testing"
)

// I3, artifact-selection.feature. File values are original bytes, including
// mixed line endings. Selection precedes generated manifests and packaging.
const (
	root     = "openapi: 3.1.0\ninfo: {title: Payments, version: 2.4.0}\npaths: {}\ncomponents:\n  schemas:\n    Money: {$ref: './components/Money.yaml'}\n"
	money    = "type: object\r\nproperties:\r\n  currency: {$ref: '../common/Currency.yaml'}\r\n"
	currency = "type: string\nenum: [USD, EUR]\n"
)

func payments() Source {
	return Source{Type: "openapi", Entrypoint: "openapi.yaml", Manifest: `{"name":"@acme/payments-api","version":"2.4.0"}`,
		Files: map[string]string{"openapi.yaml": root, "components/Money.yaml": money, "common/Currency.yaml": currency}}
}

func TestMissingTransitiveSelection(t *testing.T) {
	in := payments()
	in.Manifest = `{"name":"@acme/payments-api","version":"2.4.0","files":["openapi.yaml","components/Money.yaml"]}`
	got := Select(in)
	if got.Problem == "" || !slices.Equal(got.Chain, []string{"openapi.yaml", "components/Money.yaml", "common/Currency.yaml"}) {
		t.Fatalf("missing dependency chain: %+v", got)
	}
	if _, ok := got.Files["common/Currency.yaml"]; ok {
		t.Fatal("explicit npm selection was silently expanded")
	}
}

func TestSelectedDataOnly(t *testing.T) {
	in := payments()
	in.Manifest = `{"name":"@acme/payments-api","version":"2.4.0","scripts":{"install":"./hook.sh"},"dependencies":{"left-pad":"1.3.0"}}`
	in.Mappings = map[string]string{"guides/payments.md": "docs/usage.md"}
	in.Files["guides/payments.md"] = "# Usage\r\n"
	in.Files["LICENSE"] = "MIT\n"
	for _, file := range []string{"src/app.js", "tests/spec.js", ".npmrc", "hook.sh", "version.json", "changesets/payment.md", "release.json", "CHANGELOG.md", "changes.json", "sha256.txt"} {
		in.Files[file] = "excluded"
	}
	in.Files[".npmrc"] = "//npm.example.invalid/:_authToken=fixture-only"
	got := Select(in)
	want := map[string]string{"openapi.yaml": root, "components/Money.yaml": money, "common/Currency.yaml": currency, "docs/usage.md": "# Usage\r\n", "LICENSE": "MIT\n"}
	if got.Problem != "" || !maps.Equal(got.Files, want) {
		t.Fatalf("expected exact original data only, got %+v", got)
	}
	for reason, excluded := range map[string][]string{
		"outside-payload":       {"src/app.js", "tests/spec.js"},
		"private-configuration": {".npmrc"},
		"data-only":             {"hook.sh", "package.json#scripts", "package.json#dependencies"},
		"producer-state":        {"version.json", "changesets/payment.md", "release.json"},
		"release-history":       {"CHANGELOG.md", "changes.json"},
		"manifest-integrity":    {"sha256.txt"},
	} {
		for _, file := range excluded {
			if got.Excluded[file] != reason {
				t.Errorf("%s exclusion = %q, want %q", file, got.Excluded[file], reason)
			}
		}
	}
}

func TestMappingRejected(t *testing.T) {
	for _, tc := range []struct{ from, to, reason string }{
		{"notes.txt", "docs/notes.md", "not-markdown"},
		{"notes.md", "../notes.md", "destination-escape"},
	} {
		t.Run(tc.reason, func(t *testing.T) {
			in := payments()
			in.Files[tc.from] = "Some notes"
			in.Mappings = map[string]string{tc.from: tc.to}
			got := Select(in)
			if got.Problem != tc.reason {
				t.Fatalf("%s -> %s: %+v", tc.from, tc.to, got)
			}
		})
	}
}

// N1. The item ID resolves price relative to /catalog/, not physical /parts/.
func inventory(ref string) Source {
	return Source{Type: "json-schema", Entrypoint: "schema.json", Manifest: `{"name":"@acme/inventory-api","version":"1.0.0"}`, Files: map[string]string{
		"schema.json":      `{"$schema":"https://json-schema.org/draft/2020-12/schema","$id":"https://schemas.example.invalid/root","$ref":"catalog/item"}`,
		"parts/item.json":  fmt.Sprintf(`{"$id":"https://schemas.example.invalid/catalog/item","properties":{"price":{"$ref":%q}}}`, ref),
		"types/price.json": `{"$id":"https://schemas.example.invalid/catalog/price","type":"number"}` + "\r\n",
	}}
}
func TestIdentifierResolution(t *testing.T) {
	in := inventory("price")
	want := maps.Clone(in.Files)
	got := Select(in)
	if got.Problem != "" || !maps.Equal(got.Files, want) || got.Resolved["schema.json#/$ref"] != "parts/item.json" || got.Resolved["parts/item.json#/properties/price/$ref"] != "types/price.json" {
		t.Fatalf("standard URI resolution or file bytes differ: %+v", got)
	}
}

func TestUnavailableReference(t *testing.T) {
	for _, tc := range []struct{ name, ref string }{
		{"custom mapping only", "urn:acme:price"},
		{"remote not packaged", "https://remote.example.invalid/price.json"},
		{"root escape", "../../price.json"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := inventory(tc.ref)
			if tc.name == "root escape" {
				// Without a URI base the reference is relative to the physical file.
				in.Files["schema.json"] = `{"$schema":"https://json-schema.org/draft/2020-12/schema","$ref":"parts/item.json"}`
				in.Files["parts/item.json"] = `{"properties":{"price":{"$ref":"../../price.json"}}}`
			}
			got := Select(in)
			if got.Problem == "" || got.Location != "parts/item.json#/properties/price/$ref" || got.Target != tc.ref {
				t.Fatalf("unresolved reference not diagnosed at item: %+v", got)
			}
		})
	}
}

// Provisional presentation vector shared with acceptance/registry/packages.ts.
func TestGeneratedREADME(t *testing.T) {
	const manifest = `{
   "formatVersion":"0.1.0","type":"openapi","contract":"payments-api",
   "entrypoint":"openapi.yaml","version":"2.4.0",
   "source":{"repository":"acme/contracts","path":".contractual/contracts/payments-api",
     "commit":"a83f912111111111111111111111111111111111","releaseId":"a83f912-brave-silver-ocean"},
   "files":[{"path":"openapi.yaml","size":65,"role":"entrypoint","sha256":"18cd4fd0e5618dd6e50ce3853777b270d4fa0b86ab639cd91ce709ea026102d7"}],
   "integrity":"3e1686bee25606f199e02341e206bc03c3ebbb50af71e874fa1d187429f94170"
 }`
	const want = "# payments-api 2.4.0\n\nOpen `openapi.yaml`. Keep all referenced files together.\n"
	for _, copy := range [][]byte{[]byte(manifest), []byte(manifest)} {
		got, err := GenerateREADME(copy)
		if err != nil || string(got) != want {
			t.Fatalf("generated README %q, error %v", got, err)
		}
	}
}
