// SPDX-License-Identifier: Apache-2.0

package utils

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/bmatcuk/doublestar/v4"
	"github.com/dlclark/regexp2"
)

// GlobFiles returns files matched by the CLI's glob patterns in fast-glob
// traversal order: grouped by static base, current directory before its
// descendants, and entries in directory order. Relative inputs produce paths
// relative to cwd. Ignore patterns are relative to cwd.
func GlobFiles(patterns []string, cwd string, ignore []string) ([]string, error) {
	dir, err := filepath.Abs(cwd)
	if err != nil {
		return nil, err
	}
	tasks := []*globTask{}
	byBase := map[string]*globTask{}
	for _, pattern := range patterns {
		absolute := filepath.IsAbs(pattern)
		if !absolute {
			pattern = filepath.Join(dir, pattern)
		}
		expanded, err := expandBraces(filepath.ToSlash(pattern))
		if err != nil {
			return nil, err
		}
		for _, pattern := range expanded {
			base, rest := splitGlob(pattern)
			// A static pattern still needs a final component for matching.
			if rest == "." || rest == "" {
				base, rest = filepath.ToSlash(filepath.Dir(base)), filepath.Base(base)
			}
			base = filepath.FromSlash(base)
			if !filepath.IsAbs(base) {
				base = filepath.Join(dir, base)
			}
			key := base + "\x00" + strconv.FormatBool(absolute)
			task := byBase[key]
			if task == nil {
				task = &globTask{base: base, absolute: absolute}
				byBase[key] = task
				tasks = append(tasks, task)
			}
			matcher, err := compileGlob(rest)
			if err != nil {
				return nil, err
			}
			task.patterns = append(task.patterns, matcher)
		}
	}
	ignored := []globPattern{}
	for _, pattern := range ignore {
		matcher, err := compileGlob(filepath.ToSlash(pattern))
		if err != nil {
			return nil, err
		}
		ignored = append(ignored, matcher)
	}
	result := []string{}
	seen := map[string]bool{}
	for _, task := range tasks {
		matches, err := task.walk(dir, ignored)
		if err != nil {
			return nil, err
		}
		for _, path := range matches {
			if !seen[path] {
				seen[path] = true
				result = append(result, path)
			}
		}
	}
	return result, nil
}

type globTask struct {
	base     string
	absolute bool
	patterns []globPattern
}

type globDir struct {
	path      string
	parts     []string
	ancestors []os.FileInfo
}

func (t *globTask) walk(cwd string, ignored []globPattern) ([]string, error) {
	info, err := os.Stat(t.base)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	if !info.IsDir() {
		return nil, nil
	}
	queue := []globDir{{path: t.base, ancestors: []os.FileInfo{info}}}
	result := []string{}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		entries, err := os.ReadDir(current.path)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return nil, err
		}
		for _, entry := range entries {
			absolute := filepath.Join(current.path, entry.Name())
			parts := append(append([]string(nil), current.parts...), entry.Name())
			matched, descend := false, false
			for _, pattern := range t.patterns {
				complete, more := pattern.match(parts)
				matched = matched || complete
				descend = descend || more
			}
			if !matched && !descend {
				continue
			}
			relative, err := filepath.Rel(cwd, absolute)
			if err != nil {
				return nil, err
			}
			skip := false
			for _, pattern := range ignored {
				if match, _ := pattern.match(strings.Split(filepath.ToSlash(relative), "/")); match {
					skip = true
					break
				}
			}
			if skip {
				continue
			}
			info, err := os.Stat(absolute)
			if err != nil {
				if errors.Is(err, os.ErrNotExist) {
					continue
				}
				return nil, err
			}
			if info.IsDir() {
				if !descend {
					continue
				}
				// Following directory symlinks is legacy behavior; avoid
				// revisiting ancestors through cyclic symlinks.
				cycle := false
				for _, ancestor := range current.ancestors {
					if os.SameFile(ancestor, info) {
						cycle = true
						break
					}
				}
				if !cycle {
					ancestors := append(append([]os.FileInfo(nil), current.ancestors...), info)
					queue = append(queue, globDir{absolute, parts, ancestors})
				}
			} else if matched && info.Mode().IsRegular() {
				if t.absolute {
					result = append(result, absolute)
				} else {
					result = append(result, filepath.ToSlash(relative))
				}
			}
		}
	}
	return result, nil
}

