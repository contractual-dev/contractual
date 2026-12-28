// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/contractual-dev/contractual/internal/artifacts"
	"github.com/contractual-dev/contractual/internal/workspace"
	"github.com/contractual-dev/contractual/packages/cli/prompts"
)

var (
	contractNamePattern = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_-]*$`)
	nonName             = regexp.MustCompile(`[^a-z0-9]+`)
)

type candidate struct {
	References []string `json:"references,omitempty"`
	Problem    string   `json:"problem,omitempty"`
	Path       string   `json:"path"`
	Name       string   `json:"suggestedName"`
	Type       string   `json:"type"`
}

// Limit discovery to common entrypoint names so that components, manifests
// and arbitrary JSON data are not individually offered as contracts. An
// explicit --path bypasses filename matching, never document validation.
func candidateFor(file string) candidate {
	base := strings.ToLower(path.Base(file))
	kind := ""
	for _, suffix := range []string{"openapi.yaml", "openapi.yml", "openapi.json", "schema.json"} {
		if base == suffix || strings.HasSuffix(base, "."+suffix) {
			base = strings.TrimSuffix(base, suffix)
			kind = "openapi"
			if suffix == "schema.json" {
				kind = "json-schema"
			}
			break
		}
	}
	if base == "" && path.Dir(file) != "." {
		base = strings.ToLower(path.Base(path.Dir(file)))
	}
	if kind == "" {
		base = strings.TrimSuffix(base, path.Ext(base))
	}
	name := strings.Trim(nonName.ReplaceAllString(base, "-"), "-")
	if name == "" {
		name = "contract"
	}
	if name[0] >= '0' && name[0] <= '9' {
		name = "contract-" + name
	}
	if kind == "openapi" && !strings.HasSuffix(name, "-api") {
		name += "-api"
	}
	return candidate{Path: file, Name: name, Type: kind}
}

func references(src workspace.Source) []string {
	var files []string
	for file := range src.Files {
		if file != src.Entrypoint {
			files = append(files, file)
		}
	}
	slices.Sort(files)
	return files
}

// Selection finds the files, but the first approval must also be able to
// expand their references. Diagnose unsupported graphs before writing metadata.
func readCandidate(root fs.FS, file string) (workspace.Source, error) {
	src, err := workspace.ReadSource(root, file)
	if err != nil {
		return workspace.Source{}, err
	}
	input := artifacts.Source{Type: src.Type, Entrypoint: file, Files: make(map[string]string)}
	if err := src.Include(input.Files); err != nil {
		return workspace.Source{}, err
	}
	if _, err := artifacts.ResolveDocument(input); err != nil {
		return workspace.Source{}, fmt.Errorf("cannot review this document: %w", err)
	}
	return src, nil
}

func discoverCandidates(root setupFS, used map[string]bool) ([]candidate, error) {
	candidates := []candidate{}
	err := fs.WalkDir(root.FS, ".", func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			switch entry.Name() {
			case ".git", ".contractual", "node_modules", "vendor", "dist", "build", "coverage", ".venv", "target":
				return fs.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() || used[file] || strings.ContainsAny(file, "\r\n\t\x1b") {
			return nil
		}
		if root.gitFiles != nil && !root.gitFiles[file] {
			return nil
		}
		base := strings.ToLower(entry.Name())
		ordinary := base == "api.yaml" || base == "api.yml" || base == "api.json"
		if c := candidateFor(file); c.Type != "" || ordinary {
			// Present broken candidates with a diagnostic. One incomplete
			// document must not prevent adopting an unrelated service.
			src, err := readCandidate(root, file)
			// An api.yaml may be unrelated configuration. A blocked local
			// reference, however, is a problem the operator can fix.
			if ordinary && src.Type != "openapi" && !errors.Is(err, errIgnoredSource) {
				return nil
			}
			if err != nil {
				if ordinary {
					c.Type = "openapi"
				}
				c.Problem = err.Error()
			} else {
				c.Type = src.Type
				c.References = references(src)
			}
			candidates = append(candidates, c)
		}
		return nil
	})
	return candidates, err
}

var interactive = prompts.Options{Interactive: true}

func chooseCandidates(p *prompts.Prompter, rows []candidate) ([]candidate, error) {
	fmt.Fprintln(p.Output, "Detected contract candidates")
	for i, row := range rows {
		fmt.Fprintf(p.Output, "  %d. %s (%s)\n", i+1, row.Path, row.Type)
		if row.Problem != "" {
			fmt.Fprintln(p.Output, "     ", row.Problem)
		}
		for _, file := range row.References {
			fmt.Fprintln(p.Output, "     References", file)
		}
	}
	answer, err := p.InputText("Select contracts by number (comma-separated, all or cancel)", "", interactive)
	if err != nil {
		return nil, err
	}
	if strings.EqualFold(strings.TrimSpace(answer), "cancel") {
		return nil, nil
	}
	if strings.EqualFold(strings.TrimSpace(answer), "all") {
		return rows, nil
	}
	var result []candidate
	for _, s := range strings.Split(answer, ",") {
		i, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil || i < 1 || i > len(rows) {
			return nil, errors.New("select one or more listed contract numbers")
		}
		if slices.ContainsFunc(result, func(selected candidate) bool { return selected.Path == rows[i-1].Path }) {
			return nil, fmt.Errorf("duplicate selection %d", i)
		}
		result = append(result, rows[i-1])
	}
	return result, nil
}

func uniqueName(name string, reserved map[string]bool) string {
	base := name
	for n := 2; reserved[strings.ToLower(name)]; n++ {
		name = base + "-" + strconv.Itoa(n)
	}
	return name
}
