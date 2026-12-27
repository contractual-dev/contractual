// SPDX-License-Identifier: Apache-2.0

package action

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/contractual-dev/contractual/internal/artifacts"
	"github.com/contractual-dev/contractual/internal/workspace"
	"github.com/contractual-dev/contractual/packages/governance/linters/jsonschema"
	"github.com/contractual-dev/contractual/packages/governance/linters/openapi"
	"github.com/contractual-dev/contractual/packages/types"
)

// SyncWorkspace uses the same exact scalar replacement as the Git proposal.
// A stale managed field is an input to repair, not an authority for versioning.
func SyncWorkspace(root *os.Root, name string) (int, error) {
	var fields []workspace.FieldEdit
	var err error
	if name == "" {
		fields, err = workspace.PlanSyncAll(root.FS())
	} else {
		fields, err = workspace.PlanSync(root.FS(), name)
	}
	if err != nil {
		return 0, err
	}
	var edits []workspace.Edit
	for _, field := range fields {
		original, err := root.ReadFile(field.Path)
		if err != nil {
			return 0, err
		}
		updated, err := versionEdit(original, field)
		if err != nil {
			return 0, err
		}
		edits = append(edits, workspace.Edit{Path: field.Path, Before: original, After: []byte(updated)})
	}
	return len(edits), workspace.ApplyEdits(root, edits)
}

// LintWorkspace resolves the entire local reference graph first, so a missing
// child points back to the field in its referring document. No URL is fetched.
func LintWorkspace(dir, name string) ([]types.LintResult, error) {
	w, err := workingContracts(dir)
	if err != nil {
		return nil, err
	}
	var results []types.LintResult
	for _, c := range w.contracts {
		if name != "" && c.Name != name {
			continue
		}
		prefix := path.Join(".contractual/contracts", c.Name) + "/"
		src := artifacts.Source{Type: c.Type, Entrypoint: c.Entrypoint, Files: map[string]string{}}
		for file, data := range w.files {
			if relative, ok := strings.CutPrefix(file, prefix); ok {
				src.Files[relative] = string(data.Data)
			}
		}
		selected := artifacts.Select(src)
		if selected.Problem != "" {
			target := selected.Target
			if strings.ContainsAny(target, "?@:\r\n\\") || strings.HasPrefix(target, "//") {
				target = "external reference"
			}
			return nil, fmt.Errorf("%s%s: cannot resolve %q (%s)", prefix, selected.Location, target, selected.Problem)
		}
		var result types.LintResult
		filename := filepath.Join(dir, prefix, c.Entrypoint)
		if c.Type == "openapi" {
			result, err = openapi.LintWorkspace(dir, filename)
		} else {
			result, err = jsonschema.LintJsonSchema(filename, nil)
		}
		if err != nil {
			return nil, err
		}
		result.Contract = c.Name
		result.SpecPath = prefix + c.Entrypoint
		results = append(results, result)
	}
	if name != "" && len(results) == 0 {
		return nil, fmt.Errorf("unknown contract %q", name)
	}
	return results, nil
}

// readOptional rejects symlinks and distinguishes a new path from an existing
// empty file when constructing the proposal edit set.
func readOptional(root *os.Root, name string) ([]byte, error) {
	info, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > 8<<20 {
		return nil, fmt.Errorf("expected bounded regular file at %s", name)
	}
	return root.ReadFile(name)
}
