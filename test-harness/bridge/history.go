// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// C19 installs the test bridge as "git" in its own disposable bin directory.
// Only the IDs in the first-parent log and the corresponding record lookups
// are virtual. The branch, trees, diffs, blobs and approval records are real.
func historyFixture(args []string) error {
	path, err := exec.LookPath(os.Args[0])
	if err != nil {
		return err
	}
	bin := filepath.Dir(path)
	ids, err := os.ReadFile(filepath.Join(bin, "introductions"))
	if err != nil {
		return err
	}
	commits := strings.Fields(string(ids))
	synthetic := [...]string{
		"a83f912111111111111111111111111111111111",
		"a83f912222222222222222222222222222222222",
	}
	if len(commits) < 1 || len(commits) > len(synthetic) {
		return fmt.Errorf("expected one or two fixture approvals")
	}

	const record = ".contractual/release.json"
	local := len(args) >= 2 && args[0] == "--no-replace-objects"
	for i, commit := range commits {
		if local && len(args) == 4 && args[1] == "cat-file" && args[2] == "blob" && args[3] == synthetic[i]+":"+record {
			args[3] = commit + ":" + record
		}
	}

	cmd := exec.Command(filepath.Join(bin, "git.native"), args...)
	cmd.Stdin, cmd.Stderr = os.Stdin, os.Stderr
	if !local || args[1] != "log" || args[len(args)-1] != ":(top,literal)"+record {
		cmd.Stdout = os.Stdout
		return cmd.Run()
	}
	data, err := cmd.Output()
	if err != nil {
		return err
	}
	for line := range strings.Lines(string(data)) {
		if !strings.HasPrefix(line, ":") {
			for i, commit := range commits {
				line = strings.ReplaceAll(line, commit, synthetic[i])
			}
		}
		if _, err := fmt.Print(line); err != nil {
			return err
		}
	}
	return nil
}
