// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/contractual-dev/contractual/native/packages/cli/core"
	"github.com/contractual-dev/contractual/native/packages/cli/presentation"
	"github.com/contractual-dev/contractual/native/packages/types"
)

type BreakingOptions struct {
	Contract string
	Format   string
	FailOn   string
}

type breakingCommandResult struct {
	HasBreaking bool                          `json:"hasBreaking"`
	Results     types.Array[types.DiffResult] `json:"results"`
}

// Breaking checks changes against the selected failure threshold.
func (r Runtime) Breaking(options BreakingOptions) int {
	cfg, err := r.loadGovernanceConfigWithSpinner()
	if err != nil {
		return 1
	}

	out := r.Output
	spinner := out.StartSpinner("Checking for breaking changes...")
	diff, err := core.DiffContracts(cfg, selectedDiffOptions(options.Contract))
	if err != nil {
		spinner.Fail("Failed to check for breaking changes")
		out.Errorln(out.Red("Error:"), err.Error())
		return 1
	}

	hasBreaking := slices.ContainsFunc(diff.Results, func(result types.DiffResult) bool {
		return result.Summary.Breaking > 0
	})
	if hasBreaking {
		spinner.Fail("Breaking changes detected")
	} else {
		spinner.Succeed("No breaking changes")
	}

	out.Println()
	if options.Format == "json" {
		output, err := presentation.JSON(breakingCommandResult{HasBreaking: hasBreaking, Results: diff.Results}, true)
		if err != nil {
			spinner.Fail("Failed to check for breaking changes")
			out.Errorln(out.Red("Error:"), err.Error())
			return 1
		}
		out.Println(output)
	} else {
		printBreakingResults(out, diff.Results)
	}

	shouldFail := hasBreaking
	switch options.FailOn {
	case "any":
		shouldFail = slices.ContainsFunc(diff.Results, func(result types.DiffResult) bool {
			return len(result.Changes) > 0
		})
	case "non-breaking":
		shouldFail = slices.ContainsFunc(diff.Results, func(result types.DiffResult) bool {
			return result.Summary.Breaking > 0 || result.Summary.NonBreaking > 0
		})
	}
	if shouldFail {
		return 1
	}
	return 0
}

func printBreakingResults(out presentation.Output, results []types.DiffResult) {
	if len(results) == 0 {
		out.Println(out.Gray("No contracts were checked."))
		return
	}

	for _, result := range results {
		out.Println(out.Bold(out.Underline(result.Contract)))
		out.Println()
		if len(result.Changes) == 0 {
			out.Println(out.Gray("  No changes detected."))
			out.Println()
			continue
		}

		summary := result.Summary
		out.Println(fmt.Sprintf("  Summary: %s breaking, %s non-breaking, %s patch, %s unknown",
			out.Red(strconv.Itoa(summary.Breaking)), out.Yellow(strconv.Itoa(summary.NonBreaking)),
			out.Green(strconv.Itoa(summary.Patch)), out.Gray(strconv.Itoa(summary.Unknown))))
		out.Println("  Suggested bump: " + out.Cyan(string(result.SuggestedBump)))
		out.Println()

		for _, severity := range []types.ChangeSeverity{
			types.SeverityBreaking, types.SeverityNonBreaking, types.SeverityPatch, types.SeverityUnknown,
		} {
			hasChanges := false
			for _, change := range result.Changes {
				if change.Severity != severity {
					continue
				}
				if !hasChanges {
					out.Println("  " + out.FormatSeverity(severity) + " Changes:")
					hasChanges = true
				}
				out.Println("    - " + change.Path + ": " + change.Message)
			}
			if hasChanges {
				out.Println()
			}
		}
	}
}
