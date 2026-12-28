// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing/fstest"

	"github.com/contractual-dev/contractual/internal/adapters/git"
	"github.com/contractual-dev/contractual/internal/workspace"
	"go.yaml.in/yaml/v3"
)

// Add only the bindings selected in this invocation. YAML nodes retain the
// user's key order, comments, release policy and existing service data.
func mappingValue(n *yaml.Node, key string, kind yaml.Kind) *yaml.Node {
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}
	if kind == 0 {
		return nil
	}
	value := &yaml.Node{Kind: kind}
	n.Content = append(n.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, value)
	return value
}

func configEdit(root *os.Root, contracts []registration) (workspace.Edit, error) {
	edit := workspace.Edit{Path: "contractual.yaml"}
	var config yaml.Node
	for _, file := range []string{"contractual.yaml", "contractual.yml"} {
		data, err := root.ReadFile(file)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return edit, err
		}
		if edit.Before != nil {
			return edit, errors.New("both contractual.yaml and contractual.yml exist. Keep one project configuration")
		}
		edit.Path, edit.Before = file, data
		if err := yaml.Unmarshal(data, &config); err != nil {
			return edit, err
		}
	}
	if len(config.Content) == 0 {
		config.Content = []*yaml.Node{{Kind: yaml.MappingNode}}
	}
	cfg := config.Content[0]
	if cfg.Kind != yaml.MappingNode {
		return edit, errors.New("expected project configuration mapping")
	}
	for _, c := range contracts {
		if c.Source != "" {
			settings := mappingValue(cfg, "contracts", yaml.MappingNode)
			if settings.Kind != yaml.MappingNode || mappingValue(settings, c.Name, 0) != nil {
				return edit, fmt.Errorf("cannot replace existing settings for %s", c.Name)
			}
			entry := mappingValue(settings, c.Name, yaml.MappingNode)
			if err := entry.Encode(map[string]string{"source": c.Source}); err != nil {
				return edit, err
			}
		}
		if c.Provider == "" {
			continue
		}
		services := mappingValue(cfg, "services", yaml.SequenceNode)
		if services.Kind != yaml.SequenceNode {
			return edit, errors.New("expected services list")
		}
		var provider *yaml.Node
		for _, s := range services.Content {
			if s.Kind != yaml.MappingNode {
				return edit, errors.New("expected a service mapping")
			}
			if name := mappingValue(s, "name", 0); name != nil && name.Value == c.Provider {
				provider = s
				break
			}
		}
		if provider == nil {
			provider = &yaml.Node{Kind: yaml.MappingNode}
			if err := mappingValue(provider, "name", yaml.ScalarNode).Encode(c.Provider); err != nil {
				return edit, err
			}
			services.Content = append(services.Content, provider)
		}
		refs := mappingValue(provider, "provides", yaml.SequenceNode)
		if refs.Kind != yaml.SequenceNode {
			return edit, errors.New("expected provides list")
		}
		if !slices.ContainsFunc(refs.Content, func(n *yaml.Node) bool { return n.Value == c.Name }) {
			refs.Content = append(refs.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: c.Name})
		}
	}
	var data bytes.Buffer
	out := yaml.NewEncoder(&data)
	out.SetIndent(2)
	if err := out.Encode(cfg); err != nil {
		return edit, err
	}
	if err := out.Close(); err != nil {
		return edit, err
	}
	edit.After = data.Bytes()
	return edit, nil
}

// Never copy an arbitrary remote URL or any credentials into a manifest.
var githubOrigin = regexp.MustCompile(`^(?:https://github\.com/|git@github\.com:|ssh://git@github\.com/)([a-zA-Z0-9_.-]+/[a-zA-Z0-9_.-]+)$`)

func githubRepository(dir string) string {
	cmd := exec.Command("git", "config", "--local", "--get", "remote.origin.url")
	cmd.Dir = dir
	raw, err := cmd.Output()
	if err != nil {
		return ""
	}
	m := githubOrigin.FindStringSubmatch(strings.TrimSuffix(strings.TrimSpace(string(raw)), ".git"))
	if m == nil {
		return ""
	}
	return "git+https://github.com/" + m[1] + ".git"
}

func metadata(file string, values map[string]string) workspace.Edit {
	data, _ := json.MarshalIndent(values, "", "  ")
	return workspace.Edit{Path: file, After: append(data, '\n')}
}

func registrationEdits(root *os.Root, contracts []registration) ([]workspace.Edit, error) {
	var edits []workspace.Edit
	if slices.ContainsFunc(contracts, func(c registration) bool { return c.Source != "" || c.Provider != "" }) {
		cfg, err := configEdit(root, contracts)
		if err != nil {
			return nil, err
		}
		edits = append(edits, cfg)
	}
	for _, c := range contracts {
		dir := path.Join(".contractual/contracts", c.Name)
		edits = append(edits, metadata(dir+"/version.json", map[string]string{"version": c.Version}))
		if c.PackageName != "" {
			manifest := map[string]string{"name": c.PackageName, "version": c.Version}
			if url := githubRepository(root.Name()); url != "" {
				manifest["repository"] = url
			}
			edits = append(edits, metadata(dir+"/package.json", manifest))
		}
		edits = append(edits, workspace.InitialIntent(c.Name, c.Version))
	}
	if err := validateRegistration(root, edits); err != nil {
		return nil, err
	}
	return edits, nil
}

// Inspect the proposed metadata against the real source tree before making
// directories. Keep the user's originals on disk even during a dry run.
type setupFS struct {
	fs.FS
	changes  fstest.MapFS
	gitFiles map[string]bool
}

