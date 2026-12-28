// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/contractual-dev/contractual/packages/cli/action"
	"github.com/contractual-dev/contractual/packages/cli/arguments"
	"github.com/contractual-dev/contractual/packages/cli/commands"
)

func compareContract(inv arguments.Invocation, r commands.Runtime) int {
	format := inv.String("format")
	result := action.ContractComparison{Status: "unavailable", Findings: []action.ContractFinding{}}
	var err error
	switch {
	case format != "json" && format != "text":
		err = errors.New("--format must be text or json")
	case len(inv.Operands) != 1 || strings.TrimSpace(inv.Operands[0]) == "":
		err = fmt.Errorf("%s takes one local contract name", inv.Command)
	default:
		if since, set := inv.Options["since"]; set && strings.TrimSpace(since) == "" {
			err = errors.New("--since needs a revision")
		} else {
			result, err = action.CompareContract(r.Cwd, inv.Operands[0], inv.String("since"))
		}
	}
	code, diagnostic := 0, ""
	if err != nil {
		code, diagnostic = 2, err.Error()
	} else if inv.Command == "contract breaking" && result.Compatible != nil && !*result.Compatible {
		code, diagnostic = 1, "breaking changes detected"
	}
	if diagnostic != "" {
		r.Output.Errorln("Error:", fmt.Sprintf("%q", diagnostic))
	}
	if format == "json" {
		report := struct {
			ReportVersion string `json:"reportVersion"`
			Command       string `json:"command"`
			Success       bool   `json:"success"`
			Total         int    `json:"total"`
			Error         string `json:"error,omitempty"`
			action.ContractComparison
		}{"1", inv.Command, code == 0, len(result.Findings), diagnostic, result}
		if err := json.NewEncoder(r.Output.Out).Encode(report); err != nil {
			r.Output.Errorln("Error:", err)
			return 2
		}
	} else if err == nil {
		r.Output.Println(fmt.Sprintf("%q", result.Contract), result.Status, result.BaseSHA)
		if result.Compatible != nil {
			r.Output.Println("Compatible", *result.Compatible, "Suggested bump", result.SuggestedBump)
		}
		for _, finding := range result.Findings {
			r.Output.Println(finding.Severity, finding.Code, fmt.Sprintf("%q %q", finding.Location, finding.Message))
		}
	}
	return code
}
