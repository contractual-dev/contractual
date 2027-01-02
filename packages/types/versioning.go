// SPDX-License-Identifier: Apache-2.0

package types

// BumpType is a semver increment applied to a contract.
type BumpType string

const (
	BumpMajor BumpType = "major"
	BumpMinor BumpType = "minor"
	BumpPatch BumpType = "patch"
)

// IsBumpType checks whether a string or BumpType is a valid semver increment.
func IsBumpType(value any) bool {
	bump, ok := enumValue[BumpType](value)
	if !ok {
		return false
	}
	switch bump {
	case BumpMajor, BumpMinor, BumpPatch:
		return true
	default:
		return false
	}
}

// VersionEntry describes one released version. Released is the original ISO
// 8601 timestamp string for compatibility with existing version history.
type VersionEntry struct {
	Version    string                  `json:"version"`
	Released   string                  `json:"released"`
	Changesets Optional[Array[string]] `json:"changesets,omitzero"`
}

// ContractVersionsFile is the contents of a single contract's versions.json.
type ContractVersionsFile struct {
	Current  string              `json:"current"`
	Versions Array[VersionEntry] `json:"versions"`
}

// SimpleVersionEntry describes a version in the legacy aggregate versions file.
// Older entries can omit Released, so preserve that omission on reserialization.
type SimpleVersionEntry struct {
	Version  string           `json:"version"`
	Released Optional[string] `json:"released,omitzero"`
}

// VersionsFile is the legacy aggregate versions.json, keyed by contract name.
type VersionsFile = Object[SimpleVersionEntry]

// ChangesetFile contains a parsed Markdown changeset with version bump metadata.
type ChangesetFile struct {
	Filename string           `json:"filename"`
	Path     string           `json:"path"`
	Bumps    Object[BumpType] `json:"bumps"`
	Body     string           `json:"body"`
}

// BumpResult describes a version increment applied to one contract.
type BumpResult struct {
	Contract   string   `json:"contract"`
	OldVersion string   `json:"oldVersion"`
	NewVersion string   `json:"newVersion"`
	BumpType   BumpType `json:"bumpType"`
	Changes    string   `json:"changes"`
}

// VersionCommandResult is the result of the version command.
type VersionCommandResult struct {
	Bumps              Array[BumpResult] `json:"bumps"`
	ConsumedChangesets Array[string]     `json:"consumedChangesets"`
	Changelog          Optional[string]  `json:"changelog,omitzero"`
}

// LintCommandResult is the aggregate result of the lint command.
type LintCommandResult struct {
	Success      bool              `json:"success"`
	Results      Array[LintResult] `json:"results"`
	ErrorCount   int               `json:"errorCount"`
	WarningCount int               `json:"warningCount"`
}

// BreakingCommandResult is the aggregate result of the breaking command.
type BreakingCommandResult struct {
	HasBreaking   bool              `json:"hasBreaking"`
	Results       Array[DiffResult] `json:"results"`
	SuggestedBump SuggestedBump     `json:"suggestedBump"`
}

// ChangesetCommandResult is the result of the changeset command.
type ChangesetCommandResult struct {
	Created  bool             `json:"created"`
	Path     Optional[string] `json:"path,omitzero"`
	Filename Optional[string] `json:"filename,omitzero"`
	Bumps    Object[BumpType] `json:"bumps"`
}

// PendingBump describes a predicted version increment for a contract.
type PendingBump struct {
	Current  string   `json:"current"`
	Next     string   `json:"next"`
	BumpType BumpType `json:"bumpType"`
}

// StatusCommandResult reports versions, pending changesets and spec changes.
type StatusCommandResult struct {
	Versions              Object[string]      `json:"versions"`
	PendingChangesets     Array[string]       `json:"pendingChangesets"`
	PendingBumps          Object[PendingBump] `json:"pendingBumps"`
	HasUncommittedChanges bool                `json:"hasUncommittedChanges"`
}

// PreReleaseState is the persisted .contractual/pre.json. EnteredAt is the
// original ISO 8601 timestamp string.
type PreReleaseState struct {
	Tag             string         `json:"tag"`
	EnteredAt       string         `json:"enteredAt"`
	InitialVersions Object[string] `json:"initialVersions"`
}
