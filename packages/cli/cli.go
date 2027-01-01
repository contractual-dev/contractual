// SPDX-License-Identifier: Apache-2.0

// Package cli exposes the native Contractual command entry point.
package cli

import (
	"encoding/json"

	"github.com/contractual-dev/contractual/packages/cli/action"
	"github.com/contractual-dev/contractual/packages/cli/arguments"
	"github.com/contractual-dev/contractual/packages/cli/commands"
)

// Run parses command-line arguments and executes the selected native command.
// It returns the process exit code without calling os.Exit, so callers can
// exercise commands with explicit streams and working directories.
func Run(args []string, runtime commands.Runtime, version string) int {
	// The separately versioned GitHub Action uses a machine-readable protocol.
	// Keep it out of the existing human-facing help and command set.
	if len(args) > 0 && args[0] == "action" {
		return action.Run(args[1:], runtime)
	}
	invocation, err := arguments.Parse(args)
	if err != nil {
		runtime.Output.Errorln(err.Error())
		return 1
	}
	switch invocation.Action {
	case arguments.ShowVersion:
		runtime.Output.Println(version)
		return 0
	case arguments.ShowHelp:
		if invocation.ExitCode != 0 {
			runtime.Output.Err.Write([]byte(arguments.Help(invocation.Command)))
		} else {
			runtime.Output.Out.Write([]byte(arguments.Help(invocation.Command)))
		}
		return invocation.ExitCode
	}

	if invocation.String("format") == "json" && reportCommand(invocation.Command) {
		return runReport(invocation, runtime)
	}
	return dispatch(invocation, runtime)
}

// These top-level commands read the legacy snapshot configuration. Redirect
// instead of silently translating their flags, output and comparison baseline.
var workspaceAlternatives = map[string]string{
	"status":    "project status",
	"lint":      "contract lint [name]",
	"diff":      "contract diff <name>",
	"breaking":  "contract breaking <name>",
	"changeset": "changeset add --contract <name> --bump <level> --message <summary>",
}

func dispatch(invocation arguments.Invocation, runtime commands.Runtime) int {
	if replacement, ok := workspaceAlternatives[invocation.Command]; ok && isWorkspace(runtime) {
		msg := "This workspace uses grouped commands. Run contractual " + replacement + "."
		if invocation.Command == "lint" && invocation.String("format") == "json" {
			// Preserve the legacy lint error envelope.
			if err := json.NewEncoder(runtime.Output.Out).Encode(map[string]string{"error": msg}); err != nil {
				runtime.Output.Errorln(err)
			}
		} else {
			runtime.Output.Errorln(msg)
		}
		if invocation.Command == "diff" {
			return 2
		}
		return 1
	}

	switch invocation.Command {
	case "contract lint", "contract sync", "contract remove", "package init", "changeset add", "changeset plan", "changeset apply":
		return workspaceCommand(invocation, runtime)
	case "version", "pre enter", "pre exit", "pre status":
		if isWorkspace(runtime) {
			return workspaceCommand(invocation, runtime)
		}
	case "release list", "release inspect", "release plan", "release publish", "release verify", "package export":
		return runtime.Release(commands.ReleaseOptions{Command: invocation.Command, Operands: invocation.Operands, Format: invocation.String("format"), Output: invocation.String("output")})
	}
	switch invocation.Command {
	case "init", "project init", "contract add":
		for _, key := range []string{"path", "name", "package-name", "provider", "initial-version"} {
			if value, set := invocation.Options[key]; set && value == "" {
				runtime.Output.Errorln("Error: --" + key + " requires a value")
				return 1
			}
		}
		return runtime.Setup(commands.SetupOptions{
			Command: invocation.Command, Operands: invocation.Operands,
			Name: invocation.String("name"), Path: invocation.String("path"),
			InitialVersion: invocation.String("initial-version"),
			PackageName:    invocation.String("package-name"),
			Provider:       invocation.String("provider"),
			Format:         invocation.String("format"), DryRun: invocation.Bool("dry-run"),
			Yes: invocation.Bool("yes"),
		})
	case "contract diff", "contract breaking":
		return compareContract(invocation, runtime)
	case "contract approved":
		if len(invocation.Operands) != 1 || invocation.Operands[0] == "" || invocation.String("commit") == "" {
			runtime.Output.Errorln("Usage: contractual contract approved <name> --commit <sha>")
			return 1
		}
		data, err := action.ReadApprovedFile(runtime.Cwd, invocation.Operands[0], invocation.String("commit"))
		if err != nil {
			runtime.Output.Errorln("Error:", err)
			return 1
		}
		if _, err := runtime.Output.Out.Write([]byte(data)); err != nil {
			runtime.Output.Errorln("Error:", err)
			return 1
		}
		return 0
	case "contract context":
		return contractContext(invocation, runtime)
	case "contract list":
		if len(invocation.Operands) > 1 || (invocation.String("format") != "" && invocation.String("format") != "text" && invocation.String("format") != "json") {
			runtime.Output.Errorln("Expected contract list [name] [--format text|json]")
			return 2
		}
		name := ""
		if len(invocation.Operands) > 0 {
			name = invocation.Operands[0]
		}
		return runtime.ContractList(commands.ContractListOptions{
			Name: name, JSON: invocation.Bool("json") || invocation.String("format") == "json",
		})
	case "lint":
		return runtime.Lint(commands.LintOptions{
			Contract: invocation.String("contract"), Format: invocation.String("format"),
			FailOnWarn: invocation.Bool("fail-on-warn"),
		})
	case "diff":
		return runtime.Diff(commands.DiffOptions{
			Contract: invocation.String("contract"), Format: invocation.String("format"),
			Severity: invocation.String("severity"), Verbose: invocation.Bool("verbose"),
		})
	case "breaking":
		return runtime.Breaking(commands.BreakingOptions{
			Contract: invocation.String("contract"), Format: invocation.String("format"),
			FailOn: invocation.String("fail-on"),
		})
	case "changeset":
		return runtime.Changeset()
	case "version":
		return runtime.Version(commands.VersionOptions{
			Yes: invocation.Bool("yes"), DryRun: invocation.Bool("dry-run"),
			JSON: invocation.Bool("json"), SyncVersion: !invocation.Bool("no-sync-version"),
		})
	case "pre enter":
		return runtime.PreEnter(invocation.Operands[0])
	case "pre exit":
		return runtime.PreExit()
	case "pre status":
		return runtime.PreStatus()
	case "project status":
		return runtime.ProjectStatus(invocation.String("format"), invocation.Operands)
	case "registry inspect", "registry diff", "registry list":
		return runtime.Registry(commands.RegistryOptions{
			Command: invocation.Command, Format: invocation.String("format"), Operands: invocation.Operands,
			Locked: invocation.Bool("locked"), From: invocation.String("from"), To: invocation.String("to"),
		})
	case "status":
		return runtime.Status()
	default:
		runtime.Output.Errorln("error: unknown command '" + invocation.Command + "'")
		return 1
	}
}
