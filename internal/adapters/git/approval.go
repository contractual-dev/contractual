// SPDX-License-Identifier: Apache-2.0

package git

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/contractual-dev/contractual/internal/releases"
	"github.com/contractual-dev/contractual/internal/workspace"
	"go.yaml.in/yaml/v3"
)

type Policy struct {
	Release struct {
		Branch string `yaml:"branch"`
		Tag    *bool  `yaml:"tag"`
		Github bool   `yaml:"github"`
	} `yaml:"release"`
	Contracts map[string]struct {
		Documentation map[string]string `yaml:"documentation"`
		Source        string            `yaml:"source"`
	} `yaml:"contracts"`
}

type History struct {
	Dir, Branch, Producer string
	Approvals             []releases.Approval
}

func (h History) read(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"--no-replace-objects"}, args...)...)
	cmd.Dir = h.Dir
	cmd.Env = LocalEnv(cmd)
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("cannot read Git %s", args[0])
	}
	return out, nil
}

func (h History) value(ctx context.Context, args ...string) string {
	out, _ := h.read(ctx, args...)
	return strings.TrimSpace(string(out))
}

func (h History) PolicyAt(ctx context.Context, sha string) (Policy, error) {
	var cfg Policy
	if !objectID.MatchString(sha) {
		return cfg, errors.New("invalid configuration revision")
	}
	list, err := h.read(ctx, "ls-tree", "--full-tree", sha, "--", "contractual.yaml", "contractual.yml")
	if err != nil {
		return cfg, err
	}
	if len(list) == 0 {
		return cfg, nil
	}
	fields := strings.Fields(string(list))
	if len(fields) != 4 || fields[0] != "100644" || fields[1] != "blob" || !objectID.MatchString(fields[2]) {
		return cfg, errors.New("ambiguous or unsafe release configuration")
	}
	raw, err := h.read(ctx, "cat-file", "blob", fields[2])
	if err != nil || len(raw) > 1<<20 || yaml.Unmarshal(raw, &cfg) != nil {
		return cfg, errors.New("invalid release configuration")
	}
	return cfg, nil
}

var githubRemote = regexp.MustCompile(`^(?:git@github\.com:|https://github\.com/|ssh://git@github\.com/)([a-zA-Z0-9_.-]+/[a-zA-Z0-9_.-]+)$`)

// OpenHistory anchors lookup in origin's default branch or a branch named by
// its committed policy. A feature branch's worktree cannot designate itself.
func OpenHistory(ctx context.Context, dir string) (History, error) {
	h := History{Dir: dir}
	if h.value(ctx, "rev-parse", "--is-shallow-repository") != "false" {
		return h, ErrShallowHistory
	}
	remote := h.value(ctx, "remote", "get-url", "origin")
	switch {
	case strings.HasPrefix(remote, "file://"):
		u, err := url.Parse(remote)
		if err != nil || u.Host != "" || u.User != nil || !filepath.IsAbs(u.Path) {
			return h, errors.New("invalid local origin")
		}
		h.Producer = filepath.Clean(u.Path)
	case filepath.IsAbs(remote):
		h.Producer = filepath.Clean(remote)
	default:
		m := githubRemote.FindStringSubmatch(remote)
		if m == nil {
			return h, errors.New("a trusted origin is required")
		}
		h.Producer = strings.TrimSuffix(m[1], ".git")
	}
	const refs = "refs/remotes/origin/"
	h.Branch = strings.TrimPrefix(h.value(ctx, "symbolic-ref", "-q", refs+"HEAD"), refs)
	if h.Branch == "" {
		// A repository created locally may lack the origin/HEAD symref.
		for _, branch := range []string{"main", "master"} {
			if h.value(ctx, "rev-parse", "--verify", refs+branch) != "" {
				if h.Branch != "" {
					return h, errors.New("ambiguous origin default branch")
				}
				h.Branch = branch
			}
		}
	}
	if h.Branch == "" {
		return h, errors.New("cannot determine origin default branch, run git fetch origin")
	}
	tip := h.value(ctx, "rev-parse", "--verify", refs+h.Branch+"^{commit}")
	cfg, err := h.PolicyAt(ctx, tip)
	if err != nil {
		return h, err
	}
	if name := cfg.Release.Branch; name != "" && name != h.Branch {
		if h.value(ctx, "check-ref-format", "--branch", name) != name {
			return h, errors.New("invalid release branch")
		}
		h.Branch = name
		tip = h.value(ctx, "rev-parse", "--verify", refs+name+"^{commit}")
	}
	// The declared producer can differ on an imported bundle. Resolve display
	// collisions first, then reject any mismatched producer before exposing data.
	declared := h.Producer
	if record, err := h.read(ctx, "cat-file", "blob", tip+":"+releasePath); err == nil {
		var rec struct{ Producer string }
		if json.Unmarshal(record, &rec) == nil && rec.Producer != "" {
			declared = rec.Producer
		}
	}
	h.Approvals, err = ReleaseHistory(ctx, dir, tip, declared)
	return h, err
}

