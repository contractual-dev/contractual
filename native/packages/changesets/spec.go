// SPDX-License-Identifier: Apache-2.0

package changesets

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/contractual-dev/contractual/native/packages/types"
	"go.yaml.in/yaml/v3"
)

var jsonIndent = regexp.MustCompile("(?m)^([[:space:]]+)\"")

// UpdateSpecVersion synchronizes the appropriate version field. The bool
// indicates whether this contract type has a version field, even if malformed
// YAML prevents the update. An optional callback receives legacy warnings;
// the default prints them to stderr.
func UpdateSpecVersion(specPath, newVersion string, contractType types.ContractType, warn ...func(string)) (bool, error) {
	var path []string
	switch contractType {
	case types.ContractTypeOpenAPI, types.ContractTypeAsyncAPI:
		path = []string{"info", "version"}
	case types.ContractTypeODCS:
		path = []string{"version"}
	default:
		return false, nil
	}
	content, err := os.ReadFile(specPath)
	if err != nil {
		return false, err
	}
	if strings.EqualFold(filepath.Ext(specPath), ".json") {
		return true, updateJSONSpec(specPath, content, path, newVersion)
	}
	warning := func(message string) { fmt.Fprintln(os.Stderr, message) }
	if len(warn) > 0 && warn[0] != nil {
		warning = warn[0]
	}
	return true, updateYAMLSpec(specPath, string(content), path, newVersion, warning)
}

func updateJSONSpec(file string, content []byte, path []string, version string) error {
	value, err := decodeJSON(content)
	if err != nil {
		return err
	}
	object, ok := value.(*jsonObject)
	if !ok {
		// Assigning a non-index property to an array does not serialize it.
		if _, isArray := value.([]any); !isArray {
			return fmt.Errorf("expected JSON object at %s", strings.Join(path, "."))
		}
	} else {
		for _, key := range path[:len(path)-1] {
			child, ok := object.get(key).(*jsonObject)
			if !ok {
				if _, isArray := object.get(key).([]any); isArray {
					object = nil
					break
				}
				child = newObject()
				object.set(key, child)
			}
			object = child
		}
		if object != nil {
			object.set(path[len(path)-1], version)
		}
	}
	indent := 2
	if match := jsonIndent.FindSubmatch(content); len(match) > 1 {
		indent = len(match[1])
	}
	output := formatJSON(value, indent, true)
	if bytes.HasSuffix(content, []byte("\n")) {
		output = append(output, '\n')
	}
	return writeFileAtomic(file, output)
}

type yamlIssue struct {
	code         string
	line, column int
}

func documentRoot(doc *yaml.Node) *yaml.Node {
	if doc == nil || len(doc.Content) == 0 {
		return nil
	}
	return doc.Content[0]
}

func mappingValue(root *yaml.Node, key string) *yaml.Node {
	if root == nil || root.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Kind == yaml.ScalarNode && root.Content[i].Value == key {
			return root.Content[i+1]
		}
	}
	return nil
}

func nodeAt(root *yaml.Node, path []string) *yaml.Node {
	for _, key := range path {
		root = mappingValue(root, key)
	}
	return root
}

func duplicateKey(node *yaml.Node) *yamlIssue {
	if node.Kind == yaml.MappingNode {
		seen := make(map[string]bool)
		for i := 0; i+1 < len(node.Content); i += 2 {
			key := node.Content[i]
			if key.Kind != yaml.ScalarNode {
				continue
			}
			signature := key.Tag + "/" + key.Value
			if seen[signature] {
				return &yamlIssue{"DUPLICATE_KEY", key.Line, key.Column}
			}
			seen[signature] = true
		}
	}
	for _, child := range node.Content {
		if duplicate := duplicateKey(child); duplicate != nil {
			return duplicate
		}
	}
	return nil
}

func duplicateKeyMessage(source string, line, column int) string {
	lines := strings.Split(source, "\n")
	if line <= 0 || line > len(lines) {
		return "Map keys must be unique"
	}
	first := max(0, line-2)
	return fmt.Sprintf("Map keys must be unique at line %d, column %d:\n\n%s\n%s^\n", line, column, strings.Join(lines[first:line], "\n"), strings.Repeat(" ", max(0, column-1)))
}

