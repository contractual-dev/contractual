// SPDX-License-Identifier: Apache-2.0

package governance

import (
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestExecuteCustomCommand(t *testing.T) {
	exit := "exit"
	wait := "sleep 4"
	chain := "; "
	if runtime.GOOS == "windows" {
		exit = "exit /b"
		wait = "ping -n 5 127.0.0.1 >nul"
		chain = "& "
	}

	t.Run("successful stdout", func(t *testing.T) {
		output, err := ExecuteCustomCommand("echo success", 0)
		if err != nil || strings.TrimSpace(output) != "success" {
			t.Fatalf("got %q, %v", output, err)
		}
	})
	t.Run("nonzero with stdout", func(t *testing.T) {
		output, err := ExecuteCustomCommand("echo diagnostic" + chain + exit + " 7")
		if err != nil || strings.TrimSpace(output) != "diagnostic" {
			t.Fatalf("got %q, %v", output, err)
		}
	})
	t.Run("nonzero with stderr", func(t *testing.T) {
		command := "echo failure 1>&2" + chain + exit + " 7"
		output, err := ExecuteCustomCommand(command)
		if err == nil || output != "" {
			t.Fatalf("got %q, %v", output, err)
		}
		header := "Custom command failed: " + command + "\nExit code: 7\nStderr: "
		if !strings.HasPrefix(err.Error(), header) || strings.TrimSpace(strings.TrimPrefix(err.Error(), header)) != "failure" {
			t.Fatalf("unexpected error: %s", err)
		}
	})
	t.Run("nonzero without output", func(t *testing.T) {
		command := exit + " 9"
		output, err := ExecuteCustomCommand(command)
		want := "Custom command failed: " + command + "\nExit code: 9\nStderr: "
		if err == nil || output != "" || err.Error() != want {
			t.Fatalf("got %q, %v; want %s", output, err, want)
		}
	})
	t.Run("timeout without stdout", func(t *testing.T) {
		started := time.Now()
		output, err := ExecuteCustomCommand(wait, 250*time.Millisecond)
		if err == nil || output != "" || !strings.Contains(err.Error(), "\nExit code: unknown\nStderr: ") {
			t.Fatalf("got %q, %v", output, err)
		}
		if elapsed := time.Since(started); elapsed > 2*time.Second {
			t.Fatalf("timeout waited %s for the command", elapsed)
		}
	})
	t.Run("timeout with stdout", func(t *testing.T) {
		started := time.Now()
		output, err := ExecuteCustomCommand("echo diagnostic"+chain+wait, 500*time.Millisecond)
		if err != nil || strings.TrimSpace(output) != "diagnostic" {
			t.Fatalf("got %q, %v", output, err)
		}
		if elapsed := time.Since(started); elapsed > 2*time.Second {
			t.Fatalf("timeout waited %s for the command", elapsed)
		}
	})
}

func TestExecuteCustomCommandBackgroundOutput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell background syntax")
	}
	// A command's descendants can finish writing after the shell exits.
	command := "(sleep 0.2; echo complete) &"
	output, err := ExecuteCustomCommand(command, 2*time.Second)
	if err != nil || strings.TrimSpace(output) != "complete" {
		t.Fatalf("got %q, %v", output, err)
	}
}

func TestExecuteCustomCommandOutputLimit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX head and /dev/zero")
	}
	output, err := ExecuteCustomCommand("head -c 2000000 /dev/zero")
	if err != nil || len(output) <= maxCommandBuffer || len(output) > maxCommandBuffer+64*1024 {
		t.Fatalf("got %d bytes, %v", len(output), err)
	}
}
