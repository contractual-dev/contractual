// SPDX-License-Identifier: Apache-2.0

// Package git reads exact revisions of a local repository.
package git

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"

	"github.com/contractual-dev/contractual/internal/releases"
)

var ErrShallowHistory = errors.New("incomplete approval history: run git fetch --unshallow and retry")

var objectID = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

const releasePath = ".contractual/release.json"

// LocalEnv keeps registry and workflow credentials out of child processes
// that only need to inspect local Git objects.
func LocalEnv(cmd *exec.Cmd) []string {
	env := cmd.Environ()
	clean := env[:0]
	for _, entry := range env {
		key, _, _ := strings.Cut(entry, "=")
		switch strings.ToUpper(key) {
		case "NODE_AUTH_TOKEN", "NPM_TOKEN", "GITHUB_TOKEN", "GH_TOKEN":
			continue
		}
		clean = append(clean, entry)
	}
	return append(clean, "GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL=")
}

// ReleaseHistory requires the caller to supply the full commit of the trusted
// branch independently of the feature checkout. It never consults tags or HEAD.
func ReleaseHistory(ctx context.Context, dir, trustedTip, producer string) ([]releases.Approval, error) {
	if !objectID.MatchString(trustedTip) {
		return nil, errors.New("expected the full authorized branch commit")
	}
	read := func(args ...string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, "git", append([]string{"--no-replace-objects"}, args...)...)
		cmd.Dir = dir
		cmd.Env = LocalEnv(cmd)
		data, err := cmd.Output()
		if err != nil {
			return nil, fmt.Errorf("git %s: cannot read local approval history: %w", args[0], err)
		}
		return data, nil
	}
	shallow, err := read("rev-parse", "--is-shallow-repository")
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(string(shallow)) != "false" {
		return nil, ErrShallowHistory
	}

	// Restrict both traversal and merge diffs to the first parent. The
	// proposal may already exist on a merge's second parent. Read only
	// edited blobs, even when the branch has many unrelated commits.
	log, err := read("log", "--first-parent", "--diff-merges=first-parent", "--reverse",
		"--format=%H %P", "--raw", "--no-abbrev", "--no-renames", "--no-relative",
		"--no-color", "--no-notes", "--no-show-signature", "--no-ext-diff",
		trustedTip, "--", ":(top,literal)"+releasePath)
	if err != nil {
		return nil, err
	}
	var changes []releases.Change
	var commit string
	for line := range strings.Lines(string(log)) {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if !strings.HasPrefix(fields[0], ":") {
			if commit != "" || len(fields) < 2 || !objectID.MatchString(fields[0]) || !objectID.MatchString(fields[1]) {
				return nil, errors.New("cannot establish approval commit and first parent")
			}
			commit = fields[0]
			continue
		}
		// Raw diff fields: old mode, new mode, old ID, new ID, status, path.
		if commit == "" || len(fields) != 6 || fields[5] != releasePath || !objectID.MatchString(fields[3]) {
			return nil, errors.New("unexpected release history entry")
		}
		if fields[1] != "100644" && fields[1] != "100755" {
			return nil, fmt.Errorf("missing or non-regular %s at %s", releasePath, commit)
		}
		record, err := read("cat-file", "blob", fields[3])
		if err != nil {
			return nil, err
		}
		changes = append(changes, releases.Change{Commit: commit, Record: record})
		commit = ""
	}
	if commit != "" {
		return nil, errors.New("incomplete release history entry")
	}
	return releases.History(producer, changes)
}
