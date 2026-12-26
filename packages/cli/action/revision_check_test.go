// SPDX-License-Identifier: Apache-2.0

package action

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"

	"github.com/contractual-dev/contractual/packages/types"
)

func TestCheckRevisions(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	commit := func() string {
		git("add", ".")
		git("commit", "-qm", "fixture")
		return git("rev-parse", "HEAD")
	}
	git("init", "-q", "-b", "main")
	git("config", "user.name", "Contractual")
	git("config", "user.email", "fixture@example.invalid")
	git("config", "commit.gpgsign", "false")
	put(t, dir, "contractual.yaml", `contracts:
  - name: payments-api
    type: openapi
    path: openapi.yaml
  - name: orders
    type: json-schema
    path: schemas/order.json
`)
	const api = "openapi: 3.1.0\ninfo: {title: Payments, version: 1.0.0}\npaths:"
	const route = "\n  /legacy-payments:\n    get:\n      responses:\n        '200': {description: OK}\n"
	put(t, dir, "openapi.yaml", api+route)
	put(t, dir, "schemas/order.json", `{"type":"object","properties":{"id":{"type":"string"}}}`)
	ancestor := commit()
	// The target advanced independently. Comparing its tip to the head
	// would miss the removal made independently in both branches.
	put(t, dir, "openapi.yaml", api+" {}\n")
	base := commit()
	git("checkout", "-qb", "feature", ancestor)
	put(t, dir, "openapi.yaml", api+" {}\n")
	put(t, dir, "schemas/order.json", `{"type":"object","properties":{}}`)
	head := commit()
	merge := git("commit-tree", "HEAD^{tree}", "-p", base, "-p", head, "-m", "proposed merge")

	request := func(version int, b, h, m string) string {
		data, err := json.Marshal(map[string]any{
			"protocolVersion":  version,
			"baseSha":          b,
			"headSha":          h,
			"proposedMergeSha": m,
		})
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	valid := request(1, base, head, merge)
	// Neither the dirty edit nor a snapshot is an input to the PR comparison.
	put(t, dir, "openapi.yaml", api+route)
	put(t, dir, ".contractual/snapshots/payments-api.yaml", api+route)
	status := git("status", "--porcelain")
	code, out, stderr := run(t, dir, "check", valid)
	var report struct {
		ProtocolVersion int
		Revisions       map[string]string
		PR              struct {
			From, To string
			Results  []types.DiffResult
		}
		Errors []struct{ Scope, Code string }
	}
	if code != 0 || stderr != "" || json.Unmarshal([]byte(out), &report) != nil {
		t.Fatalf("check: code %d stdout %s stderr %s", code, out, stderr)
	}
	if report.ProtocolVersion != 1 || report.Revisions["baseSha"] != base || report.Revisions["headSha"] != head || report.Revisions["proposedMergeSha"] != merge {
		t.Fatalf("missing event identity: %s", out)
	}
	if report.PR.From != ancestor || report.PR.To != head || len(report.PR.Results) != 2 {
		t.Fatalf("expected merge-base to head comparison: %s", out)
	}
	for i, name := range []string{"payments-api", "orders"} {
		result := report.PR.Results[i]
		if result.Contract != name || result.Summary.Breaking != 1 || result.SuggestedBump != types.SuggestedBumpMajor {
			t.Fatalf("unexpected %s verdict: %+v", name, result)
		}
	}
	if len(report.Errors) != 1 || report.Errors[0].Scope != "cumulative" || report.Errors[0].Code != "approval-unavailable" || strings.Contains(out, `"cumulative":`) {
		t.Fatalf("cumulative evidence must be explicitly unavailable: %s", out)
	}
	if git("status", "--porcelain") != status || git("rev-parse", "HEAD") != head {
		t.Fatal("check changed the checkout")
	}

	for _, input := range []string{
		request(2, base, head, merge), request(1, "", head, merge),
		request(1, "--help", head, merge), request(1, strings.Repeat("0", 40), head, merge),
		valid + " {}", `{"protocolVersion":null}`, `{"protocolVersion":1,"private-token":true}`,
	} {
		code, stdout, stderr := run(t, dir, "check", input)
		if code == 0 || stdout != "" || stderr == "" || strings.Contains(stderr, "private-token") {
			t.Fatalf("malformed request: code %d stdout %s stderr %s", code, stdout, stderr)
		}
	}
	for _, input := range []string{
		request(1, base, head, strings.Repeat("e", 40)),
		request(1, ancestor, head, merge),
		request(1, base, head, head),
	} {
		code, stdout, _ := run(t, dir, "check", input)
		if code != 0 || strings.Contains(stdout, `"pr":`) || !strings.Contains(stdout, `"scope":"pr"`) {
			t.Fatalf("missing or mismatched revisions yielded a verdict: %s", stdout)
		}
	}
	put(t, dir, "schemas/order.json", `{"$ref":"https://example.invalid/secret.json"}`)
	head = commit()
	merge = git("commit-tree", "HEAD^{tree}", "-p", base, "-p", head, "-m", "proposed merge")
	code, out, _ = run(t, dir, "check", request(1, base, head, merge))
	if code != 0 || strings.Contains(out, `"pr":`) || !strings.Contains(out, "document-unavailable") || strings.Contains(out, "secret.json") {
		t.Fatalf("unresolved reference yielded partial results or leaked the reference: %s", out)
	}
}

func TestUnversionedCheckKeepsSnapshotProtocol(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "contractual.yaml", "contracts:\n  - name: order\n    type: json-schema\n    path: order.json\n    lint: false\n    breaking: false\n")
	put(t, dir, "order.json", `{}`)
	put(t, dir, ".contractual/versions.json", `{}`)
	code, out, stderr := run(t, dir, "check", `{"baseSha":"a","headSha":"b","proposedMergeSha":"c"}`)
	if code != 0 || strings.TrimSpace(out) != `{"lintResults":[],"diffResults":[]}` {
		t.Fatalf("legacy check: %d %s %s", code, out, stderr)
	}
}
