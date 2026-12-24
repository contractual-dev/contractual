// SPDX-License-Identifier: Apache-2.0

// Package workspace discovers contract directories and resolves project declarations offline.
package workspace

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/Masterminds/semver/v3"
)

const contractsDir = ".contractual/contracts"

type Contract struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	PackageName string `json:"packageName,omitempty"`
	Entrypoint  string `json:"entrypoint"`
	Version     string `json:"version"`
}

type Project struct {
	Contracts []Contract `json:"contracts"`
	Services  []Service  `json:"services"`
}

// Problem identifies the first reason a complete status cannot be reported.
type Problem struct {
	Code     string `json:"code"`
	Location string `json:"location,omitempty"`
	Message  string `json:"message"`
}

func (p *Problem) Error() string {
	if p.Location == "" {
		return p.Message
	}
	return p.Location + ": " + p.Message
}

// Inspect reads a repository or source copy. A producer needs no config, and a
// consumer needs no local contracts, Git history, installed packages or registry.
func Inspect(root fs.FS) (Project, *Problem) {
	project, overrides, problem := layout(root)
	if problem != nil {
		return Project{}, problem
	}
	for i, local := range project.Contracts {
		contract, problem := discover(root, local.Name, overrides[local.Name])
		if problem != nil {
			return Project{}, problem
		}
		project.Contracts[i] = contract
	}
	return project, nil
}

// Service declarations refer to directory names. Setup can validate them
// before this or other pre-positioned contracts have a version.
func layout(root fs.FS) (Project, map[string]string, *Problem) {
	cfg, problem := readConfig(root)
	if problem != nil {
		return Project{}, nil, problem
	}
	project := Project{Contracts: []Contract{}, Services: cfg.services}
	for _, dir := range []string{".contractual", contractsDir} {
		info, err := fs.Lstat(root, dir)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return Project{}, nil, &Problem{"read-error", dir, err.Error()}
		}
		if err == nil && !info.IsDir() {
			return Project{}, nil, &Problem{"invalid-contract", dir, "expected a directory, not a link"}
		}
	}
	entries, err := fs.ReadDir(root, contractsDir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Project{}, nil, &Problem{"read-error", contractsDir, err.Error()}
	}
	for _, entry := range entries {
		if entry.Type()&fs.ModeSymlink != 0 {
			return Project{}, nil, &Problem{"invalid-contract", path.Join(contractsDir, entry.Name()), "symlinked contracts are not supported"}
		}
		if entry.IsDir() {
			project.Contracts = append(project.Contracts, Contract{Name: entry.Name()})
		}
	}
	if err := validateServices(project.Services, project.Contracts); err != nil {
		return Project{}, nil, &Problem{"invalid-config", cfg.filename, err.Error()}
	}
	return project, cfg.entrypoints, nil
}

type config struct {
	filename    string
	services    []Service
	entrypoints map[string]string
}

func readConfig(root fs.FS) (config, *Problem) {
	for _, filename := range []string{"contractual.yaml", "contractual.yml"} {
		data, err := regularFile(root, filename)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return config{}, &Problem{"read-error", filename, err.Error()}
		}
		settings, err := parseConfig(data)
		if err != nil {
			return config{}, &Problem{"invalid-config", filename, err.Error()}
		}
		services, err := parseServices(settings)
		if err != nil {
			return config{}, &Problem{"invalid-config", filename, err.Error()}
		}
		cfg := config{filename: filename, services: services, entrypoints: make(map[string]string)}
		if raw, exists := settings["contracts"]; exists {
			contracts, ok := raw.(map[string]any)
			if !ok {
				return config{}, &Problem{"invalid-config", filename, "contracts must be a mapping of contract names to overrides"}
			}
			for name, value := range contracts {
				fields, ok := value.(map[string]any)
				if !ok {
					return config{}, &Problem{"invalid-config", filename, "contracts." + name + " must be a mapping"}
				}
				if raw, exists := fields["entrypoint"]; exists {
					entry, ok := raw.(string)
					if !ok || entry == "" {
						return config{}, &Problem{"invalid-config", filename, "contracts." + name + ".entrypoint must be a filename"}
					}
					cfg.entrypoints[name] = entry
				}
			}
		}
		return cfg, nil
	}
	return config{services: []Service{}}, nil
}

