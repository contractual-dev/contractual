// SPDX-License-Identifier: Apache-2.0

// Package workspace discovers contract directories and resolves project declarations offline.
package workspace

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"path"
	"strings"

	"github.com/Masterminds/semver/v3"
)

const contractsDir = ".contractual/contracts"

type Contract struct {
	Name       string `json:"name"`
	Entrypoint string `json:"entrypoint"`
	Version    string `json:"version"`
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
	project := Project{Contracts: []Contract{}, Services: []Service{}}
	entries, err := fs.ReadDir(root, contractsDir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return project, &Problem{"read-error", contractsDir, err.Error()}
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		contract, err := discover(root, entry.Name())
		if err != nil {
			return project, err
		}
		project.Contracts = append(project.Contracts, contract)
	}

	for _, filename := range []string{"contractual.yaml", "contractual.yml"} {
		data, err := fs.ReadFile(root, filename)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return project, &Problem{"read-error", filename, err.Error()}
		}
		services, err := parseServices(data)
		if err == nil {
			err = validateServices(services, project.Contracts)
		}
		if err != nil {
			return project, &Problem{"invalid-config", filename, err.Error()}
		}
		project.Services = services
		break
	}
	return project, nil
}

func discover(root fs.FS, name string) (Contract, *Problem) {
	dir := path.Join(contractsDir, name)
	files, err := fs.ReadDir(root, dir)
	if err != nil {
		return Contract{}, &Problem{"read-error", dir, err.Error()}
	}
	var candidates []string
	for _, file := range files {
		switch file.Name() {
		case "openapi.yaml", "openapi.json", "schema.json":
			if !file.Type().IsRegular() {
				return Contract{}, &Problem{"invalid-entrypoint", path.Join(dir, file.Name()), "expected a regular file"}
			}
			candidates = append(candidates, file.Name())
		}
	}
	if len(candidates) == 0 {
		return Contract{}, &Problem{"missing-entrypoint", dir, "missing openapi.yaml, openapi.json or schema.json"}
	}
	if len(candidates) > 1 {
		return Contract{}, &Problem{"ambiguous-entrypoint", dir, "ambiguous entrypoints " + strings.Join(candidates, ", ")}
	}

	filename := path.Join(dir, "version.json")
	data, err := fs.ReadFile(root, filename)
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
	return Contract{Name: name, Entrypoint: candidates[0], Version: version}, nil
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