// yaml.v3 accepts outdented continuations in quoted block values that the
// legacy parser reports as MISSING_CHAR. Inspect the source at each node to
// recognize these recoverable errors before choosing the scalar renderer.
func underIndentedQuote(node *yaml.Node, lines []string) *yamlIssue {
	if node.Kind == yaml.MappingNode && node.Style&yaml.FlowStyle == 0 {
		for i := 0; i+1 < len(node.Content); i += 2 {
			key, value := node.Content[i], node.Content[i+1]
			if value.Kind != yaml.ScalarNode || value.Line != key.Line ||
				value.Style&(yaml.SingleQuotedStyle|yaml.DoubleQuotedStyle) == 0 ||
				value.Line < 1 || value.Line > len(lines) {
				continue
			}
			line := lines[value.Line-1]
			start, ok := columnOffset(line, value.Column)
			if !ok {
				continue
			}
			if _, ok := quotedEnd(line[start:]); ok {
				continue
			}
			for j := value.Line; j < len(lines); j++ {
				next := strings.TrimRight(lines[j], "\r")
				if strings.TrimSpace(next) == "" {
					continue
				}
				indent := len(next) - len(strings.TrimLeft(next, " "))
				if indent < key.Column {
					return &yamlIssue{"MISSING_CHAR", value.Line, value.Column}
				}
				// The next unescaped quote ends this scalar; later lines
				// belong to the surrounding collection.
				if _, ok := quotedEnd(line[start:] + "\n" + next); ok {
					break
				}
				line += "\n" + next
			}
		}
	}
	for _, child := range node.Content {
		if issue := underIndentedQuote(child, lines); issue != nil {
			return issue
		}
	}
	return nil
}

var parseErrorLine = regexp.MustCompile("line ([0-9]+)")

func yamlParseIssue(err error) *yamlIssue {
	line := 0
	if match := parseErrorLine.FindStringSubmatch(err.Error()); len(match) > 1 {
		line, _ = strconv.Atoi(match[1])
	}
	return &yamlIssue{"UNEXPECTED_TOKEN", line, 0}
}

func updateYAMLSpec(file, content string, path []string, version string, warning func(string)) error {
	var doc yaml.Node
	decoder := yaml.NewDecoder(strings.NewReader(content))
	err := decoder.Decode(&doc)
	root := documentRoot(&doc)
	var issue *yamlIssue
	if err != nil && err != io.EOF {
		issue = yamlParseIssue(err)
		if known, _ := incompleteYAML(content); known != nil {
			issue = known
		}
		root = recoverPrefix(content, path, issue.line)
	} else if root != nil {
		issue = duplicateKey(root)
		quoteIssue := underIndentedQuote(root, strings.Split(content, "\n"))
		if issue == nil || quoteIssue != nil && quoteIssue.line < issue.line {
			issue = quoteIssue
		}
		var next yaml.Node
		if err := decoder.Decode(&next); err != io.EOF {
			if issue == nil {
				issue = &yamlIssue{"MULTIPLE_DOCS", next.Line, next.Column}
			}
		}
	}
	if issue != nil {
		where := ""
		if issue.line > 0 {
			where = fmt.Sprintf(" (e.g. %s at line %d)", issue.code, issue.line)
		}
		node := nodeAt(root, path)
		if updated, ok := spliceYAMLScalar(content, node, version); ok {
			if err := writeFileAtomic(file, []byte(updated)); err != nil {
				return err
			}
			warning(fmt.Sprintf("Spec %q has YAML parse issues%s; synced %q via in-place edit. Consider fixing the spec.", file, where, strings.Join(path, ".")))
			return nil
		}
		warning(fmt.Sprintf("Skipped version sync for %q: the file has YAML parse errors%s and %q could not be located. The version field was not changed.", file, where, strings.Join(path, ".")))
		return nil
	}

	// For valid documents, render ordered nodes with the legacy indentation.
	// The malformed fallback above is deliberately restricted to a source splice.
	if root == nil || root.Kind == yaml.ScalarNode && root.Tag == "!!null" && root.Value == "" {
		root = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		doc = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{root}}
	}
	parent := root
	for i, key := range path {
		if parent.Kind != yaml.MappingNode {
			return fmt.Errorf("Expected YAML collection at %s. Remaining path: %s", strings.Join(path[:i], "."), strings.Join(path[i:], "."))
		}
		child := mappingValue(parent, key)
		if child == nil {
			child = &yaml.Node{}
			parent.Content = append(parent.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, child)
			if i < len(path)-1 {
				*child = yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
			}
		}
		if i == len(path)-1 {
			style := child.Style & (yaml.SingleQuotedStyle | yaml.DoubleQuotedStyle | yaml.LiteralStyle | yaml.FoldedStyle)
			*child = yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: version, Style: style, Anchor: child.Anchor, HeadComment: child.HeadComment, LineComment: child.LineComment, FootComment: child.FootComment}
		}
		parent = child
	}
	var output bytes.Buffer
	encoder := yaml.NewEncoder(&output)
	encoder.SetIndent(2)
	if err := encoder.Encode(&doc); err != nil {
		return err
	}
	return writeFileAtomic(file, []byte(legacyYAMLFormatting(output.String(), content)))
}

