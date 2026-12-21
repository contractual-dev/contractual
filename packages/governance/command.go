// SPDX-License-Identifier: Apache-2.0

package governance

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

const (
	defaultCommandTimeout = 60 * time.Second
	maxCommandBuffer      = 1024 * 1024 // Node execSync's per-stream maxBuffer.
)

// ExecuteCustomCommand executes a shell command, using a 60-second timeout by
// default. An optional zero duration disables the timeout. A command that
// writes stdout can report diagnostics with a nonzero exit code.
func ExecuteCustomCommand(command string, timeout ...time.Duration) (string, error) {
	duration := defaultCommandTimeout
	if len(timeout) > 0 {
		duration = timeout[0]
	}
	if duration < 0 {
		return "", commandError(command, "unknown", "timeout must be non-negative")
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if duration > 0 {
		timer := time.AfterFunc(duration, cancel)
		defer timer.Stop()
	}

	cmd := shellCommand(ctx, command)
	// Bound the wait for a process that ignores cancellation.
	cmd.WaitDelay = 100 * time.Millisecond
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", commandError(command, "unknown", err.Error())
	}
	defer stdout.Close()
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return "", commandError(command, "unknown", err.Error())
	}
	defer stderr.Close()
	if err := cmd.Start(); err != nil {
		return "", commandError(command, "unknown", err.Error())
	}

	// A shell can exit while background children keep its pipes open. Wait
	// for their output too, closing the pipes when the command times out.
	stop := context.AfterFunc(ctx, func() {
		stdout.Close()
		stderr.Close()
	})
	defer stop()

	out := make(chan string, 1)
	errOut := make(chan string, 1)
	go func() { out <- readCommandOutput(stdout, cancel) }()
	go func() { errOut <- readCommandOutput(stderr, cancel) }()
	output, errorOutput := <-out, <-errOut
	err = cmd.Wait()
	if (err == nil && ctx.Err() == nil) || output != "" {
		return output, nil
	}

	code := "unknown"
	if ctx.Err() == nil && cmd.ProcessState != nil && cmd.ProcessState.ExitCode() >= 0 {
		code = strconv.Itoa(cmd.ProcessState.ExitCode())
	}
	return "", commandError(command, code, errorOutput)
}

func readCommandOutput(reader io.Reader, cancel context.CancelFunc) string {
	var output bytes.Buffer
	buffer := make([]byte, 64*1024)
	for {
		n, err := reader.Read(buffer)
		output.Write(buffer[:n])
		if output.Len() > maxCommandBuffer {
			cancel()
			break
		}
		if err != nil {
			break
		}
	}
	return strings.ToValidUTF8(output.String(), "\uFFFD")
}

func commandError(command, code, stderr string) error {
	return fmt.Errorf("Custom command failed: %s\nExit code: %s\nStderr: %s", command, code, stderr)
}
