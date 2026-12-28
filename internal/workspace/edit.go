// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/contractual-dev/contractual/packages/changesets"
	"github.com/contractual-dev/contractual/packages/types"
)

// CheckRemoval protects pending review intent and local service references.
// Historical approvals and installed packages are independent of discovery.
func CheckRemoval(project Project, pending []types.ChangesetFile, name string) error {
	if !slices.ContainsFunc(project.Contracts, func(c Contract) bool { return c.Name == name }) {
		return fmt.Errorf("unknown contract %q", name)
	}
	for _, f := range pending {
		if _, ok := f.Bumps[name]; ok {
			return fmt.Errorf("%s is referenced by changeset %s", name, f.Filename)
		}
	}
	for _, svc := range project.Services {
		if slices.Contains(svc.Provides, name) || slices.Contains(svc.Consumes, name) {
			return fmt.Errorf("%s is referenced by service %q", name, svc.Name)
		}
	}
	return nil
}

const intentDir = ".contractual/changesets"

// ReadPending captures the reviewed bytes as well as the parsed changesets so
// that a concurrent amendment will never be consumed based on a stale preview.
func ReadPending(root fs.FS) ([]types.ChangesetFile, map[string][]byte, error) {
	files := map[string][]byte{}
	info, err := fs.Lstat(root, intentDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, files, nil
	}
	if err != nil {
		return nil, nil, err
	}
	if !info.IsDir() {
		return nil, nil, errors.New("expected a directory at " + intentDir)
	}
	entries, err := fs.ReadDir(root, intentDir)
	if err != nil {
		return nil, nil, err
	}
	var pending []types.ChangesetFile
	budget := int64(8 << 20)
	for _, entry := range entries {
		filename := entry.Name()
		if !strings.HasSuffix(filename, ".md") {
			continue
		}
		location := path.Join(intentDir, filename)
		meta, err := entry.Info()
		if err != nil {
			return nil, nil, err
		}
		if len(pending) >= 1024 || meta.Size() > 1<<20 || meta.Size() > budget {
			return nil, nil, fmt.Errorf("changeset input exceeds workspace limits at %s", location)
		}
		budget -= meta.Size()
		data, err := regularFile(root, location)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", location, err)
		}
		parsed, err := ParsePending(location, data)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", location, err)
		}
		pending = append(pending, parsed)
		files[location] = data
	}
	return pending, files, nil
}

func CreateIntent(root *os.Root, name, bump, message string) (string, error) {
	if !types.IsBumpType(bump) || strings.TrimSpace(message) == "" {
		return "", errors.New("supply --bump major, minor or patch and a nonempty --message")
	}
	project, issue := Inspect(root.FS())
	if issue != nil {
		return "", issue
	}
	if !slices.ContainsFunc(project.Contracts, func(c Contract) bool { return c.Name == name }) {
		return "", fmt.Errorf("unknown contract %q", name)
	}
	pending, previous, err := ReadPending(root.FS())
	if err != nil {
		return "", err
	}
	for _, intent := range pending {
		if intent.Bumps[name] == Initial {
			return "", fmt.Errorf("complete the initial approval of %s before requesting a version bump", name)
		}
	}
	var names []string
	for filename := range previous {
		names = append(names, strings.TrimSuffix(path.Base(filename), ".md"))
	}
	location := path.Join(intentDir, changesets.GenerateUniqueChangesetName(names)+".md")
	data := []byte(fmt.Sprintf("---\n%q: %s\n---\n%s\n", name, bump, strings.TrimSpace(message)))
	if err := root.MkdirAll(intentDir, 0755); err != nil {
		return "", err
	}
	return location, ApplyEdits(root, []Edit{{Path: location, After: data}})
}

func EnablePackage(root *os.Root, name, packageName string) error {
	if !ValidPackageName(packageName) {
		return errors.New("provide a scoped npm package name with --package-name")
	}
	project, issue := Inspect(root.FS())
	if issue != nil {
		return issue
	}
	var version string
	for _, c := range project.Contracts {
		if c.PackageName == packageName {
			return fmt.Errorf("package %q already belongs to %s", packageName, c.Name)
		}
		if c.Name == name {
			version = c.Version
		}
	}
	if version == "" {
		return fmt.Errorf("unknown contract %q", name)
	}
	dir, err := root.OpenRoot(path.Join(contractsDir, name))
	if err != nil {
		return err
	}
	defer dir.Close()
	return createMetadata(dir, "package.json", map[string]string{"name": packageName, "version": version})
}

