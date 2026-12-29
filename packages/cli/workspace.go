// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/contractual-dev/contractual/internal/workspace"
	"github.com/contractual-dev/contractual/packages/changesets"
	"github.com/contractual-dev/contractual/packages/cli/action"
	"github.com/contractual-dev/contractual/packages/cli/arguments"
	"github.com/contractual-dev/contractual/packages/cli/commands"
	"github.com/contractual-dev/contractual/packages/cli/prompts"
	"github.com/contractual-dev/contractual/packages/cli/utils"
	"github.com/contractual-dev/contractual/packages/types"
)

func workspacePath(runtime commands.Runtime) string {
	marker := utils.FindAncestorEntry([]string{"contractual.yaml", "contractual.yml", utils.CONTRACTUAL_DIR}, runtime.Cwd)
	if marker == "" {
		return runtime.Cwd
	}
	return filepath.Dir(marker)
}

func isWorkspace(runtime commands.Runtime) bool {
	_, err := os.Lstat(filepath.Join(workspacePath(runtime), ".contractual", "contracts"))
	return !errors.Is(err, fs.ErrNotExist)
}

type workspaceFinding struct {
	Code     string `json:"code"`
	Location string `json:"location"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
}

type localCommand struct {
	arguments.Invocation
	commands.Runtime
	root     *os.Root
	fields   map[string]any
	findings []workspaceFinding
}

func workspaceCommand(inv arguments.Invocation, r commands.Runtime) int {
	c := localCommand{Invocation: inv, Runtime: r, fields: map[string]any{}, findings: []workspaceFinding{}}
	root, err := os.OpenRoot(workspacePath(r))
	if err == nil {
		defer root.Close()
		c.root = root
		err = c.execute()
	}
	code := 0
	for _, f := range c.findings {
		if f.Severity == "error" || inv.Bool("fail-on-warn") {
			code = 1
			r.Output.Errorln(f.Location+":", f.Message)
		} else if inv.String("format") != "json" {
			r.Output.Println(f.Location+":", f.Message)
		}
	}
	if err != nil {
		code = 2
		c.findings = append(c.findings, workspaceFinding{"workspace-error", ".contractual", "error", err.Error()})
		r.Output.Errorln("Error:", err)
	}
	if inv.String("format") == "json" {
		c.fields["command"] = inv.Command
		c.fields["reportVersion"] = "1"
		c.fields["success"] = code == 0
		c.fields["findings"] = c.findings
		c.fields["total"] = len(c.findings)
		if err := json.NewEncoder(r.Output.Out).Encode(c.fields); err != nil {
			r.Output.Errorln(err)
			return 2
		}
	}
	return code
}

func (c *localCommand) execute() error {
	if f := c.String("format"); f != "" && f != "text" && f != "json" {
		return errors.New("--format must be text or json")
	}
	if len(c.Operands) > 1 {
		return errors.New("supply at most one target")
	}
	name := ""
	if len(c.Operands) > 0 {
		name = c.Operands[0]
		if strings.TrimSpace(name) == "" {
			return errors.New("expected a nonempty target")
		}
	}
	switch c.Command {
	case "contract lint":
		results, err := action.LintWorkspace(c.root.Name(), name)
		if err != nil {
			return err
		}
		for _, result := range results {
			for _, issue := range append(result.Errors, result.Warnings...) {
				source := issue.Source
				if source == "" {
					source = result.SpecPath
				}
				c.findings = append(c.findings, workspaceFinding{issue.Rule.Or("lint"), source + "#" + strings.TrimPrefix(issue.Path, "#"), string(issue.Severity), issue.Message})
			}
			if c.String("format") != "json" {
				c.Output.Println(result.Contract, len(result.Errors), "errors,", len(result.Warnings), "warnings")
			}
		}
		return nil
	case "contract sync":
		if (name != "") == c.Bool("all") {
			return errors.New("specify one contract or --all")
		}
		count, err := action.SyncWorkspace(c.root, name)
		if err == nil {
			c.Output.Println("Synchronized", count, "version fields")
		}
		return err
	case "contract remove":
		if name == "" {
			return errors.New("specify the contract to move")
		}
		return workspace.MoveOut(c.root, name, c.String("destination"))
	case "package init":
		if name == "" {
			return errors.New("specify a contract for package init")
		}
		return c.initPackage(name)
	case "pre enter":
		if name == "" {
			return errors.New("specify a prerelease tag")
		}
	default:
		if name != "" {
			return fmt.Errorf("unexpected argument %q", name)
		}
	}
	switch c.Command {
	case "changeset add":
		location, err := workspace.CreateIntent(c.root, c.String("contract"), c.String("bump"), c.String("message"))
		if err == nil {
			c.Output.Println("Created", location)
		}
		return err
	case "pre status", "pre enter", "pre exit", "changeset plan", "changeset apply", "version":
		return c.versioning(name)
	}
	return errors.New("unknown workspace operation")
}

func (c *localCommand) initPackage(name string) error {
	pkg := c.String("package-name")
	if !c.Bool("yes") && !prompts.IsCI() {
		if c.Input == nil {
			return errors.New("use --yes to confirm package setup")
		}
		project, issue := workspace.Inspect(c.root.FS())
		if issue != nil {
			return issue
		}
		if !slices.ContainsFunc(project.Contracts, func(p workspace.Contract) bool { return p.Name == name }) {
			return fmt.Errorf("unknown contract %q", name)
		}
		p := prompts.Prompter{Input: c.Input, Output: c.Output.Out}
		ask := prompts.Options{Interactive: true}
		if pkg == "" {
			var err error
			pkg, err = p.InputText("Scoped package name (for example @scope/"+name+"):", "", ask)
			if err != nil {
				return err
			}
		}
		ok, err := p.Confirm("Confirm creating "+pkg+"?", false, ask)
		if err != nil {
			return err
		}
		if !ok {
			return errors.New("package setup cancelled")
		}
	}
	return workspace.EnablePackage(c.root, name, pkg)
}

const preFile = ".contractual/pre.json"

var channelName = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9-]*$`)

