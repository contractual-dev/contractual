// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"fmt"
	"slices"
	"strings"

	"github.com/contractual-dev/contractual/native/packages/cli/config"
	"github.com/contractual-dev/contractual/native/packages/cli/presentation"
	"github.com/contractual-dev/contractual/native/packages/governance"
	"github.com/contractual-dev/contractual/native/packages/types"
)

type LintOptions struct {
	Contract   string
	Format     string
	FailOnWarn bool
}

type lintCommandResult struct {
	Results  types.Array[types.LintResult] `json:"results"`
	Errors   int                           `json:"errors"`
	Warnings int                           `json:"warnings"`
}

// Lint runs the configured linters, accumulating issues across all selected
// contracts, including unavailable or failed lint engines.
func (r Runtime) Lint(options LintOptions) int {
	out := r.Output
	cfg, err := config.LoadConfigWithWarnings(r.Cwd, out.Err)
	if err != nil {
		return r.lintError(options.Format, err.Error())
	}

	contracts := cfg.Contracts
	if options.Contract != "" {
		contracts = slices.DeleteFunc(contracts, func(contract types.ResolvedContract) bool {
			return contract.Name != options.Contract
		})
		if len(contracts) == 0 {
			return r.lintError(options.Format, fmt.Sprintf(`Contract "%s" not found`, options.Contract))
		}
	}

	if len(contracts) == 0 {
		if options.Format == "json" {
			encoded, err := presentation.JSON(lintCommandResult{}, false)
			if err != nil {
				return r.lintError(options.Format, err.Error())
			}
			out.Println(encoded)
		} else {
			out.PrintWarning("No contracts configured")
		}
		return 0
	}

	var spinner *presentation.Spinner
	if options.Format == "" || options.Format == "text" {
		spinner = out.StartSpinner("Linting contracts...")
	}

	var output lintCommandResult
	for _, contract := range contracts {
		if spinner != nil {
			spinner.SetText("Linting " + contract.Name + "...")
		}
		if contract.Lint.Or(types.ToolOverride{}).Disabled() {
			if spinner != nil {
				spinner.Persist(out.Dim("-"), contract.Name+": "+out.Dim("linting disabled"))
				spinner.Start()
			}
			continue
		}

		var result types.LintResult
		linter := governance.GetLinter(contract.Type, contract.Lint)
		if linter == nil {
			result = lintFailure(contract, fmt.Sprintf("No linter available for %s. Configure a custom lint command or set lint: false.", contract.Type))
			if spinner != nil {
				spinner.Persist(out.Yellow("!"), contract.Name+": "+out.Yellow("no linter available for "+string(contract.Type)))
				spinner.Start()
			}
		} else {
			result, err = linter(contract.AbsolutePath, nil)
			if err != nil {
				result = lintFailure(contract, err.Error())
			}
		}
		result.Contract = contract.Name
		output.Results = append(output.Results, result)
		output.Errors += len(result.Errors)
		output.Warnings += len(result.Warnings)
	}

	if spinner != nil {
		spinner.Stop()
	}
	if options.Format == "json" {
		encoded, err := presentation.JSON(output, true)
		if err != nil {
			return r.lintError(options.Format, err.Error())
		}
		out.Println(encoded)
	} else {
		printLintResults(out, output)
	}

	if output.Errors > 0 || (options.FailOnWarn && output.Warnings > 0) {
		return 1
	}
	return 0
}

func (r Runtime) lintError(format, message string) int {
	if format == "json" {
		// A single string field is always JSON-serializable.
		encoded, _ := presentation.JSON(struct {
			Error string `json:"error"`
		}{Error: message}, false)
		r.Output.Println(encoded)
	} else {
		r.Output.PrintError(message)
	}
	return 1
}

func lintFailure(contract types.ResolvedContract, message string) types.LintResult {
	return types.LintResult{
		Contract: contract.Name,
		SpecPath: contract.AbsolutePath,
		Errors:   types.Array[types.LintIssue]{{Message: message, Severity: types.LintSeverityError}},
	}
}

func printLintResults(out presentation.Output, output lintCommandResult) {
	out.Println()
	for _, result := range output.Results {
		if len(result.Errors) == 0 && len(result.Warnings) == 0 {
			out.PrintSuccess(result.Contract + ": No issues found")
			continue
		}

		var summary []string
		if len(result.Errors) > 0 {
			summary = append(summary, out.Red(fmt.Sprintf("%d error(s)", len(result.Errors))))
		}
		if len(result.Warnings) > 0 {
			summary = append(summary, out.Yellow(fmt.Sprintf("%d warning(s)", len(result.Warnings))))
		}
		out.Println(out.Bold(result.Contract) + ": " + strings.Join(summary, ", "))
		for _, issue := range result.Errors {
			printLintIssue(out, out.Red("error"), issue)
		}
		for _, issue := range result.Warnings {
			printLintIssue(out, out.Yellow("warn")+" ", issue)
		}
		out.Println()
	}
	if len(output.Results) > 0 {
		out.Println(out.Dim(fmt.Sprintf("Checked %d contract(s): %d error(s), %d warning(s)",
			len(output.Results), output.Errors, output.Warnings)))
	}
}

func printLintIssue(out presentation.Output, label string, issue types.LintIssue) {
	location, rule := "", ""
	if issue.Path != "" {
		location = out.Dim("[" + issue.Path + "]")
	}
	if value := issue.Rule.Or(""); value != "" {
		rule = out.Dim("(" + value + ")")
	}
	out.Println("  " + label + " " + location + " " + issue.Message + " " + rule)
}
