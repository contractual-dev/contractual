// SPDX-License-Identifier: Apache-2.0

// Package prompts implements the CLI's interactive questions and non-interactive defaults.
package prompts

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/term"
)

type Options struct {
	Yes         bool
	Interactive bool
}

type Choice struct {
	Value       string
	Name        string
	Description string
}

type Prompter struct {
	Input  io.Reader
	Output io.Writer
	reader *bufio.Reader
}

type fileDescriptor interface {
	Fd() uintptr
}

// IsTerminal reports whether a stream is connected to an interactive terminal.
func IsTerminal(stream any) bool {
	file, ok := stream.(fileDescriptor)
	return ok && term.IsTerminal(file.Fd())
}

func IsCI() bool {
	if os.Getenv("CI") == "true" || os.Getenv("CI") == "1" {
		return true
	}
	for _, variable := range []string{"CONTINUOUS_INTEGRATION", "GITHUB_ACTIONS", "GITLAB_CI", "CIRCLECI"} {
		if os.Getenv(variable) == "true" {
			return true
		}
	}
	return false
}

func (p *Prompter) ShouldPrompt(options Options) bool {
	if options.Yes {
		return false
	}
	if options.Interactive {
		return true
	}
	return !IsCI() && IsTerminal(p.Input) && IsTerminal(p.Output)
}

func (p *Prompter) bufferedInput() *bufio.Reader {
	if p.reader == nil {
		p.reader = bufio.NewReader(p.Input)
	}
	return p.reader
}

func (p *Prompter) readLine() (string, error) {
	line, err := p.bufferedInput().ReadString('\n')
	if err != nil && !(err == io.EOF && line != "") {
		return "", err
	}
	return strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r"), nil
}

func (p *Prompter) ask(message, defaultValue string) (string, error) {
	fmt.Fprint(p.Output, "? ", message)
	if defaultValue != "" {
		fmt.Fprint(p.Output, " (", defaultValue, ")")
	}
	fmt.Fprint(p.Output, " ")
	value, err := p.readLine()
	if value == "" {
		value = defaultValue
	}
	return value, err
}

func (p *Prompter) InputText(message, defaultValue string, options Options) (string, error) {
	if !p.ShouldPrompt(options) {
		return defaultValue, nil
	}
	return p.ask(message, defaultValue)
}

func (p *Prompter) Confirm(message string, defaultValue bool, options Options) (bool, error) {
	if !p.ShouldPrompt(options) {
		return defaultValue, nil
	}
	hint := "y/N"
	if defaultValue {
		hint = "Y/n"
	}
	for {
		fmt.Fprintf(p.Output, "? %s (%s) ", message, hint)
		value, err := p.readLine()
		if err != nil {
			return false, err
		}
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "":
			return defaultValue, nil
		case "y", "yes":
			return true, nil
		case "n", "no":
			return false, nil
		}
	}
}

var versionPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(-[a-zA-Z0-9.-]+)?(\+[a-zA-Z0-9.-]+)?$`)

func (p *Prompter) Version(message, defaultValue string, options Options) (string, error) {
	if !p.ShouldPrompt(options) {
		return defaultValue, nil
	}
	for {
		value, err := p.ask(message, defaultValue)
		if err != nil {
			return "", err
		}
		if versionPattern.MatchString(value) {
			return value, nil
		}
		fmt.Fprintln(p.Output, "Please enter a valid semver version (e.g., 0.0.0, 1.2.3-beta.1)")
	}
}

func (p *Prompter) Select(message string, choices []Choice, defaultValue string, options Options) (string, error) {
	if !p.ShouldPrompt(options) {
		return defaultValue, nil
	}
	if len(choices) == 0 {
		return defaultValue, nil
	}
	if IsTerminal(p.Input) && IsTerminal(p.Output) {
		return p.selectTerminal(message, choices, defaultValue)
	}
	fmt.Fprintln(p.Output, "? "+message)
	for i, choice := range choices {
		fmt.Fprintf(p.Output, "  %d. %s", i+1, choice.Name)
		if choice.Description != "" {
			fmt.Fprint(p.Output, " - ", choice.Description)
		}
		fmt.Fprintln(p.Output)
	}
	for {
		value, err := p.ask("Selection:", defaultValue)
		if err != nil {
			return "", err
		}
		if number, err := strconv.Atoi(value); err == nil && number >= 1 && number <= len(choices) {
			return choices[number-1].Value, nil
		}
		for _, choice := range choices {
			if choice.Value == value || strings.EqualFold(choice.Name, value) {
				return choice.Value, nil
			}
		}
		fmt.Fprintln(p.Output, "Please select one of the choices.")
	}
}

// The terminal selector supports the same arrow keys, wraparound and enter
// behavior as the original CLI. Terminal mode and cursor are always restored.
func (p *Prompter) selectTerminal(message string, choices []Choice, defaultValue string) (string, error) {
	fd := p.Input.(fileDescriptor).Fd()
	state, err := term.MakeRaw(fd)
	if err != nil {
		return "", err
	}
	defer term.Restore(fd, state)
	fmt.Fprintf(p.Output, "\x1b[?25l? %s\r\n", message)
	defer fmt.Fprint(p.Output, "\x1b[?25h")

	selected := 0
	for i, choice := range choices {
		if choice.Value == defaultValue {
			selected = i
			break
		}
	}
	render := func() {
		for i, choice := range choices {
			marker := "  "
			if selected == i {
				marker = "❯ "
			}
			fmt.Fprintf(p.Output, "\r\x1b[2K%s%s\r\n", marker, choice.Name)
		}
		fmt.Fprint(p.Output, "\r\x1b[2K", choices[selected].Description)
	}
	clear := func() {
		fmt.Fprintf(p.Output, "\r\x1b[2K\x1b[%dA", len(choices))
	}
	render()
	input := p.bufferedInput()
	for {
		key, err := input.ReadByte()
		if err != nil {
			return "", err
		}
		switch key {
		case 3, 4:
			fmt.Fprint(p.Output, "\r\n")
			return "", fmt.Errorf("prompt cancelled")
		case '\r', '\n':
			clear()
			for range choices {
				fmt.Fprint(p.Output, "\r\x1b[2K\r\n")
			}
			fmt.Fprintf(p.Output, "\x1b[%dA\x1b[1A\r\x1b[2K? %s %s\r\n", len(choices), message, choices[selected].Name)
			return choices[selected].Value, nil
		case '\x1b':
			sequence, err := input.ReadByte()
			if err != nil {
				return "", err
			}
			if sequence != '[' && sequence != 'O' {
				continue
			}
			direction, err := input.ReadByte()
			if err != nil {
				return "", err
			}
			switch direction {
			case 'A':
				selected = (selected + len(choices) - 1) % len(choices)
			case 'B':
				selected = (selected + 1) % len(choices)
			case 'H':
				selected = 0
			case 'F':
				selected = len(choices) - 1
			default:
				continue
			}
		default:
			// Jump to choices beginning with the typed character.
			for offset := 1; offset <= len(choices); offset++ {
				i := (selected + offset) % len(choices)
				if strings.HasPrefix(strings.ToLower(choices[i].Name), strings.ToLower(string(key))) {
					selected = i
					break
				}
			}
		}
		clear()
		render()
	}
}

var VersionChoices = []Choice{
	{Value: "0.0.0", Name: "0.0.0", Description: "Start fresh (recommended for new projects)"},
	{Value: "1.0.0", Name: "1.0.0", Description: "Production-ready"},
	{Value: "custom", Name: "Custom", Description: "Enter a custom version"},
}

var VersioningModeChoices = []Choice{
	{Value: "independent", Name: "Independent", Description: "Each contract versioned separately"},
	{Value: "fixed", Name: "Fixed", Description: "All contracts share same version"},
}

var ContractTypeChoices = []Choice{
	{Value: "openapi", Name: "OpenAPI", Description: "OpenAPI/Swagger specification"},
	{Value: "asyncapi", Name: "AsyncAPI", Description: "AsyncAPI specification"},
	{Value: "json-schema", Name: "JSON Schema", Description: "JSON Schema definition"},
	{Value: "odcs", Name: "ODCS", Description: "Open Data Contract Standard"},
}
