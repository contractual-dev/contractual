// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/contractual-dev/contractual/native/packages/changesets"
	"github.com/contractual-dev/contractual/native/packages/cli/presentation"
	"github.com/contractual-dev/contractual/native/packages/cli/prompts"
	"github.com/contractual-dev/contractual/native/packages/cli/utils"
	"github.com/contractual-dev/contractual/native/packages/types"
	"go.yaml.in/yaml/v3"
)

type InitOptions struct {
	InitialVersion string
	Versioning     types.VersioningMode
	Yes            bool
	Force          bool
	Interactive    bool
}

var specPatterns = []string{
	"**/*.openapi.yaml",
	"**/*.openapi.yml",
	"**/*.openapi.json",
	"**/openapi.yaml",
	"**/openapi.yml",
	"**/openapi.json",
	"**/*.asyncapi.yaml",
	"**/*.asyncapi.yml",
	"**/*.asyncapi.json",
	"**/*.schema.json",
	"**/*.odcs.yaml",
	"**/*.odcs.yml",
}

var ignoredSpecPatterns = []string{
	"**/node_modules/**", "**/.git/**", "**/dist/**", "**/build/**", "**/.contractual/**",
}

var contractSuffixes = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\.openapi\.(ya?ml|json)$`),
	regexp.MustCompile(`(?i)\.asyncapi\.(ya?ml|json)$`),
	regexp.MustCompile(`(?i)\.schema\.json$`),
	regexp.MustCompile(`(?i)\.odcs\.ya?ml$`),
	regexp.MustCompile(`(?i)\.(ya?ml|json)$`),
}

func extractContractName(path string) string {
	name := filepath.Base(path)
	for _, suffix := range contractSuffixes {
		name = suffix.ReplaceAllString(name, "")
	}
	switch strings.ToLower(name) {
	case "openapi", "asyncapi", "schema", "spec", "api":
		if dir := filepath.Dir(path); dir != "." {
			name = filepath.Base(dir)
		}
	}
	return name
}

func (r Runtime) Init(options InitOptions) int {
	configPath := filepath.Join(r.Cwd, "contractual.yaml")
	if pathExists(configPath) && !options.Force {
		return r.initializeExistingProject(configPath, options)
	}

	o := r.Output
	spinner := o.StartSpinner("Scanning for spec files...")
	fail := func(err error) int {
		spinner.Fail("Initialization failed")
		o.Errorln(o.Red(err.Error()))
		return 1
	}

	files, err := utils.GlobFiles(specPatterns, r.Cwd, ignoredSpecPatterns)
	if err != nil {
		return fail(err)
	}
	spinner.Succeed(fmt.Sprintf("Found %d potential spec file(s)", len(files)))

	contracts := make([]types.ContractDefinition, 0, len(files))
	seenNames := make(map[string]bool)
	for _, path := range files {
		absolutePath := resolveSpecPath(r.Cwd, path)
		relativePath, err := filepath.Rel(r.Cwd, absolutePath)
		if err != nil {
			return fail(err)
		}
		relativePath = filepath.ToSlash(relativePath)
		kind := utils.DetectSpecType(absolutePath)
		if kind == "" {
			continue
		}
		base := extractContractName(relativePath)
		name := base
		for count := 2; seenNames[name]; count++ {
			name = fmt.Sprintf("%s-%d", base, count)
		}
		seenNames[name] = true
		contracts = append(contracts, types.ContractDefinition{Name: name, Type: kind, Path: relativePath})
	}

	if len(contracts) == 0 {
		o.Println(o.Yellow("\nNo spec files found"))
		o.Println(o.Dim("\nSupported file patterns:"))
		o.Println(o.Dim("  - *.openapi.yaml/json"))
		o.Println(o.Dim("  - *.asyncapi.yaml/json"))
		o.Println(o.Dim("  - *.schema.json"))
		o.Println(o.Dim("  - *.odcs.yaml"))
		o.Println(o.Dim("\nYou can manually create contractual.yaml to define contracts."))
		return 0
	}

	o.Println()
	for _, contract := range contracts {
		o.Println("  " + o.Dim("Found:") + " " + contract.Path + " " +
			o.Dim("(") + colorContract(o, contract.Type, string(contract.Type)) + o.Dim(")"))
	}
	o.Println()

	prompter := prompts.Prompter{Input: r.Input, Output: o.Out}
	promptOptions := prompts.Options{Yes: options.Yes, Interactive: options.Interactive}
	version := options.InitialVersion
	if version == "" {
		version, err = prompter.Select("Initial version for contracts:", prompts.VersionChoices, changesets.DefaultVersion, promptOptions)
		if err != nil {
			return fail(err)
		}
		if version == "custom" {
			version, err = prompter.Version("Enter version:", changesets.DefaultVersion, promptOptions)
			if err != nil {
				return fail(err)
			}
		}
	}
	mode := options.Versioning
	if mode == "" {
		value, err := prompter.Select("Versioning mode:", prompts.VersioningModeChoices, string(types.VersioningModeIndependent), promptOptions)
		if err != nil {
			return fail(err)
		}
		mode = types.VersioningMode(value)
	}

	contractList := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	for _, contract := range contracts {
		contractList.Content = append(contractList.Content, contractYAMLNode(contract))
	}
	configNode := mappingNode(
		scalarNode("contracts"), contractList,
		scalarNode("changeset"), mappingNode(
			scalarNode("autoDetect"), &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: "true"},
			scalarNode("requireOnPR"), &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: "true"},
		),
	)
	if mode != types.VersioningModeIndependent {
		configNode.Content = append(configNode.Content, scalarNode("versioning"), mappingNode(scalarNode("mode"), scalarNode(string(mode))))
	}
	if err := writeConfigYAML(configPath, configNode); err != nil {
		return fail(err)
	}
	dir, err := utils.EnsureContractualDir(r.Cwd)
	if err != nil {
		return fail(err)
	}
	manager, err := changesets.NewVersionManager(dir)
	if err != nil {
		return fail(err)
	}
	for _, contract := range contracts {
		if err := manager.SetVersion(contract.Name, version, filepath.Join(r.Cwd, contract.Path)); err != nil {
			return fail(err)
		}
	}

	o.Println()
	o.PrintSuccess("Initialized Contractual")
	o.Println()
	o.Println(o.Bold("Created:"))
	for _, path := range []string{
		"contractual.yaml", ".contractual/", ".contractual/changesets/", ".contractual/snapshots/", ".contractual/versions.json",
	} {
		o.Println("  " + o.Green("+") + " " + path)
	}
	o.Println()
	o.Println(o.Bold(fmt.Sprintf("Detected %d contract(s) at v%s:", len(contracts), version)))
	for _, contract := range contracts {
		o.Println("  " + o.Cyan(contract.Name) + " " +
			o.Dim("(") + colorContract(o, contract.Type, string(contract.Type)) + o.Dim(")"))
		o.Println("    " + o.Dim(contract.Path))
	}
	if mode != types.VersioningModeIndependent {
		o.Println()
		o.Println(o.Dim("Versioning mode: " + string(mode)))
	}
	o.Println()
	o.Println(o.Dim("Next steps:"))
	o.Println(o.Dim("  1. Run `contractual lint` to validate your specs"))
	o.Println(o.Dim("  2. Make changes to your specs"))
	o.Println(o.Dim("  3. Run `contractual diff` to see changes"))
	o.Println(o.Dim("  4. Run `contractual changeset` to record changes"))
	return 0
}

func (r Runtime) initializeExistingProject(configPath string, options InitOptions) int {
	o := r.Output
	_, contractsNode, err := readConfigYAML(configPath)
	if err != nil {
		return r.commandError(err)
	}
	var contracts []types.ContractDefinition
	if contractsNode != nil {
		var raw []struct {
			Name string             `yaml:"name"`
			Type types.ContractType `yaml:"type"`
			Path string             `yaml:"path"`
		}
		if err := contractsNode.Decode(&raw); err != nil {
			return r.commandError(err)
		}
		for _, contract := range raw {
			contracts = append(contracts, types.ContractDefinition{Name: contract.Name, Type: contract.Type, Path: contract.Path})
		}
	}
	if len(contracts) == 0 {
		o.Println(o.Red("Already initialized:") + " contractual.yaml exists")
		o.Println(o.Dim("Use `contractual status` to see current state"))
		return 1
	}
	dir, err := utils.EnsureContractualDir(r.Cwd)
	if err != nil {
		return r.commandError(err)
	}
	var uninitialized []types.ContractDefinition
	for _, contract := range contracts {
		if utils.GetSnapshotPath(contract.Name, dir) == "" {
			uninitialized = append(uninitialized, contract)
		}
	}
	if len(uninitialized) == 0 {
		o.Println(o.Yellow("Already initialized:") + " contractual.yaml exists")
		o.Println(o.Dim("All contracts have snapshots."))
		o.Println(o.Dim("Use `contractual status` to see current state"))
		o.Println(o.Dim("Use `--force` to reinitialize"))
		return 0
	}
	o.Println(o.Yellow(fmt.Sprintf("Found %d contract(s) without version history:", len(uninitialized))))
	for _, contract := range uninitialized {
		o.Println("  " + o.Dim("-") + " " + o.Cyan(contract.Name) + " " + o.Dim("("+string(contract.Type)+")"))
	}
	o.Println()

	p := prompts.Prompter{Input: r.Input, Output: o.Out}
	confirmed, err := p.Confirm("Initialize with version "+changesets.DefaultVersion+"?", true, prompts.Options{Yes: options.Yes, Interactive: options.Interactive})
	if err != nil {
		return r.commandError(err)
	}
	if !confirmed {
		o.Println(o.Dim("Skipped initialization"))
		return 0
	}
	manager, err := changesets.NewVersionManager(dir)
	if err != nil {
		return r.commandError(err)
	}
	for _, contract := range uninitialized {
		path := filepath.Join(r.Cwd, contract.Path)
		if !pathExists(path) {
			o.Println(o.Yellow("  Skipped " + contract.Name + ": spec file not found at " + contract.Path))
			continue
		}
		if err := manager.SetVersion(contract.Name, changesets.DefaultVersion, path); err != nil {
			return r.commandError(err)
		}
		o.PrintSuccess("Initialized " + o.Cyan(contract.Name) + " at v" + changesets.DefaultVersion)
	}
	return 0
}

func pathExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func resolveSpecPath(dir, path string) string {
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(dir, path)
}

// Errors escaping the legacy command's own error handling reach the program's
// catch handler and use exit code 2.
func (r Runtime) commandError(err error) int {
	r.Output.Errorln("Error: " + err.Error())
	return 2
}

func colorContract(o presentation.Output, kind types.ContractType, label string) string {
	switch kind {
	case types.ContractTypeOpenAPI:
		return o.Green(label)
	case types.ContractTypeJSONSchema:
		return o.Blue(label)
	case types.ContractTypeODCS:
		return o.Yellow(label)
	case types.ContractTypeAsyncAPI:
		if o.Color && label != "" {
			return "\x1b[35m" + label + "\x1b[39m"
		}
	default:
		if o.Color && label != "" {
			return "\x1b[37m" + label + "\x1b[39m"
		}
	}
	return label
}

func scalarNode(value string) *yaml.Node {
	node := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value}
	normalizeConfigScalar(node)
	return node
}

func mappingNode(entries ...*yaml.Node) *yaml.Node {
	return &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: entries}
}

func contractYAMLNode(contract types.ContractDefinition) *yaml.Node {
	return mappingNode(
		scalarNode("name"), scalarNode(contract.Name),
		scalarNode("type"), scalarNode(string(contract.Type)),
		scalarNode("path"), scalarNode(contract.Path),
	)
}

func readConfigYAML(path string) (root, contracts *yaml.Node, err error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	// Parse through the config utility as well, so duplicate keys, multiple
	// documents and excessive aliases are rejected consistently.
	if _, err := utils.ParseYAML(content); err != nil {
		return nil, nil, err
	}
	var document yaml.Node
	if err := yaml.Unmarshal(content, &document); err != nil {
		return nil, nil, err
	}
	if len(document.Content) == 0 || document.Content[0].Kind != yaml.MappingNode {
		return nil, nil, fmt.Errorf("invalid configuration in %s: expected a mapping", path)
	}
	root = document.Content[0]
	for i := 0; i < len(root.Content); i += 2 {
		if root.Content[i].Value == "contracts" {
			contracts = root.Content[i+1]
			if contracts.Kind == yaml.AliasNode {
				contracts = contracts.Alias
			}
			if contracts.Tag == "!!null" || (contracts.Kind == yaml.ScalarNode &&
				(contracts.Value == "" || contracts.Tag == "!!bool" && strings.EqualFold(contracts.Value, "false"))) {
				contracts.Kind = yaml.SequenceNode
				contracts.Tag = "!!seq"
				contracts.Value = ""
			}
			if contracts.Kind != yaml.SequenceNode {
				return nil, nil, fmt.Errorf("config.contracts is not an array")
			}
			break
		}
	}
	return root, contracts, nil
}

// Configuration is represented as YAML nodes to retain the original mapping
// key order and arbitrary contract options when appending another entry.
func writeConfigYAML(path string, root *yaml.Node) error {
	normalizeConfigYAML(root)
	var buffer bytes.Buffer
	encoder := yaml.NewEncoder(&buffer)
	encoder.SetIndent(2)
	if err := encoder.Encode(root); err != nil {
		return err
	}
	if err := encoder.Close(); err != nil {
		return err
	}
	return os.WriteFile(path, buffer.Bytes(), 0666)
}

func normalizeConfigYAML(node *yaml.Node) {
	node.HeadComment, node.LineComment, node.FootComment = "", "", ""
	if node.Kind == yaml.MappingNode || node.Kind == yaml.SequenceNode {
		node.Style = 0
	} else if node.Kind == yaml.ScalarNode {
		normalizeConfigScalar(node)
	}
	for _, child := range node.Content {
		normalizeConfigYAML(child)
	}
}

func normalizeConfigScalar(node *yaml.Node) {
	// YAML's core schema used by the previous CLI treats timestamps as
	// strings. Remove formatting from parsed nodes before writing them.
	if node.Tag == "!!timestamp" {
		node.Tag = "!!str"
	}
	node.Style = 0
	if node.Tag != "!!str" {
		return
	}
	// Prefer single quotes for scalars which would otherwise be decoded
	// as another type, like version-shaped numbers or boolean identifiers.
	if node.Value == "" {
		node.Style = yaml.SingleQuotedStyle
		return
	}
	if strings.ContainsAny(node.Value, "\r\n\t") {
		return
	}
	var plain yaml.Node
	if err := yaml.Unmarshal([]byte(node.Value), &plain); err == nil && len(plain.Content) == 1 {
		value := plain.Content[0]
		if value.Kind == yaml.ScalarNode && value.Tag != "!!str" && value.Tag != "!!timestamp" {
			node.Style = yaml.SingleQuotedStyle
		}
	}
}
