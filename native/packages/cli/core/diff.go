// SPDX-License-Identifier: Apache-2.0

// Package core coordinates governance across configured contracts.
package core

import (
	"errors"
	"fmt"
	"slices"

	"github.com/contractual-dev/contractual/native/packages/cli/utils"
	"github.com/contractual-dev/contractual/native/packages/governance"
	"github.com/contractual-dev/contractual/native/packages/types"
)

// DiffOptions controls contract selection and whether unchanged contracts
// are included in the results.
type DiffOptions struct {
	Contracts    []string
	IncludeEmpty bool
}

type DiffContractsResult struct {
	Results        []types.DiffResult
	ContractualDir string
}

// DiffContracts compares the configured specs with their last versioned
// snapshots, in configuration order.
func DiffContracts(config types.ResolvedConfig, options DiffOptions) (DiffContractsResult, error) {
	dir := utils.FindContractualDir(config.ConfigDir)
	if dir == "" {
		return DiffContractsResult{}, errors.New("No .contractual directory found. Run `contractual init` first.")
	}

	for _, name := range options.Contracts {
		if !slices.ContainsFunc(config.Contracts, func(contract types.ResolvedContract) bool {
			return contract.Name == name
		}) {
			return DiffContractsResult{}, fmt.Errorf(`Contract "%s" not found in configuration.`, name)
		}
	}

	results := make([]types.DiffResult, 0, len(config.Contracts))
	for _, contract := range config.Contracts {
		if len(options.Contracts) > 0 && !slices.Contains(options.Contracts, contract.Name) {
			continue
		}
		result, err := diffSingleContract(contract, dir)
		if err != nil {
			return DiffContractsResult{}, err
		}
		if options.IncludeEmpty || len(result.Changes) > 0 {
			results = append(results, result)
		}
	}
	return DiffContractsResult{Results: results, ContractualDir: dir}, nil
}

func diffSingleContract(contract types.ResolvedContract, dir string) (types.DiffResult, error) {
	snapshot := utils.GetSnapshotPath(contract.Name, dir)
	if snapshot == "" || contract.Breaking.Or(types.ToolOverride{}).Disabled() {
		return types.DiffResult{
			Contract:      contract.Name,
			SuggestedBump: types.SuggestedBumpNone,
		}, nil
	}

	differ := governance.GetDiffer(contract.Type, contract.Breaking)
	if differ == nil {
		return types.DiffResult{}, fmt.Errorf("No differ available for %s contract %q. Configure a custom breaking command or set breaking: false explicitly.", contract.Type, contract.Name)
	}

	result, err := differ(snapshot, contract.AbsolutePath, nil)
	if err != nil {
		return types.DiffResult{}, err
	}
	result.Contract = contract.Name
	return result, nil
}
