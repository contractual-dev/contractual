// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"encoding/json"
	"github.com/contractual-dev/contractual/internal/workspace"
)

type ContractListOptions struct {
	Name string
	JSON bool
}

func (r Runtime) ContractList(options ContractListOptions) int {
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
			r.Output.Errorln(err)
			return 2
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
