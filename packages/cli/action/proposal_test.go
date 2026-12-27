// SPDX-License-Identifier: Apache-2.0

package action

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"testing"
)

func TestProposalFromTrustedHistory(t *testing.T) {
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
	commit := func() string {
		t.Helper()
		git("add", ".")
		git("commit", "-qm", "fixture")
		return git("rev-parse", "HEAD")
	}
	git("init", "-q", "-b", "main", "--template=")
	git("config", "user.name", "Test")
	git("config", "user.email", "fixture@example.invalid")
	git("config", "commit.gpgsign", "false")
	git("config", "maintenance.auto", "false")
	put(t, root, "contractual.yaml", "contracts:\n  orders:\n    documentation:\n      guide.md: docs/usage.md\n")
	commit()

	const pay = ".contractual/contracts/payments/"
	const orders = ".contractual/contracts/orders/"
	const notes = ".contractual/changesets/"
	const record = ".contractual/release.json"
	const api = "openapi: 3.1.0\ninfo: {title: Payments, version: 2.4.0}\npaths:\n"
	const get = ":\n    get:\n      responses:\n        '200': {description: OK}\n"
	put(t, root, pay+"openapi.yaml", api+"  /payments"+get+"  /old"+get)
	put(t, root, pay+"version.json", `{"version":"2.4.0"}`)
	put(t, root, record, `{"producer":"org/demo","words":"old-blue-sea","contracts":[{"name":"payments","version":"2.4.0"}]}`)
	commit()
	put(t, root, orders+"schema.json", `{"type":"object"}`)
	put(t, root, orders+"version.json", `{"version":"1.8.2"}`)
	put(t, root, orders+"guide.md", "Old guide.\n")
	put(t, root, record, `{"producer":"org/demo","words":"red-quiet-bay","contracts":[{"name":"orders","version":"1.8.2"}]}`)
	approved := commit()
	proposal := func(sha, links string, success bool) string {
		t.Helper()
		req := fmt.Sprintf(`{"protocolVersion":1,"baseSha":"%s","repository":"org/demo","associations":%s}`, sha, links)
		code, out, stderr := run(t, root, "proposal", req)
		if !success && (code == 0 || out != "") {
			t.Fatalf("unexpected output on a rejected request: %s", out)
		}
		if success && (code != 0 || stderr != "" || !json.Valid([]byte(out))) {
			t.Fatalf("proposal failed: %d, %s, %s", code, stderr, out)
		}
		if git("status", "--porcelain") != "" {
			t.Fatal("proposal wrote to the checkout")
		}
		return out
	}
	if s := proposal(approved, "[]", true); !strings.Contains(s, `"files":[]`) {
		t.Fatalf("approved state proposed work: %s", s)
	}

	put(t, root, pay+"openapi.yaml", api+"  /payments"+get)
	put(t, root, notes+"remove.md", "---\npayments: major\n---\nRemove old.\n")
	commit()
	git("switch", "-qc", "refunds")
	put(t, root, pay+"openapi.yaml", api+"  /payments"+get+"  /refunds"+get)
	put(t, root, notes+"refunds.md", "---\npayments: minor\n---\nAdd refunds.\n")
	head := commit()
	git("switch", "-q", "main")
	git("merge", "--no-ff", "-qm", "merge refunds", head)
	merged := git("rev-parse", "HEAD")
	links := fmt.Sprintf(`[{"number":7,"mergeSha":"%s","headSha":"%s"}]`, merged, head)
	first := proposal(merged, links, true)
	if first != proposal(merged, links, true) || strings.Contains(first, orders) || strings.Contains(first, pay+"openapi.yaml") {
		t.Fatalf("unstable proposal or unrelated update: %s", first)
	}
	for _, expected := range []string{"3.0.0", pay + "CHANGELOG.md", notes + "refunds.md", notes + "remove.md", record, "Add refunds.", "Remove old.", head} {
		if !strings.Contains(first, expected) {
			t.Fatalf("missing %q in %s", expected, first)
		}
	}
	// Independently computed from the exact fixture bytes, sorted inventory
	// and empty metadata. Unmanaged OpenAPI info.version stays at 2.4.0.
	const paymentsDigest = "59c82ead79e0e54cbc7251c366cae2ead86c99182359354c031414decd9903e4"
	if !strings.Contains(first, paymentsDigest) {
		t.Fatal("unexpected reviewed Payments payload")
	}
	if strings.Contains(first, "releaseId") || strings.Contains(first, "approvalSha") {
		t.Fatal("future approval identity in proposal")
	}
	proposal(approved, links, false)
	proposal(merged, strings.Replace(links, head, approved, 1), false)

	put(t, root, orders+"guide.md", "Corrected guide.\n")
	missing := commit()
	proposal(missing, links, false)
	put(t, root, notes+"docs.md", "---\norders: patch\n---\nFix the guide.\n")
	current := commit()
	updated := proposal(current, links, true)
	const ordersDigest = "bf0852f12e6a5bcec70518f757293549464c1675795a33eb7aa307f3c0a91d64"
	for _, expected := range []string{paymentsDigest, ordersDigest, "3.0.0", "1.8.3", "docs/usage.md", "Fix the guide.", "Add refunds.", orders + "CHANGELOG.md", head} {
		if !strings.Contains(updated, expected) {
			t.Fatalf("refresh lost %q in %s", expected, updated)
		}
	}
	put(t, root, notes+"unknown.md", "---\norders: patch\nmissing: minor\n---\nBad target.\n")
	proposal(commit(), links, false)
}
