// SPDX-License-Identifier: Apache-2.0

package artifacts

import (
	"slices"
	"strings"
	"testing"
)

func TestSelectionRejectsUnsafeOrAmbiguousReferences(t *testing.T) {
	for _, ref := range []string{"../../secret.json", "%2e%2e/%2e%2e/secret.json", ".npmrc", "version.json", "https://outside.invalid/a", "#/components/schemas/Missing", "components/Money.yaml#/missing"} {
		t.Run(ref, func(t *testing.T) {
			in := payments()
			in.Files[in.Entrypoint] = strings.Replace(root, "./components/Money.yaml", ref, 1)
			in.Files[".npmrc"] = "credentials"
			in.Files["version.json"] = "{}"
			if got := Select(in); got.Problem == "" || got.Target != ref || len(got.Files) != 0 {
				t.Fatalf("unresolved reference returned a payload: %+v", got)
			}
		})
	}
	in := inventory("price")
	in.Files["duplicate.json"] = in.Files["types/price.json"]
	if got := Select(in); got.Problem != "duplicate-id" || got.Files != nil {
		t.Fatalf("ambiguous identifier returned a payload: %+v", got)
	}
}

func TestCyclicReferenceClosure(t *testing.T) {
	in := payments()
	in.Files["common/Currency.yaml"] = "type: object\nproperties:\n  amount: {$ref: '../components/Money.yaml#/properties/currency'}\n"
	got := Select(in)
	if got.Problem != "" || len(got.Files) != 3 || got.Files["common/Currency.yaml"] != in.Files["common/Currency.yaml"] {
		t.Fatalf("did not preserve cyclic document closure: %+v", got)
	}
	in.Manifest = `{"files":["openapi.yaml"]}`
	got = Select(in)
	if !slices.Equal(got.Chain, []string{"openapi.yaml", "components/Money.yaml"}) || len(got.Files) != 0 {
		t.Fatalf("unexpected missing dependency path: %+v", got)
	}
}

func TestDigestRejectsUnsupportedMetadata(t *testing.T) {
	p := Payload{
		Name:       "orders",
		Version:    "1.0.0",
		Type:       "json-schema",
		Entrypoint: "schema.json",
		Files:      map[string]File{"schema.json": {Role: "entrypoint", Data: "{}"}},
	}
	for _, metadata := range []string{`{"a":true,"a":false}`, `{"a":1.5}`, `{"a":9007199254740992}`, `{"a":{"a":1,"a":2}}`, "[]", "not json"} {
		p.Metadata = metadata
		if digest, err := ReviewedDigest(p); err == nil || digest != "" {
			t.Fatalf("unsupported metadata received digest %q", digest)
		}
	}
}
