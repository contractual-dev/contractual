// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/contractual-dev/contractual/internal/workspace"
	"github.com/contractual-dev/contractual/packages/cli/utils"
)

type projectStatusReport struct {
	ReportVersion string             `json:"reportVersion"`
	Command       string             `json:"command"`
	Success       bool               `json:"success"`
	Project       *workspace.Project `json:"project,omitempty"`
	Error         *workspace.Problem `json:"error,omitempty"`
}

func inspectProject(cwd string, operands []string) (workspace.Project, *workspace.Problem) {
	if len(operands) != 0 {
		return workspace.Project{}, &workspace.Problem{Code: "invalid-arguments", Message: fmt.Sprintf("project status takes no arguments, got %q", operands[0])}
	}
	marker := utils.FindAncestorEntry([]string{"contractual.yaml", "contractual.yml", utils.CONTRACTUAL_DIR}, cwd)
	if marker == "" {
		return workspace.Project{}, &workspace.Problem{Code: "project-not-found", Message: "project not found: expected contractual.yaml or .contractual"}
	}
	root, err := os.OpenRoot(filepath.Dir(marker))
	if err != nil {
		return workspace.Project{}, &workspace.Problem{Code: "read-error", Location: filepath.Dir(marker), Message: err.Error()}
	}
	defer root.Close()
	return workspace.Inspect(root.FS())
}

// ProjectStatus reports directory-based versions and service declarations.
// Legacy status continues to report the shared registry and pending changesets.
func (r Runtime) ProjectStatus(format string, operands []string) int {
	out := r.Output
	if format != "text" && format != "json" {
		out.Errorln("Error: --format must be text or json")
		return 1
	}
	project, err := inspectProject(r.Cwd, operands)
	if format == "json" {
		report := projectStatusReport{ReportVersion: "1", Command: "project status", Success: err == nil, Error: err}
		if err == nil {
			report.Project = &project
		}
		if writeErr := json.NewEncoder(out.Out).Encode(report); writeErr != nil {
			out.Errorln("Error:", writeErr)
			return 1
		}
	}
	if err != nil {
		out.Errorln("Error:", err)
		return 1
	}
	if format == "json" {
		return 0
	}

	out.Println(out.Bold("Contracts"))
	if len(project.Contracts) == 0 {
		out.Println("  No local contracts")
	}
	for _, contract := range project.Contracts {
		out.Println("  "+contract.Name, "v"+contract.Version, "("+contract.Entrypoint+")")
	}
	if len(project.Services) > 0 {
		out.Println(out.Bold("Services"))
	}
	for _, service := range project.Services {
		out.Println("  " + service.Name)
		if len(service.Provides) > 0 {
			out.Println("    Provides:", strings.Join(service.Provides, ", "))
		}
		if len(service.Consumes) > 0 {
			out.Println("    Consumes:", strings.Join(service.Consumes, ", "))
		}
	}
	return 0
}
