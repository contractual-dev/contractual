// SPDX-License-Identifier: Apache-2.0

package action

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
	"testing/fstest"

	"github.com/contractual-dev/contractual/internal/adapters/git"
	"github.com/contractual-dev/contractual/internal/releases"
	"github.com/contractual-dev/contractual/internal/versioning"
	"github.com/contractual-dev/contractual/internal/workspace"
	"github.com/contractual-dev/contractual/packages/differs/core"
	"github.com/contractual-dev/contractual/packages/differs/jsonschema"
	"github.com/contractual-dev/contractual/packages/differs/openapi"
	"github.com/contractual-dev/contractual/packages/types"
)

type approvedRevision struct {
	SHA     string `json:"sha"`
	Version string `json:"version"`
}

type cumulativeComparison struct {
	Baselines      map[string]approvedRevision   `json:"baselines"`
	To             string                        `json:"to"`
	Results        types.Array[types.DiffResult] `json:"results"`
	DeclaredImpact map[string]declaredImpact     `json:"declaredImpact,omitempty"`
}

// A change can remove a service declaration as well as an API guarantee.
// Keep both sides of the comparison, including explicit empty observations.
// The comparison supplies the commit IDs and the contract's breaking verdict.
type declaredImpact struct {
	Before workspace.Dependents `json:"before"`
	After  workspace.Dependents `json:"after"`
}

type revisionLocation struct {
	SHA     string `json:"sha"`
	File    string `json:"file"`
	Line    int    `json:"line"`
	Pointer string `json:"pointer"`
}

type revisionFinding struct {
	Evidence  *openapi.RequirementEvidence `json:"evidence,omitempty"`
	Scope     string                       `json:"scope"`
	Contract  string                       `json:"contract"`
	Category  string                       `json:"category"`
	Severity  types.ChangeSeverity         `json:"severity"`
	Message   string                       `json:"message"`
	Operation string                       `json:"operation,omitempty"`
	Path      string                       `json:"path"`
	Before    *revisionLocation            `json:"before,omitempty"`
	After     *revisionLocation            `json:"after,omitempty"`
}

type revisionWorkspace struct {
	sources      map[string]workspace.Source
	sha          string
	files        fstest.MapFS
	contracts    []workspace.Contract
	intents      []types.ChangesetFile
	dependencies map[string]workspace.Dependents
}

// Materialize only reachable contract sources. A shared reference must
// resolve to identical bytes for every registration in this revision.
func (w *revisionWorkspace) captureSources(budget int64, read func(string) (workspace.Source, error)) error {
	paths, err := workspace.SourcePaths(w.files)
	if err != nil {
		return err
	}
	if len(paths) > 1024 {
		return errors.New("too many source contracts")
	}
	w.sources = make(map[string]workspace.Source, len(paths))
	for name, entry := range paths {
		src, err := read(entry)
		if err != nil {
			return err
		}
		for file, data := range src.Files {
			if old := w.files[file]; old != nil && !bytes.Equal(old.Data, data) {
				return errors.New("inconsistent shared schema file")
			}
			budget -= int64(len(data))
			if len(w.files) >= 1024 || budget < 0 {
				return errors.New("source files exceed workspace limits")
			}
			w.files[file] = &fstest.MapFile{Data: data}
		}
		w.sources[name] = src
	}
	return nil
}