func (h History) Record(ctx context.Context, a releases.Approval) ([]byte, error) {
	if a.Producer != h.Producer || !objectID.MatchString(a.Commit) {
		return nil, errors.New("approval producer mismatch")
	}
	return h.read(ctx, "cat-file", "blob", a.Commit+":"+releasePath)
}

// VerifyTag compares the remote authority for local origins. For hosted
// providers lookup stays offline, relying on the caller's fetched tag refs.
func (h History) VerifyTag(ctx context.Context, a releases.Approval) error {
	id := a.Commit[:7] + "-" + a.Words
	args := []string{"rev-parse", "--verify", "refs/tags/" + id + "^{commit}"}
	if filepath.IsAbs(h.Producer) {
		args = append([]string{"--git-dir=" + h.Producer}, args...)
	}
	tag := h.value(ctx, args...)
	if tag == "" {
		return fmt.Errorf("missing required tag for release %s", id)
	}
	if tag != a.Commit {
		return fmt.Errorf("tag conflict for release %s", id)
	}
	return nil
}

// SourceAt reads only the selected document and its reachable schema files
// at an immutable commit. Never let Git resolve a path through a symlink,
// a submodule, a checkout filter or a replacement object.
func (h History) SourceAt(ctx context.Context, sha, entry string) (workspace.Source, error) {
	if !objectID.MatchString(sha) {
		return workspace.Source{}, errors.New("invalid source revision")
	}
	return workspace.LoadSource(entry, func(file string) ([]byte, error) {
		row, err := h.read(ctx, "ls-tree", "--full-tree", "-lz", sha, "--", file)
		if err != nil {
			return nil, err
		}
		header, actual, ok := strings.Cut(string(row), "\t")
		fields := strings.Fields(header)
		if !ok || actual != file+"\x00" || len(fields) != 4 || (fields[0] != "100644" && fields[0] != "100755") || fields[1] != "blob" || !objectID.MatchString(fields[2]) {
			return nil, errors.New("expected one regular Git blob")
		}
		size, err := strconv.Atoi(fields[3])
		if err != nil || size < 0 || size > 8<<20 {
			return nil, errors.New("schema exceeds size limit")
		}
		data, err := h.read(ctx, "cat-file", "blob", fields[2])
		if err != nil || len(data) != size {
			return nil, errors.New("cannot read contract source")
		}
		return data, nil
	})
}

// ContractFiles uses only Git blobs from the immutable approval. Never follow
// symlinks, consult the current index or run checkout filters.
func (h History) ContractFiles(ctx context.Context, sha, name string) (map[string]string, error) {
	if !objectID.MatchString(sha) || !fs.ValidPath(name) || strings.ContainsAny(name, "/\\:*?[") {
		return nil, errors.New("invalid requested contract")
	}
	prefix := ".contractual/contracts/" + name + "/"
	tree, err := h.read(ctx, "ls-tree", "--full-tree", "-rlz", sha, "--", prefix)
	if err != nil {
		return nil, err
	}
	files := map[string]string{}
	budget := 64 << 20
	for item := range bytes.SplitSeq(tree, []byte{0}) {
		if len(item) == 0 {
			continue
		}
		head, file, _ := strings.Cut(string(item), "\t")
		fields := strings.Fields(head)
		rel, ok := strings.CutPrefix(file, prefix)
		if !ok || !fs.ValidPath(rel) || len(fields) != 4 || fields[1] != "blob" || !objectID.MatchString(fields[2]) || (fields[0] != "100644" && fields[0] != "100755") {
			return nil, errors.New("unexpected link or unsafe Git object")
		}
		size, err := strconv.Atoi(fields[3])
		if err != nil || size < 0 || size > budget || len(files) >= 4096 {
			return nil, errors.New("contract size limit exceeded")
		}
		budget -= size
		data, err := h.read(ctx, "cat-file", "blob", fields[2])
		if err != nil || len(data) != size {
			return nil, errors.New("cannot read approved file")
		}
		files[rel] = string(data)
	}
	cfg, err := h.PolicyAt(ctx, sha)
	if err != nil {
		return nil, err
	}
	if entry := cfg.Contracts[name].Source; entry != "" {
		source, err := h.SourceAt(ctx, sha, entry)
		if err != nil {
			return nil, err
		}
		if err := source.Include(files); err != nil {
			return nil, err
		}
	}
	return files, nil
}
