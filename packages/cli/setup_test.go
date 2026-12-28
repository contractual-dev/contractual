// SPDX-License-Identifier: Apache-2.0

package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/contractual-dev/contractual/packages/cli"
	"github.com/contractual-dev/contractual/packages/cli/commands"
	"github.com/contractual-dev/contractual/packages/cli/presentation"
)

const paymentsFile = "services/payments/openapi.yaml"

func fixtureFile(t *testing.T, dir, name, data string) {
	t.Helper()
	file := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
}

func setupFixture(t *testing.T) string {
	t.Helper()
	for _, key := range []string{"CI", "CONTINUOUS_INTEGRATION", "GITHUB_ACTIONS", "GITLAB_CI", "CIRCLECI"} {
		t.Setenv(key, "")
	}
	dir := t.TempDir()
	fixtureFile(t, dir, paymentsFile, "openapi: 3.1.0\ninfo: {title: Payments, version: 2.4.0}\npaths: {}\ncomponents: {schemas: {Money: {$ref: ./Money.json}}}\n")
	fixtureFile(t, dir, "services/payments/Money.json", `{"type":"object","properties":{"currency":{"$ref":"common/Currency.json"}}}`)
	fixtureFile(t, dir, "services/payments/common/Currency.json", `{"type":"string"}`)
	fixtureFile(t, dir, "schemas/order.schema.json", `{"type":"object"}`)
	fixtureFile(t, dir, "package.json", `{"name":"app","private":true}`)
	fixtureFile(t, dir, "node_modules/example/openapi.json", "{}")
	return dir
}

func setupRun(t *testing.T, dir, input string, want int, args ...string) string {
	t.Helper()
	var out, diag bytes.Buffer
	run := commands.Runtime{Cwd: dir, Input: strings.NewReader(input), Output: presentation.Output{Out: &out, Err: &diag}}
	if actual := cli.Run(args, run, "test"); actual != want {
		t.Fatalf("%q wanted %d, got %d\n%s\n%s", args, want, actual, out.String(), diag.String())
	}
	if want != 0 {
		return diag.String()
	}
	return out.String()
}

func noWorkspace(t *testing.T, dir string) {
	t.Helper()
	for _, name := range []string{"contractual.yaml", ".contractual"} {
		if _, err := os.Lstat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatalf("unexpected change at %s: %v", name, err)
		}
	}
}

func setupRead(t *testing.T, dir, file string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, file))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestAdoptSources(t *testing.T) {
	for _, command := range [][]string{{"init"}, {"project", "init"}} {
		t.Run(strings.Join(command, " "), func(t *testing.T) {
			dir := setupFixture(t)
			source := setupRead(t, dir, paymentsFile)
			preview := setupRun(t, dir, "", 0, append(command, "--dry-run", "--format", "json")...)
			var result struct {
				Candidates []struct {
					Path       string
					References []string
				}
				Applied bool
			}
			if err := json.Unmarshal([]byte(preview), &result); err != nil || len(result.Candidates) != 2 || result.Candidates[1].Path != paymentsFile || len(result.Candidates[1].References) != 2 || result.Applied {
				t.Fatalf("%v: %s", err, preview)
			}
			noWorkspace(t, dir)
			setupRun(t, dir, "2\n\n\nn\npayments\nn\n", 0, command...)
			noWorkspace(t, dir)
			setupRun(t, dir, "2\n\n\nn\npayments\ny\n", 0, command...)
			cfg := setupRead(t, dir, "contractual.yaml")
			if !strings.Contains(cfg, "source: "+paymentsFile) || !strings.Contains(cfg, "provides:") {
				t.Fatal(cfg)
			}
			if got := setupRead(t, dir, ".contractual/changesets/initial-payments-api.md"); got != "---\npayments-api: initial\n---\nRegister payments-api at 2.4.0.\n" {
				t.Fatal(got)
			}
			setupRun(t, dir, "", 0, "contract", "add", "--name", "order-created", "--path", "schemas/order.schema.json", "--initial-version", "1.8.2", "--package-name", "@demo/orders", "--yes")
			if got := setupRun(t, dir, "", 0, "contract", "list"); got != "order-created 1.8.2 @demo/orders\npayments-api 2.4.0 Git-only\n" {
				t.Fatal(got)
			}
			if setupRead(t, dir, paymentsFile) != source || setupRead(t, dir, "package.json") != `{"name":"app","private":true}` {
				t.Fatal("overwrote original")
			}
			for _, f := range []string{".contractual/snapshots", ".contractual/versions.json", ".contractual/contracts/payments-api/openapi.yaml", ".contractual/contracts/order-created/schema.json"} {
				if _, err := os.Lstat(filepath.Join(dir, f)); !os.IsNotExist(err) {
					t.Fatal(f)
				}
			}
		})
	}
}

