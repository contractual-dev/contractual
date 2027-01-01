// SPDX-License-Identifier: Apache-2.0

package action

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/contractual-dev/contractual/internal/adapters/git"
	"github.com/contractual-dev/contractual/internal/artifacts"
	"github.com/contractual-dev/contractual/internal/releases"
)

// ReadApprovedFile treats commit as the caller's trusted first-parent tip.
// Only the introducing commit supplies bytes, even if the tip edits the source.
func ReadApprovedFile(dir, name, commit string) (string, error) {
	repo := gitRepo(dir)
	if !fullSHA.MatchString(commit) || repo.localCommit(commit) != commit {
		return "", errors.New("expected a full local Git commit ID")
	}
	producer, err := repo.producerIdentity()
	if err != nil {
		return "", err
	}
	history, err := git.ReleaseHistory(context.Background(), dir, commit, producer)
	if err != nil {
		return "", err
	}
	approval, ok := releases.Latest(history, name)
	if !ok {
		return "", errors.New("no approval for this contract at the supplied commit")
	}

	w := repo.workspaceAt(approval.Commit)
	if w == nil {
		return "", errors.New("cannot read approved workspace")
	}
	contract, ok := w.contract(name)
	if !ok || contract.Version != approval.Versions[name] {
		return "", errors.New("approved contract missing or version mismatch")
	}
	payload, err := w.payload(contract)
	if err != nil {
		return "", errors.New("cannot reconstruct approved contract")
	}
	digest, err := artifacts.ReviewedDigest(payload)
	if err != nil || digest == "" || digest != repo.approvedDigest(approval.Commit, name) {
		return "", errors.New("approved contract digest mismatch")
	}
	entry, ok := payload.Files[contract.Entrypoint]
	if !ok {
		return "", errors.New("approved entrypoint unavailable")
	}
	return entry.Data, nil
}

func (repo gitRepo) approvedDigest(commit, name string) string {
	data, ok := repo.blob(commit, releaseFile)
	var record struct {
		Contracts []struct{ Name, Digest string }
	}
	if !ok || json.Unmarshal(data, &record) != nil {
		return ""
	}
	for _, member := range record.Contracts {
		if member.Name == name {
			return member.Digest
		}
	}
	return ""
}
