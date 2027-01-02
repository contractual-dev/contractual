// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/Masterminds/semver/v3"
	"github.com/contractual-dev/contractual/internal/workspace"
	"github.com/contractual-dev/contractual/packages/cli/prompts"
	"github.com/contractual-dev/contractual/packages/cli/utils"
)

type SetupOptions struct {
	Command, Name, Path, InitialVersion, PackageName, Provider, Format string
	Operands                                                           []string
	Yes, DryRun                                                        bool
}

type registration struct {
	References  []string `json:"references,omitempty"`
	Name        string   `json:"name"`
	Source      string   `json:"source,omitempty"`
	Type        string   `json:"type,omitempty"`
	Version     string   `json:"version"`
	PackageName string   `json:"packageName,omitempty"`
	Provider    string   `json:"provider,omitempty"`
}

type setupPlan struct {
	ReportVersion string         `json:"reportVersion"`
	Command       string         `json:"command"`
	Success       bool           `json:"success"`
	Applied       bool           `json:"applied"`
	Candidates    []candidate    `json:"candidates"`
	Contracts     []registration `json:"contracts"`
	Files         []string       `json:"files"`
	Error         string         `json:"error,omitempty"`
}

// All three spellings use this one planner. Discovery and prompts do not
// create a workspace. Applying the confirmed plan is the only writing step.
func (r Runtime) Setup(options SetupOptions) int {
	plan := setupPlan{ReportVersion: "1", Command: options.Command, Candidates: []candidate{}, Contracts: []registration{}, Files: []string{}}
	err := r.registerSources(options, &plan)
	if errors.Is(err, io.EOF) {
		err = errors.New("setup cancelled before confirmation")
	}
	plan.Success = err == nil
	if err != nil {
		plan.Error = err.Error()
	}
	if options.Format == "json" {
		if err := json.NewEncoder(r.Output.Out).Encode(plan); err != nil {
			r.Output.Errorln(err)
			return 1
		}
	}
	if err != nil {
		r.Output.Errorln("Error:", err)
		return 1
	}
	return 0
}

func (r Runtime) registerSources(o SetupOptions, plan *setupPlan) error {
	if len(o.Operands) > 0 {
		return fmt.Errorf("unexpected argument %q", o.Operands[0])
	}
	if o.Format != "text" && o.Format != "json" {
		return errors.New("--format must be text or json")
	}
	if o.Name != "" && !contractNamePattern.MatchString(o.Name) {
		return errors.New("--name must start with a letter and contain only letters, numbers, hyphens or underscores")
	}
	automatic := o.Yes || prompts.IsCI() || o.Format == "json"
	discoverOnly := o.DryRun && o.Path == "" && o.Name == ""
	if automatic && !discoverOnly {
		if o.InitialVersion == "" {
			return errors.New("--initial-version is required for unattended setup")
		}
		if o.Name == "" {
			return errors.New("--name is required for unattended setup")
		}
		if !o.DryRun && !o.Yes && !prompts.IsCI() {
			return errors.New("use --yes to apply or --dry-run to preview with --format json")
		}
	}
	if o.Command == "contract add" {
		marker := utils.FindAncestorEntry([]string{"contractual.yaml", "contractual.yml", ".contractual", ".git"}, r.Cwd)
		if marker != "" {
			r.Cwd = filepath.Dir(marker)
		}
	}
	root, err := os.OpenRoot(r.Cwd)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := checkSetupDirectories(root); err != nil {
		return err
	}
	if err := rejectSnapshotConfig(root); err != nil {
		return err
	}
	p := &prompts.Prompter{Input: r.Input, Output: r.Output.Out}
	reserved := map[string]bool{}
	used := map[string]bool{}
	if o.Path == "" && o.Name != "" {
		dir, versions, err := workspace.OpenForSetup(root, o.Name)
		if err != nil {
			return fmt.Errorf("%w. For an existing file supply --path <source>", err)
		}
		defer dir.Close()
		c := registration{Name: o.Name}
		if err := c.configure(p, o, versions, automatic); err != nil {
			return err
		}
		plan.Contracts = append(plan.Contracts, c)
	} else {
		project, problem := workspace.Inspect(root.FS())
		if problem != nil {
			return problem
		}
		for _, c := range project.Contracts {
			reserved[strings.ToLower(c.Name)] = true
			if c.Source != "" {
				used[c.Source] = true
			}
		}
		var selected []candidate
		view, err := setupView(root)
		if err != nil {
			return err
		}
		if o.Path != "" {
			file := filepath.ToSlash(o.Path)
			if used[file] {
				return fmt.Errorf("%s is already registered", file)
			}
			selected = []candidate{candidateFor(file)}
		} else {
			rows, err := discoverCandidates(view, used)
			if err != nil {
				return err
			}
			plan.Candidates = rows
			if discoverOnly {
				if o.Format == "text" {
					for _, row := range rows {
						r.Output.Println(row.Path, row.Type, row.Name)
						if row.Problem != "" {
							r.Output.Println(" ", row.Problem)
						}
						for _, file := range row.References {
							r.Output.Println("  References", file)
						}
					}
				}
				return nil
			}
			if len(rows) == 0 {
				return errors.New("no unregistered OpenAPI or JSON Schema entrypoints found. Add a document or use --path <source>")
			}
			selected, err = chooseCandidates(p, rows)
			if err != nil {
				return err
			}
			if len(selected) == 0 {
				r.Output.Println("Cancelled. No files changed.")
				return nil
			}
			if len(selected) > 1 && (o.PackageName != "" || o.Provider != "") {
				return errors.New("--provider and --package-name require a single selection")
			}
		}
		for _, row := range selected {
			source, err := readCandidate(view, row.Path)
			if err != nil {
				return fmt.Errorf("%s: %w", row.Path, err)
			}
			c := registration{Name: o.Name, Source: row.Path, Type: source.Type, References: references(source)}
			if c.Name == "" {
				c.Name, err = p.InputText("Contract name for "+row.Path, uniqueName(row.Name, reserved), interactive)
				if err != nil {
					return err
				}
			}
			if !contractNamePattern.MatchString(c.Name) {
				return fmt.Errorf("invalid contract name %q", c.Name)
			}
			if reserved[strings.ToLower(c.Name)] {
				return fmt.Errorf("contract %q is already registered. Choose another name", c.Name)
			}
			reserved[strings.ToLower(c.Name)] = true
			if !automatic {
				r.Output.Println("Keep", row.Path, "in place. Store metadata under .contractual/contracts/"+c.Name)
			}
			if err := c.configure(p, o, workspace.InitialVersionChoices(source.Version), automatic); err != nil {
				return err
			}
			plan.Contracts = append(plan.Contracts, c)
		}
	}
	edits, err := registrationEdits(root, plan.Contracts)
	if err != nil {
		return err
	}
	for _, e := range edits {
		plan.Files = append(plan.Files, e.Path)
	}
	if o.Format == "text" {
		r.Output.Println("Proposed changes")
		for _, c := range plan.Contracts {
			pkg := c.PackageName
			if pkg == "" {
				pkg = "Git-only"
			}
			r.Output.Println(" ", c.Name, c.Version, pkg)
			if c.Source != "" {
				r.Output.Println("    Source", c.Source)
			}
			for _, file := range c.References {
				r.Output.Println("    References", file)
			}
			if c.Provider != "" {
				r.Output.Println("    Provider", c.Provider)
			}
		}
		for _, e := range edits {
			change := "+"
			if e.Before != nil {
				change = "~"
			}
			r.Output.Println(" ", change, e.Path)
		}
		r.Output.Println("Original documents and references stay in place.")
	}
	if o.DryRun {
		return nil
	}
	if !automatic {
		ok, err := p.Confirm("Apply changes?", false, interactive)
		if err != nil {
			return err
		}
		if !ok {
			r.Output.Println("Cancelled. No files changed.")
			return nil
		}
	}
	if err := applyRegistration(root, edits); err != nil {
		return err
	}
	plan.Applied = true
	if o.Format == "text" {
		for _, c := range plan.Contracts {
			r.Output.Println("Registered", c.Name, c.Version)
			if c.PackageName != "" {
				r.Output.Println("Before publishing, verify the npm repository, release branch and release.tag policy in your project.")
			}
		}
		r.Output.Println("Review and commit the listed files with your sources. Run contractual project status to inspect the workspace.")
	}
	return nil
}

