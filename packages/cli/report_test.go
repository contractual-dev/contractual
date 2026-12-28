// SPDX-License-Identifier: Apache-2.0

package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/contractual-dev/contractual/packages/cli"
	"github.com/contractual-dev/contractual/packages/cli/commands"
	"github.com/contractual-dev/contractual/packages/cli/presentation"
)

func TestGroupedListAndLegacyJSON(t *testing.T) {
	workspace := t.TempDir()
	dir := filepath.Join(workspace, ".contractual", "contracts", "orders")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for file, contents := range map[string]string{"schema.json": `{"type":"object"}`, "version.json": `{"version":"1.0.0"}`} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(contents), 0644); err != nil {
			t.Fatal(err)
		}
	}
	var out, diagnostics bytes.Buffer
	runtime := commands.Runtime{Cwd: workspace, Output: presentation.Output{Out: &out, Err: &diagnostics, Color: true}}
	run := func(code int, flags ...string) []byte {
		t.Helper()
		out.Reset()
		diagnostics.Reset()
		got := cli.Run(append([]string{"contract", "list"}, flags...), runtime, "dev")
		if got != code || (diagnostics.Len() == 0) != (code == 0) || !json.Valid(out.Bytes()) || strings.Contains(diagnostics.String(), "\x1b") {
			t.Fatalf("status %d stdout %s stderr %s", got, out.String(), diagnostics.String())
		}
		return out.Bytes()
	}
	var legacy []map[string]any
	if err := json.Unmarshal(run(0, "--json"), &legacy); err != nil || len(legacy) != 1 || legacy[0]["name"] != "orders" {
		t.Fatalf("legacy result %v %v", legacy, err)
	}
	var result struct {
		Command   string
		Success   bool
		Findings  []struct{ Code, Location, Message, Severity string }
		Contracts []map[string]any
		Total     int
	}
	if err := json.Unmarshal(run(0, "--format", "json"), &result); err != nil || result.Command != "contract list" || !result.Success || len(result.Contracts) != 1 || result.Findings == nil || result.Total != 0 {
		t.Fatalf("unexpected report %+v %v", result, err)
	}
	if err := os.Remove(filepath.Join(dir, "version.json")); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(run(2, "--format", "json"), &result); err != nil || result.Success || result.Total != 1 || len(result.Findings) != 1 || result.Findings[0].Severity != "error" || result.Findings[0].Code == "" || result.Findings[0].Message == "" {
		t.Fatalf("unexpected failure %+v %v", result, err)
	}
}
