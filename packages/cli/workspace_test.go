// SPDX-License-Identifier: Apache-2.0

package cli_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/contractual-dev/contractual/packages/cli"
	"github.com/contractual-dev/contractual/packages/cli/commands"
	"github.com/contractual-dev/contractual/packages/cli/presentation"
)

type beforeConfirmation func()

func (amend beforeConfirmation) Read(buf []byte) (int, error) {
	amend()
	return copy(buf, "yes\n"), nil
}

func TestLocalVersioning(t *testing.T) {
	t.Setenv("CONTRACTUAL_VERIFIED_SOURCES", "")
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	write := func(file, data string) {
		t.Helper()
		file = filepath.Join(dir, file)
		if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	read := func(file string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	run := func(expected int, args ...string) string {
		t.Helper()
		var out, diag bytes.Buffer
		code := cli.Run(args, commands.Runtime{Cwd: dir, Input: strings.NewReader(""), Output: presentation.Output{Out: &out, Err: &diag}}, "test")
		if code != expected {
			t.Fatalf("command %v exit %d: %s %s", args, code, out.String(), diag.String())
		}
		return out.String()
	}
	git("init", "-q", "-b", "main", "--template=")
	git("remote", "add", "origin", "https://github.com/example/orders.git")
	commit := func() {
		git("add", ".")
		git("-c", "user.name=Fixture", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "-qm", "base")
	}
	const base = ".contractual/contracts/payments/"
	const record = ".contractual/release.json"
	const spec = "openapi: 3.0.3\ninfo: {title: Payments, version: 2.4.0}\npaths:\n  /legacy:\n    get:\n      operationId: getLegacy\n      responses:\n        '200': {description: OK}\n"
	write(base+"version.json", `{"version":"2.4.0"}`)
	write(base+"openapi.yaml", spec)
	write("contractual.yaml", "contracts:\n  payments:\n    syncVersion: true\n")
	write(".npmrc", "@demo:registry=https://registry.example.invalid/\n//registry.example.invalid/:_authToken=never-store-me\n")
	run(0, "package", "init", "payments", "--package-name", "@demo/payments", "-y")
	commit()
	write(record, `{"producer":"example/orders","words":"bright-sunny-day","contracts":[{"name":"payments","version":"2.4.0"}]}`)
	commit()
	write(base+"openapi.yaml", strings.Split(spec, "paths:")[0]+"paths: {}\n")
	run(0, "changeset", "add", "--contract", "payments", "--bump", "minor", "--message", "Retire legacy route")
	snapshot := read(record)
	run(1, "changeset", "plan", "--format", "json")
	run(1, "changeset", "apply", "-y")
	if read(record) != snapshot {
		t.Fatal("insufficient request edited the proposal")
	}
	run(0, "changeset", "add", "--contract", "payments", "--bump", "major", "--message", "Remove route")
	// A legacy opt-out must never silently edit a managed document or
	// leave half of its reviewed proposal on disk.
	original := read(base + "openapi.yaml")
	run(2, "version", "--json", "--no-sync-version")
	if read(base+"openapi.yaml") != original || read(record) != snapshot || !strings.Contains(read(base+"version.json"), "2.4.0") {
		t.Fatal("legacy no-sync conflict changed workspace files")
	}
	if !strings.Contains(run(0, "version", "--dry-run", "--json", "--no-sync-version"), "3.0.0") {
		t.Fatal("legacy preview must remain read-only and available")
	}
	// Simulate another contributor amending the proposal while the user
	// reads the preview. Even a confirmed application must stop.
	for _, variable := range []string{"CI", "CONTINUOUS_INTEGRATION", "GITHUB_ACTIONS", "GITLAB_CI", "CIRCLECI"} {
		t.Setenv(variable, "")
	}
	var preview, problem bytes.Buffer
	input := beforeConfirmation(func() {
		write(".contractual/changesets/amended.md", "---\npayments: patch\n---\nAdditional change\n")
	})
	code := cli.Run([]string{"changeset", "apply"}, commands.Runtime{Cwd: dir, Input: input, Output: presentation.Output{Out: &preview, Err: &problem}}, "test")
	if code != 2 || !strings.Contains(problem.String(), "changed during confirmation") || read(record) != snapshot {
		t.Fatalf("stale confirmation: %d: %s %s", code, preview.String(), problem.String())
	}
	run(0, "pre", "enter", "beta")
	if !strings.Contains(run(0, "pre", "status", "--format", "json"), "beta") {
		t.Fatal("expected active channel")
	}
	run(0, "changeset", "apply", "-y")
	proposal := read(record)
	for _, s := range []string{"3.0.0-beta.0", "@demo/payments", "https://registry.example.invalid/"} {
		if !strings.Contains(proposal, s) {
			t.Errorf("proposal missing %s: %s", s, proposal)
		}
	}
	if strings.Contains(proposal, "never-store-me") {
		t.Fatal("leaked credentials")
	}
	var doc map[string]any
	if json.Unmarshal([]byte(proposal), &doc) != nil || doc["producer"] != "example/orders" {
		t.Fatal(proposal)
	}
	run(0, "pre", "exit")
	commit()
	run(0, "changeset", "apply", "-y")
	if !strings.Contains(read(base+"version.json"), "3.0.0") {
		t.Fatal("expected stable version")
	}
	for _, file := range []string{"version.json", "package.json", "openapi.yaml"} {
		if strings.Contains(read(base+file), "beta.") {
			t.Fatal(fmt.Sprintf("unpromoted %s", file))
		}
	}

	// Opting out is safe for an unmanaged OpenAPI document. Automation
	// keeps the old JSON shape and still updates the package manifest.
	commit()
	write("contractual.yaml", "contracts:\n  payments:\n    syncVersion: false\n")
	beforePatch := read(base + "openapi.yaml")
	run(0, "changeset", "add", "--contract", "payments", "--bump", "patch", "--message", "Clarify response")
	applied := run(0, "version", "--json", "--no-sync-version")
	if !json.Valid([]byte(applied)) || !strings.Contains(applied, "3.0.1") || !strings.Contains(read(base+"package.json"), "3.0.1") || read(base+"openapi.yaml") != beforePatch {
		t.Fatalf("unexpected unmanaged version application: %s", applied)
	}
}

func TestWorkspaceLintPointsToAuthoredFields(t *testing.T) {
	dir := t.TempDir()
	const entry = ".contractual/contracts/payments/openapi.yaml"
	for name, contents := range map[string]string{
		"redocly.yaml": "rules: {operation-operationId-unique: error, operation-summary: error, info-contact: error}\n",
		".contractual/contracts/payments/version.json": `{"version":"1.0.0"}`,
		entry: `openapi: 3.0.3
info: {title: Payments, version: 1.0.0}
paths:
  /payments:
    get: {operationId: list, summary: All payments, responses: {}}
  /old~payments:
    get: {operationId: list, responses: {}}
`,
	} {
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(contents), 0644); err != nil {
			t.Fatal(err)
		}
	}
	var out, diag bytes.Buffer
	code := cli.Run([]string{"contract", "lint", "payments", "--format", "json"}, commands.Runtime{Cwd: dir, Output: presentation.Output{Out: &out, Err: &diag}}, "test")
	var report struct {
		Findings []struct{ Code, Location string }
	}
	if code != 1 || json.Unmarshal(out.Bytes(), &report) != nil {
		t.Fatalf("exit %d: %s %s", code, out.String(), diag.String())
	}
	// An absent field belongs to its containing object. A duplicated value
	// belongs to the actual key, never a key named after the value.
	want := map[string]string{
		"info-contact":                 entry + "#/info",
		"operation-summary":            entry + "#/paths/~1old~0payments/get",
		"operation-operationId-unique": entry + "#/paths/~1old~0payments/get/operationId",
	}
	for _, finding := range report.Findings {
		if finding.Location != want[finding.Code] {
			t.Errorf("%s: got %q, want %q", finding.Code, finding.Location, want[finding.Code])
		}
		delete(want, finding.Code)
	}
	if len(want) != 0 {
		t.Fatalf("missing diagnostics: %v", want)
	}
}

func TestWorkspaceLintResolvesNestedFiles(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, ".contractual/contracts/payments")
	for name, contents := range map[string]string{
		"openapi.yaml": `openapi: 3.0.3
info: {title: Payments, version: 2.4.0}
paths:
  /payments:
    post:
      operationId: createPayment
      requestBody:
        required: true
        content:
          application/json:
            schema: {$ref: ./components/Money.yaml}
      responses:
        '200': {description: OK}
  /legacy-payments:
    get:
      operationId: legacyPayments
      responses:
        '200': {description: OK}
`,
		"version.json":          `{"version":"2.4.0"}`,
		"components/Money.yaml": "type: object\nproperties:\n  currency:\n    $ref: ../common/Currency.yaml\n",
		"common/Currency.yaml":  "type: string\nenum: [USD, EUR]\n",
	} {
		file := filepath.Join(base, name)
		if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(contents), 0644); err != nil {
			t.Fatal(err)
		}
	}
	for _, expected := range []int{0, 2} {
		if expected == 2 {
			if err := os.Remove(filepath.Join(base, "common/Currency.yaml")); err != nil {
				t.Fatal(err)
			}
		}
		var out, diag bytes.Buffer
		code := cli.Run([]string{"contract", "lint", "payments", "--format", "json"}, commands.Runtime{Cwd: dir, Output: presentation.Output{Out: &out, Err: &diag}}, "test")
		if code != expected {
			t.Fatalf("exit %d: %s %s", code, out.String(), diag.String())
		}
		if expected == 2 && (!strings.Contains(diag.String(), "Money.yaml#/properties/currency") || !strings.Contains(diag.String(), "Currency.yaml")) {
			t.Fatal(diag.String())
		}
	}
}