// A tracked file remains available even when a later rule ignores its path.
// Ask Git for the index and non-ignored untracked files together so nested
// ignore rules, negations and linked worktrees follow the user's Git setup.
func setupView(root *os.Root) (setupFS, error) {
	view := setupFS{FS: root.FS(), changes: fstest.MapFS{}}
	dir, err := filepath.Abs(root.Name())
	if err != nil {
		return view, err
	}
	for {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			break
		} else if !errors.Is(err, fs.ErrNotExist) {
			return view, err
		}
		if filepath.Dir(dir) == dir {
			return view, nil
		}
		dir = filepath.Dir(dir)
	}
	cmd := exec.Command("git", "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--", ".")
	cmd.Dir = root.Name()
	cmd.Env = git.LocalEnv(cmd)
	data, err := cmd.Output()
	if err != nil {
		return view, fmt.Errorf("cannot check Git ignore rules: %w", err)
	}
	view.gitFiles = map[string]bool{}
	for file := range bytes.SplitSeq(data, []byte{0}) {
		view.gitFiles[string(file)] = true
	}
	return view, nil
}

var errIgnoredSource = errors.New("Git ignores this untracked file. Move the generated input or update the ignore rules, then add and commit the source and its references")

// Proposed files do not yet appear in ls-files. Check the same Git rules
// before creating a configuration or changeset that a clone would lack.
func checkSetupOutputs(dir string, edits []workspace.Edit) error {
	var paths bytes.Buffer
	for _, edit := range edits {
		paths.WriteString(edit.Path)
		paths.WriteByte(0)
	}
	cmd := exec.Command("git", "check-ignore", "-z", "--stdin")
	cmd.Dir, cmd.Stdin = dir, &paths
	cmd.Env = git.LocalEnv(cmd)
	ignored, err := cmd.Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return nil // No matching ignore rule.
	}
	if err != nil {
		return fmt.Errorf("cannot check Git ignore rules for setup outputs: %w", err)
	}
	first, _, _ := bytes.Cut(ignored, []byte{0})
	return fmt.Errorf("Git ignores %s. Update the ignore rules to commit the registration files", first)
}

func (s setupFS) Open(file string) (fs.File, error) {
	if _, ok := s.changes[file]; ok {
		return s.changes.Open(file)
	}
	if s.gitFiles != nil && !s.gitFiles[file] {
		return nil, fmt.Errorf("%s: %w", file, errIgnoredSource)
	}
	return s.FS.Open(file)
}
func (s setupFS) Lstat(file string) (fs.FileInfo, error) {
	info, err := fs.Lstat(s.FS, file)
	if errors.Is(err, fs.ErrNotExist) {
		return fs.Lstat(s.changes, file)
	}
	return info, err
}
func (s setupFS) ReadLink(file string) (string, error) { return fs.ReadLink(s.FS, file) }
func (s setupFS) ReadDir(dir string) ([]fs.DirEntry, error) {
	current, err := fs.ReadDir(s.FS, dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	added, e := fs.ReadDir(s.changes, dir)
	if errors.Is(e, fs.ErrNotExist) {
		return current, err
	}
	if e != nil {
		return nil, e
	}
	for _, a := range added {
		if !slices.ContainsFunc(current, func(c fs.DirEntry) bool { return c.Name() == a.Name() }) {
			current = append(current, a)
		}
	}
	slices.SortFunc(current, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return current, nil
}

func validateRegistration(root *os.Root, edits []workspace.Edit) error {
	if err := checkSetupDirectories(root); err != nil {
		return err
	}
	view, err := setupView(root)
	if err != nil {
		return err
	}
	if view.gitFiles != nil {
		if err := checkSetupOutputs(root.Name(), edits); err != nil {
			return err
		}
	}
	for _, e := range edits {
		if e.Before == nil {
			if _, err := root.Lstat(e.Path); err == nil {
				return fmt.Errorf("%s already exists", e.Path)
			} else if !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
		view.changes[e.Path] = &fstest.MapFile{Data: e.After}
	}
	project, problem := workspace.Inspect(view)
	if problem != nil {
		return problem
	}
	seen := map[string]bool{}
	for _, c := range project.Contracts {
		// Inspect already follows in-place sources. With --name alone,
		// the entrypoint and its references live under the contract.
		dir := path.Join(".contractual/contracts", c.Name)
		if c.Source == "" && view.gitFiles != nil && view.changes[dir+"/version.json"] != nil {
			files, err := fs.Sub(view, dir)
			if err != nil {
				return err
			}
			if _, err := workspace.ReadSource(files, c.Entrypoint); err != nil {
				return fmt.Errorf("%s: %w", dir, err)
			}
		}
		if c.PackageName != "" && seen[c.PackageName] {
			return fmt.Errorf("package %q is already registered", c.PackageName)
		}
		seen[c.PackageName] = true
	}
	return nil
}

func applyRegistration(root *os.Root, edits []workspace.Edit) (err error) {
	if err = validateRegistration(root, edits); err != nil {
		return err
	}
	var created []string
	defer func() {
		if err != nil {
			for _, dir := range slices.Backward(created) {
				err = errors.Join(err, root.Remove(dir))
			}
		}
	}()
	for _, edit := range edits {
		dir := ""
		for _, part := range strings.Split(path.Dir(edit.Path), "/") {
			dir = path.Join(dir, part)
			info, issue := root.Lstat(dir)
			if errors.Is(issue, fs.ErrNotExist) {
				if err := root.Mkdir(dir, 0755); err != nil {
					return err
				}
				created = append(created, dir)
			} else if issue != nil {
				return issue
			} else if !info.IsDir() {
				return fmt.Errorf("expected a directory without links at %s", dir)
			}
		}
	}
	return workspace.ApplyEdits(root, edits)
}
