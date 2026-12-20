// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/contractual-dev/contractual/native/packages/changesets"
	"github.com/contractual-dev/contractual/native/packages/cli/core"
)

// Changeset auto-generates a changeset containing the classified changes for
// all contracts that differ from their snapshots.
func (r Runtime) Changeset() int {
	cfg, err := r.loadGovernanceConfigWithSpinner()
	if err != nil {
		return 1
	}

	out := r.Output
	spinner := out.StartSpinner("Detecting changes...")
	diff, err := core.DiffContracts(cfg, core.DiffOptions{})
	if err != nil {
		spinner.Fail("Failed to detect changes")
		out.Errorln(out.Red("Error:"), err.Error())
		return 1
	}
	if len(diff.Results) == 0 {
		spinner.Succeed("No changes detected")
		out.Println(out.Gray("No changeset created."))
		return 0
	}

	spinner.Succeed(fmt.Sprintf("Detected changes in %d contract(s)", len(diff.Results)))
	content := changesets.CreateChangeset(diff.Results).Content
	dir := filepath.Join(diff.ContractualDir, changesets.ChangesetsDir)
	path, err := writeChangeset(dir, content)
	if err != nil {
		spinner.Fail("Failed to detect changes")
		out.Errorln(out.Red("Error:"), err.Error())
		return 1
	}

	out.Println()
	out.Println(out.Green("Created changeset:"), out.Cyan(path))
	out.Println()
	out.Println(out.Gray("You can edit this file to add more details about the changes."))
	out.Println(out.Gray("Run `contractual version` to consume changesets and bump versions."))
	return 0
}

func writeChangeset(dir, content string) (string, error) {
	existing, err := changesets.ReadChangesets(dir)
	if err != nil {
		return "", err
	}
	names := make([]string, 0, len(existing))
	for _, entry := range existing {
		names = append(names, strings.TrimSuffix(entry.Filename, ".md"))
	}

	// Stage the content before publishing it so another changeset command can
	// never see an incomplete file. Link fails if the chosen name is taken.
	stagingDir, err := os.MkdirTemp(dir, ".changeset-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stagingDir)
	staged := filepath.Join(stagingDir, "content")
	if err := os.WriteFile(staged, []byte(content), 0666); err != nil {
		return "", err
	}
	for {
		name := changesets.GenerateUniqueChangesetName(names)
		path := filepath.Join(dir, name+".md")
		err := os.Link(staged, path)
		if errors.Is(err, os.ErrExist) {
			names = append(names, name)
			continue
		}
		if err != nil {
			return "", err
		}
		return path, nil
	}
}