type segment struct {
	pattern string
	regex   *regexp2.Regexp
	star    bool
	dot     bool
}

type globPattern []segment

func compileGlob(pattern string) (globPattern, error) {
	parts := strings.Split(pattern, "/")
	result := make(globPattern, 0, len(parts))
	for _, part := range parts {
		s := segment{
			pattern: part,
			star:    part == "**",
			dot:     allowsLeadingDot(part),
		}
		if containsExtglob(part) || strings.Contains(part, "[") {
			expr, err := globRegex(part)
			if err != nil {
				return nil, err
			}
			compiled, err := regexp2.Compile("^"+expr+"$", 0)
			if err == nil {
				compiled.MatchTimeout = 100 * time.Millisecond
				s.regex = compiled
			}
		}
		s.pattern = literalGlobSyntax(part)
		result = append(result, s)
	}
	return result, nil
}

// Braces left over after expansion are literal (e.g. {name}*.json).
func literalGlobSyntax(pattern string) string {
	var out strings.Builder
	for i := 0; i < len(pattern); i++ {
		ch := pattern[i]
		switch ch {
		case '\\':
			out.WriteByte(ch)
			if i+1 < len(pattern) {
				i++
				out.WriteByte(pattern[i])
			}
		case '{', '}':
			out.WriteByte('\\')
			out.WriteByte(ch)
		default:
			out.WriteByte(ch)
		}
	}
	return out.String()
}

func allowsLeadingDot(pattern string) bool {
	if strings.HasPrefix(pattern, ".") || strings.HasPrefix(pattern, "\\.") {
		return true
	}
	if strings.HasPrefix(pattern, "[") {
		if end := strings.IndexByte(pattern, ']'); end > 0 {
			ok, _ := doublestar.Match(pattern[:end+1], ".")
			return ok
		}
	}
	if len(pattern) >= 2 && pattern[1] == '(' {
		switch pattern[0] {
		case '!', '?', '*':
			return true
		case '@', '+':
			_, parts := groupParts(pattern, 1, ')', '|')
			for _, part := range parts {
				if allowsLeadingDot(part) {
					return true
				}
			}
		}
	}
	return false
}

func (s segment) matches(value string) bool {
	if strings.HasPrefix(value, ".") && !s.dot {
		return false
	}
	if s.regex != nil {
		ok, err := s.regex.MatchString(value)
		return ok && err == nil
	}
	ok, err := doublestar.Match(s.pattern, value)
	if err != nil {
		return s.pattern == value
	}
	return ok
}

// match keeps all possible pattern positions for a path prefix. This avoids
// recursively trying every globstar partition and also determines whether
// any descendant might match.
func (p globPattern) match(parts []string) (complete, descend bool) {
	states := make([]bool, len(p)+1)
	states[0] = true
	closeStars := func() {
		for i, s := range p {
			if states[i] && s.star {
				states[i+1] = true
			}
		}
	}
	closeStars()
	for _, name := range parts {
		next := make([]bool, len(states))
		for i, s := range p {
			if states[i] && s.matches(name) {
				if s.star {
					next[i] = true
				} else {
					next[i+1] = true
				}
			}
		}
		states = next
		closeStars()
	}
	for _, state := range states[:len(p)] {
		descend = descend || state
	}
	return states[len(p)], descend
}

// doublestar's static-prefix splitter does not recognize the extglob
// operators @, + and !. Mask the first such operator for prefix detection.
func splitGlob(pattern string) (string, string) {
	for i := 0; i+1 < len(pattern); i++ {
		if pattern[i] == '\\' {
			i++
			continue
		}
		if strings.ContainsRune("@+!", rune(pattern[i])) && pattern[i+1] == '(' {
			base, rest := doublestar.SplitPattern(pattern[:i] + "*" + pattern[i+1:])
			return base, pattern[len(pattern)-len(rest):]
		}
	}
	return doublestar.SplitPattern(pattern)
}