// Materialize just the contract inputs in a bounded in-memory filesystem.
// The inspector never reads the worktree or follows Git symlinks. Read blobs
// by their IDs so pathnames, attributes and local filters cannot select code.
func (repo gitRepo) workspaceAt(sha string) *revisionWorkspace {
	const intentDir = ".contractual/changesets"
	list, err := repo.read("ls-tree", "--full-tree", "-rlz", sha, "--",
		".contractual/contracts", intentDir, "contractual.yaml", "contractual.yml")
	if err != nil || bytes.Count(list, []byte{0}) > 1024 {
		return nil
	}
	w := &revisionWorkspace{sha: sha, files: fstest.MapFS{}, intents: []types.ChangesetFile{}}
	budget := 32 << 20
	for _, item := range bytes.Split(list, []byte{0}) {
		if len(item) == 0 {
			continue
		}
		header, file, ok := strings.Cut(string(item), "\t")
		fields := strings.Fields(header)
		if !ok || !fs.ValidPath(file) || len(fields) != 4 || fields[1] != "blob" || !fullSHA.MatchString(fields[2]) {
			return nil
		}
		if fields[0] != "100644" && fields[0] != "100755" {
			return nil
		}
		size, err := strconv.Atoi(fields[3])
		if err != nil || size < 0 || size > 8<<20 || size > budget {
			return nil
		}
		budget -= size
		data, err := repo.read("cat-file", "blob", fields[2])
		if err != nil || len(data) != size {
			return nil
		}
		w.files[file] = &fstest.MapFile{Data: data}
		if path.Dir(file) == intentDir && strings.HasSuffix(file, ".md") {
			entry, err := workspace.ParsePending(file, data)
			if err != nil {
				return nil
			}
			w.intents = append(w.intents, entry)
		}
	}
	if w.files["contractual.yaml"] != nil && w.files["contractual.yml"] != nil {
		return nil
	}
	if err := w.captureSources(int64(budget), func(entry string) (workspace.Source, error) {
		return (git.History{Dir: string(repo)}).SourceAt(context.Background(), sha, entry)
	}); err != nil {
		return nil
	}
	project, issue := workspace.Inspect(w.files)
	if issue != nil {
		return nil
	}
	w.contracts = project.Contracts
	w.dependencies = workspace.DeclaredDependencies(project.Services)
	return w
}

func (r *revisionWorkspace) contract(name string) (workspace.Contract, bool) {
	for _, c := range r.contracts {
		if c.Name == name {
			return c, true
		}
	}
	return workspace.Contract{}, false
}

// Decide evaluates one contract at a time. Validate the complete current
// queue before making any decisions so a typo cannot silently disappear.
// Historical approvals and previous intents are comparison inputs only.
func (r *revisionWorkspace) validTargets() bool {
	for _, file := range r.intents {
		for name := range file.Bumps {
			if _, found := r.contract(name); !found {
				return false
			}
		}
	}
	return true
}

// Explicitly opting an existing contract into npm is a metadata change.
// Compare the first manifest against the Git-only approval. A rename or
// removal needs its own migration policy and must not be silently accepted.
func sameContract(old, current workspace.Contract) bool {
	if old.PackageName == "" {
		old.PackageName = current.PackageName
	}
	return old == current
}