type channelState struct {
	types.PreReleaseState
	Exit bool `json:"exit,omitempty"`
}

func (c *localCommand) channel() (channelState, []byte, error) {
	var state channelState
	info, err := c.root.Lstat(preFile)
	if errors.Is(err, fs.ErrNotExist) {
		return state, nil, nil
	}
	if err != nil {
		return state, nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return state, nil, errors.New("invalid " + preFile)
	}
	data, err := c.root.ReadFile(preFile)
	if err != nil {
		return state, nil, err
	}
	if json.Unmarshal(data, &state) != nil || !channelName.MatchString(state.Tag) {
		return state, nil, errors.New("invalid prerelease state in " + preFile)
	}
	return state, data, nil
}

func (c *localCommand) versioning(name string) error {
	dir, err := c.root.Lstat(".contractual")
	if err != nil || !dir.IsDir() {
		return errors.New("expected a .contractual directory")
	}
	state, before, err := c.channel()
	if err != nil {
		return err
	}
	switch c.Command {
	case "pre status":
		c.fields["active"] = state.Tag != ""
		c.fields["tag"] = state.Tag
		c.fields["exiting"] = state.Exit
		if c.String("format") != "json" {
			if state.Tag != "" {
				c.Output.Println("Prerelease", state.Tag)
			} else {
				c.Output.Println("Stable")
			}
		}
		return nil
	case "pre enter", "pre exit":
		if c.Command == "pre enter" {
			if before != nil {
				return errors.New("already in prerelease mode")
			}
			if !channelName.MatchString(name) {
				return errors.New("invalid prerelease tag")
			}
			project, problem := workspace.Inspect(c.root.FS())
			if problem != nil {
				return problem
			}
			pending, _, err := workspace.ReadPending(c.root.FS())
			if err != nil {
				return err
			}
			if len(pending) > 0 {
				c.Output.Errorln("Warning, pending changesets for", strings.Join(slices.Sorted(maps.Keys(changesets.AggregateBumps(pending))), ", "))
			}
			state.Tag = name
			state.EnteredAt = time.Now().UTC().Format(time.RFC3339)
			state.InitialVersions = types.Object[string]{}
			for _, contract := range project.Contracts {
				state.InitialVersions[contract.Name] = contract.Version
			}
		} else {
			if before == nil {
				return errors.New("no active prerelease to exit")
			}
			state.Exit = true
		}
		data, err := json.MarshalIndent(state, "", "  ")
		if err != nil {
			return err
		}
		return workspace.ApplyEdits(c.root, []workspace.Edit{{Path: preFile, Before: before, After: append(data, '\n')}})
	}

	apply := c.Command == "changeset apply" || c.Command == "version" && !c.Bool("dry-run")
	sources := ""
	if apply {
		sources = os.Getenv("CONTRACTUAL_VERIFIED_SOURCES")
	}
	plan, err := action.PlanWorkspace(c.root, state.Tag, state.Exit, sources)
	if err != nil {
		return err
	}
	c.fields["contracts"] = plan.Contracts
	if c.Command == "changeset plan" {
		c.fields["coverage"] = map[string]any{
			"scope":              "planned-contracts",
			"uncheckedContracts": plan.UncheckedContracts,
		}
		if c.String("format") != "json" {
			if len(plan.Contracts) == 0 {
				c.Output.Println("No contracts are planned.")
			} else {
				c.Output.Println("This plan checks only the contracts in the proposal.")
			}
			if len(plan.UncheckedContracts) > 0 {
				c.Output.Println("This plan did not check", strings.Join(plan.UncheckedContracts, ", ")+". These contracts may be unchanged.")
				c.Output.Println("Inspect each with contractual contract diff <name>.")
			}
			c.Output.Println("The PR check verifies changeset coverage for every contract changed in the PR.")
		}
	}
	for _, member := range plan.Contracts {
		if !member.Covered {
			reason := "contract changes"
			if member.Required == types.SuggestedBumpMajor {
				reason = "breaking changes"
			}
			c.findings = append(c.findings, workspaceFinding{"insufficient-bump", ".contractual/contracts/" + member.Name, "error", fmt.Sprintf("%s requires %s for %s, requested %s", member.Name, member.Required, reason, member.Requested)})
		}
	}
	if len(c.findings) > 0 {
		return nil
	}
	printMember := func(m action.WorkspaceMember) {
		if m.Requested == workspace.Initial {
			c.Output.Println(m.Name, "initial", m.Version)
			return
		}
		c.Output.Println(m.Name, m.Prior, "->", m.Version)
	}
	previewed := false
	if apply {
		legacy := c.Command == "version"
		// Dropping one edit after planning would invalidate the reviewed
		// digest and leave the workspace in managed-version drift.
		if legacy && c.Bool("no-sync-version") {
			for _, edit := range plan.Edits {
				switch filepath.Base(edit.Path) {
				case "openapi.yaml", "openapi.json":
					return fmt.Errorf("--no-sync-version conflicts with syncVersion for %s. Disable syncVersion in the workspace configuration or omit --no-sync-version", edit.Path)
				}
			}
		}
		if !legacy && !c.Bool("yes") && (c.Input == nil || c.String("format") == "json" || prompts.IsCI()) {
			return errors.New("use --yes to confirm changeset application")
		}
		p := prompts.Prompter{Input: c.Input, Output: c.Output.Out}
		options := prompts.Options{Yes: c.Bool("yes") || c.Bool("json"), Interactive: !legacy}
		if p.ShouldPrompt(options) && (!legacy || len(plan.Edits) > 0 || state.Exit) {
			for _, member := range plan.Contracts {
				printMember(member)
			}
			previewed = true
			question := "Apply changesets?"
			if legacy {
				question = "Apply these version bumps?"
			}
			ok, err := p.Confirm(question, legacy, options)
			if err != nil {
				return err
			}
			if !ok {
				if legacy {
					c.Output.Println("Cancelled")
					return nil
				}
				return errors.New("changeset application cancelled")
			}
			// The confirmation can wait indefinitely. Recheck read-only inputs
			// (including the selected approval) as well as files we will edit.
			fresh, err := action.PlanWorkspace(c.root, state.Tag, state.Exit, sources)
			if err != nil {
				return err
			}
			if !reflect.DeepEqual(fresh, plan) {
				return errors.New("proposal changed during confirmation, review the new changeset plan")
			}
		}
		if _, current, err := c.channel(); err != nil || !slices.Equal(current, before) {
			return errors.New("prerelease state changed while planning")
		}
		if state.Exit {
			plan.Edits = append(plan.Edits, workspace.Edit{Path: preFile, Before: before})
		}
		if err := workspace.ApplyEdits(c.root, plan.Edits); err != nil {
			return err
		}
	}
	if c.Command == "version" && c.Bool("json") {
		bumps := []map[string]any{}
		for _, m := range plan.Contracts {
			bump := map[string]any{"contract": m.Name, "type": m.Requested}
			if apply {
				bump["old"] = m.Prior
				bump["new"] = m.Version
			} else {
				bump["current"] = m.Prior
				bump["next"] = m.Version
			}
			bumps = append(bumps, bump)
		}
		output := map[string]any{"bumps": bumps, "changesets": plan.Pending}
		if !apply {
			output["dryRun"] = true
		}
		return json.NewEncoder(c.Output.Out).Encode(output)
	}
	if c.String("format") != "json" && !previewed {
		for _, m := range plan.Contracts {
			printMember(m)
		}
	}
	return nil
}
