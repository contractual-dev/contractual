// SPDX-License-Identifier: Apache-2.0

package action

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestParameterMoveDoesNotLinkTheOtherParameter(t *testing.T) {
	root, _, commit := diffRepo(t)
	const file = ".contractual/contracts/orders/openapi.yaml"
	const doc = `openapi: 3.1.0
info: {title: Orders, version: 1.0.0}
paths:
  /orders:
    get:
      parameters:
        - {name: id, in: query, schema: {type: string}}
      responses:
        '200': {description: OK}
`
	put(t, root, ".contractual/contracts/orders/version.json", `{"version":"1.0.0"}`)
	put(t, root, file, doc)
	base := commit()
	repo := gitRepo(root)
	old := repo.workspaceAt(base)
	c, _ := old.contract("orders")
	for _, tc := range []struct{ replacement, category string }{
		{"in: header", "parameter-added"},
		{"in: header, required: true", "parameter-required-added"},
	} {
		put(t, root, file, strings.Replace(doc, "in: query", tc.replacement, 1))
		head := commit()
		_, findings, ok := compareContract("pr", c, old, repo.workspaceAt(head))
		if !ok || len(findings) != 2 {
			t.Fatalf("expected one removal and one addition, got %+v", findings)
		}
		const pointer = "/paths/~1orders/get/parameters/0"
		before := revisionLocation{base, file, 7, pointer}
		after := revisionLocation{head, file, 7, pointer}
		removed, added := findings[0], findings[1]
		if removed.Category != "parameter-removed" || removed.Before == nil || *removed.Before != before || removed.After != nil {
			t.Errorf("query removal must link only to the base, got %+v", removed)
		}
		if added.Category != tc.category || added.Before != nil || added.After == nil || *added.After != after {
			t.Errorf("header addition must link only to the head, got %+v", added)
		}
	}
}

