// SPDX-License-Identifier: Apache-2.0

package cli_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/contractual-dev/contractual/packages/cli"
	"github.com/contractual-dev/contractual/packages/cli/commands"
	"github.com/contractual-dev/contractual/packages/cli/presentation"
)

func TestContractContext(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		data, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, data)
		}
		return strings.TrimSpace(string(data))
	}
	put := func(file, data string) {
		t.Helper()
		name := filepath.Join(dir, file)
		if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	commit := func() string {
		git("add", ".")
		git("-c", "user.name=Fixture", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "-qm", "fixture")
		return git("rev-parse", "HEAD")
	}
	run := func(want int, args ...string) string {
		t.Helper()
		var out, diag bytes.Buffer
		code := cli.Run(append([]string{"contract", "context"}, args...), commands.Runtime{Cwd: dir, Output: presentation.Output{Out: &out, Err: &diag}}, "test")
		if code != want ||
			(code == 0 && diag.Len() != 0) ||
			(code != 0 && diag.Len() == 0) ||
			strings.Contains(out.String()+diag.String(), "SENTINEL") {
			t.Fatalf("context %v: exit %d, stdout %q, stderr %q", args, code, out.String(), diag.String())
		}
		if slices.Contains(args, "--json") || slices.Contains(args, "--format=json") {
			var result map[string]any
			if json.Unmarshal(out.Bytes(), &result) != nil || result["success"] != (code == 0) || result["reportVersion"] != "1" || result["command"] != "contract context" {
				t.Fatalf("unexpected envelope %s", out.String())
			}
			if code != 0 && (len(result) != 4 || result["error"] == nil) {
				t.Fatal("partial or missing context diagnostic")
			}
		} else if code != 0 && out.Len() != 0 {
			t.Fatal("unexpected output on failure")
		}
		return out.String()
	}
	const root = ".contractual/contracts/"
	const events = root + "events/"
	const payments = root + "payments/"
	const dep = "{\"type\":\"integer\"}\n"
	const api = "openapi: 3.1.0\ninfo: {title: Payments, version: 2.4.0}\npaths:\n  /refunds/{id}:\n    get:\n      operationId: refundById\n      responses:\n        '200': {description: OK}\n    post:\n      responses:\n        '202': {description: Accepted}\n"
	git("init", "-qb", "main", "--template=")
	git("config", "maintenance.auto", "false")
	put("contractual.yaml", "services:\n  - name: billing\n    provides: [payments]\n  - name: checkout\n    consumes: [payments, events]\n  - name: other\n    consumes: ['@acme/payments']\n")
	put(events+"version.json", `{"version":"1.0.0-rc.1"}`)
	put(events+"schema.json", `{"properties":{"size":{"$ref":"parts/count.json"}}}`)
	put(events+"parts/count.json", dep)
	put(events+".npmrc", "SENTINEL")
	put(events+"extra.json", `{"description":"SENTINEL"}`)
	put(payments+"version.json", `{"version":"3.0.0"}`)
	put(payments+"openapi.yaml", api)
	sha := commit()
	var report struct {
		Commit, Digest string
		Contract       struct{ Name, Version, Type string }
		Declared       struct{ Providers, Consumers []string }
		Operations     []struct{ Method, Path, Pointer, OperationID string }
		File           struct{ Path, Content string }
		Files          []struct{ Path, Role, SHA256 string }
	}
	read := func(args ...string) string {
		t.Helper()
		out := run(0, append(args, "--json")...)
		if err := json.Unmarshal([]byte(out), &report); err != nil {
			t.Fatal(err)
		}
		return out
	}
	out := read("payments")
	if run(0, "payments", "--format=json") != out {
		t.Fatal("different JSON reports")
	}
	if report.Commit != sha ||
		report.Contract.Version != "3.0.0" ||
		report.Contract.Type != "openapi" ||
		len(report.Digest) != 64 ||
		strings.Join(report.Declared.Consumers, ",") != "checkout" ||
		strings.Join(report.Declared.Providers, ",") != "billing" ||
		len(report.Operations) != 2 ||
		report.Operations[0].OperationID != "refundById" ||
		report.Operations[0].Pointer != "/paths/~1refunds~1{id}/get" ||
		strings.Contains(out, "Accepted") {
		t.Fatal(out)
	}
	if text := run(0, "payments"); !strings.Contains(text, sha) || !strings.Contains(text, "GET /refunds/{id}") {
		t.Fatal(text)
	}
	digest := report.Digest
	put(payments+"openapi.yaml", api+"  /later: {}\n")
	commit()
	put(events+"parts/count.json", "SENTINEL")
	before := git("status", "--porcelain")
	if repeated := read("payments", "--commit", sha, "--digest", digest); repeated != out {
		t.Fatal("pinned context drifted")
	}
	run(1, "payments", "--digest", digest, "--file", "openapi.yaml", "--json")
	out = read("events", "--file", "parts/count.json")
	if report.File.Content != dep ||
		report.File.Path != "parts/count.json" ||
		len(report.Files) != 2 ||
		report.Files[0].SHA256 != fmt.Sprintf("%x", sha256.Sum256([]byte(dep))) ||
		report.Contract.Version != "1.0.0-rc.1" ||
		len(report.Operations) != 0 {
		t.Fatal(out)
	}
	if before != git("status", "--porcelain") {
		t.Fatal("checkout changed")
	}
	for _, args := range [][]string{
		{}, {"missing"}, {"events", "extra"}, {"events", "--commit", "HEAD"}, {"events", "--commit", sha[:9]},
		{"events", "--commit", git("rev-parse", "HEAD^{tree}")}, {"events", "--commit", strings.Repeat("0", 40)},
		{"events", "--format", "invalid"}, {"events", "--commit="}, {"events", "--file="}, {"events", "--digest="}, {"events", "--file", "schema.json"},
		{"events", "--file", "../payments/openapi.yaml", "--json"}, {"events", "--file", ".npmrc", "--json"},
		{"events", "--file", "extra.json", "--json"}, {"events", "--file", "version.json", "--json"},
	} {
		run(1, args...)
	}
	put(events+"schema.json", `{"$ref":"https://invalid.example/SENTINEL"}`)
	commit()
	run(1, "events", "--json")
}
