// SPDX-License-Identifier: Apache-2.0

package action

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/contractual-dev/contractual/internal/workspace"
)

func TestRegisterApproveAndPublishOriginal(t *testing.T) {
	dir, git, commit := diffRepo(t)
	const source = "services/payments/openapi.yaml"
	const money = "services/payments/components/Money.yaml"
	const schema = "openapi: 3.1.0\ninfo: {title: Payments, version: 2.4.0}\npaths: {}\ncomponents:\n  schemas:\n    Money: {$ref: './components/Money.yaml'}\n"
	const prefix = ".contractual/contracts/payments/"
	const producer = "acme/demo"
	git("remote", "add", "origin", "https://github.com/"+producer+".git")
	put(t, dir, source, schema)
	put(t, dir, money, "type: integer\n")
	base := commit()
	git("switch", "-qc", "register")
	put(t, dir, "contractual.yaml", "release: {branch: main, tag: false}\ncontracts:\n  payments:\n    source: "+source+"\n")
	put(t, dir, prefix+"version.json", "{\"version\":\"2.4.0\"}\n")
	put(t, dir, prefix+"package.json", `{"name":"@acme/payments","version":"2.4.0","repository":"https://github.com/acme/demo"}`)
	intent := workspace.InitialIntent("payments", "2.4.0")
	put(t, dir, intent.Path, string(intent.After))
	head := commit()
	merge := func(branch string) string {
		git("switch", "-q", "main")
		git("merge", "--no-ff", "-qm", "Merge "+branch, branch)
		return git("rev-parse", "HEAD")
	}
	landed := merge("register")
	repo := gitRepo(dir)
	report := revisionResult{Repository: producer, Revisions: revisions{base, head, landed}}
	if err := repo.reviewWorkspace(&report, base, true); err != nil {
		t.Fatal(err)
	}
	d := report.Decisions["payments"]
	if d.Status != "initial" || d.Prior != "" || d.Next != "2.4.0" || d.Requested != workspace.Initial ||
		d.GateFailed || !d.FreshIntent || len(report.Cumulative.Baselines)+len(report.PR.Results)+len(report.Cumulative.Results)+len(report.Findings) != 0 {
		t.Fatalf("incorrect first-registration evidence: %+v", report)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	local, err := PlanWorkspace(root, "", false, "")
	if err != nil || len(local.Contracts) != 1 || local.Contracts[0].Version != "2.4.0" ||
		local.Contracts[0].Prior != "" || !local.Contracts[0].Covered {
		t.Fatalf("local preview: %+v, %v", local, err)
	}
	src := sourcePR{11, landed, head}
	request := proposalRequest{1, producer, landed, []sourcePR{src}}
	first, err := repo.planProposal(request)
	if err != nil || len(first.Contracts) != 1 || first.Contracts[0]["next"] != "2.4.0" || first.Contracts[0]["prior"] != "" {
		t.Fatalf("initial proposal failed: %+v %v", first, err)
	}
	// A second, unrelated merge should preserve a pending registration
	// including the original PR association and approved version.
	put(t, dir, "README.md", "Repository documentation.\n")
	request.BaseSHA = commit()
	retry, err := repo.planProposal(request)
	firstFiles, _ := json.Marshal(first.Files)
	retryFiles, _ := json.Marshal(retry.Files)
	if err != nil || string(firstFiles) != string(retryFiles) || len(first.Files) != 3 {
		t.Fatalf("pending registration changed: %v %s", err, retryFiles)
	}
	git("switch", "-qc", "contractual/version-contracts")
	for _, f := range retry.Files {
		switch f.Path {
		case prefix + "CHANGELOG.md":
			if !strings.Contains(*f.Content, "Register payments at 2.4.0. (#11)") {
				t.Fatal(*f.Content)
			}
			put(t, dir, f.Path, *f.Content)
		case releaseFile:
			if !strings.Contains(*f.Content, landed) || !strings.Contains(*f.Content, `"bump": "initial"`) {
				t.Fatal(*f.Content)
			}
			put(t, dir, f.Path, *f.Content)
		case intent.Path:
			if f.Content != nil {
				t.Fatal("registration was not consumed")
			}
			if err := os.Remove(filepath.Join(dir, intent.Path)); err != nil {
				t.Fatal(err)
			}
		default:
			t.Fatal("unexpected edit", f.Path)
		}
	}
	proposal := commit()
	approval := merge("contractual/version-contracts")
	next, err := repo.planProposal(proposalRequest{1, producer, approval, nil})
	if err != nil || len(next.Files) != 0 {
		t.Fatalf("repeat proposal: %+v %v", next, err)
	}

	// Never read the mutable checkout while reconstructing the first delivery.
	put(t, dir, money, "type: string\n")
	pub := publishRequest{ProtocolVersion: 1, Repository: producer, Branch: "main", BaseSHA: request.BaseSHA,
		ProposalSHA: proposal, ApprovalSHA: approval, Initial: "@acme/payments@2.4.0"}
	group, err := repo.approvedPackages(t.Context(), pub)
	if err != nil || len(group) != 1 || group[0].Payload.Version != "2.4.0" ||
		group[0].Payload.Files[source].Data != schema || group[0].Payload.Files[money].Data != "type: integer\n" {
		t.Fatalf("wrong initial delivery: %+v %v", group, err)
	}
	registry := &memoryRegistry{}
	for attempt := 1; attempt <= 2; attempt++ {
		result, err := publishGroup(t.Context(), registry, group)
		if err != nil || len(result.Receipts) != 1 || !result.Receipts[0].Verified || registry.writes != 1 {
			t.Fatalf("delivery %d failed: %+v %v", attempt, result, err)
		}
	}
	put(t, dir, intent.Path, string(intent.After))
	if _, err := repo.planProposal(proposalRequest{1, producer, commit(), nil}); err == nil {
		t.Fatal("an approved name was registered again")
	}
}

func TestRejectInvalidFirstRegistration(t *testing.T) {
	for _, scenario := range []string{"no intent", "late intent", "extra bump", "payload changed", "withdrawn", "new version", "malformed"} {
		t.Run(scenario, func(t *testing.T) {
			dir, _, commit := diffRepo(t)
			put(t, dir, "README.md", "Orders")
			commit()
			const prefix = ".contractual/contracts/orders/"
			put(t, dir, prefix+"version.json", `{"version":"1.0.0"}`)
			put(t, dir, prefix+"schema.json", `{"type":"string"}`)
			if scenario == "late intent" {
				commit()
			}
			intent := workspace.InitialIntent("orders", "1.0.0")
			if scenario != "no intent" {
				put(t, dir, intent.Path, string(intent.After))
			}
			switch scenario {
			case "extra bump":
				put(t, dir, ".contractual/changesets/edit.md", "---\norders: patch\n---\nEdit.\n")
			case "payload changed":
				commit()
				put(t, dir, prefix+"schema.json", `{"type":"integer"}`)
			case "withdrawn":
				commit()
				if err := os.Remove(filepath.Join(dir, intent.Path)); err != nil {
					t.Fatal(err)
				}
			case "new version":
				commit()
				put(t, dir, prefix+"version.json", `{"version":"3.0.0"}`)
			case "malformed":
				put(t, dir, prefix+"schema.json", `{"$ref":"missing.json"}`)
			}
			if plan, err := gitRepo(dir).planProposal(proposalRequest{1, "acme/demo", commit(), nil}); err == nil || len(plan.Files) != 0 {
				t.Fatalf("accepted unsafe registration: %+v %v", plan, err)
			}
		})
	}
}

func TestInitialRootThenMixedApproval(t *testing.T) {
	dir, _, commit := diffRepo(t)
	repo := gitRepo(dir)
	const pay = ".contractual/contracts/payments/"
	const producer = "acme/demo"
	register := func(name, v string) {
		prefix := ".contractual/contracts/" + name + "/"
		put(t, dir, prefix+"version.json", `{"version":"`+v+`"}`)
		put(t, dir, prefix+"schema.json", `{"type":"string"}`)
		intent := workspace.InitialIntent(name, v)
		put(t, dir, intent.Path, string(intent.After))
	}
	register("payments", "2.4.0")
	first, err := repo.planProposal(proposalRequest{1, producer, commit(), nil})
	if err != nil || len(first.Contracts) != 1 || first.Contracts[0]["next"] != "2.4.0" {
		t.Fatalf("root registration: %+v %v", first, err)
	}
	for _, f := range first.Files {
		if f.Content != nil {
			put(t, dir, f.Path, *f.Content)
		} else if err := os.Remove(filepath.Join(dir, f.Path)); err != nil {
			t.Fatal(err)
		}
	}
	commit()
	register("orders", "1.8.2")
	put(t, dir, pay+"guide.md", "Clarify the payment reference.")
	put(t, dir, ".contractual/changesets/guide.md", "---\npayments: patch\n---\nClarify the payment reference.\n")
	mixed, err := repo.planProposal(proposalRequest{1, producer, commit(), nil})
	if err != nil || len(mixed.Contracts) != 2 || mixed.Contracts[0]["name"] != "orders" || mixed.Contracts[0]["prior"] != "" ||
		mixed.Contracts[0]["next"] != "1.8.2" || mixed.Contracts[1]["name"] != "payments" || mixed.Contracts[1]["prior"] != "2.4.0" ||
		mixed.Contracts[1]["next"] != "2.4.1" {
		t.Fatalf("mixed proposal: %+v %v", mixed.Contracts, err)
	}
}
