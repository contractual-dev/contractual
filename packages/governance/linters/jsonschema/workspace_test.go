// SPDX-License-Identifier: Apache-2.0

package jsonschema

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWorkspaceStylePointers(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "schema.json")
	const schema = `{
		"description": "Orders",
		"patternProperties": {"a/b~c": {"format":"order-id"}},
		"$defs": {"a/b~c": {"allOf":[{"format":"order-id"}]}}
	}`
	if err := os.WriteFile(filename, []byte(schema), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := LintWorkspace(filename)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"", "", "/patternProperties/a~1b~0c", "/$defs/a~1b~0c/allOf/0"}
	if len(got.Warnings) != len(want) {
		t.Fatalf("unexpected warnings: %+v", got.Warnings)
	}
	for i, issue := range got.Warnings {
		if issue.Path != want[i] {
			t.Errorf("%s: got %q, want %q", issue.Rule.Or(""), issue.Path, want[i])
		}
	}
}

func TestWorkspaceDialect(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "schema.json")
	for _, tc := range []struct {
		uri, keyword         string
		invalid, unsupported bool
	}{
		{"https://json-schema.org/draft/2020-12/schema", `"prefixItems":[{"type":"integer"}]`, false, false},
		{"https://json-schema.org/draft/2020-12/schema", `"prefixItems":123`, true, false},
		{"https://json-schema.org/draft/2019-09/schema", `"type":"object"`, false, false},
		{"http://json-schema.org/draft-07/schema#", `"type":"objekt"`, true, false},
		{"https://example.invalid/dialect", `"type":"object"`, false, true},
	} {
		if err := os.WriteFile(filename, []byte(`{"$schema":"`+tc.uri+`",`+tc.keyword+`}`), 0600); err != nil {
			t.Fatal(err)
		}
		got, err := LintWorkspace(filename)
		if (err != nil) != tc.unsupported || (len(got.Errors) > 0) != tc.invalid {
			t.Errorf("%+v: %+v, %v", tc, got, err)
		}
	}
}
