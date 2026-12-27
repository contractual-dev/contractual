// SPDX-License-Identifier: Apache-2.0

package action

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/contractual-dev/contractual/internal/adapters/git"
	"github.com/contractual-dev/contractual/internal/adapters/npm"
	"github.com/contractual-dev/contractual/internal/artifacts"
	"github.com/contractual-dev/contractual/internal/publication"
	"github.com/contractual-dev/contractual/packages/cli/commands"
	"go.yaml.in/yaml/v3"
)

// The trusted Action checks repository identity, default-branch ancestry,
// merged PR ownership and source associations against GitHub. Only immutable
// revisions and an explicit first-package grant cross the process boundary.
type publishRequest struct {
	GroupTag        string `json:"groupTag,omitempty"`
	GitHubRelease   bool   `json:"githubRelease,omitempty"`
	CaptureArchives bool   `json:"captureArchives,omitempty"`
	ReadOnly        bool   `json:"readOnly,omitempty"`
	ProtocolVersion int    `json:"protocolVersion"`
	Repository      string `json:"repository"`
	Branch          string `json:"branch"`
	BaseSHA         string `json:"baseSha"`
	ProposalSHA     string `json:"proposalSha"`
	ApprovalSHA     string `json:"approvalSha"`
	Initial         string `json:"initial"`
}

type publishedMember struct {
	ArchiveSHA256 string             `json:"archiveSha256,omitempty"`
	Contract      string             `json:"contract"`
	Package       string             `json:"package"`
	Version       string             `json:"version"`
	Digest        string             `json:"digest"`
	Status        string             `json:"status"`
	Attempted     bool               `json:"attempted"`
	Uploaded      bool               `json:"uploaded"`
	Verified      bool               `json:"verified"`
	Evidence      npm.GitHubEvidence `json:"evidence"`
}

type publishReport struct {
	ProtocolVersion int               `json:"protocolVersion"`
	Repository      string            `json:"repository"`
	ApprovalSHA     string            `json:"approvalSha"`
	ReleaseID       string            `json:"releaseId"`
	Receipts        []publishedMember `json:"receipts"`
}

var (
	errApproval = errors.New("approval-mismatch")
	errPolicy   = errors.New("publication-policy")
	errPackage  = errors.New("package-unavailable")
)

func publish(runtime commands.Runtime) int {
	fail := func(code string) int {
		fmt.Fprintln(runtime.Output.Err, code)
		return 1
	}
	if runtime.Input == nil {
		return fail("invalid-publication-request")
	}
	const limit = 4096
	raw, err := io.ReadAll(io.LimitReader(runtime.Input, limit+1))
	var req publishRequest
	if err != nil || len(raw) > limit || decodeRequest(bytes.NewReader(raw), &req) != nil ||
		req.ProtocolVersion != 1 || (req.ReadOnly && req.Initial != "") ||
		(req.CaptureArchives && !req.GitHubRelease) || (req.GitHubRelease && (!req.ReadOnly || req.GroupTag == "")) ||
		req.Repository == "" || req.Branch == "" ||
		!fullSHA.MatchString(req.BaseSHA) || !fullSHA.MatchString(req.ApprovalSHA) || !fullSHA.MatchString(req.ProposalSHA) {
		return fail("invalid-publication-request")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	group, err := gitRepo(runtime.Cwd).approvedPackages(ctx, req)
	if err != nil {
		return fail(err.Error())
	}
	members := make([]publication.Member, len(group))
	for i, p := range group {
		members[i] = p.Delivery.Approved
	}
	registry, err := npm.NewGitHubPackages(req.Repository, os.Getenv("NODE_AUTH_TOKEN"), members, req.Initial)
	if err != nil {
		return fail("registry-unavailable")
	}
	var keep func(npm.Receipt, []byte)
	var retentionErr error
	if req.CaptureArchives {
		root, err := os.OpenRoot(os.TempDir())
		if err != nil {
			return fail("archive-unavailable")
		}
		defer root.Close()
		keep = func(r npm.Receipt, b []byte) {
			if retentionErr == nil {
				retentionErr = retainReadback(root, r, b)
			}
		}
	}
	report, err := publishVerified(ctx, registry, group, keep)
	if retentionErr != nil {
		return fail("archive-unavailable")
	}
	// Partial delivery is still an error. Keep independent receipts available
	// for diagnostics without treating any prior receipt as retry evidence.
	if len(report.Receipts) != 0 {
		if encodeErr := json.NewEncoder(runtime.Output.Out).Encode(report); encodeErr != nil {
			return fail("publication-incomplete")
		}
	}
	if err != nil || len(report.Receipts) != len(group) {
		return fail("publication-incomplete")
	}
	return 0
}

// TempDir is the per-invocation private home owned by the finalizer. Use an
// exclusive filename based only on a verified hash, never on package metadata.
func retainReadback(root *os.Root, r npm.Receipt, data []byte) error {
	if !r.Verified || r.Attempted || r.Uploaded || r.ArchiveSHA256 != fmt.Sprintf("%x", sha256.Sum256(data)) || len(data) == 0 {
		return errors.New("invalid readback")
	}
	file := r.ArchiveSHA256 + ".tgz"
	f, err := root.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = root.Remove(file)
	}
	return err
}

