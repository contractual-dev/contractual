// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/contractual-dev/contractual/internal/adapters/git"
	"github.com/contractual-dev/contractual/internal/adapters/npm"
	"github.com/contractual-dev/contractual/internal/adapters/npmconsumer"
	"github.com/contractual-dev/contractual/internal/artifacts"
	"github.com/contractual-dev/contractual/internal/publication"
	"github.com/contractual-dev/contractual/internal/releases"
)

type ReleaseOptions struct {
	Command, Format, Output string
	Operands                []string
}

type releaseContract struct {
	Name, Version, Type, Entrypoint, Digest string
	Files                                   json.RawMessage
	NPM                                     *struct{ Name, Registry string }
}

type releaseReport map[string]any

func (r Runtime) Release(options ReleaseOptions) int {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	report, err := releaseCommand(ctx, r.Cwd, options)
	if report == nil {
		report = releaseReport{}
	}
	report["reportVersion"], report["command"], report["success"] = "1", options.Command, err == nil
	if err != nil {
		report["error"] = err.Error()
		r.Output.Errorln("Error:", err)
	}
	if options.Format == "json" {
		if json.NewEncoder(r.Output.Out).Encode(report) != nil {
			return 2
		}
	} else if err == nil {
		switch options.Command {
		case "release list", "release plan", "release publish":
			groups, _ := report["releases"].([]releaseReport)
			if options.Command == "release plan" {
				groups, _ = report["pending"].([]releaseReport)
			}
			r.Output.Println(len(groups), "release groups")
			for _, g := range groups {
				r.Output.Println(g["releaseId"], g["approvalSha"])
				if members, ok := g["contracts"].([]releaseReport); ok {
					for _, m := range members {
						r.Output.Println(" ", m["name"], m["version"], m["status"])
					}
				}
			}
		case "release inspect":
			r.Output.Println(report["releaseId"], report["approvalSha"])
			for _, member := range report["contracts"].([]map[string]any) {
				r.Output.Println(" ", member["name"], member["version"])
			}
		case "package export":
			r.Output.Println("Exported workspace preview to", report["output"])
		case "release verify":
			r.Output.Println("Verified", report["releaseId"], report["sha256"])
		}
	}
	if err != nil {
		return 2
	}
	return 0
}

func groupID(a releases.Approval) string { return a.Commit[:7] + "-" + a.Words }

