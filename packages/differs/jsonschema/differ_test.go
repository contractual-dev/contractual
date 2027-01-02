// SPDX-License-Identifier: Apache-2.0

package jsonschema

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/contractual-dev/contractual/packages/types"
)

const fixturesDirectory = "../../../tests/fixtures/json-schema"

func TestCappedContainsWidening(t *testing.T) {
	old := parseSchema(t, `{"type":"array","contains":{"type":"integer"},"maxContains":1}`)
	next := parseSchema(t, `{"type":"array","contains":{"type":["integer","string"]},"maxContains":1}`)
	got := DiffJSONSchemaObjects(old, next)
	if got.Summary != (types.DiffSummary{Breaking: 1}) || got.SuggestedBump != types.SuggestedBumpMajor {
		t.Errorf("want a breaking change with a major bump, got %+v", got)
	}
	if got := CheckCompatibility(old, next); got != StrandsIncompatible {
		t.Errorf("expected incompatible, got %s", got)
	}
}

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

	missingMessage := "ENOENT: no such file or directory, open '" + missing + "'"
	cases := []struct {
		name, oldPath, newPath, want string
	}{
		{"old read error", missing, valid, fmt.Sprintf("Failed to read old schema file \"%s\": %s", missing, missingMessage)},
		{"new read error", valid, missing, fmt.Sprintf("Failed to read new schema file \"%s\": %s", missing, missingMessage)},
		{"read before parse", invalid, missing, fmt.Sprintf("Failed to read new schema file \"%s\": %s", missing, missingMessage)},
		{"old directory read error", dir, valid, fmt.Sprintf("Failed to read old schema file \"%s\": EISDIR: illegal operation on a directory, read", dir)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := DiffJSONSchema(tc.oldPath, tc.newPath)
			if err == nil || err.Error() != tc.want {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
			if tc.oldPath == missing || tc.newPath == missing {
				if !errors.Is(err, os.ErrNotExist) {
					t.Errorf("missing-file cause lost: %v", err)
				}
			}
		})
	}

	parseCases := []struct {
		name, input, message string
	}{
		{"incomplete object", "{", "Expected property name or '}' in JSON at position 1 (line 1 column 2)"},
		{"incomplete value", `{"type":`, "Unexpected end of JSON input"},
		{"trailing comma", `{"a":1,}`, "Expected double-quoted property name in JSON at position 7 (line 1 column 8)"},
		{"non JSON", "not json", "Unexpected token 'o', \"not json\" is not valid JSON"},
		{"bad unicode escape", `{"a":"\u12x4"}`, "Bad Unicode escape in JSON at position 10 (line 1 column 11)"},
	}
	for _, tc := range parseCases {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(invalid, []byte(tc.input), 0600); err != nil {
				t.Fatal(err)
			}
			_, err := DiffJSONSchema(invalid, valid)
			want := fmt.Sprintf("Failed to parse old schema as JSON \"%s\": %s", invalid, tc.message)
			if err == nil || err.Error() != want {
				t.Errorf("old error = %v, want %q", err, want)
			}
			_, err = DiffJSONSchema(valid, invalid)
			want = fmt.Sprintf("Failed to parse new schema as JSON \"%s\": %s", invalid, tc.message)
			if err == nil || err.Error() != want {
				t.Errorf("new error = %v, want %q", err, want)
			}
		})
	}
}

func TestBooleanRootCompatibility(t *testing.T) {
	obj := map[string]any{"type": "string"}
	for _, tc := range []struct {
		before, after any
		want          types.SuggestedBump
	}{
		{true, true, "none"}, {false, false, "none"},
		{true, false, "major"}, {false, true, "minor"},
		{true, obj, "major"}, {obj, false, "major"},
		{false, obj, "minor"}, {obj, true, "minor"},
		{true, map[string]any{}, "none"}, {map[string]any{}, true, "none"},
	} {
		if got := DiffJSONSchemaObjects(tc.before, tc.after); got.SuggestedBump != tc.want || got.Summary.Unknown != 0 {
			t.Errorf("%v to %v: want %s, got %+v", tc.before, tc.after, tc.want, got)
		}
	}
}
