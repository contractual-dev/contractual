// SPDX-License-Identifier: Apache-2.0

// Package arguments parses Contractual's fixed command set. It preserves the
// existing CLI's option precedence and help/result behavior across platforms.
package arguments

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode/utf16"
)

type Action uint8

const (
	Execute Action = iota
	ShowHelp
	ShowVersion
)

type Invocation struct {
	Command  string
	Options  map[string]string
	Operands []string
	Action   Action
	ExitCode int
}

func (i Invocation) String(name string) string { return i.Options[name] }
func (i Invocation) Bool(name string) bool     { return i.Options[name] == "true" }

type flagSpec struct {
	name         string
	short        string
	argument     string
	defaultValue string
}

func (f flagSpec) long() string { return "--" + f.name }

func (f flagSpec) label() string {
	label := f.long()
	if f.short != "" {
		label = "-" + f.short + ", " + label
	}
	if f.argument != "" {
		label += " <" + f.argument + ">"
	}
	return label
}

type commandSpec struct {
	flags    []flagSpec
	children []string
	required string
}

var contractFlag = flagSpec{name: "contract", short: "c", argument: "name"}
var formatFlag = flagSpec{name: "format", argument: "format", defaultValue: "text"}
var yesFlag = flagSpec{name: "yes", short: "y"}
var jsonFlag = flagSpec{name: "json"}

var setupFlags = []flagSpec{
	{name: "name", short: "n", argument: "name"},
	{name: "initial-version", argument: "version"},
	{name: "package-name", argument: "name"},
	yesFlag,
}

var commands = map[string]commandSpec{
	"": {
		flags:    []flagSpec{{name: "version", short: "V"}},
		children: []string{"init", "project", "contract", "lint", "diff", "breaking", "changeset", "version", "pre", "package", "release", "registry", "status"},
	},
	"init": {flags: []flagSpec{
		{name: "initial-version", short: "V", argument: "version"},
		{name: "versioning", argument: "mode"},
		yesFlag, {name: "force"},
	}},
	"project":        {children: []string{"init", "status"}},
	"project init":   {flags: setupFlags},
	"project status": {flags: []flagSpec{formatFlag}},
	"contract":       {children: []string{"add", "breaking", "context", "diff", "list", "lint", "remove", "sync"}},
	"contract add": {flags: append(setupFlags,
		flagSpec{name: "type", short: "t", argument: "type"},
		flagSpec{name: "path", short: "p", argument: "path"},
		flagSpec{name: "skip-validation"},
	)},
	"contract diff":     {flags: []flagSpec{formatFlag, {name: "since", argument: "revision"}}},
	"contract breaking": {flags: []flagSpec{formatFlag, {name: "since", argument: "revision"}}},
	"contract context": {flags: []flagSpec{
		{name: "commit", argument: "sha"}, {name: "digest", argument: "sha256"},
		{name: "file", argument: "path"}, formatFlag, jsonFlag,
	}},
	"contract list":   {flags: []flagSpec{jsonFlag, {name: "format", argument: "format"}}},
	"contract lint":   {flags: []flagSpec{formatFlag, {name: "fail-on-warn"}}},
	"contract remove": {flags: []flagSpec{{name: "destination", argument: "path"}}},
	"contract sync":   {flags: []flagSpec{{name: "all"}}},
	"package":         {children: []string{"init", "export"}},
	"package init":    {flags: []flagSpec{yesFlag, {name: "package-name", argument: "name"}}},
	"package export":  {flags: []flagSpec{formatFlag, {name: "output", argument: "path"}}},
	"release":         {children: []string{"list", "inspect", "plan", "publish", "verify"}},
	"release list":    {flags: []flagSpec{formatFlag}},
	"release inspect": {flags: []flagSpec{formatFlag}},
	"release plan":    {flags: []flagSpec{formatFlag}},
	"release publish": {flags: []flagSpec{formatFlag}},
	"release verify":  {flags: []flagSpec{formatFlag}},
	"lint":            {flags: []flagSpec{contractFlag, formatFlag, {name: "fail-on-warn"}}},
	"diff": {flags: []flagSpec{
		contractFlag, formatFlag, {name: "severity", argument: "level", defaultValue: "all"}, {name: "verbose"},
	}},
	"breaking": {flags: []flagSpec{
		contractFlag, formatFlag, {name: "fail-on", argument: "level", defaultValue: "breaking"},
	}},
	"changeset":        {children: []string{"add", "plan", "apply"}},
	"changeset add":    {flags: []flagSpec{contractFlag, {name: "bump", argument: "level"}, {name: "message", argument: "summary"}}},
	"changeset plan":   {flags: []flagSpec{formatFlag}},
	"changeset apply":  {flags: []flagSpec{yesFlag, formatFlag}},
	"version":          {flags: []flagSpec{yesFlag, {name: "dry-run"}, jsonFlag, {name: "no-sync-version"}}},
	"pre":              {children: []string{"enter", "exit", "status"}},
	"pre enter":        {required: "tag"},
	"pre exit":         {},
	"pre status":       {flags: []flagSpec{formatFlag}},
	"registry":         {children: []string{"diff", "inspect", "list"}},
	"registry diff":    {flags: []flagSpec{formatFlag, {name: "from", argument: "version"}, {name: "to", argument: "version"}}},
	"registry inspect": {flags: []flagSpec{formatFlag, {name: "locked"}}},
	"registry list":    {flags: []flagSpec{formatFlag}},
	"status":           {},
}

