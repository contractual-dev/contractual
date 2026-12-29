// SPDX-License-Identifier: Apache-2.0

package action

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/contractual-dev/contractual/internal/registry"
	"github.com/contractual-dev/contractual/packages/differs/core"
)

func diffRepo(t *testing.T) (string, func(...string) string, func() string) {
	t.Helper()
	root := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q", "-b", "main", "--template=")
	git("config", "user.name", "Acme")
	git("config", "user.email", "review@example.invalid")
	git("config", "commit.gpgsign", "false")
	return root, git, func() string {
		t.Helper()
		git("add", "-A")
		git("commit", "-qm", "fixture")
		return git("rev-parse", "HEAD")
	}
}

func TestContractDiffMatchesRegistryPolicy(t *testing.T) {
	dir, git, commit := diffRepo(t)
	const prefix = ".contractual/contracts/payments-api/"
	doc := func(version string) string {
		paths := "{}"
		if version == "2.4.0" {
			paths = `{"/legacy-payments":{"get":{"responses":{"200":{"description":"OK"}}}}}`
		}
		raw := `{"openapi":"3.0.3","info":{"title":"Payments","version":"1.0.0"},"paths":` + paths + `}`
		put(t, dir, prefix+"openapi.json", raw)
		put(t, dir, prefix+"version.json", `{"version":"`+version+`"}`)
		put(t, dir, prefix+"package.json", `{"name":"@acme/payments-api","version":"`+version+`"}`)
		return raw
	}
	for _, p := range []struct{ old, next, change, bump string }{{"2.4.0", "3.0.0", "removed", "major"}, {"3.0.0", "2.4.0", "added", "minor"}} {
		left, _ := core.ParseJSON([]byte(doc(p.old)))
		base := commit()
		right, _ := core.ParseJSON([]byte(doc(p.next)))
		ref := git("show-ref", "--head")
		index := git("ls-files", "--stage")
		got, err := CompareContract(dir, "payments-api", base)
		want := registry.CompareDocuments("openapi", left, right)
		if err != nil || got.Status != "compared" || got.BaseSHA != base || got.Compatible == nil || *got.Compatible != *want.Compatible ||
			string(got.SuggestedBump) != p.bump || len(got.Findings) != 1 || got.Findings[0].Finding != want.Findings[0] ||
			got.Findings[0].Change != p.change || got.Findings[0].Method != "GET" || got.Findings[0].Path != "/legacy-payments" {
			t.Fatalf("wrong directional result %+v, %v", got, err)
		}
		if git("show-ref", "--head") != ref || git("ls-files", "--stage") != index {
			t.Fatal("comparison mutated Git")
		}
	}
}

