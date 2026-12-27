// SPDX-License-Identifier: Apache-2.0

package action

import (
	"context"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/contractual-dev/contractual/internal/adapters/npm"
	"github.com/contractual-dev/contractual/internal/publication"
)

// Use the real offline packer; the registry holds immutable bytes only.
type memoryRegistry struct {
	archive       []byte
	reads, writes int
}

func (r *memoryRegistry) Read(_ context.Context, m publication.Member) npm.Download {
	r.reads++
	result := npm.Download{Registry: m.Registry, Package: m.Package, Version: m.Version, ReadAuthorized: true, Complete: true, Status: 404}
	if len(r.archive) != 0 {
		result.Archive = r.archive
		digest := sha512.Sum512(r.archive)
		result.Integrity = "sha512-" + base64.StdEncoding.EncodeToString(digest[:])
		result.Status = 200
	}
	return result
}
func (r *memoryRegistry) Create(_ context.Context, _ publication.Member, _ string, archive []byte) error {
	r.writes++
	r.archive = archive
	return nil
}

func TestApprovedGitHubPackage(t *testing.T) {
	root, git, commit := diffRepo(t)
	t.Setenv("NODE_AUTH_TOKEN", "")
	const c = ".contractual/contracts/payments/"
	const record = ".contractual/release.json"
	const api = "openapi: 3.1.0\ninfo: {title: Payments, version: 2.4.0}\npaths:\n  /payments:\n    get:\n      responses:\n        '200': {description: OK}\n"
	const manifest = `{"name":"@acme/payments","version":"2.4.0","repository":{"type":"git","url":"git+https://github.com/acme/demo.git"}}`
	put(t, root, "contractual.yaml", "release: {branch: main, tag: false}\n")
	commit()
	put(t, root, c+"version.json", `{"version":"2.4.0"}`)
	put(t, root, c+"openapi.yaml", api)
	put(t, root, record, `{"producer":"acme/demo","words":"red-quiet-bay","contracts":[{"name":"payments","version":"2.4.0"}]}`)
	commit()
	put(t, root, c+"package.json", manifest)
	put(t, root, ".contractual/changesets/publish.md", "---\npayments: patch\n---\nPublish Payments.\n")
	base := commit()
	src := sourcePR{77, base, base}
	repo := gitRepo(root)
	plan, err := repo.planProposal(proposalRequest{1, "acme/demo", base, []sourcePR{src}})
	if err != nil || len(plan.Contracts) != 1 {
		t.Fatalf("first package: %+v %v", plan, err)
	}
	git("switch", "-qc", "contractual/version-contracts")
	for _, f := range plan.Files {
		if f.Content == nil {
			if err := os.Remove(filepath.Join(root, f.Path)); err != nil {
				t.Fatal(err)
			}
		} else {
			put(t, root, f.Path, *f.Content)
		}
	}
	proposal := commit()
	git("switch", "-q", "main")
	git("merge", "--no-ff", "-qm", "Version Contracts", proposal)
	approved := git("rev-parse", "HEAD")
	req := publishRequest{ProtocolVersion: 1, Repository: "acme/demo", Branch: "main", BaseSHA: base, ProposalSHA: proposal, ApprovalSHA: approved, Initial: "@acme/payments@2.4.1"}
	// Dirty files are never part of the delivery.
	put(t, root, c+"package.json", "broken")
	put(t, root, c+"openapi.yaml", "SENTINEL")
	group, err := repo.approvedPackages(t.Context(), req)
	if err != nil || len(group) != 1 {
		t.Fatalf("prepare: %+v %v", group, err)
	}
	p := group[0]
	if p.Payload.Version != "2.4.1" || p.Payload.Files["openapi.yaml"].Data != api || !strings.Contains(p.Payload.Metadata, `"version":"2.4.1"`) ||
		p.Delivery.Approved.Package != "@acme/payments" || !strings.HasPrefix(p.Delivery.ReleaseID, approved[:7]+"-") {
		t.Fatalf("wrong approved package: %+v", p)
	}
	input, _ := json.Marshal(req)
	if code, out, stderr := run(t, root, "publish", string(input)); code != 1 || out != "" || strings.TrimSpace(stderr) != "registry-unavailable" {
		t.Fatalf("missing credentials: %d %q %q", code, out, stderr)
	}
	if code, out, stderr := run(t, root, "publish", `{"token":"SENTINEL"}`); code != 1 || out != "" || strings.TrimSpace(stderr) != "invalid-publication-request" {
		t.Fatalf("malformed request: %d %q %q", code, out, stderr)
	}
	for _, change := range []func(*publishRequest){
		func(r *publishRequest) { r.Repository = "acme/other" },
		func(r *publishRequest) { r.Branch = "feature" },
		func(r *publishRequest) { r.ApprovalSHA = proposal },
		func(r *publishRequest) { r.ProposalSHA = base },
		func(r *publishRequest) { r.BaseSHA = proposal },
	} {
		invalid := req
		change(&invalid)
		if got, err := repo.approvedPackages(t.Context(), invalid); err == nil || len(got) != 0 {
			t.Fatalf("accepted wrong identity: %+v", invalid)
		}
	}
	t.Run("read-only verification never attempts delivery even with a confirmed absence", func(t *testing.T) {
		probe := req
		probe.ReadOnly = true
		input, _ := json.Marshal(probe)
		if code, _, stderr := run(t, root, "publish", string(input)); code != 1 || strings.TrimSpace(stderr) != "invalid-publication-request" {
			t.Fatalf("accepted initial grant for a read-only request: %v %s", code, stderr)
		}
		probe.Initial = ""
		packages, err := repo.approvedPackages(t.Context(), probe)
		if err != nil || len(packages) != 1 || packages[0].Delivery.WriteGranted {
			t.Fatalf("invalid permission: %v", err)
		}
		reg := new(memoryRegistry)
		report, err := publishGroup(t.Context(), reg, packages)
		if err == nil || len(report.Receipts) != 1 || report.Receipts[0].Status != "pending" || reg.writes != 0 || reg.reads != 1 {
			t.Fatalf("unexpected delivery: %+v %v", report, err)
		}
	})
	t.Run("retry reads verified bytes without another upload", func(t *testing.T) {
		if _, err := exec.LookPath("npm"); err != nil {
			t.Skip("npm is unavailable")
		}
		reg := new(memoryRegistry)
		for _, first := range []bool{true, false} {
			// Reconstruct the approval every time.
			request := req
			if !first {
				request.ReadOnly, request.Initial = true, ""
			}
			packages, err := repo.approvedPackages(t.Context(), request)
			if err != nil {
				t.Fatal(err)
			}
			report, err := publishGroup(t.Context(), reg, packages)
			if err != nil || report.ApprovalSHA != approved || report.ReleaseID != p.Delivery.ReleaseID || len(report.Receipts) != 1 {
				t.Fatalf("report: %+v %v", report, err)
			}
			actual := report.Receipts[0]
			if !actual.Verified || actual.Status != "verified" || actual.Attempted != first || actual.Uploaded != first || actual.Digest != p.Delivery.Approved.Digest {
				t.Fatalf("receipt: %+v", actual)
			}
		}
		if reg.reads != 3 || reg.writes != 1 {
			t.Fatalf("reads %d writes %d", reg.reads, reg.writes)
		}
		reg.archive = []byte("unexpected")
		report, err := publishGroup(t.Context(), reg, group)
		if err == nil || len(report.Receipts) != 1 || report.Receipts[0].Verified || reg.writes != 1 {
			t.Fatalf("unverified delivery: %+v", report)
		}
	})
	git("restore", "--", c)
	git("switch", "-q", "contractual/version-contracts")
	// Extra paths and edits to a reviewed file must each fail even when
	// the final merge tree exactly matches the tampered proposal.
	for i, file := range []string{"other", c + "CHANGELOG.md", c + "openapi.yaml", record} {
		git("restore", "--source="+proposal, "--staged", "--worktree", "--", ".")
		put(t, root, file, fmt.Sprintf("unreviewed %d", i))
		git("add", "-A")
		bad := req
		bad.ProposalSHA = git("commit-tree", git("write-tree"), "-p", base, "-m", "tamper")
		bad.ApprovalSHA = git("commit-tree", git("write-tree"), "-p", base, "-p", bad.ProposalSHA, "-m", "merge")
		git("switch", "--detach", "-q", bad.ApprovalSHA)
		if got, err := repo.approvedPackages(t.Context(), bad); err == nil || len(got) != 0 {
			t.Fatalf("accepted tampering: %s", file)
		}
	}
}

func TestGitHubPackagePolicy(t *testing.T) {
	for _, data := range []string{
		`{"repository":"https://github.com/acme/different.git"}`,
		`{"repository":"https://github.com/acme/demo.git","private":true,"private":false}`,
		`{"repository":"https://github.com/acme/demo.git","private":true}`,
		`{"repository":"https://github.com/acme/demo.git","publishConfig":{"registry":"https://somewhere.invalid"}}`,
		`{}`,
	} {
		if packageAllowed([]byte(data), "acme/demo") {
			t.Fatalf("accepted %s", data)
		}
	}
}