func releaseCommand(ctx context.Context, dir string, o ReleaseOptions) (releaseReport, error) {
	if o.Format != "" && o.Format != "text" && o.Format != "json" {
		return nil, errors.New("invalid report format")
	}
	if len(o.Operands) > 1 {
		return nil, errors.New("expected at most one release or package")
	}
	var target string
	if len(o.Operands) == 1 {
		target = o.Operands[0]
		// Only a deliberately omitted selector means all pending releases.
		// Quoted, unset shell variables are explicit empty operands.
		if strings.TrimSpace(target) == "" {
			return nil, errors.New("expected a nonempty release or package target")
		}
	}
	switch o.Command {
	case "package export":
		return exportWorkspace(dir, target, o.Output)
	case "release verify":
		return verifyHandoff(ctx, dir, target)
	case "release list":
		if target != "" {
			return nil, errors.New("release list takes no target")
		}
	case "release inspect":
		if target == "" {
			return nil, errors.New("release inspect requires a release ID")
		}
	case "release plan", "release publish":
		if strings.HasPrefix(target, "-") {
			return nil, errors.New("expected a release ID as the target")
		}
	default:
		return nil, errors.New("invalid release operation")
	}
	h, err := git.OpenHistory(ctx, dir)
	if err != nil {
		return nil, err
	}
	selected := h.Approvals
	if target != "" {
		a, err := releases.Resolve(selected, target)
		if err != nil {
			return nil, err
		}
		selected = []releases.Approval{a}
	}
	groups := []releaseReport{}
	pending := []releaseReport{}
	packages := []string{}
	var problems []error
	for _, a := range selected {
		b, err := h.Record(ctx, a)
		if err != nil {
			return nil, err
		}
		group := releaseReport{"releaseId": groupID(a), "approvalSha": a.Commit, "producer": a.Producer}
		switch o.Command {
		case "release inspect", "release list":
			var rec struct{ Contracts []map[string]any }
			if json.Unmarshal(b, &rec) != nil {
				return nil, errors.New("invalid release record")
			}
			group["contracts"] = rec.Contracts
			if o.Command == "release inspect" {
				return group, nil
			}
			groups = append(groups, group)
			continue
		}
		if _, err := releases.Resolve(h.Approvals, groupID(a)); err != nil {
			return nil, err
		}
		work, err := approvedGroup(ctx, h, a, b)
		if err != nil {
			return nil, err
		}
		reports := []releaseReport{}
		outstanding := []releaseReport{}
		for _, item := range work {
			result, deliveryErr := reconcilePackage(ctx, item, o.Command == "release publish")
			reports = append(reports, result)
			if deliveryErr != nil {
				problems = append(problems, fmt.Errorf("%s: %w", item.Delivery.Approved.Contract, deliveryErr))
			}
			if result["verified"] != true {
				outstanding = append(outstanding, result)
			}
			if result["uploaded"] == true {
				packages = append(packages, item.Delivery.Approved.Package+"@"+item.Delivery.Approved.Version)
			}
		}
		group["contracts"] = reports
		groups = append(groups, group)
		if len(outstanding) > 0 {
			pending = append(pending, releaseReport{"releaseId": groupID(a), "approvalSha": a.Commit, "contracts": outstanding})
		}
	}
	if o.Command == "release list" {
		return releaseReport{"releases": groups}, nil
	}
	if o.Command == "release plan" {
		return releaseReport{"pending": pending}, errors.Join(problems...)
	}
	status := "complete"
	if len(pending) > 0 || len(problems) > 0 {
		status = "incomplete"
	}
	return releaseReport{"publishStatus": status, "published": len(packages) > 0, "publishedPackages": packages, "releases": groups}, errors.Join(problems...)
}

// Bind each member to the release record, producer, tag policy, configuration
// and source tree at the same first-parent commit. Validate the group before
// allowing a single member to submit bytes.
func approvedGroup(ctx context.Context, h git.History, a releases.Approval, raw []byte) ([]npm.Package, error) {
	var rec struct{ Contracts []releaseContract }
	if json.Unmarshal(raw, &rec) != nil || len(rec.Contracts) == 0 {
		return nil, errors.New("invalid release group")
	}
	cfg, err := h.PolicyAt(ctx, a.Commit)
	if err != nil {
		return nil, err
	}
	if branch := cfg.Release.Branch; branch != "" && branch != h.Branch {
		return nil, errors.New("release branch mismatch")
	}
	if cfg.Release.Github {
		return nil, errors.New("GitHub release delivery requires the GitHub Action")
	}
	tag := cfg.Release.Tag == nil || *cfg.Release.Tag
	if tag {
		if err := h.VerifyTag(ctx, a); err != nil {
			return nil, err
		}
	}
	var group []npm.Package
	seen := map[string]bool{}
	for _, m := range rec.Contracts {
		if m.NPM == nil {
			continue
		}
		if seen[m.NPM.Name] {
			return nil, errors.New("duplicate npm package in release")
		}
		seen[m.NPM.Name] = true
		files, err := h.ContractFiles(ctx, a.Commit, m.Name)
		if err != nil {
			return nil, err
		}
		meta, err := artifacts.DecodeMetadata(files["package.json"])
		if err != nil || meta["name"] != m.NPM.Name || meta["version"] != m.Version {
			return nil, errors.New("npm manifest mismatch")
		}
		if value, exists := meta["private"]; exists && value != false {
			return nil, errors.New("private contract cannot be published")
		}
		var version struct{ Version string }
		if json.Unmarshal([]byte(files["version.json"]), &version) != nil || version.Version != m.Version {
			return nil, errors.New("approved version mismatch")
		}
		payload, err := artifacts.Project(artifacts.Source{Files: files, Type: m.Type, Entrypoint: m.Entrypoint, Mappings: cfg.Contracts[m.Name].Documentation}, m.Name, m.Version)
		if err != nil {
			return nil, err
		}
		endpoint := m.NPM.Registry
		if endpoint == "" && !filepath.IsAbs(a.Producer) {
			endpoint = "https://npm.pkg.github.com/"
		}
		member := publication.Member{Producer: a.Producer, Contract: m.Name, Version: m.Version, Digest: m.Digest, Registry: endpoint, Package: m.NPM.Name}
		d := publication.Delivery{Approved: member, Proposed: member, Commit: a.Commit, ReleaseID: groupID(a), TagDisabled: !tag}
		if tag {
			d.TagCommit = a.Commit
		}
		pkg := npm.Package{Delivery: d, Payload: payload}
		tree, err := pkg.Files()
		if err != nil {
			return nil, err
		}
		var embedded struct{ Files json.RawMessage }
		if json.Unmarshal([]byte(tree["contractual.json"]), &embedded) != nil || !sameInventory(m.Files, embedded.Files) {
			return nil, errors.New("approved file inventory mismatch")
		}
		group = append(group, pkg)
	}
	return group, nil
}