// Parse resolves a command and its options without performing any I/O or
// executing a command. A usage error is returned with the legacy CLI wording.
func Parse(args []string) (Invocation, error) {
	return parseCommand("", args, nil)
}

type parsedOptions struct {
	values       map[string]string
	operands     []string
	unknown      []string
	version      bool
	literalIndex int // index of the first operand following --, or -1
}

func scanOptions(spec commandSpec, args []string, root bool) (parsedOptions, error) {
	result := parsedOptions{values: make(map[string]string), literalIndex: -1}
	for _, flag := range spec.flags {
		if flag.defaultValue != "" {
			result.values[flag.name] = flag.defaultValue
		}
	}

	// A parent's unrecognized options and subsequent operands are passed to
	// its subcommand. Known parent flags still take precedence; for example,
	// the global -V flag is handled before init's short initial-version flag.
	unknown := false
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			if unknown {
				result.unknown = append(result.unknown, args[index:]...)
			} else {
				result.literalIndex = len(result.operands)
				result.operands = append(result.operands, args[index+1:]...)
			}
			break
		}

		// Short boolean flags can be combined in a single argument. String
		// options accept either the remainder of that argument or the next.
		consumed := false
		for {
			flag, attached, recognized := findFlag(spec, arg)
			if !recognized {
				break
			}
			if root && flag.name == "version" {
				result.version = true
				return result, nil
			}
			if flag.argument != "" {
				if attached == nil {
					index++
					if index == len(args) {
						return result, fmt.Errorf("error: option '%s' argument missing", flag.label())
					}
					value := args[index]
					attached = &value
				}
				result.values[flag.name] = *attached
				consumed = true
				break
			}
			result.values[flag.name] = "true"
			if attached == nil {
				consumed = true
				break
			}
			arg = "-" + *attached
		}
		if consumed {
			continue
		}
		if looksLikeFlag(arg) {
			unknown = true
		}
		if unknown {
			result.unknown = append(result.unknown, arg)
		} else {
			result.operands = append(result.operands, arg)
		}
	}
	return result, nil
}

func looksLikeFlag(value string) bool { return len(value) > 1 && value[0] == '-' }

func findFlag(spec commandSpec, arg string) (flagSpec, *string, bool) {
	if !looksLikeFlag(arg) {
		return flagSpec{}, nil, false
	}
	for _, flag := range spec.flags {
		if arg == flag.long() || flag.short != "" && arg == "-"+flag.short {
			return flag, nil, true
		}
		if flag.argument != "" {
			if value, ok := strings.CutPrefix(arg, flag.long()+"="); ok {
				return flag, &value, true
			}
		}
		if flag.short != "" && strings.HasPrefix(arg, "-"+flag.short) && len(arg) > 2 {
			value := arg[2:]
			return flag, &value, true
		}
	}
	return flagSpec{}, nil, false
}