func containsExtglob(pattern string) bool {
	for i := 0; i+1 < len(pattern); i++ {
		if pattern[i] == '\\' {
			i++
		} else if strings.ContainsRune("@!?+*", rune(pattern[i])) && pattern[i+1] == '(' {
			return true
		}
	}
	return false
}

// globRegex converts an extglob-bearing path segment to a bounded regex.
// Standard patterns are handled directly by doublestar.
const maxGlobRegexLength = 64 * 1024

func globRegex(pattern string) (string, error) {
	var out strings.Builder
	for i := 0; i < len(pattern); i++ {
		ch := pattern[i]
		if ch == '\\' && i+1 < len(pattern) {
			i++
			_, size := utf8.DecodeRuneInString(pattern[i:])
			out.WriteString(regexp.QuoteMeta(pattern[i : i+size]))
			i += size - 1
			continue
		}
		if i+1 < len(pattern) && pattern[i+1] == '(' && strings.ContainsRune("@!?+*", rune(ch)) {
			end, alternatives := groupParts(pattern, i+1, ')', '|')
			if end >= 0 {
				for j, alt := range alternatives {
					var err error
					alternatives[j], err = globRegex(alt)
					if err != nil {
						return "", err
					}
				}
				group := "(?:" + strings.Join(alternatives, "|") + ")"
				if ch == '!' {
					// The suffix participates in negative extglob matching:
					// !(foo).json excludes foo.json, but allows foobar.json.
					suffix, err := globRegex(pattern[end+1:])
					if err != nil {
						return "", err
					}
					if out.Len()+len(group)+2*len(suffix)+8 > maxGlobRegexLength {
						return "", fmt.Errorf("extglob expression exceeds %d characters", maxGlobRegexLength)
					}
					out.WriteString("(?!" + group + suffix + "$).*")
					out.WriteString(suffix)
					return out.String(), nil
				}
				if out.Len()+len(group)+1 > maxGlobRegexLength {
					return "", fmt.Errorf("extglob expression exceeds %d characters", maxGlobRegexLength)
				}
				out.WriteString(group)
				if ch != '@' {
					out.WriteByte(ch)
				}
				i = end
				continue
			}
		}
		switch ch {
		case '*':
			out.WriteString(".*")
		case '?':
			out.WriteByte('.')
		case '[':
			if end := strings.IndexByte(pattern[i+1:], ']'); end >= 0 {
				end += i + 1
				class := pattern[i+1 : end]
				if strings.HasPrefix(class, "!") {
					class = "^" + class[1:]
				}
				expr := "[" + class + "]"
				// A simple list matches its own bracketed spelling too.
				if !strings.ContainsAny(class, "^-!\\.") {
					expr = "(?:" + expr + "|" + regexp.QuoteMeta(pattern[i:end+1]) + ")"
				}
				out.WriteString(expr)
				i = end
			} else {
				out.WriteString("\\[")
			}
		default:
			_, size := utf8.DecodeRuneInString(pattern[i:])
			out.WriteString(regexp.QuoteMeta(pattern[i : i+size]))
			i += size - 1
		}
	}
	return out.String(), nil
}

