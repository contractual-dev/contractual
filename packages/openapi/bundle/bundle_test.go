// SPDX-License-Identifier: Apache-2.0

package bundle

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/contractual-dev/contractual/packages/differs/core"
)

type oracleCase struct {
	SHA256   string    `json:"sha256"`
	Problems []Problem `json:"problems"`
	Thrown   string    `json:"thrown"`
}

// The oracle is produced by the pinned TS dependency, @redocly/openapi-core
// 2.72.1. Hash the ordered JSON.stringify result to cover all authored fields
// without duplicating the existing repository fixtures.
func TestRedoclyOracle(t *testing.T) {
	data, err := os.ReadFile("testdata/oracle.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases map[string]oracleCase
	if err = json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for name, want := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join("testdata", name)
			if strings.HasPrefix(name, "fixtures/") {
				path = filepath.Join("../../../tests/fixtures/openapi", strings.TrimPrefix(name, "fixtures/"))
			}
			got, err := BundleWithDiagnostics(path)
			if want.Thrown != "" {
				if err == nil {
					t.Fatalf("expected %s", want.Thrown)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			encoded, err := core.StringifyJSON(got.Root)
			if err != nil {
				t.Fatal(err)
			}
			hash := fmt.Sprintf("%x", sha256.Sum256(encoded))
			if hash != want.SHA256 {
				t.Errorf("ordered bundle hash = %s, want %s", hash, want.SHA256)
				if name == "refs/api.yaml" || name == "collision/api.json" || strings.HasPrefix(name, "external/") {
					t.Log(string(encoded))
				}
			}
			cwd, _ := os.Getwd()
			for i := range got.Problems {
				got.Problems[i].Source = ""
				got.Problems[i].Message = strings.ReplaceAll(got.Problems[i].Message, cwd, "<package>")
			}
			if !reflect.DeepEqual(got.Problems, want.Problems) {
				t.Errorf("problems = %+v, want %+v", got.Problems, want.Problems)
			}
		})
	}
}

func TestDocumentResolve(t *testing.T) {
	doc, err := Open("testdata/refs/api.yaml")
	if err != nil {
		t.Fatal(err)
	}
	target, err := doc.Resolve("./schema.yaml#/A", "")
	if err != nil {
		t.Fatal(err)
	}
	if target.Pointer != "#/A" || !strings.HasSuffix(target.Source, "schema.yaml") {
		t.Fatalf("unexpected target: %+v", target)
	}
	next, err := doc.Resolve("#/B", target.Source)
	if err != nil || next.Pointer != "#/B" {
		t.Fatalf("next target: %+v %v", next, err)
	}
	_, err = doc.Resolve("#/missing", "")
	var re *ReferenceError
	if !errors.As(err, &re) || re.Kind != MissingPointer {
		t.Fatalf("missing pointer error: %v", err)
	}
	_, err = doc.Resolve("./missing.yaml#/x", "")
	if !errors.As(err, &re) || re.Kind != LoadDocument {
		t.Fatalf("missing source error: %v", err)
	}
}

func TestParseAuthoredValues(t *testing.T) {
	v, err := Parse([]byte("z: null\na: []\ny: {}\nversion: 2024-01-02\n"))
	if err != nil {
		t.Fatal(err)
	}
	o := v.(*core.Object)
	encoded, err := core.StringifyJSON(o)
	if err != nil {
		t.Fatal(err)
	}
	if string(encoded) != `{"z":null,"a":[],"y":{},"version":"2024-01-02"}` {
		t.Fatalf("decoded: %s", encoded)
	}
	if _, err = Parse([]byte("a: 1\na: 2\n")); err == nil {
		t.Fatal("duplicate keys should fail")
	}
}

func TestRemoteReferences(t *testing.T) {
	// Use the real HTTP request path with a deterministic transport, avoiding a
	// dependency on external services or a bound port in a CI sandbox.
	responses := map[string]string{
		"https://spec.example/root.yaml": `openapi: 3.1.0
info: {title: Remote, version: 1.0.0}
paths: {}
components:
  schemas:
    Root:
      $ref: ./model.yaml#/Node
`,
		"https://spec.example/model.yaml": `Node:
  type: object
  properties:
    next:
      $ref: '#/Node'
    file:
      $ref: file:///private/model.yaml
`,
	}
	requests := []string{}
	transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		requests = append(requests, req.URL.String())
		if req.Header.Get("X-Test") != "authorized" {
			t.Errorf("missing matched resolver header")
		}
		content, ok := responses[req.URL.String()]
		if !ok {
			return &http.Response{StatusCode: 404, Status: "404 Not Found", Header: make(http.Header), Body: io.NopCloser(strings.NewReader(""))}, nil
		}
		return &http.Response{StatusCode: 200, Status: "200 OK", Header: http.Header{"Content-Type": []string{"application/yaml"}}, Body: io.NopCloser(strings.NewReader(content))}, nil
	})
	doc, err := OpenWithOptions("https://spec.example/root.yaml", Options{HTTPClient: &http.Client{Transport: transport}, Headers: []Header{{Name: "X-Test", Matches: "spec.example/**", Value: "authorized"}}})
	if err != nil {
		t.Fatal(err)
	}
	result, err := bundleDocument(doc, core.NewObject())
	if err != nil {
		t.Fatal(err)
	}
	schemas := result.Root.Get("components").(*core.Object).Get("schemas").(*core.Object)
	if ref := schemas.Get("Root").(*core.Object).Get("$ref"); ref != "#/components/schemas/Node" {
		t.Fatalf("root ref = %v", ref)
	}
	node := schemas.Get("Node").(*core.Object)
	next := node.Get("properties").(*core.Object).Get("next").(*core.Object).Get("$ref")
	if next != "#/components/schemas/Node" {
		t.Fatalf("circular ref = %v", next)
	}
	if len(requests) != 2 {
		t.Fatalf("expected two cached HTTP documents, got %v", requests)
	}
	if len(result.Problems) != 1 || !strings.Contains(result.Problems[0].Message, "remote document can't reference") {
		t.Fatalf("remote local-file rejection: %+v", result.Problems)
	}
}

