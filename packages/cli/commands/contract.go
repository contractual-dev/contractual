// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf16"

	"github.com/contractual-dev/contractual/packages/changesets"
	"github.com/contractual-dev/contractual/packages/cli/config"
	"github.com/contractual-dev/contractual/packages/cli/prompts"
	"github.com/contractual-dev/contractual/packages/cli/utils"
	"github.com/contractual-dev/contractual/packages/types"
	"go.yaml.in/yaml/v3"
)

type ContractAddOptions struct {
	Name           string
	PackageName    string
	Operands       []string
	Type           types.ContractType
	Path           string
	InitialVersion string
	SkipValidation bool
	Yes            bool
	Interactive    bool
}

type ContractListOptions struct {
	Name string
	JSON bool
}

var contractNamePattern = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_-]*$`)

func (r Runtime) ContractAdd(options ContractAddOptions) int {
	if dir := workspaceDir(r.Cwd); dir != "" {
		r.Cwd = dir
		return r.Setup(options)
	}
	o := r.Output
	if options.PackageName != "" {
		o.Errorln("Error: --package-name requires a directory-based workspace")
		return 1
	}
	configPath := filepath.Join(r.Cwd, "contractual.yaml")
	if !pathExists(configPath) {
		o.Println(o.Red("Not initialized:") + " contractual.yaml not found")
		o.Println(o.Dim("Run `contractual init` first"))
		return 1
	}

	root, contracts, err := readConfigYAML(configPath)
	if err != nil {
		return r.commandError(err)
	}
	if contracts == nil {
		contracts = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		root.Content = append(root.Content, scalarNode("contracts"), contracts)
	}

	p := prompts.Prompter{Input: r.Input, Output: o.Out}
	promptOptions := prompts.Options{Yes: options.Yes, Interactive: options.Interactive}

	name := options.Name
	if name == "" {
		name, err = p.InputText("Contract name:", "", promptOptions)
		if err != nil {
			return r.commandError(err)
		}
		if name == "" {
			o.Println(o.Red("Contract name is required"))
			return 1
		}
	}
	var existing []struct {
		Name string `yaml:"name"`
	}
	if err := contracts.Decode(&existing); err != nil {
		return r.commandError(err)
	}
	for _, contract := range existing {
		if contract.Name == name {
			o.Println(o.Red("Contract exists:") + " " + name + " already defined")
			return 1
		}
	}
	if options.Name == "" && !contractNamePattern.MatchString(name) {
		o.Println(o.Red("Invalid name:") + " Must start with letter, contain only letters, numbers, hyphens, underscores")
		return 1
	}

	path := options.Path
	if path == "" {
		path, err = p.InputText("Path to spec file:", "", promptOptions)
		if err != nil {
			return r.commandError(err)
		}
		if path == "" {
			o.Println(o.Red("Spec path is required"))
			return 1
		}
	}
	absolutePath := resolveSpecPath(r.Cwd, path)
	if !pathExists(absolutePath) {
		o.Println(o.Red("File not found:") + " " + path)
		return 1
	}

	kind := options.Type
	if kind == "" {
		detected := utils.DetectSpecType(absolutePath)
		if detected != "" && options.Yes {
			kind = detected
		} else {
			choices := make([]prompts.Choice, len(prompts.ContractTypeChoices))
			copy(choices, prompts.ContractTypeChoices)
			for i := range choices {
				if choices[i].Value == string(detected) {
					choices[i].Name += " (detected)"
				}
			}
			if detected == "" {
				detected = types.ContractTypeOpenAPI
			}
			value, err := p.Select("Contract type:", choices, string(detected), promptOptions)
			if err != nil {
				return r.commandError(err)
			}
			kind = types.ContractType(value)
		}
	}

	version := options.InitialVersion
	if version == "" {
		version, err = p.Version("Initial version:", changesets.DefaultVersion, promptOptions)
		if err != nil {
			return r.commandError(err)
		}
	}
	if !options.SkipValidation {
		detected := utils.DetectSpecType(absolutePath)
		if detected == "" {
			o.Println(o.Red("Invalid spec file:") + " Could not detect spec type")
			o.Println(o.Dim("Expected: " + string(kind)))
			return 1
		}
		if detected != kind {
			o.Println(o.Yellow("Type mismatch:") + " Detected " + o.Cyan(string(detected)) + ", specified " + o.Cyan(string(kind)))
			o.Println(o.Dim("Use --skip-validation to override"))
			return 1
		}
		o.PrintSuccess("Valid " + string(kind) + " spec")
	}

	contract := types.ContractDefinition{Name: name, Type: kind, Path: path}
	contracts.Content = append(contracts.Content, contractYAMLNode(contract))
	if err := writeConfigYAML(configPath, root); err != nil {
		return r.commandError(err)
	}
	dir := utils.FindContractualDir(r.Cwd)
	created, err := utils.EnsureContractualDir(r.Cwd)
	if err != nil {
		return r.commandError(err)
	}
	if dir == "" {
		dir = created
	}
	manager, err := changesets.NewVersionManager(dir)
	if err != nil {
		return r.commandError(err)
	}
	if _, err := changesets.UpdateSpecVersion(absolutePath, version, kind, func(message string) {
		o.Errorln(message)
	}); err != nil {
		return r.commandError(err)
	}
	if err := manager.SetVersion(name, version, absolutePath); err != nil {
		return r.commandError(err)
	}

	ext := filepath.Ext(filepath.Base(path))
	if ext == "" || ext == filepath.Base(path) {
		ext = ".yaml"
	}
	o.Println()
	o.PrintSuccess("Added " + o.Cyan(name) + " (" + string(kind) + ") at v" + version)
	o.Println()
	o.Println(o.Bold("Updated:"))
	o.Println("  " + o.Yellow("~") + " contractual.yaml")
	o.Println(o.Bold("Created:"))
	o.Println("  " + o.Green("+") + " .contractual/snapshots/" + name + ext)
	o.Println("  " + o.Green("+") + " .contractual/versions.json (updated)")
	return 0
}

type contractInfo struct {
	Name    string             `json:"name"`
	Type    types.ContractType `json:"type"`
	Version string             `json:"version"`
	Path    string             `json:"path"`
}

func (r Runtime) ContractList(options ContractListOptions) int {
	if workspaceDir(r.Cwd) != "" {
		return r.listWorkspace(options)
	}
	o := r.Output
	cfg, err := config.LoadConfigWithWarnings(r.Cwd, o.Err)
	if err != nil {
		o.Errorln(o.Red("Failed to load configuration:"), err.Error())
		return 1
	}

	var manager *changesets.VersionManager
	if dir := utils.FindContractualDir(cfg.ConfigDir); dir != "" {
		manager, err = changesets.NewVersionManager(dir)
		if err != nil {
			return r.commandError(err)
		}
	}

	contracts := make([]contractInfo, 0, len(cfg.Contracts))
	for _, contract := range cfg.Contracts {
		if options.Name != "" && options.Name != contract.Name {
			continue
		}
		version := changesets.DefaultVersion
		if manager != nil {
			if stored, exists := manager.GetVersion(contract.Name); exists {
				version = stored
			}
		}
		contracts = append(contracts, contractInfo{Name: contract.Name, Type: contract.Type, Version: version, Path: contract.Path})
	}
	if options.Name != "" && len(contracts) == 0 {
		o.Errorln(o.Red("Contract not found: " + options.Name))
		return 1
	}

	if options.JSON {
		encoder := json.NewEncoder(o.Out)
		encoder.SetIndent("", "  ")
		encoder.SetEscapeHTML(false)
		if err := encoder.Encode(contracts); err != nil {
			return r.commandError(err)
		}
		return 0
	}
	if len(contracts) == 0 {
		o.Println(o.Dim("No contracts configured."))
		return 0
	}

	nameWidth, typeWidth, versionWidth := 4, 4, 7
	for _, contract := range contracts {
		nameWidth = max(nameWidth, displayLength(contract.Name))
		typeWidth = max(typeWidth, displayLength(string(contract.Type)))
		versionWidth = max(versionWidth, displayLength(contract.Version))
	}
	header := padContractColumn("Name", nameWidth) + "  " + padContractColumn("Type", typeWidth) + "  " +
		padContractColumn("Version", versionWidth) + "  Path"
	o.Println(o.Dim(header))
	o.Println(o.Dim(strings.Repeat("─", displayLength(header)+10)))
	for _, contract := range contracts {
		o.Println(o.Cyan(padContractColumn(contract.Name, nameWidth)) + "  " +
			colorContract(o, contract.Type, padContractColumn(string(contract.Type), typeWidth)) + "  " +
			o.Green(padContractColumn(contract.Version, versionWidth)) + "  " + o.Dim(contract.Path))
	}
	return 0
}

func displayLength(value string) int {
	return len(utf16.Encode([]rune(value)))
}

func padContractColumn(value string, width int) string {
	return value + strings.Repeat(" ", max(0, width-displayLength(value)))
}
