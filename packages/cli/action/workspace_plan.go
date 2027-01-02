// SPDX-License-Identifier: Apache-2.0

package action

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Masterminds/semver/v3"
	"github.com/contractual-dev/contractual/internal/registry"
	"github.com/contractual-dev/contractual/internal/releases"
	"github.com/contractual-dev/contractual/internal/versioning"
	"github.com/contractual-dev/contractual/internal/workspace"
	"github.com/contractual-dev/contractual/packages/changesets"
	"github.com/contractual-dev/contractual/packages/types"
)

const releaseFile = ".contractual/release.json"

type WorkspaceMember struct {
	Name      string              `json:"name"`
	Prior     string              `json:"prior"`
	Version   string              `json:"version,omitempty"`
	Required  types.SuggestedBump `json:"requiredBump"`
	Requested types.BumpType      `json:"requestedBump"`
	Covered   bool                `json:"covered"`
}

type WorkspacePlan struct {
	Contracts          []WorkspaceMember
	UncheckedContracts []string
	Pending            int
	Edits              []workspace.Edit
}

type attribution struct {
	PR     int    `json:"pr"`
	Commit string `json:"commit"`
}

// Requested source labels are attribution only. Bind every supplied commit to
// the actual first-parent history of the named contract's pending files.
func (repo gitRepo) attributions(w *revisionWorkspace, tip, raw string) (map[string][]attribution, map[string]int, error) {
	byName := map[string][]attribution{}
	order := map[string]int{}
	if raw == "" {
		return byName, order, nil
	}
	bad := errors.New("invalid CONTRACTUAL_VERIFIED_SOURCES attribution")
	if json.Unmarshal([]byte(raw), &byName) != nil || byName == nil {
		return nil, nil, bad
	}
	all, err := repo.read("log", "--first-parent", "--reverse", "--format=%H", "--no-notes", "--no-show-signature", tip, "--", ".contractual/changesets")
	if err != nil {
		return nil, nil, bad
	}
	indices := map[string]int{}
	for i, sha := range strings.Fields(string(all)) {
		indices[sha] = i + 1
	}
	for name, sources := range byName {
		var files []string
		for _, file := range w.intents {
			if _, ok := file.Bumps[name]; ok {
				files = append(files, file.Path)
			}
		}
		if len(files) == 0 || len(sources) == 0 {
			return nil, nil, bad
		}
		args := []string{"log", "--first-parent", "--format=%H", "--no-notes", "--no-show-signature", tip, "--"}
		log, err := repo.read(append(args, files...)...)
		if err != nil {
			return nil, nil, bad
		}
		seen := map[string]bool{}
		for _, src := range sources {
			if src.PR <= 0 || !fullSHA.MatchString(src.Commit) || seen[src.Commit] || indices[src.Commit] == 0 || !slices.Contains(strings.Fields(string(log)), src.Commit) {
				return nil, nil, bad
			}
			seen[src.Commit] = true
			if order[name] == 0 || indices[src.Commit] < order[name] {
				order[name] = indices[src.Commit]
			}
		}
	}
	return byName, order, nil
}

func (repo gitRepo) producerIdentity() (string, error) {
	raw, err := repo.read("config", "--local", "--get", "remote.origin.url")
	value := strings.TrimSpace(string(raw))
	bad := errors.New("configure an origin without embedded credentials for this proposal")
	if err != nil || value == "" || strings.ContainsAny(value, "?#\r\n") {
		return "", bad
	}
	if name, ok := strings.CutPrefix(value, "git@github.com:"); ok {
		if strings.Contains(name, "@") {
			return "", bad
		}
		return strings.TrimSuffix(name, ".git"), nil
	}
	if filepath.IsAbs(value) {
		return value, nil
	}
	u, err := url.Parse(value)
	if err != nil {
		return "", bad
	}
	if u.Scheme == "file" && u.User == nil && u.Host == "" && filepath.IsAbs(u.Path) {
		return u.Path, nil
	}
	if u.Hostname() == "github.com" && (u.Scheme == "https" || u.Scheme == "ssh") {
		if u.User != nil && (u.Scheme != "ssh" || u.User.String() != "git") {
			return "", bad
		}
		return strings.TrimSuffix(strings.TrimPrefix(u.Path, "/"), ".git"), nil
	}
	if u.Scheme == "https" && u.User == nil && u.Host != "" {
		return value, nil
	}
	return "", bad
}

