// SPDX-License-Identifier: Apache-2.0

package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/contractual-dev/contractual/packages/cli"
	"github.com/contractual-dev/contractual/packages/cli/commands"
	"github.com/contractual-dev/contractual/packages/cli/presentation"
)

func TestComparisonExitCodes(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	git("init", "-q", "-b", "main", "--template=")
	root := filepath.Join(dir, ".contractual", "contracts", "orders")
	if err := os.MkdirAll(root, 0755); err != nil {
		t.Fatal(err)
	}
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write("version.json", `{"version":"1.0.0"}`)
	write("schema.json", `{"type":"object","properties":{"amount":{"type":"number"}}}`)
	git("add", ".")
	git("-c", "user.name=Fixture", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "-qm", "base")
	run := func(command, since string, expected int, verdict any) {
		t.Helper()
		var out, diag bytes.Buffer
		args := []string{"contract", command, "orders", "--since=" + since, "--format=json"}
		code := cli.Run(args, commands.Runtime{Cwd: dir, Output: presentation.Output{Out: &out, Err: &diag}}, "test")
		var report map[string]any
		if json.Unmarshal(out.Bytes(), &report) != nil || code != expected || (diag.Len() != 0) != (code != 0) || report["command"] != "contract "+command || report["reportVersion"] != "1" || report["success"] != (code == 0) || report["compatible"] != verdict {
			t.Fatalf("args %v: exit %d: %s %s", args, code, out.String(), diag.String())
		}
		if _, has := report["compatible"]; has != (verdict != nil) {
			t.Fatalf("unexpected verdict: %s", out.String())
		}
		if verdict == false && (report["suggestedBump"] != "major" || report["total"] == float64(0)) {
			t.Fatalf("missing finding: %s", out.String())
		}
	}
	run("breaking", "main", 0, true)
	write("schema.json", `{"type":"object","properties":{"amount":{"type":"number"}},"required":["amount"]}`)
	run("diff", "main", 0, false)
	run("breaking", "main", 1, false)
	run("breaking", "absent", 2, nil)
	run("diff", "", 2, nil)
	write("schema.json", `{"$ref":"missing.json"}`)
	run("diff", "main", 2, nil)
}
