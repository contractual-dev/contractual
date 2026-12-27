// SPDX-License-Identifier: Apache-2.0

package action

import (
	"os"
	"strings"
	"testing"
)

func TestFetchedPolicyProtectsComparisonAndPlanning(t *testing.T) {
	dir, git, commit := diffRepo(t)
	git("remote", "add", "origin", "git@github.com:demo/contracts.git")
	const base = ".contractual/contracts/orders/"
	const record = ".contractual/release.json"
	put(t, dir, "contractual.yaml", "release: {branch: main}\n")
	put(t, dir, base+"version.json", `{"version":"1.0.0"}`)
	put(t, dir, base+"schema.json", `{"type":"object","properties":{"total":{"type":"number"}}}`)
	commit()
	put(t, dir, record, `{"producer":"demo/contracts","words":"blue-calm-river","contracts":[{"name":"orders","version":"1.0.0"}]}`)
	approved := commit()
	git("update-ref", "refs/remotes/origin/main", approved)

	// Even when the feature is pushed and both local branches point at the
	// draft, origin/main is still the only trusted source of policy.
	git("switch", "-qc", "proposal")
	put(t, dir, "contractual.yaml", "release: {branch: proposal}\n")
	put(t, dir, base+"schema.json", `{"type":"object","properties":{"total":{"type":"number"}},"required":["total"]}`)
	put(t, dir, record, `{"producer":"demo/contracts","words":"red-quiet-tide","contracts":[{"name":"orders","version":"1.0.1"}]}`)
	draft := commit()
	git("update-ref", "refs/remotes/origin/proposal", draft)
	git("branch", "-f", "main", draft)
	put(t, dir, ".contractual/changesets/update.md", "---\norders: patch\n---\nUpdate total\n")

	diff, err := CompareContract(dir, "orders", "")
	if err != nil || diff.BaseSHA != approved || diff.Compatible == nil || *diff.Compatible {
		t.Fatalf("feature controlled the comparison: %+v %v", diff, err)
	}
	if _, err := CompareContract(dir, "orders", draft[:7]+"-red-quiet-tide"); err == nil {
		t.Fatal("unlanded record became a selectable approval")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	plan, err := PlanWorkspace(root, "", false, "")
	if err != nil || len(plan.Contracts) != 1 || plan.Contracts[0].Required != "major" || plan.Contracts[0].Covered || len(plan.Edits) != 0 {
		t.Fatalf("insufficient intent authorized by draft: %+v %v", plan, err)
	}
	put(t, dir, ".contractual/changesets/update.md", "---\norders: major\n---\nUpdate total\n")
	_, err = PlanWorkspace(root, "", false, `{"orders":[{"pr":2,"commit":"`+draft+`"}]}`)
	if err == nil || !strings.Contains(err.Error(), "attribution") {
		t.Fatalf("accepted off-branch attribution: %v", err)
	}
}

func TestSyncWorkspaceChecksAllTargetsBeforeRepair(t *testing.T) {
	dir := t.TempDir()
	const payments = ".contractual/contracts/payments/"
	const orders = ".contractual/contracts/orders/"
	const drift = `{"name":"@demo/orders","version":"0.1.0"}`
	put(t, dir, orders+"version.json", `{"version":"1.0.0"}`)
	put(t, dir, orders+"schema.json", "{}")
	put(t, dir, orders+"package.json", drift)
	put(t, dir, payments+"version.json", `{"version":"invalid"}`)
	put(t, dir, payments+"schema.json", "{}")
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if _, err := SyncWorkspace(root, ""); err == nil {
		t.Fatal("expected invalid version to block workspace sync")
	}
	if actual, err := root.ReadFile(orders + "package.json"); err != nil || string(actual) != drift {
		t.Fatalf("partial sync edited %s: %s, %v", orders, actual, err)
	}
	put(t, dir, payments+"version.json", `{"version":"1.0.0"}`)
	if count, err := SyncWorkspace(root, ""); err != nil || count != 1 {
		t.Fatalf("expected one repaired field: count %d, %v", count, err)
	}
}
