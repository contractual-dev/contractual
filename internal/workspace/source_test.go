// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"io/fs"
	"os"
	"testing"
	"testing/fstest"
)

func TestSourceKeepsOnlyReachableOriginals(t *testing.T) {
	const api = "services/payments/openapi.yaml"
	const money = "services/payments/components/Money.yaml"
	const currency = "shared/Currency.yaml"
	files := fstest.MapFS{
		api:                              {Data: []byte("openapi: 3.1.0\ninfo: {title: Payments, version: 2.4.0}\npaths: {}\ncomponents:\n  schemas:\n    Money: {$ref: 'components/Money.yaml'}\n")},
		money:                            {Data: []byte("type: object\nproperties:\n  currency: {$ref: '../../../shared/Currency.yaml'}\n")},
		currency:                         {Data: []byte("type: string\r\n")},
		"shared/secret.json":             {Data: []byte("unrelated")},
		"services/payments/package.json": {Data: []byte("unrelated")},
	}
	src, err := ReadSource(files, api)
	if err != nil || src.Version != "2.4.0" || src.Type != "openapi" || src.Entrypoint != api || len(src.Files) != 3 {
		t.Fatalf("unexpected source %+v: %v", src, err)
	}
	for _, name := range []string{api, money, currency} {
		if string(src.Files[name]) != string(files[name].Data) {
			t.Fatalf("%s was not preserved", name)
		}
	}
	delete(files, currency)
	if _, err := ReadSource(files, api); err == nil {
		t.Fatal("missing transitive reference was accepted")
	}
}

func TestSourceDisallowsLinksAndUnscopedReferences(t *testing.T) {
	const entry = "schemas/order.schema.json"
	files := fstest.MapFS{
		entry:                {Data: []byte(`{"type":"object","properties":{"money":{"$ref":"Money.json"}}}`)},
		"schemas/Money.json": {Data: []byte(`{"type":"integer"}`)},
	}
	actual, err := ReadSource(files, entry)
	if err != nil || actual.Type != "json-schema" || len(actual.Files) != 2 {
		t.Fatalf("schema %+v: %v", actual, err)
	}
	files["schemas/Money.json"] = &fstest.MapFile{Mode: fs.ModeSymlink, Data: []byte("real.json")}
	files["schemas/real.json"] = &fstest.MapFile{Data: []byte("{}")}
	if _, err := ReadSource(files, entry); err == nil {
		t.Fatal("followed a symlink")
	}
	files["alias"] = &fstest.MapFile{Mode: fs.ModeSymlink, Data: []byte("schemas")}
	if _, err := ReadSource(files, "alias/real.json"); err == nil {
		t.Fatal("followed a directory link")
	}
	for _, ref := range []string{"../../outside.json", "../package.json", "../node_modules/lib/data.json", "../.git/data.json", "https://example.invalid/remote.json", "../contractual.yaml", "file:///tmp/data.json"} {
		t.Run(ref, func(t *testing.T) {
			_, err := LoadSource(entry, func(file string) ([]byte, error) {
				if file != entry {
					t.Fatalf("attempted to read %q", file)
				}
				return []byte(`{"$ref":"` + ref + `"}`), nil
			})
			if err == nil {
				t.Fatal("accepted an invalid source reference")
			}
		})
	}
}

func TestSourceRejectsMultipleOwners(t *testing.T) {
	for _, option := range []string{"syncVersion: true", "entrypoint: openapi.yaml", "source: another.json"} {
		f := fstest.MapFS{
			"contractual.yaml":                           {Data: []byte("contracts:\n  orders:\n    source: order.schema.json\n    " + option + "\n")},
			"order.schema.json":                          {Data: []byte("{}")},
			".contractual/contracts/orders/version.json": {Data: []byte(`{"version":"1.0.0"}`)},
		}
		if _, issue := Inspect(f); issue == nil {
			t.Fatalf("accepted conflicting source option %s", option)
		}
	}
}

func TestLocalSchemaIdentifierMustMatchResolvedReference(t *testing.T) {
	files := fstest.MapFS{
		"orders/root.json":  {Data: []byte(`{"$id":"https://contracts.example/root.json","type":"object","properties":{"money":{"$ref":"Money.json"}}}`)},
		"orders/Money.json": {Data: []byte(`{"$id":"https://contracts.example/Money.json","type":"number"}`)},
	}
	if src, err := ReadSource(files, "orders/root.json"); err != nil || len(src.Files) != 2 {
		t.Fatalf("failed to load local $id: %v", err)
	}
	files["orders/Money.json"].Data = []byte(`{"$id":"https://another.example/Money.json","type":"number"}`)
	if _, err := ReadSource(files, "orders/root.json"); err == nil {
		t.Fatal("mismatched identifier accepted")
	}
}

func TestMoveOutPreservesApplicationSource(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := root.MkdirAll(".contractual/contracts/orders", 0755); err != nil {
		t.Fatal(err)
	}
	for file, data := range map[string]string{
		"contractual.yaml":                           "contracts:\n  orders:\n    source: order.schema.json\nrelease:\n  tag: false\n",
		"order.schema.json":                          `{"type":"object"}`,
		".contractual/contracts/orders/version.json": `{"version":"1.0.0"}`,
	} {
		if err := root.WriteFile(file, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := MoveOut(root, "orders", "archive/orders"); err != nil {
		t.Fatal(err)
	}
	if p, issue := Inspect(root.FS()); issue != nil || len(p.Contracts) != 0 {
		t.Fatalf("stale registration %+v %v", p, issue)
	}
	for file, data := range map[string]string{"order.schema.json": `{"type":"object"}`, "archive/orders/version.json": `{"version":"1.0.0"}`} {
		if b, err := root.ReadFile(file); err != nil || string(b) != data {
			t.Fatal(file, err)
		}
	}
}
