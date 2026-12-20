// SPDX-License-Identifier: Apache-2.0

package changesets

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/contractual-dev/contractual/native/packages/types"
	"go.yaml.in/yaml/v3"
)

var adjectives = strings.Fields("brave calm eager fancy gentle happy jolly kind lively mighty noble proud quick ready sharp swift tender vivid warm zesty")
var nouns = strings.Fields("bears cats dogs eagles foxes geese hawks ibis jays kites lions mice newts owls pandas quails ravens seals tigers wolves")
var verbs = strings.Fields("fly run jump swim dance sing play rest hunt roam climb glide soar leap dash drift march prowl race sprint")

func GenerateChangesetName() string {
	return adjectives[rand.IntN(len(adjectives))] + "-" + nouns[rand.IntN(len(nouns))] + "-" + verbs[rand.IntN(len(verbs))]
}

func GenerateUniqueChangesetName(existingNames []string, retries ...int) string {
	maxRetries := 100
	if len(retries) > 0 {
		maxRetries = retries[0]
	}
	existing := make(map[string]bool, len(existingNames))
	for _, name := range existingNames {
		existing[name] = true
	}
	for i := 0; i < maxRetries; i++ {
		name := GenerateChangesetName()
		if !existing[name] {
			return name
		}
	}
	return fmt.Sprintf("%s-%d", GenerateChangesetName(), time.Now().UnixMilli())
}

type CreateChangesetResult struct {
	Filename string `json:"filename"`
	Content  string `json:"content"`
}

func CreateChangeset(results []types.DiffResult, overrides ...map[string]types.BumpType) CreateChangesetResult {
	bumps := make(map[string]types.BumpType)
	var names, body []string
	for _, result := range results {
		if len(result.Changes) == 0 {
			continue
		}
		bump := types.BumpPatch
		switch {
		case result.Summary.Breaking > 0:
			bump = types.BumpMajor
		case result.Summary.NonBreaking > 0:
			bump = types.BumpMinor
		}
		if len(overrides) > 0 {
			if override, ok := overrides[0][result.Contract]; ok {
				bump = override
			}
		}
		if _, ok := bumps[result.Contract]; !ok {
			names = append(names, result.Contract)
		}
		bumps[result.Contract] = bump

		body = append(body, "## "+result.Contract, "")
		for _, change := range result.Changes {
			label := string(change.Severity)
			switch change.Severity {
			case types.SeverityBreaking:
				label = "BREAKING"
			case types.SeverityNonBreaking:
				label = "minor"
			}
			body = append(body, fmt.Sprintf("- **[%s]** %s", label, change.Message))
		}
		body = append(body, "")
	}
	var lines []string
	for _, name := range jsKeyOrder(names) {
		lines = append(lines, fmt.Sprintf("\"%s\": %s", name, bumps[name]))
	}
	return CreateChangesetResult{
		Filename: GenerateChangesetName() + ".md",
		Content:  "---\n" + strings.Join(lines, "\n") + "\n---\n\n" + trimSpace(strings.Join(body, "\n")) + "\n",
	}
}

// ChangesetParseError adds filename context when a changeset is read from disk.
type ChangesetParseError struct {
	Message  string
	Filename string
}

func (e *ChangesetParseError) Error() string {
	if e.Filename == "" {
		return e.Message
	}
	return fmt.Sprintf("Failed to parse changeset %q: %s", e.Filename, e.Message)
}

var unknownAlias = regexp.MustCompile(`unknown anchor '([^']+)' referenced`)

type ParsedChangesetContent struct {
	Bumps         types.Object[types.BumpType] `json:"bumps"`
	Body          string                       `json:"body"`
	ContractNames []string                     `json:"-"`
}

