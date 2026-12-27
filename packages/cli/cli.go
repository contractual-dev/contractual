// SPDX-License-Identifier: Apache-2.0

// Package cli exposes the native Contractual command entry point.
package cli

import (
	"github.com/contractual-dev/contractual/packages/cli/action"
	"github.com/contractual-dev/contractual/packages/cli/arguments"
	"github.com/contractual-dev/contractual/packages/cli/commands"
	"github.com/contractual-dev/contractual/packages/types"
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

func dispatch(invocation arguments.Invocation, runtime commands.Runtime) int {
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
	case "init":
		return runtime.Init(commands.InitOptions{
			InitialVersion: invocation.String("initial-version"),
			Versioning:     types.VersioningMode(invocation.String("versioning")),
			Yes:            invocation.Bool("yes"),
			Force:          invocation.Bool("force"),
		})
	case "project init", "contract add":
		if name, supplied := invocation.Options["package-name"]; supplied && name == "" {
			runtime.Output.Errorln("Error: --package-name requires a scoped npm package name")
			return 1
		}
		opts := commands.ContractAddOptions{
			PackageName:    invocation.String("package-name"),
			Operands:       invocation.Operands,
			Name:           invocation.String("name"),
			Type:           types.ContractType(invocation.String("type")),
			Path:           invocation.String("path"),
			InitialVersion: invocation.String("initial-version"),
			SkipValidation: invocation.Bool("skip-validation"),
			Yes:            invocation.Bool("yes"),
		}
		if invocation.Command == "project init" {
			return runtime.Setup(opts)
		}
		return runtime.ContractAdd(opts)
	case "contract diff", "contract breaking":
		return compareContract(invocation, runtime)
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
