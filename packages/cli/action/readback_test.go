// SPDX-License-Identifier: Apache-2.0

package action

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/contractual-dev/contractual/internal/adapters/npm"
)

func TestGitHubReleasePolicyRequiresTheExactExistingGroupRef(t *testing.T) {
	dir, git, commit := diffRepo(t)
	repo := gitRepo(dir)
	put(t, dir, "contractual.yaml", "release: {branch: main, tag: true, github: true}\n")
	sha := commit()
	id := sha[:7] + "-test-quiet-ocean"
	req := publishRequest{ApprovalSHA: sha, Branch: "main", GroupTag: id, ReadOnly: true, GitHubRelease: true, CaptureArchives: true}
	if repo.allowsPublication(req, id) {
		t.Fatal("missing group ref was accepted")
	}
	git("update-ref", "refs/tags/"+id, sha)
	if !repo.allowsPublication(req, id) {
		t.Fatal("verified local fixture group tag rejected")
	}
	if repo.allowsPublication(req, id+"x") {
		t.Fatal("wrong group selected")
	}
	req.GroupTag = ""
	if repo.allowsPublication(req, id) {
		t.Fatal("tag policy silently dropped")
	}
	req.GroupTag = id
	put(t, dir, "contractual.yaml", "release: {branch: main, tag: true, github: false}\n")
	req.ApprovalSHA = commit()
	if repo.allowsPublication(req, id) {
		t.Fatal("tag at prior approval")
	}
	req.GroupTag = req.ApprovalSHA[:7] + "-test-quiet-ocean"
	git("update-ref", "refs/tags/"+req.GroupTag, req.ApprovalSHA)
	if repo.allowsPublication(req, req.GroupTag) {
		t.Fatal("GitHub Release explicitly disabled")
	}
	req.GitHubRelease = false
	req.CaptureArchives = false
	if !repo.allowsPublication(req, req.GroupTag) {
		t.Fatal("matching tag alone should permit registry verification")
	}
}

func TestArchiveHandoffRequiresAnIndependentVerifiedRead(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	data := []byte("fixture archive")
	hash := fmt.Sprintf("%x", sha256.Sum256(data))
	good := npm.Receipt{ArchiveSHA256: hash, Verified: true}
	for _, r := range []npm.Receipt{
		{ArchiveSHA256: hash}, {ArchiveSHA256: hash, Verified: true, Attempted: true},
		{ArchiveSHA256: hash, Verified: true, Uploaded: true}, {ArchiveSHA256: "../other", Verified: true},
	} {
		if retainReadback(root, r, data) == nil {
			t.Fatalf("unsafe readback %+v", r)
		}
	}
	if retainReadback(root, good, []byte("substitution")) == nil {
		t.Fatal("substituted bytes accepted")
	}
	if err := retainReadback(root, good, data); err != nil {
		t.Fatal(err)
	}
	if retainReadback(root, good, data) == nil {
		t.Fatal("existing file overwritten")
	}
	got, err := root.ReadFile(hash + ".tgz")
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("wrong handoff bytes %v", err)
	}
}

func TestGitHubReleaseModeNeverAllowsRegistryWrites(t *testing.T) {
	dir := t.TempDir()
	req := publishRequest{ProtocolVersion: 1, Repository: "acme/demo", Branch: "main", BaseSHA: strings.Repeat("a", 40), ProposalSHA: strings.Repeat("b", 40), ApprovalSHA: strings.Repeat("c", 40)}
	for _, edit := range []func(*publishRequest){
		func(q *publishRequest) { q.CaptureArchives = true; q.ReadOnly = true },
		func(q *publishRequest) { q.GitHubRelease = true; q.GroupTag = "ccccccc-test-quiet-ocean" },
		func(q *publishRequest) { q.ReadOnly = true; q.GitHubRelease = true },
	} {
		bad := req
		edit(&bad)
		raw, _ := json.Marshal(bad)
		if code, out, stderr := run(t, dir, "publish", string(raw)); code == 0 || out != "" || strings.TrimSpace(stderr) != "invalid-publication-request" {
			t.Fatalf("invalid mode %s %d %s %s", raw, code, out, stderr)
		}
	}
}