func publishGroup(ctx context.Context, registry npm.Registry, group []npm.Package) (publishReport, error) {
	return publishVerified(ctx, registry, group, nil)
}

func publishVerified(ctx context.Context, registry npm.Registry, group []npm.Package, keep func(npm.Receipt, []byte)) (publishReport, error) {
	receipts, err := npm.PublishWithReadback(ctx, registry, group, keep)
	if len(receipts) == 0 {
		return publishReport{}, err
	}
	d := group[0].Delivery
	report := publishReport{ProtocolVersion: 1, Repository: d.Approved.Producer, ApprovalSHA: d.Commit, ReleaseID: d.ReleaseID}
	for _, r := range receipts {
		m := r.Member
		report.Receipts = append(report.Receipts, publishedMember{
			Contract: m.Contract, Package: m.Package, Version: m.Version, Digest: m.Digest, ArchiveSHA256: r.ArchiveSHA256,
			Status: r.Status, Attempted: r.Attempted, Uploaded: r.Uploaded, Verified: r.Verified,
			Evidence: npm.GitHubDiagnostics(registry, m),
		})
	}
	return report, err
}

type releaseMember struct {
	Name    string
	Version string
	Digest  string
	NPM     struct{ Name string }
	Sources []sourcePR
}

// Recompute the same proposal from its first parent, then compare the complete
// Git delta and reviewed bytes. Source associations can only affect attribution.
func (repo gitRepo) approvedPackages(ctx context.Context, req publishRequest) ([]npm.Package, error) {
	from, issue := repo.mergeBase(revisions{req.BaseSHA, req.ProposalSHA, req.ApprovalSHA})
	if issue != nil || from != req.BaseSHA || !repo.atHead(req.ApprovalSHA) {
		return nil, errApproval
	}
	first, err := repo.read("rev-parse", "--verify", req.ProposalSHA+"^1")
	if err != nil || strings.TrimSpace(string(first)) != req.BaseSHA {
		return nil, errApproval
	}
	trees, err := repo.read("rev-parse", req.ProposalSHA+"^{tree}", req.ApprovalSHA+"^{tree}")
	ids := strings.Fields(string(trees))
	if err != nil || len(ids) != 2 || ids[0] != ids[1] {
		return nil, errApproval
	}
	history, err := git.ReleaseHistory(ctx, string(repo), req.ApprovalSHA, req.Repository)
	if err != nil || len(history) == 0 || history[0].Commit != req.ApprovalSHA {
		return nil, errApproval
	}
	record, ok := repo.blob(req.ApprovalSHA, ".contractual/release.json")
	var release struct{ Contracts []releaseMember }
	if !ok || json.Unmarshal(record, &release) != nil || len(release.Contracts) == 0 {
		return nil, errApproval
	}
	proposal := proposalRequest{ProtocolVersion: 1, Repository: req.Repository, BaseSHA: req.BaseSHA}
	seen := make(map[sourcePR]bool)
	for _, member := range release.Contracts {
		for _, pr := range member.Sources {
			if !seen[pr] {
				proposal.Associations = append(proposal.Associations, pr)
				seen[pr] = true
			}
		}
	}
	plan, err := repo.planProposal(proposal)
	if err != nil || len(plan.Contracts) != len(release.Contracts) || !repo.matchesPlan(req, plan.Files) {
		return nil, errApproval
	}
	w := repo.workspaceAt(req.ApprovalSHA)
	if w == nil || len(w.intents) != 0 {
		return nil, errApproval
	}
	id := req.ApprovalSHA[:7] + "-" + history[0].Words
	if !repo.allowsPublication(req, id) {
		return nil, errPolicy
	}
	var group []npm.Package
	for _, member := range release.Contracts {
		if member.NPM.Name == "" {
			continue
		}
		c, ok := w.contract(member.Name)
		if !ok || c.PackageName != member.NPM.Name || c.Version != member.Version {
			return nil, errApproval
		}
		manifest := w.files[".contractual/contracts/"+member.Name+"/package.json"]
		if manifest == nil || !packageAllowed(manifest.Data, req.Repository) || strings.Contains(member.Version, "-") {
			return nil, errPolicy
		}
		payload, err := w.payload(c)
		if err != nil {
			return nil, errPackage
		}
		digest, err := artifacts.ReviewedDigest(payload)
		if err != nil {
			return nil, errPackage
		}
		m := publication.Member{Producer: req.Repository, Contract: c.Name, Package: c.PackageName, Version: c.Version, Registry: "https://npm.pkg.github.com/", Digest: member.Digest}
		d := publication.Delivery{Approved: m, Proposed: m, Commit: req.ApprovalSHA, ReleaseID: id, TagDisabled: req.GroupTag == "", WriteGranted: !req.ReadOnly}
		if req.GroupTag != "" {
			d.TagCommit = req.ApprovalSHA
		}
		d.Proposed.Digest = digest
		if !d.Validate() {
			return nil, errApproval
		}
		group = append(group, npm.Package{Delivery: d, Payload: payload})
	}
	if len(group) == 0 {
		return nil, errPackage
	}
	if !repo.atHead(req.ApprovalSHA) {
		return nil, errApproval
	}
	return group, nil
}