func parseCommand(path string, args, inheritedFlags []string) (Invocation, error) {
	spec := commands[path]
	parsed, err := scanOptions(spec, args, path == "")
	if err != nil {
		return Invocation{}, err
	}
	if parsed.version {
		return Invocation{Action: ShowVersion}, nil
	}

	availableFlags := append([]string{}, inheritedFlags...)
	for _, flag := range spec.flags {
		availableFlags = append(availableFlags, flag.long())
	}
	availableFlags = append(availableFlags, "--help")
	if len(spec.children) > 0 && len(parsed.operands) > 0 {
		name := parsed.operands[0]
		if name == "help" {
			if len(parsed.operands) == 1 {
				return Invocation{Command: path, Action: ShowHelp}, nil
			}
			child := parsed.operands[1]
			if hasChild(spec, child) {
				return Invocation{Command: childPath(path, child), Action: ShowHelp}, nil
			}
			return Invocation{Command: path, Action: ShowHelp, ExitCode: 1}, nil
		}
		if hasChild(spec, name) {
			childArgs := append(append([]string{}, parsed.operands[1:]...), parsed.unknown...)
			// Preserve -- through every level of command dispatch. Otherwise
			// a literal selector like --format=json becomes a flag, silently
			// widening a targeted publication to all pending approvals.
			if parsed.literalIndex >= 0 {
				childArgs = slices.Insert(childArgs, max(0, parsed.literalIndex-1), "--")
			}
			return parseCommand(childPath(path, name), childArgs, availableFlags)
		}
	}

	for _, arg := range parsed.unknown {
		if arg == "--help" || arg == "-h" {
			return Invocation{Command: path, Action: ShowHelp}, nil
		}
	}

	if len(spec.children) > 0 && len(parsed.operands) > 0 {
		name := parsed.operands[0]
		candidates := append(append([]string{}, spec.children...), "help")
		return Invocation{}, fmt.Errorf("error: unknown command '%s'%s", name, similar(name, candidates))
	}
	if len(parsed.unknown) > 0 {
		option := parsed.unknown[0]
		return Invocation{}, fmt.Errorf("error: unknown option '%s'%s", option, similar(option, availableFlags))
	}
	if len(spec.children) > 0 && path != "changeset" {
		return Invocation{Command: path, Action: ShowHelp, ExitCode: 1}, nil
	}
	if path == "release publish" || path == "release plan" {
		if parsed.literalIndex >= 0 && len(parsed.operands) == 0 {
			return Invocation{}, fmt.Errorf("error: expected a release ID after --")
		}
		if parsed.values["format"] == "" {
			return Invocation{}, fmt.Errorf("error: --format must be text or json")
		}
	}
	if spec.required != "" && len(parsed.operands) == 0 {
		return Invocation{}, fmt.Errorf("error: missing required argument '%s'", spec.required)
	}
	return Invocation{
		Command: path, Options: parsed.values, Operands: parsed.operands, Action: Execute,
	}, nil
}

func childPath(parent, name string) string {
	if parent == "" {
		return name
	}
	return parent + " " + name
}

func hasChild(spec commandSpec, name string) bool {
	for _, child := range spec.children {
		if child == name {
			return true
		}
	}
	return false
}

// similar returns only the closest plausible command/option suggestions.
// Restrict option suggestions to the long form, matching the existing CLI.
func similar(word string, candidates []string) string {
	prefix := ""
	if strings.HasPrefix(word, "--") {
		prefix = "--"
		word = word[2:]
	} else if looksLikeFlag(word) {
		return ""
	}
	best := 3
	suggestions := make([]string, 0)
	seen := make(map[string]bool)
	for _, candidate := range candidates {
		if prefix != "" {
			candidate = strings.TrimPrefix(candidate, prefix)
		}
		if seen[candidate] {
			continue
		}
		seen[candidate] = true
		a, b := utf16.Encode([]rune(word)), utf16.Encode([]rune(candidate))
		if len(b) <= 1 {
			continue
		}
		distance := editDistance(a, b)
		length := max(len(a), len(b))
		if float64(length-distance)/float64(length) <= 0.4 || distance > best {
			continue
		}
		if distance < best {
			suggestions = suggestions[:0]
			best = distance
		}
		suggestions = append(suggestions, prefix+candidate)
	}
	sort.Strings(suggestions)
	if len(suggestions) == 1 {
		return "\n(Did you mean " + suggestions[0] + "?)"
	}
	if len(suggestions) > 1 {
		return "\n(Did you mean one of " + strings.Join(suggestions, ", ") + "?)"
	}
	return ""
}

// editDistance computes the optimal string-alignment distance including a
// transposition. Candidate names are short fixed command/flag names.
func editDistance(a, b []uint16) int {
	if len(a)-len(b) > 3 || len(b)-len(a) > 3 {
		return max(len(a), len(b))
	}
	matrix := make([][]int, len(a)+1)
	for i := range matrix {
		matrix[i] = make([]int, len(b)+1)
		matrix[i][0] = i
	}
	for j := range matrix[0] {
		matrix[0][j] = j
	}
	for i := 1; i <= len(a); i++ {
		for j := 1; j <= len(b); j++ {
			cost := 0
			if a[i-1] != b[j-1] {
				cost = 1
			}
			distance := min(matrix[i-1][j]+1, matrix[i][j-1]+1, matrix[i-1][j-1]+cost)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				distance = min(distance, matrix[i-2][j-2]+1)
			}
			matrix[i][j] = distance
		}
	}
	return matrix[len(a)][len(b)]
}
