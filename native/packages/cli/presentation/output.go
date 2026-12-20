// SPDX-License-Identifier: Apache-2.0

// Package presentation provides the CLI's shared output formatting.
package presentation

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/contractual-dev/contractual/native/packages/types"
)

// Output writes the CLI's standard output and diagnostic output independently.
// Color is determined by the caller from its environment and terminal.
type Output struct {
	Out   io.Writer
	Err   io.Writer
	Color bool
}

func (o Output) Println(args ...any) { fmt.Fprintln(o.Out, args...) }
func (o Output) Errorln(args ...any) { fmt.Fprintln(o.Err, args...) }

func (o Output) style(text, open, close string) string {
	if !o.Color || text == "" {
		return text
	}
	return open + strings.ReplaceAll(text, close, close+open) + close
}

func (o Output) Red(text string) string    { return o.style(text, "\x1b[31m", "\x1b[39m") }
func (o Output) Green(text string) string  { return o.style(text, "\x1b[32m", "\x1b[39m") }
func (o Output) Yellow(text string) string { return o.style(text, "\x1b[33m", "\x1b[39m") }
func (o Output) Blue(text string) string   { return o.style(text, "\x1b[34m", "\x1b[39m") }
func (o Output) Cyan(text string) string   { return o.style(text, "\x1b[36m", "\x1b[39m") }
func (o Output) Gray(text string) string   { return o.style(text, "\x1b[90m", "\x1b[39m") }
func (o Output) Bold(text string) string   { return o.style(text, "\x1b[1m", "\x1b[22m") }
func (o Output) Dim(text string) string    { return o.style(text, "\x1b[2m", "\x1b[22m") }
func (o Output) Underline(text string) string {
	return o.style(text, "\x1b[4m", "\x1b[24m")
}

// ColorEnabled follows the CLI's explicit color overrides before falling back
// to the caller's detection of a color-capable terminal.
func ColorEnabled(lookupEnv func(string) (string, bool), terminal bool) bool {
	if value, exists := lookupEnv("FORCE_COLOR"); exists {
		switch value {
		case "", "true":
			return true
		case "false":
			return false
		}
		if level, err := strconv.Atoi(value); err == nil {
			return level > 0
		}
	}
	if _, exists := lookupEnv("NO_COLOR"); exists {
		return false
	}
	if value, exists := lookupEnv("TERM"); exists && value == "dumb" {
		return false
	}
	return terminal
}

func (o Output) PrintSuccess(message string) { o.Println(o.Green("✓") + " " + message) }
func (o Output) PrintError(message string)   { o.Println(o.Red("✗") + " " + message) }
func (o Output) PrintWarning(message string) { o.Println(o.Yellow("⚠") + " " + message) }
func (o Output) PrintInfo(message string)    { o.Println(o.Blue("ℹ") + " " + message) }

// JS string length counts UTF-16 code units, as did the TypeScript table.
func stringLength(value string) int { return len(utf16.Encode([]rune(value))) }

func padEnd(value string, width int) string {
	padding := width - stringLength(value)
	if padding > 0 {
		return value + strings.Repeat(" ", padding)
	}
	return value
}

// PrintTable prints the existing simple ASCII table representation.
func (o Output) PrintTable(headers []string, rows [][]string) {
	if len(headers) == 0 {
		return
	}
	widths := make([]int, len(headers))
	for i, header := range headers {
		widths[i] = stringLength(header)
		for _, row := range rows {
			if i < len(row) {
				widths[i] = max(widths[i], stringLength(row[i]))
			}
		}
	}
	var separator strings.Builder
	separator.WriteString("+")
	for _, width := range widths {
		separator.WriteString(strings.Repeat("-", width+2) + "+")
	}
	printRow := func(cells []string) {
		var line strings.Builder
		line.WriteString("|")
		for i, cell := range cells {
			if i < len(widths) {
				cell = padEnd(cell, widths[i])
			}
			line.WriteString(" " + cell + " |")
		}
		o.Println(line.String())
	}

	o.Println(separator.String())
	printRow(headers)
	o.Println(separator.String())
	for _, row := range rows {
		printRow(row)
	}
	o.Println(separator.String())
}

// FormatSeverity is the uppercase severity label used by breaking and status
// output. The diff formatter has its own padded labels.
func (o Output) FormatSeverity(severity types.ChangeSeverity) string {
	switch severity {
	case types.SeverityBreaking:
		return o.Red(o.Bold("BREAKING"))
	case types.SeverityNonBreaking:
		return o.Yellow("NON-BREAKING")
	case types.SeverityPatch:
		return o.Green("PATCH")
	default:
		return o.Gray("UNKNOWN")
	}
}

// Spinner tracks progress separately from machine-readable standard output.
type Spinner struct {
	output Output
	text   string
	active bool
}

func (o Output) StartSpinner(message string) *Spinner {
	spinner := &Spinner{output: o, text: message}
	spinner.Start()
	return spinner
}

func (s *Spinner) Start() {
	if s.active {
		return
	}
	s.active = true
	s.output.Errorln("- " + s.text)
}

func (s *Spinner) SetText(message string) { s.text = message }
func (s *Spinner) Stop()                  { s.active = false }

func (s *Spinner) Persist(symbol, message string) {
	s.Stop()
	s.output.Errorln(symbol + " " + message)
}

func (s *Spinner) Succeed(message string) {
	s.Persist(s.output.Green("✔"), message)
}

func (s *Spinner) Fail(message string) {
	s.Persist(s.output.Red("✖"), message)
}

func (s *Spinner) Warn(message string) {
	s.Persist(s.output.Yellow("⚠"), message)
}

func (s *Spinner) Info(message string) {
	s.Persist(s.output.Blue("ℹ"), message)
}