// A feature compares its own branch point to its head. The cumulative
// comparison starts independently for each contract at the last approval on
// the trusted base, even if a later group approved other contracts.
func (repo gitRepo) reviewWorkspace(report *revisionResult, from string, strict bool) *diagnostic {
	event := report.Revisions
	previous, current := repo.workspaceAt(from), repo.workspaceAt(event.HeadSHA)
	invalid := &diagnostic{"pr", "workspace-unavailable", "Keep existing contracts intact and register each new contract with its own initial changeset."}
	if previous == nil || current == nil || len(current.contracts) == 0 {
		return invalid
	}
	// An addition is not a rename. Every previous identity must survive.
	for _, prior := range previous.contracts {
		if c, found := current.contract(prior.Name); !found || !sameContract(prior, c) {
			return invalid
		}
	}
	pr := &comparison{From: from, To: event.HeadSHA, DeclaredImpact: make(map[string]declaredImpact)}
	var findings []revisionFinding
	introduced := make(map[string]types.DiffResult)
	for _, c := range current.contracts {
		body, err := current.registration(c.Name)
		if err != nil {
			return invalid
		}
		if _, present := previous.contract(c.Name); !present {
			if body == "" {
				return invalid
			}
			// There is no predecessor to compare. Prove a first registration
			// against complete base history and the proposed merge below.
			continue
		}
		result, evidence, ok := compareContract("pr", c, previous, current)
		if !ok {
			return &diagnostic{"pr", "document-unavailable", "The PR comparison requires readable, self-contained documents with classified changes."}
		}
		introduced[c.Name] = result
		if len(result.Changes) != 0 {
			pr.Results = append(pr.Results, result)
			pr.DeclaredImpact[c.Name] = declaredImpact{previous.dependencies[c.Name], current.dependencies[c.Name]}
			findings = append(findings, evidence...)
		}
	}
	report.PR = pr
	report.Findings = findings
	merged := repo.workspaceAt(event.ProposedMergeSHA)
	if merged == nil || !slices.Equal(merged.contracts, current.contracts) {
		return &diagnostic{"cumulative", "workspace-unavailable", "The proposed merge has invalid inputs or a different contract inventory. Refresh the PR and retry."}
	}
	if !current.validTargets() || !merged.validTargets() {
		return &diagnostic{"intent", "unknown-contract", "Each changeset must name an existing contract. Check the names in the PR and proposed merge."}
	}
	history, err := git.ReleaseHistory(context.Background(), string(repo), event.BaseSHA, report.Repository)
	unavailable := &diagnostic{"cumulative", "approval-unavailable", "Check the producer, full history and approved contract versions on the base branch."}
	if err != nil {
		return unavailable
	}
	cumulative := &cumulativeComparison{
		To:             event.ProposedMergeSHA,
		Baselines:      make(map[string]approvedRevision),
		DeclaredImpact: make(map[string]declaredImpact),
	}
	decisions := make(map[string]versioning.Decision)
	// Share the immutable snapshots across all members of the same group.
	revisions := map[string]*revisionWorkspace{current.sha: current, previous.sha: previous}
	at := func(sha string) *revisionWorkspace {
		if _, seen := revisions[sha]; !seen {
			revisions[sha] = repo.workspaceAt(sha)
		}
		return revisions[sha]
	}
	for _, c := range merged.contracts {
		approval, ok := releases.Latest(history, c.Name)
		body, err := merged.registration(c.Name)
		if err != nil {
			return invalid
		}
		_, existing := previous.contract(c.Name)
		if !ok {
			if body == "" {
				return unavailable
			}
			digest, err := merged.registrationDigest(c)
			if err != nil || !current.matchesRegistration(c, body, digest) {
				return &diagnostic{"cumulative", "document-unavailable", "Check the new contract and its local references in the PR and proposed merge."}
			}
			origin, err := repo.registrationOrigin(event.BaseSHA, c)
			proposing := event.BaseSHA == event.HeadSHA
			if err != nil {
				return unavailable
			}
			if origin == "" {
				// New registration in an unmerged feature, with no previous identity.
				if existing || proposing {
					return unavailable
				}
			} else if (!existing && !proposing) || !at(origin).matchesRegistration(c, body, digest) {
				// A pending registration on the base must match the original bytes.
				return unavailable
			}
			decisions[c.Name] = versioning.Decision{
				Status: "initial", Next: c.Version, Requested: workspace.Initial,
				Minimum: types.SuggestedBumpNone, FreshIntent: !existing,
			}
			continue
		}
		if !existing || body != "" || approval.Versions[c.Name] != c.Version {
			return unavailable
		}
		before := at(approval.Commit)
		if before == nil {
			return unavailable
		}
		if prior, found := before.contract(c.Name); !found || !sameContract(prior, c) {
			return unavailable
		}
		cumulative.Baselines[c.Name] = approvedRevision{approval.Commit, c.Version}
		result, evidence, ok := compareContract("cumulative", c, before, merged)
		if !ok {
			return &diagnostic{"cumulative", "document-unavailable", "The approved and proposed documents must be readable, self-contained and comparable."}
		}
		if len(result.Changes) != 0 {
			cumulative.Results = append(cumulative.Results, result)
			cumulative.DeclaredImpact[c.Name] = declaredImpact{before.dependencies[c.Name], merged.dependencies[c.Name]}
			findings = append(findings, evidence...)
		}
		decisions[c.Name] = versioning.Decide(versioning.Facts{
			Name: c.Name, Prior: c.Version, PR: introduced[c.Name], Cumulative: result,
			Previous: previous.intents, Current: current.intents, Pending: merged.intents,
			FailOnBreaking: strict,
		})
	}
	report.Cumulative = cumulative
	report.Findings = findings
	report.Decisions = decisions
	return nil
}

