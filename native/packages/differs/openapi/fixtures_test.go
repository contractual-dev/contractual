// SPDX-License-Identifier: Apache-2.0

package openapi

import (
	"encoding/json"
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