func (repo gitRepo) matchesPlan(req publishRequest, files []plannedFile) bool {
	raw, err := repo.read("diff-tree", "-r", "-z", "--no-commit-id", "--no-renames", "--no-ext-diff", "--ignore-submodules=none",
		"--raw", "--no-abbrev", req.BaseSHA, req.ApprovalSHA)
	if err != nil || len(files) == 0 {
		return false
	}
	fields := bytes.Split(raw, []byte{0})
	if len(fields) != len(files)*2+1 {
		return false
	}
	expected := make(map[string]*string, len(files))
	for _, f := range files {
		expected[f.Path] = f.Content
	}
	for i := 0; i < len(fields)-1; i += 2 {
		header := strings.Fields(string(fields[i]))
		path := string(fields[i+1])
		content, ok := expected[path]
		if !ok || len(header) != 5 || header[0] != ":000000" && header[0] != ":100644" {
			return false
		}
		delete(expected, path)
		if content == nil {
			if header[4] != "D" {
				return false
			}
		} else {
			if header[1] != "100644" {
				return false
			}
			data, found := repo.blob(req.ApprovalSHA, path)
			if !found || string(data) != *content {
				return false
			}
		}
	}
	return len(expected) == 0
}

func (repo gitRepo) allowsPublication(req publishRequest, id string) bool {
	raw, ok := repo.blob(req.ApprovalSHA, "contractual.yaml", "contractual.yml")
	var config struct {
		Release struct {
			Branch string `yaml:"branch"`
			Tag    *bool  `yaml:"tag"`
			GitHub bool   `yaml:"github"`
		} `yaml:"release"`
	}
	if !ok || yaml.Unmarshal(raw, &config) != nil || config.Release.Tag == nil ||
		*config.Release.Tag != (req.GroupTag != "") || (req.GitHubRelease && !config.Release.GitHub) {
		return false
	}
	if req.GroupTag != "" {
		if req.GroupTag != id {
			return false
		}
		// Require the exact same lightweight ref checked by the trusted workflow.
		target, err := repo.read("show-ref", "--verify", "--hash", "refs/tags/"+id)
		if err != nil || strings.TrimSpace(string(target)) != req.ApprovalSHA {
			return false
		}
	}
	branch := config.Release.Branch
	if branch == "" {
		branch = "main"
	}
	return req.Branch == branch
}

// This mode never routes writes from project-controlled npm settings.
func packageAllowed(data []byte, repo string) bool {
	manifest, err := artifacts.DecodeMetadata(string(data))
	if err != nil {
		return false
	}
	if _, ok := manifest["publishConfig"]; ok {
		return false
	}
	if private, ok := manifest["private"]; ok && private != false {
		return false
	}
	target, _ := manifest["repository"].(string)
	if link, ok := manifest["repository"].(map[string]any); ok && link["type"] == "git" {
		target, _ = link["url"].(string)
	}
	return strings.TrimSuffix(strings.TrimPrefix(target, "git+"), ".git") == "https://github.com/"+repo
}