func compareContract(scope string, c workspace.Contract, old, next *revisionWorkspace) (types.DiffResult, []revisionFinding, bool) {
	left, oldIndex, err := indexedDocument(old, c)
	if err != nil {
		return types.DiffResult{}, nil, false
	}
	right, newIndex, err := indexedDocument(next, c)
	if err != nil {
		return types.DiffResult{}, nil, false
	}
	kind := types.ContractType(c.Type)
	// Managed sources are indexed relative to their contract directory.
	prefix := ""
	if c.Source == "" {
		prefix = path.Join(".contractual/contracts", c.Name) + "/"
	}
	var result types.DiffResult
	var oldAPI, newAPI *core.Object
	if kind == types.ContractTypeOpenAPI {
		oldAPI, _ = core.AsObject(left)
		newAPI, _ = core.AsObject(right)
		if oldAPI == nil || newAPI == nil {
			return types.DiffResult{}, nil, false
		}
		result = openapi.DiffOpenAPIObjects(oldAPI, newAPI)
	} else {
		result = jsonschema.DiffJSONSchemaObjects(left, right)
	}
	if result.Summary.Unknown > 0 {
		return types.DiffResult{}, nil, false
	}
	result.Contract = c.Name
	distributed, err := distributedChanges(c, old, next)
	if err != nil {
		return types.DiffResult{}, nil, false
	}
	if len(distributed) > 0 {
		if len(result.Changes) == 0 {
			result.SuggestedBump = types.SuggestedBumpPatch
		}
		result.Changes = append(result.Changes, distributed...)
		result.Summary.Patch += len(distributed)
	}
	if len(result.Changes) == 0 {
		result.SuggestedBump = types.SuggestedBumpNone
		return result, nil, true
	}
	var findings []revisionFinding
	for i, change := range result.Changes {
		f := revisionFinding{
			Scope: scope, Contract: c.Name, Category: change.Category,
			Severity: change.Severity, Message: change.Message, Path: change.Path,
		}
		followTerminal := change.Category == string(types.ChangeTypeMediaSchemaChanged)
		if loc, ok := oldIndex(change.Path, followTerminal); ok {
			f.Before = &revisionLocation{old.sha, prefix + loc.Path, loc.Line, loc.Pointer}
		}
		if loc, ok := newIndex(change.Path, followTerminal); ok {
			f.After = &revisionLocation{next.sha, prefix + loc.Path, loc.Line, loc.Pointer}
		}
		// Parameter identity includes "in", but the logical path only
		// names the parameter. A move can match a different parameter.
		switch change.Category {
		case string(types.ChangeTypeParameterRemoved):
			f.After = nil
		case string(types.ChangeTypeParameterAdded), string(types.ChangeTypeParameterRequiredAdded):
			f.Before = nil
		}
		if kind == types.ContractTypeOpenAPI {
			f.Operation = affectedOperation(change.Path, oldAPI, newAPI)
			f.Evidence = openapi.ExplainRequirement(oldAPI, newAPI, change)
			if f.Evidence != nil {
				f.Message = f.Evidence.Message(f.Operation)
				result.Changes[i].Message = f.Message
			}
		}
		findings = append(findings, f)
	}
	return result, findings, true
}

func affectedOperation(pointer string, documents ...*core.Object) string {
	parts := strings.Split(pointer, "/")
	if len(parts) < 3 || parts[1] != "paths" {
		return ""
	}
	route := strings.NewReplacer("~1", "/", "~0", "~").Replace(parts[2])
	methods := []string{"get", "post", "put", "patch", "delete", "head", "options", "trace"}
	if len(parts) > 3 && slices.Contains(methods, parts[3]) {
		return strings.ToUpper(parts[3]) + " " + route
	}
	// A path-level addition or removal can still identify one operation.
	for _, doc := range documents {
		paths, ok := core.AsObject(doc.Get("paths"))
		if !ok {
			continue
		}
		item, ok := core.AsObject(paths.Get(route))
		if !ok {
			continue
		}
		var operation string
		for _, method := range methods {
			if item.Has(method) {
				if operation != "" {
					return route
				}
				operation = strings.ToUpper(method) + " " + route
			}
		}
		if operation != "" {
			return operation
		}
	}
	return route
}
