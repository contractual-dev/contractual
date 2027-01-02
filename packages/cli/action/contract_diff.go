// SPDX-License-Identifier: Apache-2.0

package action

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"regexp"
	"strings"
	"testing/fstest"

	"github.com/contractual-dev/contractual/internal/adapters/git"
	"github.com/contractual-dev/contractual/internal/artifacts"
	"github.com/contractual-dev/contractual/internal/locations"
	"github.com/contractual-dev/contractual/internal/registry"
	"github.com/contractual-dev/contractual/internal/releases"
	"github.com/contractual-dev/contractual/internal/workspace"
	"github.com/contractual-dev/contractual/packages/differs/core"
	"github.com/contractual-dev/contractual/packages/types"
)

type ContractFinding struct {
	registry.Finding
	Severity string `json:"severity"`
	Location string `json:"location"`
}

type ContractComparison struct {
	Contract      string              `json:"contract"`
	Status        string              `json:"status"`
	BaseSHA       string              `json:"baseSha,omitempty"`
	Compatible    *bool               `json:"compatible,omitempty"`
	SuggestedBump types.SuggestedBump `json:"suggestedBump,omitempty"`
	Findings      []ContractFinding   `json:"findings"`
}

// CompareContract compares one immutable revision with the working files.
// A breaking verdict is a completed comparison. The caller decides whether
// to gate on it. Neither new contracts nor operational errors yield a verdict.
func CompareContract(dir, name, since string) (ContractComparison, error) {
	result := ContractComparison{Contract: name, Status: "unavailable", Findings: []ContractFinding{}}
	fail := func(code string, err error) (ContractComparison, error) {
		result.Findings = []ContractFinding{{
			Finding:  registry.Finding{Code: code, Message: err.Error()},
			Severity: "error", Location: path.Join(".contractual/contracts", name),
		}}
		return result, err
	}
	root, err := gitRepo(dir).read("rev-parse", "--show-toplevel")
	if err != nil {
		return fail("git-unavailable", errors.New("run contract comparison inside a Git working tree"))
	}
	repo := gitRepo(strings.TrimSuffix(string(root), "\n"))
	current, err := workingContracts(string(repo))
	if err != nil {
		return fail("invalid-workspace", err)
	}
	after, ok := current.contract(name)
	if !ok {
		return fail("unknown-contract", fmt.Errorf("local contract %q was not found", name))
	}
	base, err := repo.comparisonBase(name, since)
	if err != nil {
		return fail("baseline-unavailable", err)
	}
	result.BaseSHA = base
	right, newIndex, err := indexedDocument(current, after)
	if err != nil {
		return fail("working-document", fmt.Errorf("check the working document: %w", err))
	}
	if base == "" {
		result.Status = "new"
		return result, nil
	}
	previous := repo.workspaceAt(base)
	if previous == nil {
		return fail("invalid-baseline", errors.New("cannot inspect contract files at the selected Git revision"))
	}
	before, ok := previous.contract(name)
	if !ok || before.Type != after.Type {
		return fail("incompatible-baseline", errors.New("the baseline must contain the same contract name and schema type"))
	}
	left, oldIndex, err := indexedDocument(previous, before)
	if err != nil {
		return fail("baseline-document", fmt.Errorf("check the baseline document: %w", err))
	}
	diff := registry.CompareDocuments(after.Type, left, right)
	if diff.Compatible == nil {
		return fail("unknown-analysis", errors.New("cannot establish compatibility for the selected documents"))
	}
	result.Status, result.Compatible, result.SuggestedBump = "compared", diff.Compatible, diff.SuggestedBump
	for _, f := range diff.Findings {
		severity := f.Classification
		if severity == "compatible" {
			severity = "non-breaking"
		}
		primary := newIndex
		if f.Change == "removed" {
			primary = oldIndex
		}
		// A modified constraint can disappear (e.g. a type widening).
		// Never construct a link to a node that was not authored.
		followTerminal := f.Code == string(types.ChangeTypeMediaSchemaChanged)
		loc, ok := primary(f.Pointer, followTerminal)
		if !ok && f.Change == "modified" {
			loc, ok = oldIndex(f.Pointer, followTerminal)
		}
		location := ""
		if ok {
			location = loc.Path + "#" + loc.Pointer
		}
		result.Findings = append(result.Findings, ContractFinding{
			Finding: f, Severity: severity, Location: location,
		})
	}
	return result, nil
}

