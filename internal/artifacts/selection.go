// SPDX-License-Identifier: Apache-2.0

package artifacts

import (
	"encoding/json"
	"io/fs"
	"maps"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
	"github.com/contractual-dev/contractual/packages/differs/core"
	"github.com/contractual-dev/contractual/packages/openapi/bundle"
)

// Source contains original data keyed by contract-relative path. Mappings
// associate Markdown sources and their destinations inside the package.
type Source struct {
	Type, Entrypoint, Manifest string
	Files, Mappings            map[string]string
}

type Selection struct {
	Files, Excluded, Resolved map[string]string
	Chain                     []string
	Problem, Location, Target string
}

func safePath(name string) bool {
	if !fs.ValidPath(name) || strings.ContainsAny(name, "\\?#:%\u2028\u2029") {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if !safeLabel.MatchString(part) || strings.EqualFold(part, "node_modules") {
			return false
		}
	}
	return true
}

func exclusion(name string) string {
	switch strings.ToLower(path.Base(name)) {
	case ".npmrc", ".env", ".netrc":
		return "private-configuration"
	case "version.json", "release.json", "package.json", "package-lock.json":
		return "producer-state"
	case "changelog.md", "changes.json":
		return "release-history"
	case "sha256.txt", "checksums.txt":
		return "manifest-integrity"
	}
	if strings.HasPrefix(name, "changesets/") {
		return "producer-state"
	}
	if path.Ext(name) == ".sh" {
		return "data-only"
	}
	return "outside-payload"
}

func validRole(name, role string) bool {
	if exclusion(name) != "outside-payload" {
		return false
	}
	switch role {
	case "documentation":
		return strings.EqualFold(path.Ext(name), ".md")
	case "license":
		return name == "LICENSE" || name == "LICENSE.md" || name == "LICENSE.txt"
	case "entrypoint", "reference":
		ext := strings.ToLower(path.Ext(name))
		return ext == ".json" || ext == ".yaml" || ext == ".yml"
	}
	return false
}

// IsSchemaPath restricts lazy workspace reads to the same safe data paths
// that can be carried in a published archive.
func IsSchemaPath(name string) bool {
	return safePath(name) && validRole(name, "reference")
}

type selector struct {
	load    func(string) (string, error)
	loadErr error
	Source
	out      Selection
	patterns []string
	ids      map[string]string
	docs     map[string]any
}

func (s *selector) fail(code, location, target string, chain []string) bool {
	s.out.Problem, s.out.Location, s.out.Target, s.out.Chain = code, location, target, chain
	return false
}

func (s *selector) allowed(name string) bool {
	if s.patterns == nil {
		return true
	}
	for _, pattern := range s.patterns {
		pattern = strings.TrimPrefix(pattern, "./")
		if match, _ := doublestar.Match(pattern, name); match || strings.HasPrefix(name, strings.TrimSuffix(pattern, "/")+"/") {
			return true
		}
	}
	return false
}

func (s *selector) indexID(name, data string) bool {
	// Only supplied JSON Schema documents participate in the URI
	// index. A duplicate identifier provides no unique resolution.
	if s.Type == "json-schema" && strings.HasSuffix(name, ".json") {
		var doc struct {
			ID string `json:"$id"`
		}
		if json.Unmarshal([]byte(data), &doc) == nil && doc.ID != "" {
			id, err := url.Parse(doc.ID)
			if err != nil || !id.IsAbs() || id.Fragment != "" || id.User != nil {
				return s.fail("invalid-id", name+"#/$id", doc.ID, nil)
			}
			if _, found := s.ids[id.String()]; found {
				return s.fail("duplicate-id", name+"#/$id", doc.ID, nil)
			}
			s.ids[id.String()] = name
		}
	}
	return true
}

