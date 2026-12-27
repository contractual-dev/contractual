// SPDX-License-Identifier: Apache-2.0

// Package versioning separates PR compatibility, review intent and release
// coverage. Its inputs are resolved locally by the caller.
package versioning

import (
	"strings"

	"github.com/Masterminds/semver/v3"
	"github.com/contractual-dev/contractual/packages/changesets"
	"github.com/contractual-dev/contractual/packages/types"
)

// Facts describes one existing contract. Previous and Current come from the
// merge base and head. Pending is the complete queue in the proposed merge.
// A target-branch change can cover a bump but cannot explain this PR.
type Facts struct {
	Name, Prior, Channel       string
	PR, Cumulative             types.DiffResult
	Previous, Current, Pending []types.ChangesetFile
	FailOnBreaking             bool
}

type Decision struct {
	Prior       string              `json:"prior"`
	Next        string              `json:"next"`
	Status      string              `json:"status"`
	Package     string              `json:"package,omitempty"`
	Minimum     types.SuggestedBump `json:"minimum"`
	Requested   types.BumpType      `json:"requested"`
	PRBreaking  bool                `json:"prBreaking"`
	GateFailed  bool                `json:"gateFailed"`
	FreshIntent bool                `json:"freshIntent"`
}

func rank(bump types.SuggestedBump) int {
	switch bump {
	case types.SuggestedBumpNone:
		return 0
	case types.SuggestedBumpPatch:
		return 1
	case types.SuggestedBumpMinor:
		return 2
	case types.SuggestedBumpMajor:
		return 3
	}
	return -1
}

type request struct {
	bump types.BumpType
	body string
}

// Compare only the entry for this contract. Renaming a file, reformatting
// whitespace or editing another contract's bump cannot create new intent.
func requests(name string, files []types.ChangesetFile) (map[request]bool, bool) {
	entries := make(map[request]bool)
	for _, file := range files {
		bump, ok := file.Bumps[name]
		if !ok {
			continue
		}
		body := strings.Join(strings.Fields(file.Body), " ")
		if !types.IsBumpType(bump) || body == "" {
			return nil, false
		}
		entries[request{bump, body}] = true
	}
	return entries, true
}

// Decide never authorizes a write. Next is a preview, even when a strict
// gate is blocked or an older request covers the bump but lacks fresh intent.
func Decide(f Facts) Decision {
	d := Decision{Prior: f.Prior, Status: "unavailable"}
	if f.Name == "" {
		return d
	}
	for _, diff := range []types.DiffResult{f.PR, f.Cumulative} {
		if (diff.Contract != "" && diff.Contract != f.Name) || diff.Summary.Unknown != 0 || rank(diff.SuggestedBump) < 0 {
			return d
		}
	}
	d.PRBreaking = f.PR.Summary.Breaking > 0
	d.GateFailed = d.PRBreaking && f.FailOnBreaking
	d.Minimum = f.Cumulative.SuggestedBump
	if _, err := semver.StrictNewVersion(f.Prior); err != nil {
		return d
	}
	previous, beforeOK := requests(f.Name, f.Previous)
	current, headOK := requests(f.Name, f.Current)
	pending, mergedOK := requests(f.Name, f.Pending)
	if !beforeOK || !headOK || !mergedOK {
		return d
	}
	for entry := range current {
		if !previous[entry] && pending[entry] {
			d.FreshIntent = true
			break
		}
	}
	d.Requested = changesets.AggregateBumps(f.Pending)[f.Name]
	changed := f.PR.SuggestedBump != types.SuggestedBumpNone
	if d.Requested == "" {
		if changed || d.Minimum != types.SuggestedBumpNone {
			d.Status = "missing-intent"
		} else {
			d.Status, d.Next = "unchanged", f.Prior
		}
		return d
	}
	if rank(types.SuggestedBump(d.Requested)) < rank(d.Minimum) {
		d.Status = "insufficient"
		return d
	}
	next, err := changesets.IncrementVersionWithPreRelease(f.Prior, d.Requested, f.Channel)
	if err != nil {
		return d
	}
	if _, err := semver.StrictNewVersion(next); err != nil {
		return d
	}
	d.Status, d.Next = "covered", next
	if changed && !d.FreshIntent {
		d.Status = "missing-pr-intent"
	}
	return d
}
