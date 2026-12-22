// SPDX-License-Identifier: Apache-2.0

package changesets

import (
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

// The YAML encoder uses the same two-space block structure as the legacy
// printer. Restore its flow spacing, standalone comments and word wrapping on
// the emitted nodes, where the source ranges are known to be valid.
func legacyYAMLFormatting(output, original string) string {
	lines := strings.Split(output, "\n")
	var doc yaml.Node
	if yaml.Unmarshal([]byte(output), &doc) != nil {
		return output
	}
	originalRoot := documentRoot(&doc)
	padFlows(originalRoot, lines)
	// Padding is only applied to flow collections. Reparse to obtain accurate
	// scalar offsets before folding plain and quoted block values.
	if yaml.Unmarshal([]byte(strings.Join(lines, "\n")), &doc) == nil {
		foldMappingScalars(documentRoot(&doc), lines)
	}
	// yaml.v3 can attach a trailing standalone comment to a much deeper node
	// than the original YAML. Retain the authored indentation of an
	// unambiguous standalone comment.
	commentIndent := make(map[string]string)
	for _, line := range strings.Split(original, "\n") {
		comment := strings.TrimSpace(line)
		if strings.HasPrefix(comment, "#") {
			indent := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
			if _, duplicate := commentIndent[comment]; duplicate {
				// Duplicate comment text does not identify a unique location.
				commentIndent[comment] = "\x00"
			} else {
				commentIndent[comment] = indent
			}
		}
	}
	for i, line := range lines {
		comment := strings.TrimSpace(line)
		if indent, ok := commentIndent[comment]; ok && indent != "\x00" {
			if i+1 < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i+1]), "- ") &&
				len(line)-len(strings.TrimLeft(line, " ")) == len(lines[i+1])-len(strings.TrimLeft(lines[i+1], " ")) {
				continue
			}
			lines[i] = indent + comment
		}
	}
	formatted := strings.Join(lines, "\n")
	var check yaml.Node
	if yaml.Unmarshal([]byte(formatted), &check) != nil || !equalYAMLValues(originalRoot, documentRoot(&check)) {
		return output
	}
	return formatted
}

func equalYAMLValues(a, b *yaml.Node) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.Kind != b.Kind || a.Tag != b.Tag || a.Value != b.Value || a.Anchor != b.Anchor || len(a.Content) != len(b.Content) {
		return false
	}
	for i, child := range a.Content {
		if !equalYAMLValues(child, b.Content[i]) {
			return false
		}
	}
	return true
}

// Collect flow replacements in reverse source order so nested collections do
// not invalidate the offsets of outer collections.
func padFlows(root *yaml.Node, lines []string) {
	type position struct{ line, offset int }
	var openings []position
	var walk func(*yaml.Node, bool)
	walk = func(node *yaml.Node, inFlow bool) {
		if node == nil {
			return
		}
		flow := node.Kind == yaml.MappingNode || node.Kind == yaml.SequenceNode
		flow = flow && (inFlow || node.Style&yaml.FlowStyle != 0)
		if flow && len(node.Content) > 0 && node.Line > 0 && node.Line <= len(lines) {
			line := lines[node.Line-1]
			if offset, ok := columnOffset(line, node.Column); ok && offset < len(line) &&
				(line[offset] == '[' || line[offset] == '{') {
				openings = append(openings, position{node.Line - 1, offset})
			}
		}
		for _, child := range node.Content {
			walk(child, flow)
		}
	}
	walk(root, false)
	// Process only single-line collections with a verifiable matching closer.
	// Multiple nested collections share a line, so collect insertion positions
	// against the original line and insert after scanning all nodes.
	insertions := make(map[int]map[int]bool)
	for _, pos := range openings {
		line := lines[pos.line]
		if end, ok := flowEnd(line, pos.offset); ok {
			if insertions[pos.line] == nil {
				insertions[pos.line] = make(map[int]bool)
			}
			if pos.offset+1 < len(line) && line[pos.offset+1] != ' ' {
				insertions[pos.line][pos.offset+1] = true
			}
			if end > 0 && line[end-1] != ' ' {
				insertions[pos.line][end] = true
			}
		}
	}
	for i, offsets := range insertions {
		var output strings.Builder
		for j := 0; j < len(lines[i]); j++ {
			if offsets[j] {
				output.WriteByte(' ')
			}
			output.WriteByte(lines[i][j])
		}
		lines[i] = output.String()
	}
}