func (c *registration) configure(p *prompts.Prompter, o SetupOptions, choices []string, automatic bool) error {
	var err error
	c.Version = o.InitialVersion
	if c.Version == "" {
		c.Version, err = p.InputText("Initial version: "+strings.Join(choices, ", ")+" version", choices[0], interactive)
		if err != nil {
			return err
		}
	}
	if _, err := semver.StrictNewVersion(c.Version); err != nil {
		return fmt.Errorf("expected a valid semantic version, got %q", c.Version)
	}
	c.PackageName = o.PackageName
	if !automatic && c.PackageName == "" {
		enable, err := p.Confirm("Set up npm?", false, interactive)
		if err != nil {
			return err
		}
		if enable {
			c.PackageName, err = p.InputText("Scoped npm package name (e.g. @scope/"+c.Name+"):", "", interactive)
			if err != nil {
				return err
			}
			if c.PackageName == "" {
				return errors.New("a scoped npm package name is required")
			}
		}
	}
	if c.PackageName != "" && !workspace.ValidPackageName(c.PackageName) {
		return fmt.Errorf("expected a scoped npm package name, got %q", c.PackageName)
	}
	c.Provider = o.Provider
	if !automatic && c.Source != "" && c.Provider == "" {
		c.Provider, err = p.InputText("Provider service (optional)", "", interactive)
		if err != nil {
			return err
		}
	}
	if c.Provider != "" && strings.TrimSpace(c.Provider) == "" {
		return errors.New("provider service name cannot be blank")
	}
	return nil
}

func checkSetupDirectories(root *os.Root) error {
	for _, dir := range []string{".contractual", ".contractual/contracts", ".contractual/changesets"} {
		info, err := root.Lstat(dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("expected a directory at %s", dir)
		}
	}
	return nil
}

func rejectSnapshotConfig(root *os.Root) error {
	for _, file := range []string{".contractual/versions.json", ".contractual/snapshots"} {
		_, err := root.Lstat(file)
		if err == nil {
			return errors.New("snapshot project detected. Preserve the original sources and archive the snapshot configuration before registering them")
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}
