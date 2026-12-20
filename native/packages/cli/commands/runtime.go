// SPDX-License-Identifier: Apache-2.0

// Package commands implements Contractual's native CLI commands. Command
// options and output are independent of the argument parser.
package commands

import (
	"io"

	"github.com/contractual-dev/contractual/native/packages/cli/presentation"
)

// Runtime provides the command's working directory and streams.
type Runtime struct {
	Cwd    string
	Input  io.Reader
	Output presentation.Output
}
