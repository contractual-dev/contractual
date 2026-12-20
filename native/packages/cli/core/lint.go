// SPDX-License-Identifier: Apache-2.0

package core

import (
	"fmt"

	"github.com/contractual-dev/contractual/native/packages/governance"
	"github.com/contractual-dev/contractual/native/packages/types"
)

// LintStatus describes the linter lookup for a contract.
type LintStatus string

const (
	LintRunning     LintStatus = "running"
	LintDisabled    LintStatus = "disabled"
	LintUnavailable LintStatus = "unavailable"
)

// LintContracts runs the configured linters in configuration order. Disabled
// contracts are omitted; unavailable and failed linters produce error results.
func LintContracts(contracts []types.ResolvedContract) []types.LintResult {
	return LintContractsWithProgress(contracts, nil)
}

// LintContractsWithProgress also reports each contract's lookup status before
// invoking its linter, allowing callers to display progress independently.
func LintContractsWithProgress(contracts []types.ResolvedContract, progress func(types.ResolvedContract, LintStatus)) []types.LintResult {
	results := make([]types.LintResult, 0, len(contracts))
	for _, contract := range contracts {
		status := LintRunning
		var linter types.LintFn
		if contract.Lint.Or(types.ToolOverride{}).Disabled() {
			status = LintDisabled
		} else {
			linter = governance.GetLinter(contract.Type, contract.Lint)
			if linter == nil {
				status = LintUnavailable
			}
		}

		if progress != nil {
			progress(contract, status)
		}

		var result types.LintResult
		switch status {
		case LintDisabled:
			continue
		case LintUnavailable:
			result = lintFailure(contract, fmt.Sprintf("No linter available for %s. Configure a custom lint command or set lint: false.", contract.Type))
		default:
			var err error
			result, err = linter(contract.AbsolutePath, nil)
			if err != nil {
				result = lintFailure(contract, err.Error())
			}
		}
		result.Contract = contract.Name
		results = append(results, result)
	}
	return results
}

func lintFailure(contract types.ResolvedContract, message string) types.LintResult {
	return types.LintResult{
		Contract: contract.Name,
		SpecPath: contract.AbsolutePath,
		Errors:   types.Array[types.LintIssue]{{Message: message, Severity: types.LintSeverityError}},
	}
}
