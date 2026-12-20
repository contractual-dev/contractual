// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/contractual-dev/contractual/native/packages/changesets"
	"github.com/contractual-dev/contractual/native/packages/cli/utils"
	"github.com/contractual-dev/contractual/native/packages/types"
)

const missingContractualDirectory = "No .contractual directory found. Run `contractual init` first."

// PreEnter saves the requested pre-release tag and the initial registry state.
func (r Runtime) PreEnter(tag string) int {
	out := r.Output
	dir := utils.FindContractualDir(r.Cwd)
	if dir == "" {
		out.Errorln(out.Red(missingContractualDirectory))
		return 1
	}
	manager, err := changesets.NewVersionManager(dir)
	if err != nil {
		out.Errorln(out.Red("Failed to enter pre-release mode:"), versionPathDiagnostic(err))
		return 1
	}
	pre := changesets.NewPreReleaseManager(dir)
	if pre.IsActive() {
		currentTag := preDisplayTag(dir, pre.GetState())
		out.Println(out.Yellow("Already in pre-release mode:") + " " + currentTag)
		out.Println(out.Dim("Run `contractual pre exit` to leave pre-release mode first."))
		return 1
	}

	if err := pre.Enter(tag, manager); err != nil {
		out.Errorln(out.Red("Failed to enter pre-release mode:"), versionPathDiagnostic(err))
		return 1
	}
	out.Println(out.Green("✓") + " Entered pre-release mode: " + out.Cyan(tag))
	out.Println()
	out.Println(out.Bold("Created:"))
	out.Println("  " + out.Green("+") + " .contractual/pre.json")
	out.Println()
	out.Println(out.Dim("Next versions will use " + tag + " identifier (e.g., 2.0.0-" + tag + ".0)"))
	out.Println(out.Dim("Run `contractual version` to apply changesets with pre-release versions."))
	return 0
}

// PreExit leaves pre-release mode. A future version command can finalize the
// versions; exiting itself only removes the pre-release state file.
func (r Runtime) PreExit() int {
	out := r.Output
	dir := utils.FindContractualDir(r.Cwd)
	if dir == "" {
		out.Errorln(out.Red(missingContractualDirectory))
		return 1
	}
	manager, err := changesets.NewVersionManager(dir)
	if err != nil {
		out.Errorln(out.Red("Failed to exit pre-release mode:"), versionPathDiagnostic(err))
		return 1
	}
	pre := changesets.NewPreReleaseManager(dir)
	if !pre.IsActive() {
		out.Println(out.Yellow("Not in pre-release mode."))
		return 0
	}
	state := pre.GetState()
	tag := preDisplayTag(dir, state)
	current := manager.GetAllVersions()
	out.Println(out.Bold("Exiting pre-release mode"))
	out.Println()

	hasPreRelease := false
	for _, name := range manager.ContractNames() {
		version := current[name]
		base, _, isPreRelease := strings.Cut(version, "-")
		if !isPreRelease {
			continue
		}
		if !hasPreRelease {
			out.Println(out.Dim("Current pre-release versions:"))
			hasPreRelease = true
		}
		out.Println("  " + out.Cyan(name) + ": " + out.Gray(version) + " → " + out.Green(base))
	}
	if hasPreRelease {
		out.Println()
		out.Println(out.Dim("Run `contractual version` after exiting to finalize versions."))
	}

	if err := pre.Exit(); err != nil {
		out.Errorln(out.Red("Failed to exit pre-release mode:"), versionPathDiagnostic(err))
		return 1
	}
	out.Println()
	out.Println(out.Green("✓") + " Exited pre-release mode")
	out.Println()
	out.Println(out.Bold("Removed:"))
	out.Println("  " + out.Red("-") + " .contractual/pre.json")
	if state != nil {
		out.Println()
		out.Println(out.Dim("Pre-release tag was: " + tag))
		out.Println(out.Dim("Entered at: " + preLocalDate(state.EnteredAt)))
	}
	return 0
}

// PreStatus reports the tag and changes since pre-release mode was entered.
func (r Runtime) PreStatus() int {
	out := r.Output
	dir := utils.FindContractualDir(r.Cwd)
	if dir == "" {
		out.Errorln(out.Red(missingContractualDirectory))
		return 1
	}
	pre := changesets.NewPreReleaseManager(dir)
	if !pre.IsActive() {
		out.Println(out.Dim("Not in pre-release mode."))
		out.Println(out.Dim("Run `contractual pre enter <tag>` to enter pre-release mode."))
		return 0
	}
	state := pre.GetState()
	if state == nil {
		out.Println(out.Yellow("Pre-release state file is corrupted."))
		out.Println(out.Dim("Run `contractual pre exit` to reset."))
		return 0
	}
	manager, err := changesets.NewVersionManager(dir)
	if err != nil {
		out.Errorln("Error: " + versionPathDiagnostic(err))
		return 2
	}
	current := manager.GetAllVersions()
	out.Println(out.Bold("Pre-release Status"))
	out.Println()
	out.Println("  " + out.Dim("Tag:") + "       " + out.Cyan(preDisplayTag(dir, state)))
	out.Println("  " + out.Dim("Since:") + "     " + preLocalDate(state.EnteredAt))

	hadChanges := false
	for _, name := range manager.ContractNames() {
		if state.InitialVersions == nil {
			out.Errorln(fmt.Sprintf("Error: Cannot read properties of undefined (reading '%s')", name))
			return 2
		}
		initial := state.InitialVersions[name]
		if initial == "" || initial == current[name] {
			continue
		}
		if !hadChanges {
			out.Println()
			out.Println(out.Bold("Version changes since entering pre-release:"))
			hadChanges = true
		}
		out.Println("  " + out.Cyan(name) + ": " + out.Gray(initial) + " → " + out.Green(current[name]))
	}

	out.Println()
	out.Println(out.Dim("Commands:"))
	out.Println(out.Dim("  contractual version    Apply changesets with pre-release versions"))
	out.Println(out.Dim("  contractual pre exit   Exit pre-release mode"))
	return 0
}

// preDisplayTag preserves the legacy interpolation of absent and null tags.
// The versioning manager owns state loading and mutation; inspect the original
// field only when its typed string is empty and this distinction matters.
func preDisplayTag(dir string, state *types.PreReleaseState) string {
	if state == nil {
		return "undefined"
	}
	if state.Tag != "" {
		return state.Tag
	}
	data, err := os.ReadFile(filepath.Join(dir, changesets.PreReleaseFile))
	if err != nil {
		return "undefined"
	}
	var raw struct {
		Tag json.RawMessage `json:"tag"`
	}
	if json.Unmarshal(data, &raw) != nil || len(raw.Tag) == 0 {
		return "undefined"
	}
	if string(raw.Tag) == "null" {
		return "null"
	}
	return state.Tag
}

func preLocalDate(enteredAt string) string {
	instant, err := time.Parse(time.RFC3339Nano, enteredAt)
	if err != nil {
		return "Invalid Date"
	}
	return instant.In(time.Local).Format("1/2/2006, 3:04:05 PM")
}
