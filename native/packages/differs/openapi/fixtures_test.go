// SPDX-License-Identifier: Apache-2.0

package openapi

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestFileDiffFixtures(t *testing.T) {
	var cases []struct {
		OldSpec string          `json:"oldSpec"`
		NewSpec string          `json:"newSpec"`
		Result  json.RawMessage `json:"result"`
	}
	readCases(t, "fixture-diffs.json", &cases)
	root := filepath.Join("..", "..", "..", "..", "tests", "fixtures", "openapi")
	for _, tc := range cases {
		t.Run(tc.OldSpec+"/"+tc.NewSpec, func(t *testing.T) {
			actual, err := DiffOpenAPI(filepath.Join(root, tc.OldSpec), filepath.Join(root, tc.NewSpec))
			if err != nil {
				t.Fatal(err)
			}
			assertJSON(t, "DiffOpenAPI", actual, tc.Result)
		})
	}
}

func TestExternalFileDiffs(t *testing.T) {
	var cases []struct {
		Scenario string                     `json:"scenario"`
		OldFiles map[string]json.RawMessage `json:"oldFiles"`
		NewFiles map[string]json.RawMessage `json:"newFiles"`
		Result   json.RawMessage            `json:"result"`
	}
	readCases(t, "external-diffs.json", &cases)
	for _, tc := range cases {
		t.Run(tc.Scenario, func(t *testing.T) {
			writeFiles := func(files map[string]json.RawMessage) string {
				t.Helper()
				dir := t.TempDir()
				for file, data := range files {
					if err := os.WriteFile(filepath.Join(dir, file), data, 0o600); err != nil {
						t.Fatal(err)
					}
				}
				return filepath.Join(dir, "api.json")
			}
			oldPath := writeFiles(tc.OldFiles)
			newPath := writeFiles(tc.NewFiles)
			actual, err := DiffOpenAPI(oldPath, newPath)
			if err != nil {
				t.Fatal(err)
			}
			assertJSON(t, "DiffOpenAPI", actual, tc.Result)
		})
	}
}