func TestAdoptRejectsIncompleteOrUnsafeRequests(t *testing.T) {
	dir := setupFixture(t)
	t.Setenv("CI", "true")
	for _, args := range [][]string{
		{"--versioning", "fixed"}, {"--force"}, {"--skip-validation"}, {"--type", "openapi"},
		{"--path", paymentsFile, "--name", "api"},
		{"--path", paymentsFile, "--initial-version", "1.0.0"},
		{"--path", paymentsFile, "--name", "api", "--initial-version", "next"},
		{"--path", paymentsFile, "--name", "api", "--initial-version", "1.0.0", "--package-name", "invalid"},
		{"--path", "../other.json", "--name", "api", "--initial-version", "1.0.0"},
	} {
		if s := setupRun(t, dir, "", 1, append([]string{"project", "init"}, args...)...); s == "" {
			t.Fatalf("missing diagnostic for %q", args)
		}
		noWorkspace(t, dir)
	}
	if err := os.Remove(filepath.Join(dir, "services/payments/common/Currency.json")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CI", "false")
	if s := setupRun(t, dir, "all\n\n\nn\n\n", 1, "init"); !strings.Contains(s, "Currency.json") {
		t.Fatal(s)
	}
	noWorkspace(t, dir)
}

func TestAdoptPreservesConfigurationAndPreventsDuplicates(t *testing.T) {
	dir := setupFixture(t)
	fixtureFile(t, dir, "contractual.yml", "# Repository policy\nrelease:\n  tag: true # tags enabled\nservices:\n  - name: payments\n    consumes: ['@org/external']\n")
	args := []string{"contract", "add", "--provider", "payments", "--name", "pay", "--path", paymentsFile, "--initial-version", "3.0.0", "-y"}
	setupRun(t, dir, "", 0, args...)
	cfg := setupRead(t, dir, "contractual.yml")
	for _, part := range []string{"# Repository policy", "tag: true # tags enabled", "@org/external", "provides:", "source: " + paymentsFile} {
		if !strings.Contains(cfg, part) {
			t.Fatalf("lost %q in %s", part, cfg)
		}
	}
	for _, name := range []string{"pay", "another-name"} {
		args[5] = name
		if got := setupRun(t, dir, "", 1, args...); !strings.Contains(got, "already registered") {
			t.Fatal(got)
		}
		if setupRead(t, dir, "contractual.yml") != cfg {
			t.Fatal("changed configuration on retry")
		}
	}
}

func TestAdoptResolvesNameCollisionsBeforeWriting(t *testing.T) {
	dir := setupFixture(t)
	fixtureFile(t, dir, "events/order.schema.json", `{"type":"object"}`)
	out := setupRun(t, dir, "1,2\n\n\nn\n\n\n\nn\n\ny\n", 0, "init")
	for _, pattern := range []string{`order 0\.1\.0`, `order-2 0\.1\.0`} {
		if !regexp.MustCompile(pattern).MatchString(out) {
			t.Fatal(out)
		}
	}
}

func TestAdoptRefusesLegacyConfiguration(t *testing.T) {
	dir := setupFixture(t)
	cfg := "contracts: [{name: payments, path: services/payments/openapi.yaml}]\n"
	fixtureFile(t, dir, "contractual.yaml", cfg)
	for _, command := range [][]string{{"init"}, {"project", "init"}, {"contract", "add"}} {
		got := setupRun(t, dir, "", 1, command...)
		if !strings.Contains(got, "legacy contracts list") || setupRead(t, dir, "contractual.yaml") != cfg {
			t.Fatal(got)
		}
	}
}

func TestSetupRejectsUnreviewableReferencesBeforeWriting(t *testing.T) {
	for _, tc := range []struct{ doc, reason string }{
		{`{"type":"object","properties":{"child":{"$ref":"#"}}}`, "reference expansion limit"},
		{`{"$ref":"money.json","description":"USD"}`, "unsupported reference or sibling"},
	} {
		t.Run(tc.reason, func(t *testing.T) {
			dir := setupFixture(t)
			const file = "schemas/order.schema.json"
			fixtureFile(t, dir, file, tc.doc)
			fixtureFile(t, dir, "schemas/money.json", `{"type":"number"}`)
			preview := setupRun(t, dir, "", 0, "project", "init", "--dry-run", "--format", "json")
			if !strings.Contains(preview, tc.reason) || !strings.Contains(preview, paymentsFile) {
				t.Errorf("missing diagnostic or unrelated candidate: %s", preview)
			}
			noWorkspace(t, dir)
			got := setupRun(t, dir, "", 1, "project", "init", "--path", file, "--name", "orders", "--initial-version", "1.0.0", "--yes")
			if !strings.Contains(got, tc.reason) || !strings.Contains(got, file) {
				t.Fatal(got)
			}
			noWorkspace(t, dir)
		})
	}
}

func TestPendingRegistrationRejectsExtraBump(t *testing.T) {
	dir := setupFixture(t)
	setupRun(t, dir, "", 0, "project", "init", "--name", "orders", "--path", "schemas/order.schema.json", "--initial-version", "1.8.2", "--yes")
	const intent = ".contractual/changesets/initial-orders.md"
	before := setupRead(t, dir, intent)
	diagnostic := setupRun(t, dir, "", 2, "changeset", "add", "--contract", "orders", "--bump", "patch", "--message", "Update the example.")
	if !strings.Contains(diagnostic, "initial approval") {
		t.Fatalf("missing next step: %q", diagnostic)
	}
	entries, err := os.ReadDir(filepath.Join(dir, ".contractual", "changesets"))
	if err != nil || len(entries) != 1 || setupRead(t, dir, intent) != before {
		t.Fatalf("unexpected changeset edits: %v %v", entries, err)
	}
}
