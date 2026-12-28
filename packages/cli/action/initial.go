// SPDX-License-Identifier: Apache-2.0

package action

import (
	"errors"
	"path"
	"strings"

	"github.com/contractual-dev/contractual/internal/artifacts"
	"github.com/contractual-dev/contractual/internal/workspace"
)

// A registration is a standalone request for the selected version. Never
// let the aggregate bump calculation collapse a registration and a bump.
func (w *revisionWorkspace) registration(name string) (string, error) {
	var summary string
	count := 0
	for _, file := range w.intents {
		if bump, ok := file.Bumps[name]; ok {
			count++
			if bump == workspace.Initial {
				summary = file.Body
			}
		}
	}
	if summary != "" && count != 1 {
		return "", errors.New("initial registration cannot be combined with another changeset for the same contract")
	}
	return summary, nil
}

// A first-parent registration must add the version and the intent together.
// Once landed, subsequent unrelated pushes can refresh the Version Contracts
// PR. They cannot reassign its source, change the original version or payload,
// or promote an older, unapproved directory by adding an intent later.
func (repo gitRepo) registrationOrigin(tip string, c workspace.Contract) (string, error) {
	registration := workspace.InitialIntent(c.Name, c.Version)
	version := path.Join(".contractual/contracts", c.Name, "version.json")
	raw, err := repo.read("log", "--first-parent", "--diff-merges=first-parent", "--no-patch", "--no-renames",
		"--no-show-signature", "--no-notes", "-2", "--format=%H", tip, "--", version, registration.Path)
	commits := strings.Fields(string(raw))
	if err != nil || len(commits) > 1 || len(commits) == 1 && !fullSHA.MatchString(commits[0]) {
		return "", errors.New("cannot establish an unmodified first registration")
	}
	if len(commits) == 0 {
		return "", nil
	}
	return commits[0], nil
}

func (w *revisionWorkspace) registrationDigest(c workspace.Contract) (string, error) {
	if _, err := comparisonDocument(w, c); err != nil {
		return "", err
	}
	payload, err := w.payload(c)
	if err != nil {
		return "", err
	}
	return artifacts.ReviewedDigest(payload)
}

func (w *revisionWorkspace) matchesRegistration(c workspace.Contract, summary, digest string) bool {
	if w == nil {
		return false
	}
	old, found := w.contract(c.Name)
	body, err := w.registration(c.Name)
	if !found || old != c || err != nil || body != summary {
		return false
	}
	actual, err := w.registrationDigest(old)
	return err == nil && actual == digest
}
