// SPDX-License-Identifier: Apache-2.0

package cli_test

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"strings"
	"testing"

	"github.com/contractual-dev/contractual/packages/cli"
	"github.com/contractual-dev/contractual/packages/cli/commands"
	"github.com/contractual-dev/contractual/packages/cli/presentation"
)

func TestContractApproved(t *testing.T) {
	dir := setupFixture(t)
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		data, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %v %s", args, err, data)
		}
		return strings.TrimSpace(string(data))
	}
	commit := func() string {
		t.Helper()
		git("add", "-A")
		git("-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "-qm", "fixture")
		return git("rev-parse", "HEAD")
	}
	check := func(name, sha, want string) {
		t.Helper()
		var out, diag bytes.Buffer
		runtime := commands.Runtime{Cwd: dir, Output: presentation.Output{Out: &out, Err: &diag}}
		code := cli.Run([]string{"contract", "approved", name, "--commit", sha}, runtime, "test")
		if want == "" {
			if code == 0 || out.Len() != 0 || diag.Len() == 0 {
				t.Fatalf("expected closed failure: %d %q %q", code, out.String(), diag.String())
			}
		} else if code != 0 || out.String() != want || diag.Len() != 0 {
			t.Fatalf("expected exact bytes: %d %q %q", code, out.String(), diag.String())
		}
	}
	git("init", "-qb", "main", "--template=")
	git("remote", "add", "origin", "https://github.com/acme/shop.git")
	const source = "openapi: 3.1.0\r\ninfo: {title: Example, version: 1.0.0}\r\npaths: {}\r\ncomponents: {schemas: {Money: {$ref: ./Money.json}}}"
	fixtureFile(t, dir, paymentsFile, source)
	git("config", "core.autocrlf", "false")
	git("config", "core.safecrlf", "false")
	commit()
	setupRun(t, dir, "", 0, "project", "init", "--path", paymentsFile, "--name", "payments", "--initial-version", "1.0.0", "--yes")
	base := commit()
	check("payments", base, "")
	setupRun(t, dir, "", 0, "changeset", "apply", "--yes")
	const record = ".contractual/release.json"
	original := setupRead(t, dir, record)
	approved := commit()
	check("payments", approved, source)
	// A later approval for another contract cannot select candidate bytes.
	fixtureFile(t, dir, record, `{"producer":"acme/shop","words":"blue-summer-sky","contracts":[{"name":"orders","version":"2.0.0"}]}`)
	fixtureFile(t, dir, paymentsFile, "candidate")
	tip := commit()
	fixtureFile(t, dir, paymentsFile, "uncommitted")
	check("payments", tip, source)
	check("payments", "HEAD", "")
	git("replace", approved, tip)
	check("payments", tip, source)
	git("replace", "-d", approved)
	git("remote", "remove", "origin")
	check("payments", tip, "")
	git("remote", "add", "origin", "https://github.com/acme/shop.git")
	check("payments", tip[:8], "")
	check("payments", git("rev-parse", "HEAD^{tree}"), "")
	check("payments", strings.Repeat("a", 40), "")
	check("missing", tip, "")
	git("remote", "set-url", "origin", "https://github.com/acme/other.git")
	check("payments", tip, "")
	git("remote", "set-url", "origin", "https://github.com/acme/shop.git")
	git("switch", "-q", "--discard-changes", "--detach", base)
	fixtureFile(t, dir, record, original)
	fixtureFile(t, dir, "services/payments/common/Currency.json", `{"type":"integer"}`)
	check("payments", commit(), "")
	git("switch", "-q", "--discard-changes", "--detach", base)
	var group struct {
		Contracts []map[string]any `json:"contracts"`
		Producer  string           `json:"producer"`
		Words     string           `json:"words"`
	}
	if err := json.Unmarshal([]byte(original), &group); err != nil {
		t.Fatal(err)
	}
	delete(group.Contracts[0], "digest")
	data, err := json.Marshal(group)
	if err != nil {
		t.Fatal(err)
	}
	fixtureFile(t, dir, record, string(data))
	check("payments", commit(), "")
	check("payments", tip, source)
}
