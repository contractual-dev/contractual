// SPDX-License-Identifier: Apache-2.0

package jsonschema

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/contractual-dev/contractual/native/packages/types"
)

const fixturesDirectory = "../../../../tests/fixtures/json-schema"

// Port the schema-specific direct-call cases from
// tests/e2e/09-differs.json-schema.test.ts. The file pairs are the unchanged
// repository fixtures, and the four inline targets come from the same tests.
// The complete legacy differ response checks all severity, category, path,
// message, value, summary and bump assertions, as well as their order.
func TestDiffJSONSchemaE2E(t *testing.T) {
	data, err := os.ReadFile("testdata/e2e-diffs.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name    string          `json:"name"`
		Fixture string          `json:"fixture"`
		Target  json.RawMessage `json:"target"`
		Want    json.RawMessage `json:"want"`
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}

	basePath := filepath.Join(fixturesDirectory, "order-base.json")
	base, err := os.ReadFile(basePath)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			var targetPath string
			if tc.Fixture != "" {
				targetPath = filepath.Join(fixturesDirectory, tc.Fixture)
			} else {
				targetPath = filepath.Join(t.TempDir(), "target.json")
				if err := os.WriteFile(targetPath, tc.Target, 0600); err != nil {
					t.Fatal(err)
				}
			}

			result, err := DiffJSONSchema(basePath, targetPath)
			if err != nil {
				t.Fatal(err)
			}
			assertDiffJSON(t, result, tc.Want)

			target, err := os.ReadFile(targetPath)
			if err != nil {
				t.Fatal(err)
			}
			objectResult := DiffJSONSchemaObjects(
				parseSchema(t, string(base)), parseSchema(t, string(target)),
			)
			assertDiffJSON(t, objectResult, tc.Want)
		})
	}
}

func assertDiffJSON(t *testing.T, result types.DiffResult, expected json.RawMessage) {
	t.Helper()
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var got, want any
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(expected, &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("DiffJSONSchema() = %s, want %s", data, expected)
	}
}

func TestDiffJSONSchemaErrors(t *testing.T) {
	dir := t.TempDir()
	valid := filepath.Join(dir, "valid.json")
	invalid := filepath.Join(dir, "invalid.json")
	missing := filepath.Join(dir, "missing.json")
	if err := os.WriteFile(valid, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(invalid, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, oldPath, newPath, prefix string
	}{
		{"old read error", missing, valid, "Failed to read old schema file \"" + missing + "\":"},
		{"new read error", valid, missing, "Failed to read new schema file \"" + missing + "\":"},
		{"read before parse", invalid, missing, "Failed to read new schema file \"" + missing + "\":"},
		{"old parse error", invalid, valid, "Failed to parse old schema as JSON \"" + invalid + "\":"},
		{"new parse error", valid, invalid, "Failed to parse new schema as JSON \"" + invalid + "\":"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := DiffJSONSchema(tc.oldPath, tc.newPath)
			if err == nil || !strings.HasPrefix(err.Error(), tc.prefix) {
				t.Errorf("error = %v, want prefix %q", err, tc.prefix)
			}
		})
	}
}
