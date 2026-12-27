// SPDX-License-Identifier: Apache-2.0

// Package action exposes the machine protocol used by Contractual's GitHub
// Action. It delegates governance and versioning to the CLI's native engines.
package action

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"

	"github.com/contractual-dev/contractual/packages/changesets"
	"github.com/contractual-dev/contractual/packages/cli/commands"
	"github.com/contractual-dev/contractual/packages/cli/config"
	"github.com/contractual-dev/contractual/packages/cli/core"
	"github.com/contractual-dev/contractual/packages/cli/utils"
	"github.com/contractual-dev/contractual/packages/governance"
	"github.com/contractual-dev/contractual/packages/types"
)

type inspection struct {
	Config         types.ResolvedConfig             `json:"config"`
	Changesets     types.Array[types.ChangesetFile] `json:"changesets"`
	ContractualDir string                           `json:"contractualDir"`
	Snapshots      types.Object[string]             `json:"snapshots"`
	SnapshotError  string                           `json:"snapshotError,omitempty"`
}

type checkResult struct {
	LintResults types.Array[types.LintResult] `json:"lintResults"`
	DiffResults types.Array[types.DiffResult] `json:"diffResults"`
}

type versionRequest struct {
	PreReleaseTag string `json:"preReleaseTag"`
	SyncVersion   *bool  `json:"syncVersion"`
}

type versionResult struct {
	types.VersionCommandResult
	ContractualDir string `json:"contractualDir"`
}

// Run dispatches a machine operation. Successful requests write one JSON
// value to stdout, including when lint detects errors or the diff is breaking.
// Operational failures write diagnostics to stderr and return a nonzero status.
func Run(args []string, runtime commands.Runtime) int {
	if len(args) != 1 {
		fmt.Fprintln(runtime.Output.Err, "Expected one Action operation: inspect, check, changeset, version, proposal, or publish")
		return 2
	}

	var result any
	var err error
	switch args[0] {
	case "inspect":
		result, err = inspect(runtime)
	case "check":
		result, err = checkRequest(runtime)
	case "changeset":
		result, err = createChangeset(runtime.Input)
	case "proposal":
		result, err = proposal(runtime)
	case "publish":
		return publish(runtime)
	case "version":
		result, err = version(runtime)
	default:
		err = fmt.Errorf("unknown Action operation %q", args[0])
	}
	if err != nil {
		fmt.Fprintln(runtime.Output.Err, err)
		return 1
	}
	encoder := json.NewEncoder(runtime.Output.Out)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(result); err != nil {
		fmt.Fprintln(runtime.Output.Err, err)
		return 1
	}
	return 0
}

func inspect(runtime commands.Runtime) (inspection, error) {
	cfg, err := config.LoadConfigWithWarnings(runtime.Cwd, runtime.Output.Err)
	if err != nil {
		return inspection{}, err
	}
	// The Action checks changesets relative to the resolved configuration.
	files, err := changesets.ReadChangesets(filepath.Join(cfg.ConfigDir, utils.CONTRACTUAL_DIR, utils.CHANGESETS_DIR))
	if err != nil {
		return inspection{}, err
	}
	dir := utils.FindContractualDir(cfg.ConfigDir)
	result := inspection{Config: cfg, Changesets: files, ContractualDir: dir, Snapshots: make(types.Object[string])}
	if dir != "" {
		// Post-release checks the version registry before creating any tags.
		// Preserve that check without making an unrelated PR inspection fail.
		if _, err := changesets.NewVersionManager(dir); err != nil {
			result.SnapshotError = err.Error()
			return result, nil
		}
		for _, contract := range cfg.Contracts {
			if path := utils.GetSnapshotPath(contract.Name, dir); path != "" {
				result.Snapshots[contract.Name] = path
			}
		}
	}
	return result, nil
}

func check(runtime commands.Runtime) (checkResult, error) {
	cfg, err := config.LoadConfigWithWarnings(runtime.Cwd, runtime.Output.Err)
	if err != nil {
		return checkResult{}, err
	}
	lintResults := core.LintContracts(cfg.Contracts)
	// The Action has always required an available differ, even if an enabled
	// contract does not have a snapshot yet.
	for _, contract := range cfg.Contracts {
		if !contract.Breaking.Or(types.ToolOverride{}).Disabled() && governance.GetDiffer(contract.Type, contract.Breaking) == nil {
			return checkResult{}, fmt.Errorf("No differ available for %s. Configure a custom breaking command or set breaking: false.", contract.Type)
		}
	}
	diff, err := core.DiffContracts(cfg, core.DiffOptions{IncludeEmpty: false})
	if err != nil {
		return checkResult{}, err
	}
	return checkResult{LintResults: lintResults, DiffResults: diff.Results}, nil
}

func createChangeset(input io.Reader) (changesets.CreateChangesetResult, error) {
	var request struct {
		Results []types.DiffResult `json:"results"`
	}
	if err := decodeRequest(input, &request); err != nil {
		return changesets.CreateChangesetResult{}, err
	}
	if len(request.Results) == 0 {
		return changesets.CreateChangesetResult{}, errors.New("changeset requires a nonempty results array")
	}
	seen := make(map[string]bool)
	for _, result := range request.Results {
		if result.Contract == "" || len(result.Changes) == 0 || seen[result.Contract] {
			return changesets.CreateChangesetResult{}, errors.New("changeset results must contain distinct contract names and changes")
		}
		seen[result.Contract] = true
		for _, change := range result.Changes {
			if !types.IsChangeSeverity(change.Severity) {
				return changesets.CreateChangesetResult{}, fmt.Errorf("invalid change severity %q", change.Severity)
			}
		}
	}
	return changesets.CreateChangeset(request.Results), nil
}

func version(runtime commands.Runtime) (versionResult, error) {
	var request versionRequest
	if err := decodeRequest(runtime.Input, &request); err != nil {
		return versionResult{}, err
	}
	if request.SyncVersion == nil {
		return versionResult{}, errors.New("version requires a boolean syncVersion")
	}
	cfg, err := config.LoadConfigWithWarnings(runtime.Cwd, runtime.Output.Err)
	if err != nil {
		return versionResult{}, err
	}
	dir := utils.FindContractualDir(cfg.ConfigDir)
	if dir == "" {
		return versionResult{}, errors.New("No .contractual directory found")
	}
	result, err := runtime.ApplyActionVersion(request.PreReleaseTag, *request.SyncVersion)
	return versionResult{VersionCommandResult: result, ContractualDir: dir}, err
}

func decodeRequest(input io.Reader, target any) error {
	if input == nil {
		return errors.New("missing Action request")
	}
	decoder := json.NewDecoder(input)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("invalid Action request: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return errors.New("invalid Action request: expected exactly one JSON value")
	}
	return nil
}