func ParseChangeset(content string) (ParsedChangesetContent, error) {
	var result ParsedChangesetContent
	content = trimSpace(content)
	if !strings.HasPrefix(content, "---") {
		return result, &ChangesetParseError{Message: "Changeset must start with YAML frontmatter (---)"}
	}
	yamlContent, body, ok := strings.Cut(content[3:], "---")
	if !ok {
		return result, &ChangesetParseError{Message: "Changeset frontmatter must be closed with ---"}
	}
	var doc yaml.Node
	yamlContent = trimSpace(yamlContent)
	if err := yaml.Unmarshal([]byte(yamlContent), &doc); err != nil {
		message := err.Error()
		if _, known := incompleteYAML(yamlContent); known != "" {
			message = known
		} else if match := unknownAlias.FindStringSubmatch(message); len(match) == 2 {
			message = "Unresolved alias (the anchor must be set before the alias): " + match[1]
		}
		return result, &ChangesetParseError{Message: "Invalid YAML in frontmatter: " + message}
	}
	root := documentRoot(&doc)
	if root == nil || root.Kind != yaml.MappingNode {
		return result, &ChangesetParseError{Message: "Changeset frontmatter must contain a YAML object"}
	}
	if issue := duplicateKey(root); issue != nil {
		return result, &ChangesetParseError{Message: "Invalid YAML in frontmatter: " + duplicateKeyMessage(trimSpace(yamlContent), issue.line, issue.column)}
	}

	result.Bumps = make(types.Object[types.BumpType])
	values := make(map[string]*yaml.Node)
	for i := 0; i < len(root.Content); i += 2 {
		key, value := root.Content[i], root.Content[i+1]
		name := yamlJSString(key)
		if _, exists := values[name]; !exists {
			result.ContractNames = append(result.ContractNames, name)
		}
		values[name] = value
	}
	result.ContractNames = jsKeyOrder(result.ContractNames)
	for _, name := range result.ContractNames {
		value := values[name]
		if value.Kind == yaml.AliasNode && value.Alias != nil {
			value = value.Alias
		}
		if value.Kind != yaml.ScalarNode || value.Tag != "!!str" || !types.IsBumpType(value.Value) {
			return ParsedChangesetContent{}, &ChangesetParseError{Message: fmt.Sprintf("Invalid bump type \"%s\" for contract \"%s\". Must be major, minor, patch.", yamlJSString(value), name)}
		}
		result.Bumps[name] = types.BumpType(value.Value)
	}
	result.Body = trimSpace(body)
	return result, nil
}

func yamlJSString(node *yaml.Node) string {
	return yamlStringValue(node, make(map[*yaml.Node]bool))
}

func yamlStringValue(node *yaml.Node, visiting map[*yaml.Node]bool) string {
	if visiting[node] {
		return ""
	}
	visiting[node] = true
	defer delete(visiting, node)
	switch node.Kind {
	case yaml.AliasNode:
		if node.Alias != nil {
			return yamlStringValue(node.Alias, visiting)
		}
	case yaml.MappingNode:
		return "[object Object]"
	case yaml.SequenceNode:
		parts := make([]string, 0, len(node.Content))
		for _, child := range node.Content {
			part := yamlStringValue(child, visiting)
			if child.Tag == "!!null" {
				part = ""
			}
			parts = append(parts, part)
		}
		return strings.Join(parts, ",")
	case yaml.ScalarNode:
		if node.Tag == "!!null" {
			return "null"
		}
		if node.Tag == "!!bool" {
			return strings.ToLower(node.Value)
		}
		if node.Tag == "!!int" || node.Tag == "!!float" {
			// The legacy YAML parser uses YAML 1.2 core numbers and JS String.
			var number float64
			if node.Decode(&number) == nil {
				switch {
				case math.IsInf(number, 1):
					return "Infinity"
				case math.IsInf(number, -1):
					return "-Infinity"
				case math.IsNaN(number):
					return "NaN"
				case number == 0:
					return "0"
				default:
					if data, err := json.Marshal(number); err == nil {
						return string(data)
					}
				}
			}
			if number, err := strconv.ParseFloat(node.Value, 64); err == nil {
				return strconv.FormatFloat(number, 'g', -1, 64)
			}
		}
		return node.Value
	}
	return ""
}