func TestWorkspaceRevisionEvidence(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		data, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, data)
		}
		return strings.TrimSpace(string(data))
	}
	commit := func(message string) string {
		t.Helper()
		git("add", ".")
		git("commit", "-qm", message)
		return git("rev-parse", "HEAD")
	}
	git("init", "-q", "-b", "main", "--template=")
	git("config", "user.name", "Test")
	git("config", "user.email", "fixture@example.invalid")
	git("config", "commit.gpgsign", "false")
	put(t, root, "contractual.yaml", "contracts: {}\n")
	commit("empty workspace")

	const api = ".contractual/contracts/payments/openapi.yaml"
	const record = ".contractual/release.json"
	const prefix = "openapi: 3.1.0\ninfo: {title: Payments, version: 2.4.0}\npaths:\n"
	const route = "  /retired:\n    get:\n      responses:\n        '200': {description: OK}\n"
	const refunds = "  /refunds:\n    get:\n      responses:\n        '200': {description: OK}\n"
	const endpoints = `  /payments:
    get:
      responses:
        '200':
          description: OK
          content:
            application/json:
              schema: {$ref: '#/components/schemas/Payment'}
  /latest:
    get:
      responses:
        '200':
          description: OK
          content:
            application/json:
              schema: {$ref: '#/components/schemas/Payment'}
components:
  schemas:
    Payment:
      type: object
      required: [id]
      properties:
        id:
          type: integer
`
	put(t, root, api, prefix+route+endpoints)
	put(t, root, ".contractual/contracts/payments/version.json", `{"version":"2.4.0"}`)
	put(t, root, record, `{"producer":"org/demo","words":"blue-calm-river","contracts":[{"name":"payments","version":"2.4.0"}]}`)
	const historical = ".contractual/changesets/archive.md"
	put(t, root, historical, "---\nformer: patch\n---\nHistorical queue entry.\n")
	put(t, root, "contractual.yaml", "services: [{name: old-client, consumes: [payments]}]\n")
	payments := commit("approve Payments")
	if err := os.Remove(filepath.Join(root, historical)); err != nil {
		t.Fatal(err)
	}
	put(t, root, ".contractual/contracts/orders/schema.json", `{"type":"object"}`)
	put(t, root, ".contractual/contracts/orders/version.json", `{"version":"1.8.2"}`)
	put(t, root, record, `{"producer":"org/demo","words":"red-calm-river","contracts":[{"name":"orders","version":"1.8.2"}]}`)
	orders := commit("approve Orders")
	put(t, root, api, prefix+endpoints)
	put(t, root, ".contractual/changesets/older.md", "---\npayments: major\n---\nRemove retired route.\n")
	put(t, root, "contractual.yaml", "services: [{name: existing, consumes: [payments]}]\n")
	base := commit("target removes retired route")

	git("switch", "-qc", "feature")
	fixed := prefix + refunds + endpoints
	wide := strings.Replace(fixed, "type: integer", "type: [integer, string]", 1)
	put(t, root, api, wide)
	const intent = ".contractual/changesets/feature.md"
	put(t, root, intent, "---\npayments: major\n---\nWiden shared response and add refunds.\n")
	const services = `services:
  - {name: storefront, consumes: [payments]}
  - {name: unrelated, consumes: [orders, '@vendor/payments']}
  - {name: billing, provides: [payments]}
  - {name: checkout, consumes: [payments]}
`
	put(t, root, "contractual.yaml", services)
	head := commit("widen response")
	read := func(producer string) revisionResult {
		t.Helper()
		merge := git("commit-tree", head+"^{tree}", "-p", base, "-p", head, "-m", "proposed")
		data, err := json.Marshal(map[string]any{
			"protocolVersion":  1,
			"repository":       producer,
			"strict":           true,
			"baseSha":          base,
			"headSha":          head,
			"proposedMergeSha": merge,
		})
		if err != nil {
			t.Fatal(err)
		}
		status := git("status", "--porcelain")
		code, out, stderr := run(t, root, "check", string(data))
		var result revisionResult
		if code != 0 || json.Unmarshal([]byte(out), &result) != nil || stderr != "" {
			t.Fatalf("check returned %d, %s, %s", code, out, stderr)
		}
		if git("status", "--porcelain") != status || git("rev-parse", "HEAD") != head {
			t.Fatal("check modified the checkout")
		}
		return result
	}
	put(t, root, api, fixed) // A dirty worktree must not suppress a committed break.
	put(t, root, "contractual.yaml", "services: []\n")
	broken := read("org/demo")
	put(t, root, "contractual.yaml", services)
	if len(broken.Errors) != 0 || broken.PR == nil || broken.Cumulative == nil {
		t.Fatalf("missing evidence: %+v", broken)
	}
	// Declared consumers are revision-specific even if the PR drops a
	// declaration, the worktree is dirty or a package has the same suffix.
	for _, scope := range []struct {
		impact map[string]declaredImpact
		before string
	}{
		{broken.PR.DeclaredImpact, "existing"},
		{broken.Cumulative.DeclaredImpact, "old-client"},
	} {
		row := scope.impact["payments"]
		if len(scope.impact) != 1 || !slices.Equal(row.Before.Consumers, []string{scope.before}) ||
			!slices.Equal(row.After.Providers, []string{"billing"}) ||
			!slices.Equal(row.After.Consumers, []string{"checkout", "storefront"}) {
			t.Fatalf("incorrect declared impact: %+v", scope.impact)
		}
	}
	baselines := broken.Cumulative.Baselines
	if baselines["payments"].SHA != payments || baselines["orders"].SHA != orders {
		t.Fatalf("wrong per-contract approvals: %+v", baselines)
	}
	d := broken.Decisions["payments"]
	if !d.GateFailed || !d.FreshIntent || d.Status != "covered" || d.Next != "3.0.0" || broken.Decisions["orders"].Status != "unchanged" {
		t.Fatalf("unexpected decisions: %+v", broken.Decisions)
	}
	operations := make(map[string]bool)
	for _, f := range broken.Findings {
		if f.Scope == "pr" && f.Category == "type-widened" {
			if f.After == nil || f.After.SHA != head || f.After.File != api || f.After.Line != strings.Count(wide, "\n") || f.After.Pointer != "/components/schemas/Payment/properties/id/type" {
				t.Fatalf("bad shared response location: %+v", f)
			}
			operations[f.Operation] = true
		}
	}
	if !operations["GET /payments"] || !operations["GET /latest"] || len(operations) != 2 {
		t.Fatalf("missing affected operations: %+v", operations)
	}
	wrong := read("other/demo")
	if wrong.PR == nil || wrong.Cumulative != nil || wrong.Decisions != nil || len(wrong.Errors) != 1 || wrong.Errors[0].Code != "approval-unavailable" {
		t.Fatalf("wrong producer accepted: %+v", wrong)
	}
	if err := os.Remove(filepath.Join(root, intent)); err != nil {
		t.Fatal(err)
	}
	head = commit("restore integer responses and withdraw obsolete intent")
	repaired := read("org/demo")
	if d := repaired.Decisions["payments"]; d.GateFailed || d.PRBreaking || d.Status != "missing-pr-intent" || d.Next != "3.0.0" {
		t.Fatalf("older major cannot supply fresh intent: %+v", repaired)
	}
	put(t, root, intent, "---\npayments: minor\n---\nIntroduce refunds.\n")
	head = commit("record refunds intent")
	covered := read("org/demo")
	if d := covered.Decisions["payments"]; d.GateFailed || !d.FreshIntent || d.Status != "covered" || d.Next != "3.0.0" {
		t.Fatalf("independent gate and coverage: %+v", covered)
	}
	put(t, root, intent, "---\npayments: minor\npaymetns: patch\n---\nAdd refunds.\n")
	head = commit("introduce a second, unknown changeset target")
	invalid := read("org/demo")
	if invalid.Decisions != nil || len(invalid.Errors) != 1 || invalid.Errors[0].Code != "unknown-contract" {
		t.Fatalf("accepted an unknown changeset member: %+v", invalid)
	}
	put(t, root, "contractual.yaml", "services: [{name: checkout, consumes: [missing]}]\n")
	head = commit("declare an unknown local dependency")
	missing := read("org/demo")
	if missing.PR != nil || missing.Cumulative != nil || len(missing.Errors) != 1 || missing.Errors[0].Code != "workspace-unavailable" {
		t.Fatalf("invalid declarations produced impact evidence: %+v", missing)
	}
	for _, f := range covered.Findings {
		if f.Scope == "cumulative" && f.Category == "path-removed" && f.Before != nil && f.Before.SHA == payments && f.Before.Line == 4 && f.After == nil {
			return
		}
	}
	t.Fatalf("missing original location for removed route: %+v", covered.Findings)
}
