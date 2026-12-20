// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"fmt"
	"slices"
	"strings"

	"github.com/contractual-dev/contractual/native/packages/cli/config"
	"github.com/contractual-dev/contractual/native/packages/cli/core"
	"github.com/contractual-dev/contractual/native/packages/cli/presentation"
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

	var statuses []core.LintStatus
	var progress func(types.ResolvedContract, core.LintStatus)
	if options.Format == "json" {
		progress = func(_ types.ResolvedContract, status core.LintStatus) {
			if status != core.LintDisabled {
				statuses = append(statuses, status)
			}
		}
	} else if spinner != nil {
		progress = func(contract types.ResolvedContract, status core.LintStatus) {
			spinner.SetText("Linting " + contract.Name + "...")
			switch status {
			case core.LintDisabled:
				spinner.Persist(out.Dim("-"), contract.Name+": "+out.Dim("linting disabled"))
				spinner.Start()
			case core.LintUnavailable:
				spinner.Persist(out.Yellow("!"), contract.Name+": "+out.Yellow("no linter available for "+string(contract.Type)))
				spinner.Start()
			}
		}
	}

	output := lintCommandResult{Results: core.LintContractsWithProgress(contracts, progress)}
	for _, result := range output.Results {
		output.Errors += len(result.Errors)
		output.Warnings += len(result.Warnings)
	}

	if spinner != nil {
		spinner.Stop()
	}
	if options.Format == "json" {
		encoded, err := formatLintJSON(output, statuses)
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

// The unavailable-linter diagnostic was constructed in a different field
// order from execution errors and diagnostics returned by real linters.
// Preserve that order in the CLI JSON without changing the shared issue type.
type unavailableLintIssue struct {
	Path     string             `json:"path"`
	Severity types.LintSeverity `json:"severity"`
	Message  string             `json:"message"`
}

type unavailableLintResult struct {
	Contract string                            `json:"contract"`
	SpecPath string                            `json:"specPath"`
	Errors   types.Array[unavailableLintIssue] `json:"errors"`
	Warnings types.Array[types.LintIssue]      `json:"warnings"`
}

func formatLintJSON(output lintCommandResult, statuses []core.LintStatus) (string, error) {
	results := make(types.Array[any], 0, len(output.Results))
	for i, result := range output.Results {
		if statuses[i] != core.LintUnavailable {
			results = append(results, result)
			continue
		}
		issue := result.Errors[0]
		results = append(results, unavailableLintResult{
			Contract: result.Contract,
			SpecPath: result.SpecPath,
			Errors: types.Array[unavailableLintIssue]{
				{Path: issue.Path, Severity: issue.Severity, Message: issue.Message},
			},
			Warnings: result.Warnings,
		})
	}
	return presentation.JSON(struct {
		Results  types.Array[any] `json:"results"`
		Errors   int              `json:"errors"`
		Warnings int              `json:"warnings"`
	}{Results: results, Errors: output.Errors, Warnings: output.Warnings}, true)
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