func TestDataDocumentCannotResolveLocalReferences(t *testing.T) {
	const dataDocument = "data:application/json,%7B%7D"
	tests := []struct {
		name string
		ref  string
	}{
		{"file URL", "file:///local-model.json"},
		{"absolute path", "/local-model.json"},
		{"relative path", "local-model.json"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			// Source resolution must refuse a local path before opening any file.
			if source, err := canonicalSource(dataDocument, test.ref); err == nil {
				t.Fatalf("data document resolved a local reference to %q", source)
			}
		})
	}
	const remote = "https://spec.example/model.json"
	if source, err := canonicalSource(dataDocument, remote); err != nil || source != remote {
		t.Fatalf("absolute remote reference: %q, %v", source, err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestRedoclyConfigResolver(t *testing.T) {
	directory := t.TempDir()
	t.Chdir(directory)
	if err := os.WriteFile("base.yaml", []byte("extends: [minimal]\nresolve:\n  http:\n    headers:\n      - name: X-Token\n        matches: 'https://example.com/**'\n        envVariable: EXAMPLE_TOKEN\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("redocly.yaml", []byte("extends: [base.yaml, ./missing.yaml]\nrules:\n  info-license: error\n"), 0600); err != nil {
		t.Fatal(err)
	}
	options, err := loadResolverOptions()
	if err != nil {
		t.Fatal(err)
	}
	if len(options.Headers) != 0 {
		t.Fatalf("resolver headers should be root-only: %+v", options.Headers)
	}
	if err := os.WriteFile("api.yaml", []byte("openapi: 3.1.0\ninfo: {title: Example, version: 1.0.0}\npaths: {}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Bundle("api.yaml"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("redocly.yaml", []byte("plugins: [./plugin.mjs]\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Bundle("api.yaml"); err == nil || !strings.Contains(err.Error(), "executable plugins") {
		t.Fatalf("unsupported plugin error: %v", err)
	}
}

func TestYAMLCoreNumbers(t *testing.T) {
	v, err := Parse([]byte("a: 012\nb: 0o12\nc: 1_000\nd: 0x12\ne: 2024-01-01\nf: 1:20\ng: 2.0\nh: 1e2\ni: +012\nj: -012\n"))
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := core.StringifyJSON(v)
	if err != nil {
		t.Fatal(err)
	}
	if string(encoded) != `{"a":12,"b":10,"c":"1_000","d":18,"e":"2024-01-01","f":"1:20","g":2,"h":100,"i":12,"j":-12}` {
		t.Fatalf("YAML Core result: %s", encoded)
	}
}

func TestRedoclyParseDiagnostics(t *testing.T) {
	cases := []struct {
		name, source, message string
		line, col             int
	}{
		{"deficient.yaml", "openapi: [\n", "deficient indentation", 2, 1},
		{"duplicate.yaml", "openapi: 3.1.0\ninfo:\n  title: One\n  title: Two\n", "duplicated mapping key", 4, 3},
		{"indent.yaml", "openapi: 3.1.0\ninfo:\n  title: X\n    title: Y\n", "bad indentation of a mapping entry", 4, 10},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			path := writeConfigTestFile(t, c.name, c.source)
			expected := fmt.Sprintf("%s in %q (%d:%d)", c.message, path, c.line, c.col)
			_, err := Read(path)
			if err == nil || err.Error() != expected {
				t.Fatalf("Read error %v, want %s", err, expected)
			}
			_, err = OpenWithOptions(path, Options{})
			var re *ReferenceError
			if !errors.As(err, &re) || re.Kind != ParseDocument || err.Error() != expected {
				t.Fatalf("Open error %v, want %s", err, expected)
			}
			_, err = Bundle(path)
			if err == nil || err.Error() != expected {
				t.Fatalf("Bundle error %v, want %s", err, expected)
			}
		})
	}
}

func TestExternalRedoclyParseDiagnostic(t *testing.T) {
	directory := t.TempDir()
	bad := filepath.Join(directory, "bad.yaml")
	api := filepath.Join(directory, "api.yaml")
	if err := os.WriteFile(bad, []byte("Thing: [\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(api, []byte("openapi: 3.1.0\ninfo: {title: Test, version: 1.0.0}\npaths: {}\ncomponents:\n  schemas:\n    X: {$ref: './bad.yaml#/Thing'}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	result, err := BundleWithDiagnostics(api)
	if err != nil {
		t.Fatal(err)
	}
	message := fmt.Sprintf("deficient indentation in %q (2:1)", bad)
	if len(result.Problems) != 2 || result.Problems[0].Source != bad || result.Problems[0].Pointer != "" || result.Problems[0].Message != "Failed to parse: "+message || result.Problems[1].Pointer != "#/components/schemas/X" || result.Problems[1].Message != "Can't resolve $ref: "+message {
		t.Fatalf("unexpected malformed-ref problems: %+v", result.Problems)
	}
}