func flowEnd(line string, start int) (int, bool) {
	depth := 0
	for i := start; i < len(line); i++ {
		switch line[i] {
		case '\'', '"':
			if i > 0 && !strings.ContainsRune(" \t[{,:", rune(line[i-1])) {
				continue // a quote inside a plain scalar
			}
			end, ok := quotedEnd(line[i:])
			if !ok {
				return 0, false
			}
			i += end - 1
		case '[', '{':
			depth++
		case ']', '}':
			depth--
			if depth == 0 {
				return i, true
			}
		case '#':
			if i > 0 && line[i-1] == ' ' {
				return 0, false
			}
		}
	}
	return 0, false
}

func foldMappingScalars(node *yaml.Node, lines []string) {
	if node == nil {
		return
	}
	if node.Kind == yaml.MappingNode && node.Style&yaml.FlowStyle == 0 {
		for i := 0; i+1 < len(node.Content); i += 2 {
			key, value := node.Content[i], node.Content[i+1]
			if (value.Kind == yaml.MappingNode || value.Kind == yaml.SequenceNode) &&
				value.Style&yaml.FlowStyle == 0 && key.Line > 0 && key.Line <= len(lines) && value.Line > key.Line {
				line := lines[key.Line-1]
				if before, after, ok := strings.Cut(line, ": #"); ok {
					lines[key.Line-1] = before + ":\n" + strings.Repeat(" ", key.Column+1) + "#" + after
				}
			}
			if key.Line != value.Line || value.Line < 1 || value.Line > len(lines) {
				continue
			}
			line := lines[value.Line-1]
			offset, ok := columnOffset(line, value.Column)
			if !ok {
				continue
			}
			// A comment on the key of a block collection belongs inside it
			// in the legacy output.
			if value.Kind == yaml.MappingNode || value.Kind == yaml.SequenceNode {
				continue
			}
			if value.Kind != yaml.ScalarNode || value.Style&(yaml.LiteralStyle|yaml.FoldedStyle|yaml.TaggedStyle) != 0 ||
				value.Anchor != "" || value.LineComment != "" || strings.Contains(value.Value, "\n") {
				continue
			}
			indent := key.Column - 1
			if utf8.RuneCountInString(line) <= 80+indent {
				continue
			}
			raw := line[offset:]
			if value.Style&(yaml.SingleQuotedStyle|yaml.DoubleQuotedStyle) != 0 {
				if end, ok := quotedEnd(raw); !ok || end != len(raw) {
					continue
				}
			} else if raw != value.Value {
				continue
			}
			if utf8.RuneCountInString(raw) <= max(21, 79-indent) {
				continue
			}
			folded := foldWords(raw, 80+indent-value.Column+1, indent+2)
			// A second YAML parse verifies that the fold preserved the value.
			if folded != raw {
				candidate := line[:offset] + folded
				var check yaml.Node
				if yaml.Unmarshal([]byte(strings.Repeat(" ", indent)+candidate[indent:]), &check) == nil {
					if checkValue := mappingValue(documentRoot(&check), key.Value); checkValue != nil && checkValue.Value == value.Value {
						lines[value.Line-1] = candidate
					}
				}
			}
		}
	}
	for _, child := range node.Content {
		foldMappingScalars(child, lines)
	}
}

func foldWords(value string, firstWidth, indent int) string {
	runes := []rune(value)
	width := firstWidth
	var out strings.Builder
	for len(runes) > width {
		split := -1
		for i := min(width, len(runes)-2); i > 0; i-- {
			if runes[i] == ' ' && runes[i-1] != ' ' && runes[i+1] != ' ' {
				split = i
				break
			}
		}
		if split < 0 {
			break
		}
		out.WriteString(string(runes[:split]))
		out.WriteByte('\n')
		out.WriteString(strings.Repeat(" ", indent))
		runes = runes[split+1:]
		width = max(20, 80-indent)
	}
	out.WriteString(string(runes))
	return out.String()
}
