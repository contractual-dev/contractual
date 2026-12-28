// SPDX-License-Identifier: Apache-2.0

package action

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/contractual-dev/contractual/internal/artifacts"
	"github.com/contractual-dev/contractual/internal/workspace"
	"github.com/contractual-dev/contractual/packages/types"
	"go.yaml.in/yaml/v3"
)

type distributionOptions struct {
	Documentation map[string]string `yaml:"documentation"`
	SyncVersion   bool              `yaml:"syncVersion"`
}

func (w *revisionWorkspace) options(name string) (distributionOptions, error) {
	var cfg struct {
		Contracts map[string]distributionOptions `yaml:"contracts"`
	}
	for _, filename := range []string{"contractual.yaml", "contractual.yml"} {
		if file := w.files[filename]; file != nil {
			if err := yaml.Unmarshal(file.Data, &cfg); err != nil {
				return distributionOptions{}, errors.New("invalid contract distribution options")
			}
		}
	}
	return cfg.Contracts[name], nil
}

// Use the same mapping and offline selection for reviews and proposals.
// Only data intended for consumers participates in the reviewed digest.
func (w *revisionWorkspace) documentSource(c workspace.Contract) (artifacts.Source, error) {
	opts, err := w.options(c.Name)
	if err != nil {
		return artifacts.Source{}, err
	}
	source := artifacts.Source{Type: c.Type, Entrypoint: c.Entrypoint, Mappings: opts.Documentation, Files: make(map[string]string)}
	prefix := path.Join(".contractual/contracts", c.Name) + "/"
	for name, data := range w.files {
		if file, found := strings.CutPrefix(name, prefix); found {
			source.Files[file] = string(data.Data)
		}
	}
	if c.Source != "" {
		original, ok := w.sources[c.Name]
		if !ok || original.Entrypoint != c.Source {
			return artifacts.Source{}, errors.New("missing original contract source")
		}
		if err := original.Include(source.Files); err != nil {
			return artifacts.Source{}, err
		}
	}
	return source, nil
}

func (w *revisionWorkspace) payload(c workspace.Contract) (artifacts.Payload, error) {
	source, err := w.documentSource(c)
	if err != nil {
		return artifacts.Payload{}, err
	}
	return artifacts.Project(source, c.Name, c.Version)
}

func distributedChanges(c workspace.Contract, old, next *revisionWorkspace) ([]types.Change, error) {
	before, err := old.payload(c)
	if err != nil {
		return nil, err
	}
	after, err := next.payload(c)
	if err != nil {
		return nil, err
	}
	var changes []types.Change
	if before.Metadata != after.Metadata {
		changes = append(changes, types.Change{Path: "package.json", Severity: types.SeverityPatch, Category: "metadata-changed", Message: "Distributed metadata changed."})
	}
	names := maps.Clone(before.Files)
	maps.Copy(names, after.Files)
	for _, name := range slices.Sorted(maps.Keys(names)) {
		file := names[name]
		if (file.Role == "documentation" || file.Role == "license") && before.Files[name] != after.Files[name] {
			changes = append(changes, types.Change{Path: name, Severity: types.SeverityPatch, Category: file.Role + "-changed", Message: "Distributed " + file.Role + " changed."})
		}
	}
	return changes, nil
}

func fileInventory(p artifacts.Payload) []map[string]any {
	var files []map[string]any
	for _, name := range slices.Sorted(maps.Keys(p.Files)) {
		f := p.Files[name]
		files = append(files, map[string]any{
			"path": name, "role": f.Role, "size": len(f.Data), "sha256": fmt.Sprintf("%x", sha256.Sum256([]byte(f.Data))),
		})
	}
	return files
}