func (s *selector) selectFiles() bool {
	if s.Type != "openapi" && s.Type != "json-schema" {
		return s.fail("unsupported-type", s.Entrypoint, "", nil)
	}
	if s.Manifest != "" {
		var native map[string]json.RawMessage
		if json.Unmarshal([]byte(s.Manifest), &native) != nil || native == nil {
			return s.fail("invalid-manifest", "package.json", "", nil)
		}
		if raw, present := native["files"]; present {
			if json.Unmarshal(raw, &s.patterns) != nil || s.patterns == nil {
				return s.fail("invalid-selection", "package.json#/files", "", nil)
			}
			for _, pattern := range s.patterns {
				if !doublestar.ValidatePattern(pattern) || pattern == "" || strings.HasPrefix(pattern, "!") {
					return s.fail("invalid-selection", "package.json#/files", pattern, nil)
				}
			}
		}
		for _, key := range []string{"scripts", "dependencies", "devDependencies", "peerDependencies", "optionalDependencies"} {
			if _, exists := native[key]; exists {
				s.out.Excluded["package.json#"+key] = "data-only"
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(s.Files)) {
		s.out.Excluded[name] = exclusion(name)
		if !safePath(name) || s.out.Excluded[name] != "outside-payload" {
			continue
		}
		if validRole(name, "license") {
			s.out.Files[name] = s.Files[name]
			delete(s.out.Excluded, name)
		}
		if !s.indexID(name, s.Files[name]) {
			return false
		}
	}
	if !s.visit(s.Entrypoint, "entrypoint", "", "", nil) {
		return false
	}
	for _, source := range slices.Sorted(maps.Keys(s.Mappings)) {
		dest := s.Mappings[source]
		if !safePath(source) || exclusion(source) != "outside-payload" {
			return s.fail("invalid-source", source, dest, nil)
		}
		if !safePath(dest) {
			return s.fail("destination-escape", source, dest, nil)
		}
		if !validRole(source, "documentation") || !validRole(dest, "documentation") {
			return s.fail("not-markdown", source, dest, nil)
		}
		data, found := s.Files[source]
		if !found || !s.allowed(dest) {
			return s.fail("missing-documentation", source, dest, nil)
		}
		_, exists := s.Files[dest]
		if _, used := s.out.Files[dest]; used || (exists && source != dest) {
			return s.fail("destination-conflict", source, dest, nil)
		}
		s.out.Files[dest] = data
		delete(s.out.Excluded, source)
	}
	return true
}

// Select resolves the document closure entirely in memory. A URI identifies
// a supplied document. It never grants permission to download one.
func Select(in Source) Selection {
	return selectSource(in, nil).out
}

// SelectLocal follows references using the same offline policy as Select.
// It opens only validated schema paths reached from the supplied entrypoint.
// No URI or directory listing can expand that set into unrelated files.
func SelectLocal(in Source, load func(string) (string, error)) (Selection, error) {
	s := selectSource(in, load)
	return s.out, s.loadErr
}

func selectSource(in Source, load func(string) (string, error)) *selector {
	s := &selector{
		Source: in, load: load,
		ids:  make(map[string]string),
		docs: make(map[string]any),
		out:  Selection{Files: map[string]string{}, Resolved: map[string]string{}, Excluded: map[string]string{}},
	}
	if !s.selectFiles() {
		s.out.Files, s.out.Resolved = nil, nil
	}
	return s
}

func (s *selector) visit(name, role, location, raw string, chain []string) bool {
	if _, seen := s.docs[name]; seen {
		return true
	}
	data, ok := s.Files[name]
	chain = append(chain, name)
	if !safePath(name) || !validRole(name, role) || !s.allowed(name) {
		return s.fail("unavailable-reference", location, raw, chain)
	}
	if len(chain) > 128 {
		return s.fail("reference-depth", location, raw, chain)
	}
	if !ok {
		if s.load == nil {
			return s.fail("unavailable-reference", location, raw, chain)
		}
		data, s.loadErr = s.load(name)
		if s.loadErr != nil {
			return s.fail("unavailable-reference", location, raw, chain)
		}
		if !s.indexID(name, data) {
			return false
		}
	}
	parse := bundle.Parse
	if strings.HasSuffix(name, ".json") {
		parse = core.ParseJSON
	}
	value, err := parse([]byte(data))
	if err != nil {
		return s.fail("invalid-document", name, "", chain)
	}
	switch value.(type) {
	case *core.Object, bool:
	default:
		return s.fail("invalid-document", name, "", chain)
	}
	s.docs[name] = value
	s.out.Files[name] = data
	delete(s.out.Excluded, name)
	var base *url.URL
	if obj, ok := value.(*core.Object); ok && s.Type == "json-schema" {
		if id, present := obj.Lookup("$id"); present {
			key, valid := id.(string)
			if !valid || s.ids[key] != name {
				return s.fail("invalid-id", name+"#/$id", "", chain)
			}
			base, _ = url.Parse(key)
		}
	}
	return s.walk(value, name, "", base, chain, 0)
}

func (s *selector) walk(value any, file, ptr string, base *url.URL, chain []string, depth int) bool {
	if depth > 256 {
		return s.fail("document-depth", file+"#"+ptr, "", chain)
	}
	switch node := value.(type) {
	case *core.Object:
		for _, key := range node.Keys() {
			next := ptr + "/" + strings.ReplaceAll(strings.ReplaceAll(key, "~", "~0"), "/", "~1")
			where := file + "#" + next
			if key == "$dynamicRef" || (s.Type == "json-schema" && ptr != "" && key == "$id") {
				return s.fail("unsupported-reference-scope", where, "", chain)
			}
			if key != "$ref" {
				if !s.walk(node.Get(key), file, next, base, chain, depth+1) {
					return false
				}
				continue
			}
			raw, ok := node.Get(key).(string)
			if !ok {
				return s.fail("invalid-reference", where, "", chain)
			}
			target := s.resolve(file, raw, base)
			// When a JSON Schema defines a URI base, a relative reference
			// can use a local file only if its declared identifier matches
			// the resolved URI. Never turn a remote URI into a path.
			if target == "" && base != nil && s.load != nil {
				candidate := s.resolve(file, raw, nil)
				if candidate != "" && IsSchemaPath(candidate) && s.visit(candidate, "reference", where, raw, chain) {
					resolved := s.resolve(file, raw, base)
					if resolved == candidate {
						target = resolved
					}
				}
			}
			if target == "" {
				return s.fail("unavailable-reference", where, raw, chain)
			}
			if !s.visit(target, "reference", where, raw, chain) {
				return false
			}
			ref, _ := url.Parse(raw)
			if !hasPointer(s.docs[target], ref.Fragment) {
				return s.fail("unavailable-reference", where, raw, chain)
			}
			s.out.Resolved[where] = target
		}
	case []any:
		for i, item := range node {
			if !s.walk(item, file, ptr+"/"+strconv.Itoa(i), base, chain, depth+1) {
				return false
			}
		}
	}
	return true
}

func (s *selector) resolve(file, raw string, base *url.URL) string {
	target, err := url.Parse(raw)
	if err != nil || target.User != nil || (target.Host != "" && !target.IsAbs()) {
		return ""
	}
	target.Fragment, target.RawFragment = "", ""
	if target.IsAbs() {
		return s.ids[target.String()]
	}
	if base != nil {
		return s.ids[base.ResolveReference(target).String()]
	}
	if target.RawQuery != "" || strings.HasPrefix(target.Path, "/") {
		return ""
	}
	if target.Path == "" {
		return file
	}
	return path.Join(path.Dir(file), target.Path)
}

// hasPointer checks a URI-decoded JSON Pointer in the selected document.
// Plain-name anchors need their own index and currently fail closed.
func hasPointer(doc any, fragment string) bool {
	_, ok := lookupPointer(doc, fragment)
	return ok
}

func lookupPointer(doc any, fragment string) (any, bool) {
	if fragment == "" {
		return doc, true
	}
	parts, ok := strings.CutPrefix(fragment, "/")
	if !ok {
		return nil, false
	}
	for _, part := range strings.Split(parts, "/") {
		key := strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
		if strings.ReplaceAll(strings.ReplaceAll(key, "~", "~0"), "/", "~1") != part {
			return nil, false
		}
		switch v := doc.(type) {
		case *core.Object:
			doc, ok = v.Lookup(key)
			if !ok {
				return nil, false
			}
		case []any:
			i, err := strconv.Atoi(key)
			if err != nil || i < 0 || i >= len(v) || strconv.Itoa(i) != key {
				return nil, false
			}
			doc = v[i]
		default:
			return nil, false
		}
	}
	return doc, true
}
