// SPDX-License-Identifier: Apache-2.0

// Package releases locates approved contract versions in supplied Git history.
package releases

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/Masterminds/semver/v3"
)

var (
	fullCommit = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)
	threeWords = regexp.MustCompile(`^[a-z]+-[a-z]+-[a-z]+$`)
)

// Change is one revision of .contractual/release.json on the authorized branch.
type Change struct {
	Commit string
	Record []byte
}

// Approval indexes the original record by its introducing commit. The index
// is sufficient to select comparison baselines, not to authorize publication.
type Approval struct {
	Commit   string
	Producer string
	Words    string
	Versions map[string]string
}

// History consumes changes in first-parent order, oldest first, and returns
// approvals newest first. Never expose a partial index after a malformed edit.
func History(producer string, changes []Change) ([]Approval, error) {
	if strings.TrimSpace(producer) == "" {
		return nil, errors.New("missing trusted producer")
	}
	var approvals []Approval
	for _, change := range changes {
		current, err := introduction(producer, change)
		if err != nil {
			return nil, fmt.Errorf("invalid .contractual/release.json at %s: %w", change.Commit, err)
		}
		// Match the Action's group identity. Reordering members or editing
		// attribution cannot move the baseline to a later commit.
		if n := len(approvals); n > 0 {
			prev := approvals[n-1]
			if prev.Words == current.Words && maps.Equal(prev.Versions, current.Versions) {
				continue
			}
		}
		approvals = append(approvals, current)
	}
	slices.Reverse(approvals)
	return approvals, nil
}

func introduction(producer string, change Change) (Approval, error) {
	var record struct {
		Producer    string          `json:"producer"`
		Words       string          `json:"words"`
		ApprovalSHA json.RawMessage `json:"approvalSha"`
		ReleaseID   json.RawMessage `json:"releaseId"`
		Contracts   []struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"contracts"`
	}
	if err := json.Unmarshal(change.Record, &record); err != nil {
		return Approval{}, err
	}
	if !validCommit(change.Commit) || record.ApprovalSHA != nil || record.ReleaseID != nil {
		return Approval{}, errors.New("approval identity must come from Git")
	}
	if record.Producer != producer || !threeWords.MatchString(record.Words) || len(record.Words) > 240 {
		return Approval{}, errors.New("unexpected producer or invalid review words")
	}
	if len(record.Contracts) == 0 {
		return Approval{}, errors.New("empty contract group")
	}
	versions := make(map[string]string, len(record.Contracts))
	for _, member := range record.Contracts {
		if strings.TrimSpace(member.Name) == "" || versions[member.Name] != "" {
			return Approval{}, errors.New("missing or duplicate contract name")
		}
		if _, err := semver.StrictNewVersion(member.Version); err != nil {
			return Approval{}, fmt.Errorf("invalid version for %q", member.Name)
		}
		versions[member.Name] = member.Version
	}
	return Approval{Commit: change.Commit, Producer: producer, Words: record.Words, Versions: versions}, nil
}

func validCommit(commit string) bool {
	return fullCommit.MatchString(commit) && strings.Trim(commit, "0") != ""
}

// Latest finds the newest approval that included this contract.
func Latest(history []Approval, name string) (Approval, bool) {
	for _, approval := range history {
		if _, ok := approval.Versions[name]; ok {
			return approval, true
		}
	}
	return Approval{}, false
}

// Resolve matches a complete display ID against the authorized history. A
// seven-character prefix alone cannot uniquely identify an approved release.
func Resolve(history []Approval, id string) (Approval, error) {
	var match Approval
	for _, approval := range history {
		if !validCommit(approval.Commit) || approval.Commit[:7]+"-"+approval.Words != id {
			continue
		}
		if match.Commit != "" && match.Commit != approval.Commit {
			return Approval{}, fmt.Errorf("ambiguous release ID %q", id)
		}
		match = approval
	}
	if match.Commit == "" {
		return Approval{}, fmt.Errorf("unknown release ID %q", id)
	}
	return match, nil
}