// Decode a bounded prefix entirely before a fatal parse error. Only edit if
// the desired path exists in this independently valid prefix. A broken region
// can never be used to guess a version's position.
func recoverPrefix(content string, path []string, errorLine int) *yaml.Node {
	lines := strings.Split(content, "\n")
	for end := min(errorLine-1, len(lines)); end > 0 && end >= errorLine-32; end-- {
		var doc yaml.Node
		if yaml.Unmarshal([]byte(strings.Join(lines[:end], "\n")+"\n"), &doc) != nil {
			continue
		}
		root := documentRoot(&doc)
		if nodeAt(root, path) != nil {
			return root
		}
		// Once the prefix is syntactically valid, there is no earlier target
		// to recover.
		break
	}
	return nil
}

func columnOffset(line string, column int) (int, bool) {
	if column < 1 {
		return 0, false
	}
	offset := 0
	for i := 1; i < column; i++ {
		if offset >= len(line) {
			return 0, false
		}
		_, size := utf8.DecodeRuneInString(line[offset:])
		offset += size
	}
	return offset, true
}

// quotedEnd finds the end of a single- or double-quoted YAML scalar including
// escaped quotes. The returned byte index is exclusive.
func quotedEnd(value string) (int, bool) {
	if len(value) == 0 || value[0] != '\'' && value[0] != '"' {
		return 0, false
	}
	quote := value[0]
	for i := 1; i < len(value); i++ {
		if quote == '"' && value[i] == '\\' {
			i++
			continue
		}
		if value[i] == quote {
			if quote == '\'' && i+1 < len(value) && value[i+1] == '\'' {
				i++
				continue
			}
			return i + 1, true
		}
	}
	return 0, false
}

var fallbackPlain = regexp.MustCompile("^[A-Za-z0-9_.-]+$")
var fallbackAmbiguous = regexp.MustCompile("(?i)^[+-]?([0-9]|\\.[0-9]|true|false|null|~)")

func renderYAMLScalar(version string, style yaml.Style) string {
	switch {
	case style&yaml.SingleQuotedStyle != 0 && !strings.ContainsAny(version, "\r\n"):
		return "'" + strings.ReplaceAll(version, "'", "''") + "'"
	case style&yaml.DoubleQuotedStyle != 0:
		return jsonString(version)
	default:
		if fallbackPlain.MatchString(version) && !fallbackAmbiguous.MatchString(version) {
			return version
		}
	}
	return jsonString(version)
}

func spliceYAMLScalar(content string, node *yaml.Node, version string) (string, bool) {
	if node == nil || node.Kind != yaml.ScalarNode || node.Anchor != "" ||
		node.Style&(yaml.TaggedStyle|yaml.LiteralStyle|yaml.FoldedStyle) != 0 {
		return "", false
	}
	lines := strings.Split(content, "\n")
	if node.Line < 1 || node.Line > len(lines) {
		return "", false
	}
	line := lines[node.Line-1]
	start, ok := columnOffset(line, node.Column)
	if !ok {
		return "", false
	}
	raw := line[start:]
	end := len(node.Value)
	if node.Style&(yaml.SingleQuotedStyle|yaml.DoubleQuotedStyle) != 0 {
		end, ok = quotedEnd(raw)
	} else {
		ok = node.Value != "" && strings.HasPrefix(raw, node.Value)
	}
	if !ok || end > len(raw) {
		return "", false
	}
	// Validate the exact token independently, keeping surrounding YAML intact.
	var doc yaml.Node
	if yaml.Unmarshal([]byte(raw[:end]), &doc) != nil {
		return "", false
	}
	parsed := documentRoot(&doc)
	if parsed == nil || parsed.Kind != yaml.ScalarNode || parsed.Value != node.Value {
		return "", false
	}
	rest := raw[end:]
	trimmed := strings.TrimSpace(rest)
	if trimmed != "" && !strings.ContainsRune("#,]}", rune(trimmed[0])) {
		return "", false
	}
	lines[node.Line-1] = line[:start] + renderYAMLScalar(version, node.Style) + rest
	return strings.Join(lines, "\n"), true
}