// OrderedChangesetFile adds the authored per-file contract order to the wire DTO.
type OrderedChangesetFile struct {
	types.ChangesetFile
	ContractNames []string `json:"-"`
}

// ReadChangesets reads Markdown files in directory entry order (sorted by name).
func ReadChangesets(dir string) ([]types.ChangesetFile, error) {
	files, _, err := ReadChangesetsWithOrder(dir)
	return files, err
}

// ReadChangesetsWithOrder also returns the first-seen contract order for callers
// that need to iterate AggregateBumps in the same order as the legacy CLI.
func ReadChangesetsWithOrder(dir string) ([]types.ChangesetFile, []string, error) {
	detailed, err := ReadChangesetsDetailed(dir)
	if err != nil {
		return nil, nil, err
	}
	files := make([]types.ChangesetFile, 0, len(detailed))
	names := make([]string, 0)
	seen := make(map[string]bool)
	for _, file := range detailed {
		files = append(files, file.ChangesetFile)
		for _, name := range file.ContractNames {
			if !seen[name] {
				seen[name] = true
				names = append(names, name)
			}
		}
	}
	return files, jsKeyOrder(names), nil
}

// ReadChangesetsDetailed preserves the member order of every individual file.
func ReadChangesetsDetailed(dir string) ([]OrderedChangesetFile, error) {
	files := make([]OrderedChangesetFile, 0)
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return files, nil
	}
	if err != nil {
		return nil, err
	}
	// os.ReadDir returns names in sorted order.
	for _, entry := range entries {
		filename := entry.Name()
		if !strings.HasSuffix(filename, ".md") {
			continue
		}
		path := filepath.Join(dir, filename)
		content, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		parsed, err := ParseChangeset(string(content))
		if err != nil {
			return nil, &ChangesetParseError{Message: err.Error(), Filename: filename}
		}
		files = append(files, OrderedChangesetFile{
			ChangesetFile: types.ChangesetFile{Filename: filename, Path: path, Bumps: parsed.Bumps, Body: parsed.Body},
			ContractNames: parsed.ContractNames,
		})
	}
	return files, nil
}

func AggregateBumps(changesets []types.ChangesetFile) types.Object[types.BumpType] {
	priorities := map[types.BumpType]int{types.BumpPatch: 1, types.BumpMinor: 2, types.BumpMajor: 3}
	bumps := make(types.Object[types.BumpType])
	for _, changeset := range changesets {
		for contract, bump := range changeset.Bumps {
			if current, ok := bumps[contract]; !ok || priorities[bump] > priorities[current] {
				bumps[contract] = bump
			}
		}
	}
	return bumps
}

func ExtractContractChanges(changesets []types.ChangesetFile, name string) string {
	var sections []string
	for _, changeset := range changesets {
		if _, ok := changeset.Bumps[name]; !ok {
			continue
		}
		var lines []string
		inSection := false
		for _, line := range strings.Split(changeset.Body, "\n") {
			if strings.HasPrefix(line, "##") {
				rest := strings.TrimPrefix(line, "##")
				if trimSpace(rest) == name && strings.TrimLeftFunc(rest, jsWhitespace) != rest {
					inSection = true
					continue
				}
			}
			if inSection {
				if strings.HasPrefix(line, "## ") {
					break
				}
				lines = append(lines, line)
			}
		}
		if section := trimSpace(strings.Join(lines, "\n")); section != "" {
			sections = append(sections, section)
		}
	}
	return strings.Join(sections, "\n\n")
}

// JavaScript trim also strips BOM and excludes NEL.
func jsWhitespace(r rune) bool      { return r == '\ufeff' || (r != '\u0085' && unicode.IsSpace(r)) }
func trimSpace(value string) string { return strings.TrimFunc(value, jsWhitespace) }