func TestContractDiffUsesSeparateReferenceClosures(t *testing.T) {
	dir, git, commit := diffRepo(t)
	git("remote", "add", "origin", "git@github.com:acme/contracts.git")
	const prefix = ".contractual/contracts/payments/"
	const money = prefix + "components/Money.yaml"
	const record = ".contractual/release.json"
	put(t, dir, "contractual.yaml", "release: {branch: main}\n")
	put(t, dir, prefix+"version.json", `{"version":"2.4.0"}`)
	put(t, dir, prefix+"openapi.yaml", `openapi: 3.0.3
info: {title: Payments, version: 2.4.0}
paths:
  /payments:
    post:
      requestBody:
        required: true
        content:
          application/json:
            schema: {$ref: './components/Money.yaml'}
      responses:
        '200': {description: OK}
`)
	const props = "type: object\nadditionalProperties: false\nproperties:\n  note: {type: string}\n"
	const currency = "  currency: {$ref: '../common/Currency.yaml'}\n"
	put(t, dir, money, props)
	commit()
	approve := func(name, words string) string {
		put(t, dir, record, fmt.Sprintf(`{"producer":"acme/contracts","words":"%s","contracts":[{"name":"%s","version":"2.4.0"}]}`, words, name))
		return commit()
	}
	first := approve("payments", "blue-calm-river")
	put(t, dir, money, props+currency)
	put(t, dir, prefix+"common/Currency.yaml", "type: string\n")
	commit()
	second := approve("another", "blue-warm-lake")
	git("branch", "other", second)
	git("tag", "-a", "history", "-m", "annotated", second)
	git("switch", "-qc", "proposal")
	approve("payments", "blue-cool-water")
	put(t, dir, money, props+currency+"  tax: {type: number}\n")
	for _, since := range []string{"", second, "other", "history", second[:7] + "-blue-warm-lake"} {
		expected := second
		if since == "" {
			expected = first
		}
		got, err := CompareContract(dir, "payments", since)
		has := func(field string) bool {
			return slices.ContainsFunc(got.Findings, func(f ContractFinding) bool {
				return strings.Contains(f.Location, field) && strings.Contains(f.Code, "add")
			})
		}
		if err != nil || got.BaseSHA != expected || !has("tax") || has("currency") != (since == "") || got.Compatible == nil || !*got.Compatible {
			t.Fatalf("since %q: %+v %v", since, got, err)
		}
	}
	put(t, dir, money, props+"required: [note]\n")
	got, err := CompareContract(dir, "payments", "")
	if err != nil || got.Compatible == nil || *got.Compatible || !slices.ContainsFunc(got.Findings, func(f ContractFinding) bool { return f.Severity == "breaking" && strings.Contains(f.Message, "note") }) {
		t.Fatalf("missing required field: %+v %v", got, err)
	}
	put(t, dir, ".contractual/contracts/new/version.json", `{"version":"1.0.0"}`)
	put(t, dir, ".contractual/contracts/new/schema.json", `{"type":"string"}`)
	fresh, err := CompareContract(dir, "new", "")
	if err != nil || fresh.Status != "new" || fresh.BaseSHA != "" || fresh.Compatible != nil || fresh.SuggestedBump != "" || fresh.Findings == nil || len(fresh.Findings) != 0 {
		t.Fatalf("synthetic verdict for new contract: %+v %v", fresh, err)
	}
	git("tag", "other", first)
	for _, bad := range []string{"other", "HEAD~1", "--help", "unknown", first[:7] + "-wrong-words-here"} {
		if got, err := CompareContract(dir, "payments", bad); err == nil || got.Compatible != nil {
			t.Fatalf("accepted ambiguous or invalid ref %q", bad)
		}
	}
	if err := os.Remove(filepath.Join(dir, money)); err != nil {
		t.Fatal(err)
	}
	missing, err := CompareContract(dir, "payments", "")
	b, _ := json.Marshal(missing)
	if err == nil || !strings.Contains(err.Error(), "Money.yaml") || len(missing.Findings) == 0 || strings.Contains(string(b), `"compatible"`) {
		t.Fatalf("missing ref: %s, %v", b, err)
	}
}

func TestContractDiffRejectsIncompleteHistoryAndDocuments(t *testing.T) {
	dir, git, commit := diffRepo(t)
	const prefix = ".contractual/contracts/demo/"
	put(t, dir, prefix+"version.json", `{"version":"1.0.0"}`)
	put(t, dir, prefix+"schema.json", `{"type":"string"}`)
	base := commit()
	if r, err := CompareContract(dir, "demo", ""); err != nil || r.Status != "new" {
		t.Fatalf("unpublished local project: %+v %v", r, err)
	}
	put(t, dir, "unrelated", "ignored")
	commit()
	shallow := t.TempDir()
	git("clone", "--quiet", "--no-local", "--depth=1", dir, shallow)
	if r, err := CompareContract(shallow, "demo", ""); err == nil || r.Compatible != nil || r.Status == "new" || !strings.Contains(err.Error(), "unshallow") {
		t.Fatalf("shallow checkout: %+v %v", r, err)
	}
	put(t, dir, prefix+"schema.json", `{"$ref":"https://user:private@example.invalid/x.json"}`)
	r, err := CompareContract(dir, "demo", base)
	if err == nil || r.Compatible != nil || strings.Contains(err.Error(), "private") {
		t.Fatalf("remote reference: %+v %v", r, err)
	}
	if err := os.Truncate(filepath.Join(dir, prefix, "schema.json"), (8<<20)+1); err != nil {
		t.Fatal(err)
	}
	if r, err := CompareContract(dir, "demo", base); err == nil || r.Compatible != nil {
		t.Fatalf("oversized file: %+v %v", r, err)
	}
}