func sameInventory(left, right json.RawMessage) bool {
	type file struct {
		Path, Role, SHA256 string
		Size               int
	}
	var a, b []file
	return json.Unmarshal(left, &a) == nil && json.Unmarshal(right, &b) == nil && len(a) > 0 && slices.Equal(a, b)
}

func reconcilePackage(ctx context.Context, item npm.Package, write bool) (releaseReport, error) {
	m := item.Delivery.Approved
	report := releaseReport{"name": m.Contract, "version": m.Version, "registry": m.Registry, "package": m.Package, "status": "unresolved", "verified": false, "uploaded": false}
	scope, _, _ := strings.Cut(m.Package, "/")
	client, err := npmconsumer.Configured(scope)
	if err != nil {
		return report, err
	}
	if client.Endpoint() != m.Registry {
		return report, errors.New("npm registry destination mismatch")
	}
	current, err := client.Observe(ctx, m.Package, m.Version)
	if err != nil {
		return report, err
	}
	if current.Absent && write {
		unlock, err := client.LockVersion(ctx, m.Package, m.Version)
		if err != nil {
			return report, err
		}
		defer unlock()
		current, err = client.Observe(ctx, m.Package, m.Version)
		if err != nil {
			return report, err
		}
	}
	var uploadErr error
	var packed []byte
	if current.Absent {
		tag, err := current.Channel(m.Version)
		if err != nil {
			return report, err
		}
		if !write {
			if err := client.RequireChannel(ctx, m.Package, tag); err != nil {
				return report, err
			}
			report["status"] = "pending"
			return report, nil
		}
		files, err := item.Files()
		if err != nil {
			return report, err
		}
		packed, err = npm.PackLocal(ctx, files)
		if err != nil {
			return report, fmt.Errorf("npm pack required, failed or archive mismatch: %w", err)
		}
		uploadErr = client.Submit(ctx, m.Package, m.Version, tag, packed)
		current, err = client.Observe(ctx, m.Package, m.Version)
		if err != nil || current.Absent {
			if uploadErr != nil {
				return report, uploadErr
			}
			return report, errors.New("cannot verify exact version after upload")
		}
	}
	if err := verifyRegistry(item, current, packed); err != nil {
		return report, err
	}
	report["verified"], report["uploaded"], report["status"] = true, len(packed) > 0 && uploadErr == nil, "verified"
	if write {
		file, err := saveHandoff(m, current.Archive)
		if err != nil {
			return report, err
		}
		if file != "" {
			report["archivePath"] = file
		}
	}
	return report, nil
}