func MoveOut(root *os.Root, name, dest string) error {
	project, issue := Inspect(root.FS())
	if issue != nil {
		return issue
	}
	pending, _, err := ReadPending(root.FS())
	if err != nil {
		return err
	}
	if err := CheckRemoval(project, pending, name); err != nil {
		return err
	}
	if dest == "" {
		dest = name
	}
	dest = strings.TrimRight(dest, "/")
	if !fs.ValidPath(dest) || dest == "." || strings.ContainsAny(dest, "\\:") {
		return fmt.Errorf("invalid repository-relative destination for %s", name)
	}
	current := ""
	for _, part := range strings.Split(dest, "/") {
		if strings.EqualFold(part, ".git") || strings.EqualFold(part, ".contractual") {
			return fmt.Errorf("choose a destination outside metadata directories for %s", name)
		}
		current = path.Join(current, part)
		info, err := root.Lstat(current)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if current == dest || !info.IsDir() {
			return fmt.Errorf("destination %s already exists or conflicts with %s", dest, name)
		}
	}
	if err := root.MkdirAll(path.Dir(dest), 0755); err != nil {
		return err
	}
	dir := path.Join(contractsDir, name)
	for _, contract := range project.Contracts {
		if contract.Name == name && contract.Source != "" {
			edit, err := detachSource(root.FS(), contract)
			if err != nil {
				return err
			}
			if err = edit.apply(root); err != nil {
				return err
			}
			if err = root.Rename(dir, dest); err != nil {
				rollback := Edit{Path: edit.Path, Before: edit.After, After: edit.Before}
				return errors.Join(err, rollback.apply(root))
			}
			return nil
		}
	}
	return root.Rename(dir, dest)
}

// PlanSyncAll validates every target before any repair takes place.
func PlanSyncAll(root fs.FS) ([]FieldEdit, error) {
	project, overrides, issue := layout(root)
	if issue != nil {
		return nil, issue
	}
	var edits []FieldEdit
	for _, c := range project.Contracts {
		_, changes, issue := discover(root, c.Name, overrides[c.Name])
		if issue != nil {
			return nil, issue
		}
		edits = append(edits, changes...)
	}
	return edits, nil
}

// Edit uses nil for absence. Replacements and removals require the exact
// original content. Creates must never overwrite an existing file.
type Edit struct {
	Path          string
	Before, After []byte
}

func (e Edit) check(root *os.Root) error {
	data, err := regularFile(root.FS(), e.Path)
	if e.Before == nil && errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if e.Before == nil || !bytes.Equal(data, e.Before) {
		return fmt.Errorf("file changed while planning: %s", e.Path)
	}
	return nil
}

func (e Edit) apply(root *os.Root) error {
	if err := e.check(root); err != nil {
		return err
	}
	if e.After == nil {
		return root.Remove(e.Path)
	}
	mode := fs.FileMode(0644)
	name := e.Path
	if e.Before != nil {
		info, err := root.Lstat(e.Path)
		if err != nil {
			return err
		}
		mode = info.Mode().Perm()
		name += "." + changesets.GenerateChangesetName() + ".tmp"
	}
	file, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	_, err = file.Write(e.After)
	err = errors.Join(err, file.Close())
	if err == nil && e.Before != nil {
		if err = e.check(root); err == nil {
			err = root.Rename(name, e.Path)
		}
	}
	if err != nil {
		return errors.Join(err, root.Remove(name))
	}
	return nil
}

// ApplyEdits preflights the entire set and rolls back completed edits if
// any write fails. This provides process-level rollback, not crash recovery.
func ApplyEdits(root *os.Root, edits []Edit) error {
	for _, edit := range edits {
		if err := edit.check(root); err != nil {
			return err
		}
	}
	for i, edit := range edits {
		if err := edit.apply(root); err != nil {
			for j := i - 1; j >= 0; j-- {
				prior := edits[j]
				err = errors.Join(err, (Edit{Path: prior.Path, Before: prior.After, After: prior.Before}).apply(root))
			}
			return err
		}
	}
	return nil
}