// groupParts finds the matching closer and top-level alternative separators,
// ignoring escaped, quoted, bracketed and nested content.
func groupParts(pattern string, start int, closer, separator byte) (int, []string) {
	var stack []byte
	quote := byte(0)
	brackets := 0
	parts := []string{}
	begin := start + 1
	for i := begin; i < len(pattern); i++ {
		ch := pattern[i]
		if ch == '\\' {
			i++
			continue
		}
		if quote != 0 {
			if ch == quote {
				quote = 0
			}
			continue
		}
		if brackets > 0 {
			if ch == ']' {
				brackets--
			}
			continue
		}
		switch ch {
		case '[':
			brackets++
		case '\'', '"', '`':
			quote = ch
		case '(', '{':
			stack = append(stack, ch)
		case ')', '}':
			if len(stack) == 0 && ch == closer {
				return i, append(parts, pattern[begin:i])
			}
			if len(stack) > 0 {
				last := stack[len(stack)-1]
				if (last == '(' && ch == ')') || (last == '{' && ch == '}') {
					stack = stack[:len(stack)-1]
				}
			}
		default:
			if len(stack) == 0 && ch == separator {
				parts = append(parts, pattern[begin:i])
				begin = i + 1
			}
		}
	}
	return -1, nil
}

const maxBraceExpansions = 4096

// Expand brace alternatives before grouping tasks by static base. A bound on
// generated alternatives prevents small products of ranges from exhausting
// memory even when each authored glob is within the depth and length guards.
func expandBraces(pattern string) ([]string, error) {
	result := []string{}
	var expand func(string, int) error
	expand = func(pattern string, offset int) error {
		if len(result) >= maxBraceExpansions {
			return fmt.Errorf("brace expansion exceeds %d patterns", maxBraceExpansions)
		}
		quote := byte(0)
		brackets := 0
		for i := offset; i < len(pattern); i++ {
			ch := pattern[i]
			if ch == '\\' {
				i++
				continue
			}
			if quote != 0 {
				if quote == ch {
					quote = 0
				}
				continue
			}
			if brackets > 0 {
				if ch == ']' {
					brackets--
				}
				continue
			}
			switch ch {
			case '\'', '"', '`':
				quote = ch
			case '[':
				brackets++
			case '{':
				end, choices := groupParts(pattern, i, '}', ',')
				if end < 0 {
					continue
				}
				if len(choices) == 1 {
					var err error
					choices, err = braceRange(choices[0])
					if err != nil {
						return err
					}
				}
				if len(choices) == 0 {
					continue
				}
				for _, choice := range choices {
					if err := expand(pattern[:i]+choice+pattern[end+1:], i); err != nil {
						return err
					}
				}
				return nil
			}
		}
		result = append(result, pattern)
		return nil
	}
	err := expand(pattern, 0)
	return result, err
}

func braceRange(text string) ([]string, error) {
	parts := strings.Split(text, "..")
	if len(parts) != 2 && len(parts) != 3 {
		return nil, nil
	}
	start, e1 := strconv.Atoi(parts[0])
	end, e2 := strconv.Atoi(parts[1])
	alpha := e1 != nil && e2 != nil && len(parts[0]) == 1 && len(parts[1]) == 1
	if alpha {
		start, end = int(parts[0][0]), int(parts[1][0])
	} else if e1 != nil || e2 != nil {
		return nil, nil
	}
	step := 1
	if len(parts) == 3 {
		var err error
		step, err = strconv.Atoi(parts[2])
		if err != nil || step < 1 {
			return nil, nil
		}
	}
	width := 0
	if !alpha && (strings.HasPrefix(parts[0], "0") || strings.HasPrefix(parts[1], "0")) {
		width = max(len(parts[0]), len(parts[1]))
	}
	// Restrict arithmetic to bounds well inside machine int limits.
	if start < -1_000_000_000 || start > 1_000_000_000 || end < -1_000_000_000 || end > 1_000_000_000 || step > 1_000_000_000 {
		return nil, fmt.Errorf("brace range exceeds supported bounds")
	}
	direction := 1
	if start > end {
		direction = -1
	}
	result := []string{}
	for n := start; (direction == 1 && n <= end) || (direction == -1 && n >= end); n += direction * step {
		if len(result) >= maxBraceExpansions {
			return nil, fmt.Errorf("brace expansion exceeds %d patterns", maxBraceExpansions)
		}
		if alpha {
			result = append(result, string(rune(n)))
		} else {
			result = append(result, fmt.Sprintf("%0*d", width, n))
		}
	}
	return result, nil
}
