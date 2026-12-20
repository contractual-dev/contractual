// SPDX-License-Identifier: Apache-2.0

package utils

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/contractual-dev/contractual/native/packages/types"
)

const (
	CONTRACTUAL_DIR = ".contractual"
	CHANGESETS_DIR  = "changesets"
	SNAPSHOTS_DIR   = "snapshots"
	VERSIONS_FILE   = "versions.json"
)

// FindAncestorEntry checks the starting directory (or cwd) and its parent,
// preserving the TypeScript discovery boundary and filename precedence.
func FindAncestorEntry(names []string, startDir ...string) string {
	dir := "."
	if len(startDir) > 0 {
		dir = startDir[0]
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return ""
	}
	for _, candidate := range []string{dir, filepath.Dir(dir)} {
		for _, name := range names {
			path := filepath.Join(candidate, name)
			if _, err := os.Stat(path); err == nil {
				return path
			}
		}
	}
	return ""
}

func FindContractualDir(startDir ...string) string {
	return FindAncestorEntry([]string{CONTRACTUAL_DIR}, startDir...)
}

// EnsureContractualDir creates the local bookkeeping structure without
// overwriting existing data, even when initialization runs concurrently.
func EnsureContractualDir(baseDir string) (string, error) {
	dir := filepath.Join(baseDir, CONTRACTUAL_DIR)
	for _, subdir := range []string{CHANGESETS_DIR, SNAPSHOTS_DIR} {
		if err := os.MkdirAll(filepath.Join(dir, subdir), 0755); err != nil {
			return "", err
		}
	}
	for _, entry := range []struct{ path, contents string }{
		{VERSIONS_FILE, "{}"},
		{filepath.Join(CHANGESETS_DIR, ".gitkeep"), ""},
		{filepath.Join(SNAPSHOTS_DIR, ".gitkeep"), ""},
	} {
		f, err := os.OpenFile(filepath.Join(dir, entry.path), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0666)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, writeErr := f.WriteString(entry.contents)
		if err := errors.Join(writeErr, f.Close()); err != nil {
			return "", err
		}
	}
	return dir, nil
}

// ReadSpecFile parses JSON files as JSON and other extensions as YAML.
func ReadSpecFile(path string) (any, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if strings.EqualFold(nodeExtension(path), ".json") {
		var value any
		err := json.Unmarshal(content, &value)
		return value, err
	}
	return ParseYAML(content)
}

var specExtensions = []struct {
	pattern *regexp.Regexp
	kind    types.ContractType
}{
	{regexp.MustCompile(`(?i)\.openapi\.(ya?ml|json)$`), types.ContractTypeOpenAPI},
	{regexp.MustCompile(`(?i)\.asyncapi\.(ya?ml|json)$`), types.ContractTypeAsyncAPI},
	{regexp.MustCompile(`(?i)\.odcs\.ya?ml$`), types.ContractTypeODCS},
	{regexp.MustCompile(`(?i)\.schema\.json$`), types.ContractTypeJSONSchema},
}

// DetectSpecType uses filename conventions first, then document content.
// An empty type means the format could not be determined.
func DetectSpecType(path string) types.ContractType {
	for _, spec := range specExtensions {
		if spec.pattern.MatchString(path) {
			return spec.kind
		}
	}
	value, err := ReadSpecFile(path)
	if err != nil {
		return ""
	}
	spec, ok := value.(map[string]any)
	if !ok {
		return ""
	}
	has := func(key string) bool {
		_, ok := spec[key]
		return ok
	}
	switch {
	case has("openapi") || has("swagger"):
		return types.ContractTypeOpenAPI
	case has("asyncapi"):
		return types.ContractTypeAsyncAPI
	case has("dataContractSpecification") || spec["kind"] == "DataContract":
		return types.ContractTypeODCS
	case (has("$schema") && strings.Contains(jsString(spec["$schema"]), "json-schema")) ||
		(has("type") && has("properties")):
		return types.ContractTypeJSONSchema
	default:
		return ""
	}
}

func nodeExtension(path string) string {
	base := filepath.Base(path)
	ext := filepath.Ext(base)
	if base == ext || base == ".." {
		return ""
	}
	return ext
}

func GetSpecExtension(path string) string {
	ext := strings.ToLower(nodeExtension(path))
	if ext == "" {
		return ".yaml"
	}
	return ext
}

// CopyToSnapshots saves an exact byte copy of the current spec. The snapshot
// directory must already exist.
func CopyToSnapshots(specPath, contractName, contractualDir string) (string, error) {
	if !safeSnapshotName(contractName) {
		return "", fmt.Errorf("invalid snapshot contract name %q", contractName)
	}
	name := contractName + GetSpecExtension(specPath)
	root, err := os.OpenRoot(contractualDir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	source, err := os.Open(specPath)
	if err != nil {
		return "", err
	}
	defer source.Close()
	info, err := source.Stat()
	if err != nil {
		return "", err
	}
	relative := filepath.Join(SNAPSHOTS_DIR, name)
	if existing, err := root.Stat(relative); err == nil && os.SameFile(info, existing) {
		return filepath.Join(contractualDir, relative), nil
	}
	target, err := root.OpenFile(relative, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, info.Mode().Perm())
	if err != nil {
		return "", err
	}
	_, err = io.Copy(target, source)
	if err := errors.Join(err, target.Close()); err != nil {
		return "", err
	}
	return filepath.Join(contractualDir, relative), nil
}

// Snapshot names are single file names; spec paths may be arbitrary paths.
func safeSnapshotName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, "/\\\x00")
}

// GetSnapshotPath returns the first existing snapshot in legacy extension
// order, or the empty string when no snapshot exists.
func GetSnapshotPath(contractName, contractualDir string) string {
	if !safeSnapshotName(contractName) {
		return ""
	}
	root, err := os.OpenRoot(contractualDir)
	if err != nil {
		return ""
	}
	defer root.Close()
	for _, ext := range []string{".yaml", ".yml", ".json"} {
		name := filepath.Join(SNAPSHOTS_DIR, contractName+ext)
		if _, err := root.Stat(name); err == nil {
			return filepath.Join(contractualDir, name)
		}
	}
	return ""
}