func regularFile(root fs.FS, filename string) ([]byte, error) {
	info, err := fs.Lstat(root, filename)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("expected a regular file")
	}
	return fs.ReadFile(root, filename)
}

var entrypoints = []string{"openapi.yaml", "openapi.json", "schema.json"}

// ResolveEntrypoint selects one recognized root document without filename precedence.
func ResolveEntrypoint(candidates []string, override string) (string, string, error) {
	if override != "" {
		if !slices.Contains(candidates, override) {
			return "", "", fmt.Errorf("missing or unsupported entrypoint %q", override)
		}
	} else {
		switch len(candidates) {
		case 0:
			return "", "", errors.New("missing openapi.yaml, openapi.json or schema.json")
		case 1:
			override = candidates[0]
		default:
			return "", "", errors.New("ambiguous entrypoints " + strings.Join(candidates, ", ") + ", select one in contractual.yaml")
		}
	}
	if !slices.Contains(entrypoints, override) {
		return "", "", fmt.Errorf("unsupported entrypoint %q", override)
	}
	if override == "schema.json" {
		return override, "json-schema", nil
	}
	return override, "openapi", nil
}

func source(root fs.FS, name, override string) (Contract, *Problem) {
	dir := path.Join(contractsDir, name)
	files, err := fs.ReadDir(root, dir)
	if err != nil {
		return Contract{}, &Problem{"read-error", dir, err.Error()}
	}
	var candidates []string
	for _, file := range files {
		if slices.Contains(entrypoints, file.Name()) {
			if !file.Type().IsRegular() {
				return Contract{}, &Problem{"invalid-entrypoint", path.Join(dir, file.Name()), "expected a regular file"}
			}
			candidates = append(candidates, file.Name())
		}
	}
	entry, kind, err := ResolveEntrypoint(candidates, override)
	if err != nil {
		code := "missing-entrypoint"
		if override == "" && len(candidates) > 1 {
			code = "ambiguous-entrypoint"
		}
		return Contract{}, &Problem{code, dir, err.Error()}
	}
	return Contract{Name: name, Entrypoint: entry, Type: kind}, nil
}

func discover(root fs.FS, name, override string) (Contract, *Problem) {
	contract, problem := source(root, name, override)
	if problem != nil {
		return Contract{}, problem
	}
	dir := path.Join(contractsDir, name)
	filename := path.Join(dir, "version.json")
	data, err := regularFile(root, filename)
	if errors.Is(err, fs.ErrNotExist) {
		return Contract{}, &Problem{"missing-version", filename, "missing version file"}
	}
	if err != nil {
		return Contract{}, &Problem{"read-error", filename, err.Error()}
	}
	version, err := readVersion(data)
	if err != nil {
		return Contract{}, &Problem{"invalid-version", filename, err.Error()}
	}
	contract.Version = version
	filename = path.Join(dir, "package.json")
	data, err = regularFile(root, filename)
	if errors.Is(err, fs.ErrNotExist) {
		return contract, nil
	}
	if err != nil {
		return Contract{}, &Problem{"read-error", filename, err.Error()}
	}
	var manifest map[string]json.RawMessage
	if json.Unmarshal(data, &manifest) != nil || json.Unmarshal(manifest["name"], &contract.PackageName) != nil || !validPackageName(contract.PackageName) {
		return Contract{}, &Problem{"invalid-package", filename, "expected a scoped npm package name"}
	}
	return contract, nil
}

// Decode the one authoritative field explicitly. Unmarshalling into a struct
// silently accepts repeated keys and matches field names case-insensitively.
func readVersion(data []byte) (string, error) {
	if !json.Valid(data) {
		return "", errors.New("invalid JSON")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	start, _ := decoder.Token()
	field, _ := decoder.Token()
	var version string
	if start != json.Delim('{') || field != "version" || decoder.Decode(&version) != nil || decoder.More() {
		return "", errors.New("expected exactly one \"version\" field containing a string")
	}
	if _, err := semver.StrictNewVersion(version); err != nil {
		return "", errors.New("expected a valid semantic version in the version field")
	}
	return version, nil
}
