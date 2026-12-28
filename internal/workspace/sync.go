// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/contractual-dev/contractual/packages/cli/utils"
)

// FieldEdit records a managed version that differs from version.json.
type FieldEdit struct {
	Path, Field, From, To string
}

// PlanSync examines only the selected contract. Inspect rejects version drift,
// so a repair must start from the directory layout instead of a clean project.
func PlanSync(root fs.FS, name string) ([]FieldEdit, error) {
	project, overrides, problem := layout(root)
	if problem != nil {
		return nil, problem
	}
	for _, local := range project.Contracts {
		if local.Name == name {
			_, edits, problem := discover(root, name, overrides[name])
			if problem != nil {
				return nil, problem
			}
			return edits, nil
		}
	}
	return nil, fmt.Errorf("unknown contract %q", name)
}

func managedVersions(root fs.FS, dir string, contract *Contract, syncVersion bool) ([]FieldEdit, *Problem) {
	var edits []FieldEdit
	check := func(filename, field, value string) {
		if value != contract.Version {
			edits = append(edits, FieldEdit{Path: filename, Field: field, From: value, To: contract.Version})
		}
	}

	filename := path.Join(dir, "package.json")
	data, err := regularFile(root, filename)
	if err == nil {
		var manifest map[string]json.RawMessage
		if json.Unmarshal(data, &manifest) != nil || json.Unmarshal(manifest["name"], &contract.PackageName) != nil || !ValidPackageName(contract.PackageName) {
			return nil, &Problem{"invalid-package", filename, "expected a scoped npm package name"}
		}
		var version string
		if json.Unmarshal(manifest["version"], &version) != nil || version == "" {
			return nil, &Problem{"invalid-package", filename, "expected a nonempty version string"}
		}
		check(filename, "version", version)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, &Problem{"read-error", filename, err.Error()}
	}

	if syncVersion && contract.Type == "openapi" {
		filename = path.Join(dir, contract.Entrypoint)
		data, err = regularFile(root, filename)
		if err != nil {
			return nil, &Problem{"read-error", filename, err.Error()}
		}
		if strings.HasSuffix(filename, ".json") && !json.Valid(data) {
			return nil, &Problem{"invalid-entrypoint", filename, "invalid JSON"}
		}
		doc, err := utils.ParseYAML(data)
		if err != nil {
			return nil, &Problem{"invalid-entrypoint", filename, err.Error()}
		}
		api, _ := doc.(map[string]any)
		info, _ := api["info"].(map[string]any)
		version, _ := info["version"].(string)
		if version == "" {
			return nil, &Problem{"invalid-entrypoint", filename, "expected a nonempty info.version string"}
		}
		check(filename, "info.version", version)
	}
	return edits, nil
}