// Project npmrc can declare a destination for review. Never import auth
// material into the record or use this information as a write credential.
func registryDestination(rc []byte, name string) (string, error) {
	scope, _, _ := strings.Cut(name, "/")
	endpoint, scoped := "", ""
	for line := range strings.Lines(string(rc)) {
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		switch strings.TrimSpace(k) {
		case scope + ":registry":
			scoped = strings.TrimSpace(v)
		case "registry":
			endpoint = strings.TrimSpace(v)
		}
	}
	if scoped != "" {
		endpoint = scoped
	}
	if endpoint == "" {
		return "", nil
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.User != nil || u.Hostname() == "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.ContainsAny(endpoint, "$%\\") ||
		(u.Scheme != "https" && !(u.Scheme == "http" && net.ParseIP(u.Hostname()).IsLoopback())) {
		return "", errors.New("configure a credential-free HTTPS registry for " + scope)
	}
	return strings.TrimSuffix(u.String(), "/") + "/", nil
}

func (repo gitRepo) checkBump(w *revisionWorkspace, c workspace.Contract, base string) (types.DiffResult, error) {
	result := types.DiffResult{Contract: c.Name, SuggestedBump: types.SuggestedBumpNone}
	right, err := comparisonDocument(w, c)
	if err != nil || base == "" {
		return result, err
	}
	before := repo.workspaceAt(base)
	if before == nil {
		return result, fmt.Errorf("cannot inspect approval %s for %s", base, c.Name)
	}
	prior, ok := before.contract(c.Name)
	if !ok || prior.Type != c.Type {
		return result, fmt.Errorf("different contract type at the approval for %s", c.Name)
	}
	left, err := comparisonDocument(before, prior)
	if err != nil {
		return result, err
	}
	delta := registry.CompareDocuments(c.Type, left, right)
	if delta.Compatible == nil {
		return result, fmt.Errorf("unknown compatibility for %s", c.Name)
	}
	if len(delta.Findings) > 0 {
		result.SuggestedBump = delta.SuggestedBump
	}
	if !*delta.Compatible {
		result.Summary.Breaking = 1
	}
	if result.SuggestedBump == types.SuggestedBumpNone {
		extra, err := distributedChanges(c, before, w)
		if err != nil {
			return result, err
		}
		if len(extra) > 0 {
			result.SuggestedBump = types.SuggestedBumpPatch
		}
	}
	return result, nil
}

// PlanWorkspace reads the actual working tree for each invocation. Its result
// is never accepted as authorization for a later apply, approval or upload.
func PlanWorkspace(root *os.Root, channel string, exiting bool, rawSources string) (WorkspacePlan, error) {
	plan := WorkspacePlan{Contracts: []WorkspaceMember{}}
	w, err := workingContracts(root.Name())
	if err != nil {
		var problem *workspace.Problem
		if errors.As(err, &problem) && problem.Code == "version-drift" {
			return plan, fmt.Errorf("%w. Repair with contractual contract sync --all", err)
		}
		return plan, err
	}
	pending, pendingData, err := workspace.ReadPending(root.FS())
	if err != nil {
		return plan, err
	}
	w.intents = pending
	plan.Pending = len(pending)
	requested := changesets.AggregateBumps(pending)
	for name := range requested {
		if _, ok := w.contract(name); !ok {
			return plan, fmt.Errorf("unknown changeset target %q", name)
		}
	}
	if exiting {
		active := channel
		channel = ""
		for _, c := range w.contracts {
			v, err := semver.StrictNewVersion(c.Version)
			if err != nil {
				return plan, err
			}
			tag, _, _ := strings.Cut(v.Prerelease(), ".")
			if tag == active && requested[c.Name] == "" {
				w.intents = append(w.intents, types.ChangesetFile{Bumps: types.Object[types.BumpType]{c.Name: types.BumpPatch}, Body: "Promote the prerelease to stable."})
				requested[c.Name] = types.BumpPatch
			}
		}
	}
	// Exiting a prerelease can add implicit targets. All other contracts
	// remain outside this plan, whether or not their sources have changed.
	plan.UncheckedContracts = []string{}
	for _, contract := range w.contracts {
		if requested[contract.Name] == "" {
			plan.UncheckedContracts = append(plan.UncheckedContracts, contract.Name)
		}
	}
	slices.Sort(plan.UncheckedContracts)
	if len(requested) == 0 {
		return plan, nil
	}
	repo := gitRepo(root.Name())
	index, err := repo.approvalIndex()
	if err != nil {
		return plan, err
	}
	sources, order, err := repo.attributions(w, index.tip, rawSources)
	if err != nil {
		return plan, err
	}
	slices.SortStableFunc(w.contracts, func(a, b workspace.Contract) int { return order[a.Name] - order[b.Name] })
	incomplete := false
	for _, c := range w.contracts {
		if requested[c.Name] == "" {
			continue
		}
		approval, approved := releases.Latest(index.approvals, c.Name)
		summary, err := w.registration(c.Name)
		if err != nil {
			return plan, fmt.Errorf("%s: %w", c.Name, err)
		}
		if summary != "" {
			if approved {
				return plan, fmt.Errorf("%s already has an approval", c.Name)
			}
			digest, err := w.registrationDigest(c)
			if err != nil {
				return plan, fmt.Errorf("%s: %w", c.Name, err)
			}
			origin, err := repo.registrationOrigin(index.tip, c)
			if err != nil || origin != "" && !repo.workspaceAt(origin).matchesRegistration(c, summary, digest) {
				return plan, fmt.Errorf("cannot verify original registration of %s", c.Name)
			}
			plan.Contracts = append(plan.Contracts, WorkspaceMember{Name: c.Name, Version: c.Version, Required: types.SuggestedBumpNone, Requested: workspace.Initial, Covered: true})
			continue
		}
		delta, err := repo.checkBump(w, c, approval.Commit)
		if err != nil {
			return plan, fmt.Errorf("%s: %w", c.Name, err)
		}
		d := versioning.Decide(versioning.Facts{Name: c.Name, Prior: c.Version, Channel: channel, PR: delta, Cumulative: delta, Pending: w.intents, Current: w.intents})
		if d.Status != "covered" && d.Status != "insufficient" {
			return plan, fmt.Errorf("cannot plan %s: %s", c.Name, d.Status)
		}
		plan.Contracts = append(plan.Contracts, WorkspaceMember{Name: c.Name, Prior: c.Version, Version: d.Next, Required: d.Minimum, Requested: d.Requested, Covered: d.Status == "covered"})
		incomplete = incomplete || d.Status != "covered"
	}
	if incomplete {
		return plan, nil
	}

	if index.producer == "" {
		return plan, errors.New("configure an origin to prepare a version proposal")
	}
	rc, err := readOptional(root, ".npmrc")
	if err != nil {
		return plan, err
	}
	previous := maps.Clone(w.files)
	record, err := readOptional(root, releaseFile)
	if err != nil {
		return plan, err
	}
	result := proposalResult{}
	var members []map[string]any
	for _, proposed := range plan.Contracts {
		c, _ := w.contract(proposed.Name)
		member, err := result.addMember(w, c, proposed.Prior, proposed.Version, nil)
		if err != nil {
			return plan, err
		}
		paths := []string{}
		for _, f := range pending {
			if _, ok := f.Bumps[c.Name]; ok {
				paths = append(paths, f.Path)
			}
		}
		member["changesets"] = paths
		if len(sources[c.Name]) > 0 {
			member["sources"] = sources[c.Name]
		}
		if c.PackageName != "" {
			registryURL, err := registryDestination(rc, c.PackageName)
			if err != nil {
				return plan, err
			}
			if registryURL != "" {
				member["npm"] = map[string]string{"name": c.PackageName, "registry": registryURL}
			}
		}
		members = append(members, member)
	}
	if _, issue := workspace.Inspect(w.files); issue != nil {
		return plan, issue
	}
	identity, err := json.Marshal(members)
	if err != nil {
		return plan, err
	}
	data, err := json.MarshalIndent(map[string]any{"producer": index.producer, "words": reviewWords(identity), "contracts": members}, "", "  ")
	if err != nil {
		return plan, err
	}
	for _, file := range result.Files {
		edit := workspace.Edit{Path: file.Path, After: []byte(*file.Content)}
		if old := previous[file.Path]; old != nil {
			edit.Before = old.Data
		}
		plan.Edits = append(plan.Edits, edit)
	}
	plan.Edits = append(plan.Edits, workspace.Edit{Path: releaseFile, Before: record, After: append(data, '\n')})
	for _, f := range pending {
		plan.Edits = append(plan.Edits, workspace.Edit{Path: f.Path, Before: pendingData[f.Path]})
	}
	return plan, nil
}