func TestContractDiffPreservesOpenRequestConstraints(t *testing.T) {
	dir, _, commit := diffRepo(t)
	const prefix = ".contractual/contracts/demo/"
	put(t, dir, prefix+"version.json", `{"version":"1.0.0"}`)
	const doc = `openapi: 3.0.3
info: {title: Demo, version: 1.0.0}
paths:
  /items:
    post:
      requestBody:
        content:
          application/json:
            schema: {type: object, properties: {}}
      responses:
        '200': {description: OK}
`
	put(t, dir, prefix+"openapi.yaml", doc)
	base := commit()
	// An open request previously accepted tax as any type. Declaring it
	// optional and numeric narrows those valid requests.
	put(t, dir, prefix+"openapi.yaml", strings.Replace(doc, "properties: {}", "properties: {tax: {type: number}}", 1))
	if r, err := CompareContract(dir, "demo", base); err != nil || r.Compatible == nil || *r.Compatible || r.SuggestedBump != "major" {
		t.Fatalf("unsafe narrowing: %+v %v", r, err)
	}
}

func TestContractDiffBooleanRootLocation(t *testing.T) {
	dir, _, commit := diffRepo(t)
	const prefix = ".contractual/contracts/orders/"
	put(t, dir, prefix+"version.json", `{"version":"1.0.0"}`)
	put(t, dir, prefix+"schema.json", "true")
	base := commit()
	put(t, dir, prefix+"schema.json", "false")
	got, err := CompareContract(dir, "orders", base)
	if err != nil || got.SuggestedBump != "major" || len(got.Findings) != 1 || got.Findings[0].Pointer != "" || got.Findings[0].Location != "schema.json#" {
		t.Fatalf("expected a root pointer, got %+v %v", got, err)
	}
}

func TestComparisonLocationsAcrossReferenceTargets(t *testing.T) {
	for _, tc := range []struct {
		name, entry, document, before, after, logical, physical string
	}{
		{
			name:     "JSON Schema property with escaped tokens",
			entry:    "order.schema.json",
			document: `{"type":"object","properties":{"a/b~":{"$ref":"./source.json#/field"}}}`,
			before:   `{"field":{"type":"number"}}`,
			after:    `{"field":{"type":"integer"}}`,
			logical:  "/properties/a~1b~0/type",
			physical: "/field/type",
		},
		{
			name:  "OpenAPI referenced query parameter",
			entry: "openapi.yaml",
			document: `openapi: 3.1.0
info: {title: Orders, version: 1.0.0}
paths:
  /orders:
    get:
      parameters:
        - {$ref: './source.json#/field'}
      responses:
        '200': {description: OK}
`,
			before:   `{"field":{"name":"limit","in":"query","schema":{"type":"number"}}}`,
			after:    `{"field":{"name":"limit","in":"query","schema":{"type":"integer"}}}`,
			logical:  "/paths/~1orders/get/parameters/limit/schema/type",
			physical: "/field/schema/type",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, _, commit := diffRepo(t)
			put(t, root, "contractual.yaml", "contracts:\n  orders:\n    source: "+tc.entry+"\n")
			put(t, root, ".contractual/contracts/orders/version.json", `{"version":"1.0.0"}`)
			put(t, root, tc.entry, tc.document)
			put(t, root, "source.json", tc.before)
			base := commit()
			put(t, root, tc.entry, strings.Replace(tc.document, "source.json", "next.json", 1))
			put(t, root, "next.json", "\n"+tc.after)
			head := commit()

			got, err := CompareContract(root, "orders", base)
			if err != nil || got.SuggestedBump != "major" || len(got.Findings) != 1 || got.Findings[0].Pointer != tc.logical || got.Findings[0].Location != "next.json#"+tc.physical {
				t.Errorf("wrong CLI provenance: %+v %v", got, err)
			}
			repo := gitRepo(root)
			old := repo.workspaceAt(base)
			c, _ := old.contract("orders")
			_, findings, ok := compareContract("pr", c, old, repo.workspaceAt(head))
			before := revisionLocation{base, "source.json", 1, tc.physical}
			after := revisionLocation{head, "next.json", 2, tc.physical}
			if !ok || len(findings) != 1 || findings[0].Path != tc.logical || findings[0].Before == nil || *findings[0].Before != before || findings[0].After == nil || *findings[0].After != after {
				t.Fatalf("want %+v and %+v, got %+v", before, after, findings)
			}
		})
	}
}
