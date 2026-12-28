// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"

	"github.com/contractual-dev/contractual/internal/artifacts"
	"github.com/contractual-dev/contractual/packages/cli/utils"
	"go.yaml.in/yaml/v3"
)

// Source is a self-contained graph of original files. Keep repository paths
// in the package so even refs into shared sibling directories remain valid.
type Source struct {
	Type, Entrypoint, Version string
	Files                     map[string][]byte
}

// ReadSource is shared by registration, inspection and export. The supplied
// filesystem should be a confined repository root or an immutable file map.
func ReadSource(root fs.FS, entry string) (Source, error) {
	return LoadSource(entry, func(name string) ([]byte, error) {
		dir := ""
		parts := strings.Split(name, "/")
		for _, part := range parts[:len(parts)-1] {
			dir = path.Join(dir, part)
			info, err := fs.Lstat(root, dir)
			if err != nil || !info.IsDir() {
				return nil, fmt.Errorf("expected a directory without links at %s", dir)
			}
		}
		info, err := fs.Lstat(root, name)
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() || info.Size() > 8<<20 {
			return nil, fmt.Errorf("expected a regular schema file up to 8 MiB at %s", name)
		}
		f, err := root.Open(name)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, info.Size()+1))
		if err != nil || int64(len(data)) != info.Size() {
			return nil, fmt.Errorf("cannot read stable source %s", name)
		}
		return data, nil
	})
}

// LoadSource permits a caller reading Git objects to use the same admission,
// reference and size rules as the local workspace without a checkout.
func LoadSource(entry string, read func(string) ([]byte, error)) (Source, error) {
	if !artifacts.IsSchemaPath(entry) || entry == "contractual.yaml" || entry == "contractual.yml" {
		return Source{}, fmt.Errorf("invalid repository-relative contract source %q", entry)
	}
	s := Source{Entrypoint: entry, Files: map[string][]byte{}}
	budget := 32 << 20
	load := func(file string) (string, error) {
		if file == "contractual.yaml" || file == "contractual.yml" {
			return "", errors.New("project config cannot be a contract reference")
		}
		b, err := read(file)
		if err != nil {
			return "", fmt.Errorf("cannot read %s: %w", file, err)
		}
		if len(s.Files) >= 1024 || len(b) > 8<<20 || len(b) > budget {
			return "", errors.New("contract source exceeds workspace size limits")
		}
		budget -= len(b)
		s.Files[file] = b
		return string(b), nil
	}
	raw, err := load(entry)
	if err != nil {
		return Source{}, err
	}
	doc, err := utils.ParseYAML([]byte(raw))
	if err != nil {
		return Source{}, fmt.Errorf("cannot parse contract source %s", entry)
	}
	obj, isObject := doc.(map[string]any)
	_, openAPI := obj["openapi"]
	if openAPI {
		version, _ := obj["openapi"].(string)
		info, ok := obj["info"].(map[string]any)
		if !ok || (!strings.HasPrefix(version, "3.0.") && !strings.HasPrefix(version, "3.1.")) {
			return Source{}, fmt.Errorf("%s: expected an OpenAPI 3.0 or 3.1 document with info", entry)
		}
		s.Type = "openapi"
		s.Version, _ = info["version"].(string)
	} else {
		_, boolean := doc.(bool)
		if path.Ext(entry) != ".json" || !json.Valid([]byte(raw)) || (!isObject && !boolean) {
			return Source{}, fmt.Errorf("%s: expected OpenAPI or a JSON Schema", entry)
		}
		s.Type = "json-schema"
	}
	selected, err := artifacts.SelectLocal(artifacts.Source{Type: s.Type, Entrypoint: entry, Files: map[string]string{entry: raw}}, load)
	if err != nil {
		return Source{}, err
	}
	if selected.Problem != "" {
		return Source{}, fmt.Errorf("%s: %s at %s", entry, selected.Problem, selected.Location)
	}
	return s, nil
}

// SourcePaths returns the bindings in the supplied revision, independent of
// any local configuration or other revisions.
func SourcePaths(root fs.FS) (map[string]string, error) {
	cfg, problem := readConfig(root)
	if problem != nil {
		return nil, problem
	}
	paths := map[string]string{}
	for name, options := range cfg.contracts {
		if options.source != "" {
			paths[name] = options.source
		}
	}
	return paths, nil
}

// Include adds only the approved reference graph to a contract's metadata
// directory view. Refuse shadowing rather than picking between two copies.
func (s Source) Include(files map[string]string) error {
	for file, data := range s.Files {
		if _, duplicate := files[file]; duplicate {
			return fmt.Errorf("source conflicts with managed file %s", file)
		}
		files[file] = string(data)
	}
	return nil
}

// detachSource removes only the selected binding. The original document and
// shared references are application-owned and never move with the metadata.
func detachSource(root fs.FS, c Contract) (Edit, error) {
	cfg, issue := readConfig(root)
	if issue != nil {
		return Edit{}, issue
	}
	original, err := regularFile(root, cfg.filename)
	if err != nil {
		return Edit{}, err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(original, &doc); err != nil {
		return Edit{}, err
	}
	lookup := func(node *yaml.Node, key string) (int, *yaml.Node) {
		if node != nil && node.Kind == yaml.MappingNode {
			for i := 0; i < len(node.Content); i += 2 {
				if node.Content[i].Value == key {
					return i, node.Content[i+1]
				}
			}
		}
		return -1, nil
	}
	_, contracts := lookup(doc.Content[0], "contracts")
	index, settings := lookup(contracts, c.Name)
	field, source := lookup(settings, "source")
	if source == nil || source.Kind != yaml.ScalarNode || source.Value != c.Source {
		return Edit{}, errors.New("cannot safely detach a changed or indirect source")
	}
	node, i := settings, field
	if len(settings.Content) == 2 {
		node, i = contracts, index
	}
	node.Content = append(node.Content[:i], node.Content[i+2:]...)
	data, err := yaml.Marshal(&doc)
	return Edit{Path: cfg.filename, Before: original, After: data}, err
}