// Capture a bounded workspace before comparing. OpenRoot confines file access
// even if a directory is exchanged during the walk. Never read through links.
func workingContracts(dir string) (*revisionWorkspace, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	w := &revisionWorkspace{files: fstest.MapFS{}}
	budget := int64(32 << 20)
	read := func(file string) error {
		info, err := root.Lstat(file)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Size() > 8<<20 || info.Size() > budget {
			return fmt.Errorf("expected bounded regular file at %q", file)
		}
		f, err := root.Open(file)
		if err != nil {
			return err
		}
		defer f.Close()
		b, err := io.ReadAll(io.LimitReader(f, info.Size()+1))
		if err != nil || int64(len(b)) != info.Size() {
			return fmt.Errorf("unable to read a stable copy of %q", file)
		}
		budget -= int64(len(b))
		w.files[file] = &fstest.MapFile{Data: b}
		return nil
	}
	for _, cfg := range []string{"contractual.yaml", "contractual.yml"} {
		if err := read(cfg); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	if len(w.files) > 1 {
		return nil, errors.New("choose only one contractual.yaml or contractual.yml")
	}
	if dir, err := root.Lstat(".contractual"); err != nil || !dir.IsDir() {
		return nil, errors.New("expected a regular .contractual directory")
	}
	entries := 0
	err = fs.WalkDir(root.FS(), ".contractual", func(file string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if file == ".contractual" {
			return nil
		}
		if path.Dir(file) == ".contractual" && file != ".contractual/contracts" {
			if e.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		entries++
		if entries > 1024 {
			return errors.New("workspace exceeds 1024 entries")
		}
		if e.IsDir() {
			if e.Name() == "node_modules" || e.Name() == ".git" {
				return fs.SkipDir
			}
			return nil
		}
		if !e.Type().IsRegular() {
			return fmt.Errorf("unsupported workspace file %q", file)
		}
		if e.Name() == "LICENSE" || e.Name() == "LICENSE.txt" {
			return read(file)
		}
		switch strings.ToLower(path.Ext(file)) {
		case ".yaml", ".yml", ".json", ".md":
			return read(file)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if err := w.captureSources(budget, func(entry string) (workspace.Source, error) { return workspace.ReadSource(root.FS(), entry) }); err != nil {
		return nil, err
	}
	project, issue := workspace.Inspect(w.files)
	if issue != nil {
		return nil, issue
	}
	w.contracts = project.Contracts
	return w, nil
}

func comparisonDocument(w *revisionWorkspace, c workspace.Contract) (any, error) {
	doc, _, err := indexedDocument(w, c)
	return doc, err
}

func indexedDocument(w *revisionWorkspace, c workspace.Contract) (any, locations.Lookup, error) {
	source, err := w.documentSource(c)
	if err != nil {
		return nil, nil, err
	}
	source.Manifest = source.Files["package.json"]
	doc, selection, err := artifacts.ResolveWithSelection(source)
	if err != nil {
		// Include only contract-relative filenames from the resolution chain,
		// never the raw reference (which could contain URL credentials).
		where := c.Entrypoint
		if len(selection.Chain) > 0 {
			if v := selection.Chain[len(selection.Chain)-1]; fs.ValidPath(v) && !strings.ContainsAny(v, "?#:%\\") {
				where = v
			}
		}
		return nil, nil, fmt.Errorf("%q: %w", where, err)
	}
	if c.Type == "openapi" {
		root, ok := core.AsObject(doc)
		if !ok {
			return nil, nil, errors.New("expected an OpenAPI object")
		}
		version, _ := root.Get("openapi").(string)
		if (!strings.HasPrefix(version, "3.0.") && !strings.HasPrefix(version, "3.1.")) || !root.Has("info") {
			return nil, nil, errors.New("expected an OpenAPI 3.0 or 3.1 entrypoint with info")
		}
	}
	return doc, locations.Index(source.Entrypoint, selection), nil
}

var displayID = regexp.MustCompile(`^[0-9a-f]{7}-[a-z]+-[a-z]+-[a-z]+$`)

func (repo gitRepo) localCommit(ref string) string {
	out, err := repo.read("rev-parse", "--verify", "--end-of-options", ref+"^{commit}")
	sha := strings.TrimSpace(string(out))
	if err != nil || !fullSHA.MatchString(sha) {
		return ""
	}
	return sha
}

func (repo gitRepo) comparisonBase(name, since string) (string, error) {
	if since != "" && !displayID.MatchString(since) {
		unknown := errors.New("select an existing local branch, tag, full commit SHA or release ID")
		if fullSHA.MatchString(since) {
			if repo.localCommit(since) != since {
				return "", unknown
			}
			return since, nil
		}
		if strings.HasPrefix(since, "-") {
			return "", unknown
		}
		if _, err := repo.read("check-ref-format", "refs/heads/"+since); err != nil {
			return "", unknown
		}
		branch, tag := repo.localCommit("refs/heads/"+since), repo.localCommit("refs/tags/"+since)
		if branch != "" && tag != "" && branch != tag {
			return "", errors.New("ambiguous branch and tag, use the full commit SHA")
		}
		if branch != "" {
			return branch, nil
		}
		if tag != "" {
			return tag, nil
		}
		return "", unknown
	}

	index, err := repo.approvalIndex()
	if err != nil {
		return "", err
	}
	if since != "" {
		approval, err := releases.Resolve(index.approvals, since)
		return approval.Commit, err
	}
	approval, _ := releases.Latest(index.approvals, name)
	return approval.Commit, nil
}

type approvalIndex struct {
	tip, producer string
	approvals     []releases.Approval
}

// Discovery follows the fetched default branch and its committed release policy.
// A feature branch cannot elect itself, even by changing contractual.yaml or
// moving the local release branch. Explicit --since Git revisions remain valid
// comparison inputs but never establish approval.
func (repo gitRepo) approvalIndex() (approvalIndex, error) {
	ctx := context.Background()
	remote, err := repo.read("for-each-ref", "--count=1", "--format=%(refname)", "refs/remotes/origin/")
	if err != nil {
		return approvalIndex{}, errors.New("cannot read remote tracking references")
	}
	if len(remote) > 0 {
		history, err := git.OpenHistory(ctx, string(repo))
		if err != nil {
			return approvalIndex{}, err
		}
		for _, a := range history.Approvals {
			if a.Producer != history.Producer {
				return approvalIndex{}, errors.New("approval producer mismatch")
			}
		}
		tip := repo.localCommit("refs/remotes/origin/" + history.Branch)
		if tip == "" {
			return approvalIndex{}, errors.New("fetch the configured release branch before comparing")
		}
		return approvalIndex{tip, history.Producer, history.Approvals}, nil
	}

	// A repository initialized locally may have no remote-tracking refs yet.
	// Anchor this fallback to policy committed on the local default branch.
	tip := repo.localCommit("refs/heads/main")
	if tip == "" {
		tip = repo.localCommit("refs/heads/master")
	}
	if tip == "" {
		return approvalIndex{}, errors.New("fetch the full history of the configured release branch before comparing")
	}
	policy, err := (git.History{Dir: string(repo)}).PolicyAt(ctx, tip)
	if err != nil {
		return approvalIndex{}, err
	}
	if branch := policy.Release.Branch; branch != "" {
		if _, err := repo.read("check-ref-format", "refs/heads/"+branch); err != nil {
			return approvalIndex{}, errors.New("invalid release branch")
		}
		tip = repo.localCommit("refs/heads/" + branch)
		if tip == "" {
			return approvalIndex{}, errors.New("fetch the full history of the configured release branch before comparing")
		}
	}
	origin, _ := repo.read("config", "--local", "--get", "remote.origin.url")
	if len(origin) == 0 {
		shallow, err := repo.read("rev-parse", "--is-shallow-repository")
		if err != nil || strings.TrimSpace(string(shallow)) != "false" {
			return approvalIndex{}, git.ErrShallowHistory
		}
		seen, err := repo.read("rev-list", "--first-parent", "--max-count=1", tip, "--", releaseFile)
		if err == nil && len(seen) == 0 {
			return approvalIndex{tip: tip}, nil
		}
		return approvalIndex{}, errors.New("configure origin for approval history or select a Git revision with --since")
	}
	producer, err := repo.producerIdentity()
	if err != nil {
		return approvalIndex{}, err
	}
	history, err := git.ReleaseHistory(ctx, string(repo), tip, producer)
	return approvalIndex{tip, producer, history}, err
}
