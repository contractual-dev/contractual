// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/Masterminds/semver/v3"
	"github.com/contractual-dev/contractual/packages/cli/utils"
)

// InitialVersionChoices returns suggestions in prompt order. The first is
// available by pressing Enter, never by omission in unattended setup.
func InitialVersionChoices(documentVersion string) []string {
	choices := []string{"0.1.0", "custom"}
	if _, err := semver.StrictNewVersion(documentVersion); err == nil && documentVersion != choices[0] {
		return append([]string{documentVersion}, choices...)
	}
	return choices
}

// OpenForSetup opens an existing, unregistered contract. Keep this directory
// handle across prompts so writes remain confined to the selected directory.
func OpenForSetup(root *os.Root, name string) (*os.Root, []string, error) {
	project, overrides, problem := layout(root.FS())
	if problem != nil {
		return nil, nil, problem
	}
	dir := path.Join(contractsDir, name)
	if !slices.ContainsFunc(project.Contracts, func(contract Contract) bool { return contract.Name == name }) {
		return nil, nil, fmt.Errorf("contract directory %s not found", dir)
	}
	contract, problem := source(root.FS(), name, overrides[name])
	if problem != nil {
		return nil, nil, problem
	}
	for _, file := range []string{"version.json", "package.json"} {
		filename := path.Join(dir, file)
		if _, err := root.Lstat(filename); !errors.Is(err, os.ErrNotExist) {
			if err != nil {
				return nil, nil, err
			}
			return nil, nil, fmt.Errorf("%s already exists", filename)
		}
	}
	filename := path.Join(dir, contract.Entrypoint)
	if contract.Source != "" {
		filename = contract.Source
	}
	data, err := regularFile(root.FS(), filename)
	if err != nil {
		return nil, nil, err
	}
	if strings.HasSuffix(filename, ".json") && !json.Valid(data) {
		return nil, nil, fmt.Errorf("%s: invalid JSON", filename)
	}
	var version string
	if contract.Type == "openapi" {
		doc, err := utils.ParseYAML(data)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", filename, err)
		}
		api, _ := doc.(map[string]any)
		info, _ := api["info"].(map[string]any)
		version, _ = info["version"].(string)
	}
	target, err := root.OpenRoot(dir)
	return target, InitialVersionChoices(version), err
}

// Register writes only metadata. A failed opt-in must not leave a partial
// registration or overwrite an existing manifest.
func Register(dir *os.Root, version, packageName string) error {
	if _, err := semver.StrictNewVersion(version); err != nil {
		return fmt.Errorf("expected a valid semantic version, got %q", version)
	}
	if packageName != "" && !ValidPackageName(packageName) {
		return fmt.Errorf("expected a scoped npm package name, got %q", packageName)
	}
	if err := createMetadata(dir, "version.json", map[string]string{"version": version}); err != nil {
		return err
	}
	if packageName != "" {
		if err := createMetadata(dir, "package.json", map[string]string{"name": packageName, "version": version}); err != nil {
			return errors.Join(err, dir.Remove("version.json"))
		}
	}
	return nil
}

func createMetadata(dir *os.Root, filename string, fields map[string]string) error {
	file, err := dir.OpenFile(filename, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0666)
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	if err := errors.Join(encoder.Encode(fields), file.Close()); err != nil {
		return errors.Join(err, dir.Remove(filename))
	}
	return nil
}
