// SPDX-License-Identifier: Apache-2.0

package utils

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
)

type ExecResult struct {
	Stdout   string `json:"stdout"`
	Stderr   string `json:"stderr"`
	ExitCode int    `json:"exitCode"`
}

// ExecOptions represents the execution options relevant to the native CLI.
// Env, when provided, replaces the inherited environment.
type ExecOptions struct {
	Cwd       string
	Env       []string
	Input     string
	Shell     string
	Timeout   time.Duration
	MaxBuffer int
}

var placeholder = regexp.MustCompile(`\{(spec|old|new)\}`)

func HasPlaceholders(command string) bool { return placeholder.MatchString(command) }

// SubstitutePlaceholders applies the configured command substitutions; values
// remain shell text so quoting is controlled by the authored command.
func SubstitutePlaceholders(command string, substitutions map[string]string) string {
	for _, key := range slices.Sorted(maps.Keys(substitutions)) {
		token := "{" + key + "}"
		value := substitutions[key]
		var result strings.Builder
		start := 0
		for {
			i := strings.Index(command[start:], token)
			if i < 0 {
				break
			}
			i += start
			result.WriteString(command[start:i])
			result.WriteString(replacement(value, token, command[:i], command[i+len(token):]))
			start = i + len(token)
		}
		result.WriteString(command[start:])
		command = result.String()
	}
	return command
}

// JavaScript's String.replace expands these dollar sequences in replacement
// strings. A dollar followed by anything else is kept literally.
func replacement(value, match, prefix, suffix string) string {
	var result strings.Builder
	for i := 0; i < len(value); i++ {
		if value[i] == '$' && i+1 < len(value) {
			switch value[i+1] {
			case '$':
				result.WriteByte('$')
			case '&':
				result.WriteString(match)
			case '`':
				result.WriteString(prefix)
			case '\'':
				result.WriteString(suffix)
			default:
				result.WriteByte(value[i])
				continue
			}
			i++
		} else {
			result.WriteByte(value[i])
		}
	}
	return result.String()
}

type boundedBuffer struct {
	buffer   bytes.Buffer
	limit    int
	exceeded bool
}

func (b *boundedBuffer) Write(data []byte) (int, error) {
	remaining := b.limit - b.buffer.Len()
	if len(data) > remaining {
		b.exceeded = true
		n, _ := b.buffer.Write(data[:remaining])
		return n, errors.New("maxBuffer exceeded")
	}
	return b.buffer.Write(data)
}

// ExecCommand executes the substituted command synchronously in the same
// platform shell used by Node's execSync.
func ExecCommand(command string, substitutions map[string]string, options ...ExecOptions) ExecResult {
	var opts ExecOptions
	if len(options) > 0 {
		opts = options[0]
	}
	ctx := context.Background()
	if opts.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, opts.Timeout)
		defer cancel()
	}

	shell := opts.Shell
	if shell == "" {
		if runtime.GOOS == "windows" {
			shell = os.Getenv("ComSpec")
			if shell == "" {
				shell = "cmd.exe"
			}
		} else {
			shell = "/bin/sh"
		}
	}
	resolved := SubstitutePlaceholders(command, substitutions)
	args := []string{"-c", resolved}
	if runtime.GOOS == "windows" && (strings.EqualFold(shell, "cmd") || strings.HasSuffix(strings.ToLower(shell), "cmd.exe")) {
		args = []string{"/d", "/s", "/c", resolved}
	}
	cmd := exec.CommandContext(ctx, shell, args...)
	cmd.Dir = opts.Cwd
	cmd.Env = opts.Env
	cmd.Stdin = strings.NewReader(opts.Input)
	cmd.WaitDelay = time.Second
	limit := opts.MaxBuffer
	if limit <= 0 {
		limit = 1024 * 1024
	}
	stdout := &boundedBuffer{limit: limit}
	stderr := &boundedBuffer{limit: limit}
	cmd.Stdout, cmd.Stderr = stdout, stderr

	err := cmd.Run()
	result := ExecResult{Stdout: stdout.buffer.String()}
	if err == nil && !stdout.exceeded && !stderr.exceeded {
		return result
	}
	result.Stderr = stderr.buffer.String()
	result.ExitCode = 1
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() >= 0 && !stdout.exceeded && !stderr.exceeded {
		result.ExitCode = exit.ExitCode()
	} else if err != nil && cmd.Process == nil {
		// A spawn I/O error has no captured subprocess output.
		result.Stderr = ""
	}
	return result
}

func ExecCommandOrThrow(command string, substitutions map[string]string, options ...ExecOptions) (string, error) {
	result := ExecCommand(command, substitutions, options...)
	if result.ExitCode != 0 {
		return "", fmt.Errorf("Command failed with exit code %d: %s", result.ExitCode, result.Stderr)
	}
	return result.Stdout, nil
}
