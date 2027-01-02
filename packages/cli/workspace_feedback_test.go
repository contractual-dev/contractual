// SPDX-License-Identifier: Apache-2.0

package cli_test

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/contractual-dev/contractual/packages/cli"
	"github.com/contractual-dev/contractual/packages/cli/commands"
	"github.com/contractual-dev/contractual/packages/cli/presentation"
)

func TestWorkspaceCommandGuidance(t *testing.T) {
	dir := setupFixture(t)
	for _, args := range [][]string{{"--help"}, {"changeset", "--help"}, {"changeset", "plan", "--help"}} {
		help := setupRun(t, dir, "", 0, args...)
		if strings.Contains(help, "Create changeset from detected changes") || strings.Contains(help, "validate coverage") {
			t.Errorf("misleading help: %s", help)
		}
		if len(args) == 1 {
			for _, part := range []string{"project status", "contract lint", "contract diff", "contract breaking", "changeset add", "changeset plan"} {
				if !strings.Contains(help, part) {
					t.Errorf("root help missing %q", part)
				}
			}
		}
		if len(args) == 3 && (!strings.Contains(help, "contract diff") || !strings.Contains(help, "PR check")) {
			t.Errorf("missing coverage guidance: %s", help)
		}
	}
	noWorkspace(t, dir)
	setupRun(t, dir, "", 0, "project", "init", "--name", "orders", "--initial-version", "1.0.0", "--path", "schemas/order.schema.json", "--yes")
	original := setupRead(t, dir, "contractual.yaml")
	for _, tc := range []struct {
		command, redirect string
		exit              int
	}{
		{"status", "project status", 1}, {"lint", "contract lint", 1}, {"diff", "contract diff <name>", 2},
		{"breaking", "contract breaking <name>", 1}, {"changeset", "changeset add", 1},
	} {
		got := setupRun(t, dir, "", tc.exit, tc.command)
		if !strings.Contains(got, "contractual "+tc.redirect) || strings.Contains(got, "must be array") {
			t.Errorf("%s: %s", tc.command, got)
		}
	}
	var out, diag bytes.Buffer
	runtime := commands.Runtime{Cwd: dir, Output: presentation.Output{Out: &out, Err: &diag}}
	code := cli.Run([]string{"lint", "--format", "json"}, runtime, "test")
	var report struct{ Error string }
	if code != 1 || diag.Len() != 0 || json.Unmarshal(out.Bytes(), &report) != nil || !strings.Contains(report.Error, "contractual contract lint") {
		t.Fatalf("invalid lint redirect: %d %s %s", code, out.String(), diag.String())
	}
	if setupRead(t, dir, "contractual.yaml") != original {
		t.Fatal("redirect altered the workspace")
	}
	setupRun(t, dir, "", 0, "project", "status")
	setupRun(t, dir, "", 0, "contract", "lint", "orders")
}

func TestChangesetPlanCoverage(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%q: %v %s", args, err, out)
		}
	}
	git("init", "-q", "-b", "main", "--template=")
	git("remote", "add", "origin", "https://github.com/acme/shop.git")
	spec := "openapi: 3.1.0\ninfo: {title: API, version: 1.0.0}\npaths:\n  /v1:\n    get:\n      responses:\n        '200': {description: OK}\n"
	const root = ".contractual/contracts/"
	for _, name := range []string{"users", "orders", "billing"} {
		fixtureFile(t, dir, root+name+"/version.json", `{"version":"1.0.0"}`)
		fixtureFile(t, dir, root+name+"/openapi.yaml", spec)
	}
	git("add", ".")
	git("-c", "user.name=Fixture", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "-qm", "Register")
	fixtureFile(t, dir, ".contractual/release.json", `{"producer":"acme/shop","words":"bright-sunny-day","contracts":[{"name":"orders","version":"1.0.0"},{"name":"billing","version":"1.0.0"},{"name":"users","version":"1.0.0"}]}`)
	git("add", ".")
	git("-c", "user.name=Fixture", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "-qm", "Approve")
	for _, name := range []string{"orders", "billing"} {
		fixtureFile(t, dir, root+name+"/openapi.yaml", spec+"  /health:\n    get:\n      responses:\n        '200': {description: OK}\n")
	}
	check := func(planned int, unchecked ...string) {
		t.Helper()
		data := setupRun(t, dir, "", 0, "changeset", "plan", "--format", "json")
		var result struct {
			Success   bool
			Contracts []struct {
				Name    string
				Covered bool
			}
			Coverage struct {
				Scope              string
				UncheckedContracts []string
			}
		}
		if json.Unmarshal([]byte(data), &result) != nil || !result.Success || len(result.Contracts) != planned {
			t.Fatalf("unexpected changeset plan: %s", data)
		}
		if result.Coverage.Scope != "planned-contracts" || result.Coverage.UncheckedContracts == nil ||
			!slices.Equal(result.Coverage.UncheckedContracts, unchecked) {
			t.Errorf("want %d planned and %v unchecked, got %s", planned, unchecked, data)
		}
		if planned == 1 && (len(result.Contracts) != 1 || result.Contracts[0].Name != "orders" || !result.Contracts[0].Covered) {
			t.Errorf("unexpected plan: %s", data)
		}
	}
	add := func(name string) {
		setupRun(t, dir, "", 0, "changeset", "add", "--contract", name, "--bump", "minor", "--message", "Add health checks")
	}
	check(0, "billing", "orders", "users")
	add("orders")
	check(1, "billing", "users")
	text := setupRun(t, dir, "", 0, "changeset", "plan")
	for _, want := range []string{"orders 1.0.0 -> 1.1.0", "billing, users", "may be unchanged", "contractual contract diff <name>", "PR check"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in %s", want, text)
		}
	}
	for _, args := range [][]string{{"version", "--dry-run", "--json"}, {"pre", "status", "--format", "json"}} {
		if got := setupRun(t, dir, "", 0, args...); strings.Contains(got, "coverage") || !json.Valid([]byte(got)) {
			t.Errorf("unexpected %v report %s", args, got)
		}
	}
	add("billing")
	add("users")
	check(3)
	if got := setupRun(t, dir, "", 0, "changeset", "apply", "--yes", "--format", "json"); strings.Contains(got, "coverage") || !json.Valid([]byte(got)) {
		t.Errorf("unexpected apply report %s", got)
	}
}
