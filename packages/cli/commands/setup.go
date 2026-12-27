// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/contractual-dev/contractual/internal/workspace"
	"github.com/contractual-dev/contractual/packages/cli/prompts"
	"github.com/contractual-dev/contractual/packages/cli/utils"
)

func workspaceDir(cwd string) string {
	marker := utils.FindAncestorEntry([]string{"contractual.yaml", "contractual.yml", utils.CONTRACTUAL_DIR}, cwd)
	if marker == "" {
		return ""
	}
	dir := filepath.Dir(marker)
	if filepath.Base(marker) != utils.CONTRACTUAL_DIR {
		// Only explicit legacy registrations may use the snapshot writer.
		if info, err := os.Lstat(marker); err != nil || !info.Mode().IsRegular() {
			return dir // Workspace loading reports the invalid file without following it.
		}
		data, err := os.ReadFile(marker)
		if err == nil && workspace.IsLegacyConfig(data) {
			return ""
		}
		return dir
	}
	if _, err := os.Lstat(filepath.Join(marker, "contracts")); errors.Is(err, os.ErrNotExist) {
		return ""
	}
	return dir
}

// Setup registers an original document in place, without invoking the legacy
// snapshot or synchronization lifecycle.
func (r Runtime) Setup(options ContractAddOptions) int {
	fail := func(err error) int {
		if errors.Is(err, io.EOF) {
			err = errors.New("setup cancelled before confirmation")
		}
		r.Output.Errorln("Error:", err)
		return 1
	}
	if len(options.Operands) > 0 {
		return fail(fmt.Errorf("unexpected argument %q", options.Operands[0]))
	}
	if options.Path != "" || options.Type != "" || options.SkipValidation {
		return fail(errors.New("--path, --type and --skip-validation are legacy options; place the original in .contractual/contracts/<name>"))
	}
	if !contractNamePattern.MatchString(options.Name) {
		return fail(errors.New("--name must specify a valid contract directory name"))
	}
	unattended := options.Yes || prompts.IsCI()
	if unattended && options.InitialVersion == "" {
		return fail(errors.New("--initial-version is required for unattended setup"))
	}
	root, err := os.OpenRoot(r.Cwd)
	if err != nil {
		return fail(err)
	}
	defer root.Close()
	dir, choices, err := workspace.OpenForSetup(root, options.Name)
	if err != nil {
		return fail(err)
	}
	defer dir.Close()

	p := prompts.Prompter{Input: r.Input, Output: r.Output.Out}
	ask := prompts.Options{Interactive: true}
	version := options.InitialVersion
	if version == "" {
		version, err = p.InputText("Initial version: "+strings.Join(choices, ", ")+" version", choices[0], ask)
		if err != nil {
			return fail(err)
		}
	}
	pkg := options.PackageName
	if !unattended && pkg == "" {
		enable, err := p.Confirm("Set up npm?", false, ask)
		if err != nil {
			return fail(err)
		}
		if enable {
			pkg, err = p.InputText("Scoped npm package name (e.g. @scope/"+options.Name+"):", "", ask)
			if err != nil {
				return fail(err)
			}
			if pkg == "" {
				return fail(errors.New("a scoped npm package name is required"))
			}
		}
	}
	if err := workspace.Register(dir, version, pkg); err != nil {
		return fail(err)
	}
	r.Output.Println("Registered", options.Name, version)
	return 0
}

func (r Runtime) listWorkspace(options ContractListOptions) int {
	project, problem := inspectProject(r.Cwd, nil)
	if problem != nil {
		r.Output.Errorln("Error:", problem)
		return 1
	}
	contracts := project.Contracts
	if options.Name != "" {
		contracts = nil
		for _, c := range project.Contracts {
			if c.Name == options.Name {
				contracts = []workspace.Contract{c}
				break
			}
		}
		if len(contracts) == 0 {
			r.Output.Errorln("Contract not found:", options.Name)
			return 1
		}
	}
	if options.JSON {
		if err := json.NewEncoder(r.Output.Out).Encode(contracts); err != nil {
			return r.commandError(err)
		}
		return 0
	}
	if len(contracts) == 0 {
		r.Output.Println("No local contracts")
	}
	for _, c := range contracts {
		label := c.PackageName
		if label == "" {
			label = "Git-only"
		}
		r.Output.Println(c.Name, c.Version, label)
	}
	return 0
}
