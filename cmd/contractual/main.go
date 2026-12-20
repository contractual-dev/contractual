// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"os"

	"github.com/contractual-dev/contractual/native/packages/cli"
	"github.com/contractual-dev/contractual/native/packages/cli/commands"
	"github.com/contractual-dev/contractual/native/packages/cli/presentation"
	"github.com/contractual-dev/contractual/native/packages/cli/prompts"
	releaseVersion "github.com/contractual-dev/contractual/native/version"
)

// version is injected by the reviewed native release build.
var version string

func main() {
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(2)
	}
	runtime := commands.Runtime{
		Cwd: cwd, Input: os.Stdin,
		Output: presentation.Output{
			Out: os.Stdout, Err: os.Stderr,
			Color: presentation.ColorEnabled(os.LookupEnv, prompts.IsTerminal(os.Stdout)),
		},
	}
	os.Exit(cli.Run(os.Args[1:], runtime, releaseVersion.Current(version)))
}
