// SPDX-License-Identifier: Apache-2.0

package governance

import (
	"context"
	"os"
	"os/exec"
	"syscall"
)

func shellCommand(ctx context.Context, command string) *exec.Cmd {
	shell := os.Getenv("ComSpec")
	if shell == "" {
		shell = "cmd.exe"
	}
	cmd := exec.CommandContext(ctx, shell, "/d", "/s", "/c", command)
	// cmd.exe parses quotes differently from the Windows C runtime. Node's
	// shell invocation passes the complete command wrapped in double quotes.
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `"` + shell + `" /d /s /c "` + command + `"`}
	return cmd
}
