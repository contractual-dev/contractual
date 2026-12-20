// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/contractual-dev/contractual/native/packages/cli/presentation"
)

func TestLintJSONUnavailableFieldOrder(t *testing.T) {
	dir := t.TempDir()
	specPath := filepath.Join(dir, "spec.json")
	if err := os.WriteFile(specPath, []byte("{}"), 0644); err != nil {
		t.Fatal(err)
	}
	config := `contracts:
  - name: disabled
    type: asyncapi
    path: spec.json
    lint: false
  - name: unavailable
    type: asyncapi
    path: spec.json
  - name: custom
    type: asyncapi
    path: spec.json
    lint: "echo error: {spec}"
`
	if err := os.WriteFile(filepath.Join(dir, "contractual.yaml"), []byte(config), 0644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	r := Runtime{Cwd: dir, Output: presentation.Output{Out: &stdout, Err: &stderr}}
	if code := r.Lint(LintOptions{Format: "json"}); code != 1 {
		t.Fatalf("got exit code %d, want 1", code)
	}
	if stderr.Len() != 0 {
		t.Errorf("unexpected stderr: %s", stderr.String())
	}

	// The legacy CLI emits severity before message only for an unavailable
	// linter. Verify the whole envelope, including a disabled contract and a
	// real custom linter's error with the ordinary field order.
	encodedPath, err := json.Marshal(specPath)
	if err != nil {
		t.Fatal(err)
	}
	encodedMessage, err := json.Marshal("error: " + specPath)
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf(`{
  "results": [
    {
      "contract": "unavailable",
      "specPath": %s,
      "errors": [
        {
          "path": "",
          "severity": "error",
          "message": "No linter available for asyncapi. Configure a custom lint command or set lint: false."
        }
      ],
      "warnings": []
    },
    {
      "contract": "custom",
      "specPath": "",
      "errors": [
        {
          "path": "",
          "message": %s,
          "severity": "error"
        }
      ],
      "warnings": []
    }
  ],
  "errors": 2,
  "warnings": 0
}
`, encodedPath, encodedMessage)
	if got := stdout.String(); got != want {
		t.Errorf("lint JSON differed from legacy output\ngot:\n%s\nwant:\n%s", got, want)
	}
}
