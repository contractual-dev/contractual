// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"github.com/contractual-dev/contractual/native/packages/cli/config"
	"github.com/contractual-dev/contractual/native/packages/cli/core"
	"github.com/contractual-dev/contractual/native/packages/cli/presentation"
	"github.com/contractual-dev/contractual/native/packages/types"
)

type DiffOptions struct {
	Contract string
	Format   string
	Severity string
	Verbose  bool
}

// Diff shows classified changes. Exit codes distinguish configuration errors
// (2) from comparison errors (3); differences themselves are informational.
func (r Runtime) Diff(options DiffOptions) int {
	cfg, err := r.loadGovernanceConfigWithSpinner()
	if err != nil {
		return 2
	}

	out := r.Output
	spinner := out.StartSpinner("Comparing specs against snapshots...")
	diff, err := core.DiffContracts(cfg, selectedDiffOptions(options.Contract))
	if err != nil {
		spinner.Fail("Comparison failed")
		out.Errorln(out.Red("Error:"), err.Error())
		return 3
	}

	spinner.Succeed("Comparison complete")
	out.Println()
	severity := options.Severity
	if severity == "" {
		severity = "all"
	}
	results := presentation.FilterBySeverity(diff.Results, severity)
	if options.Format == "json" {
		output, err := presentation.FormatDiffJSON(results)
		if err != nil {
			spinner.Fail("Comparison failed")
			out.Errorln(out.Red("Error:"), err.Error())
			return 3
		}
		out.Println(output)
	} else {
		out.FormatDiffText(results, options.Verbose)
	}
	return 0
}

func selectedDiffOptions(contract string) core.DiffOptions {
	options := core.DiffOptions{IncludeEmpty: true}
	if contract != "" {
		options.Contracts = []string{contract}
	}
	return options
}

func (r Runtime) loadGovernanceConfigWithSpinner() (types.ResolvedConfig, error) {
	out := r.Output
	spinner := out.StartSpinner("Loading configuration...")
	cfg, err := config.LoadConfigWithWarnings(r.Cwd, out.Err)
	if err != nil {
		spinner.Fail("Failed to load configuration")
		out.Errorln(out.Red(err.Error()))
	} else {
		spinner.Succeed("Configuration loaded")
	}
	return cfg, err
}
