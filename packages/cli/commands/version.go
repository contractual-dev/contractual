// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/contractual-dev/contractual/packages/changesets"
	"github.com/contractual-dev/contractual/packages/cli/config"
	"github.com/contractual-dev/contractual/packages/cli/presentation"
	"github.com/contractual-dev/contractual/packages/cli/prompts"
	"github.com/contractual-dev/contractual/packages/cli/utils"
	"github.com/contractual-dev/contractual/packages/internal/diagnostic"
	"github.com/contractual-dev/contractual/packages/types"
)

// VersionOptions controls the changeset consumption command.
// The argument parser defaults SyncVersion to true.
type VersionOptions struct {
	Yes         bool
	DryRun      bool
	JSON        bool
	SyncVersion bool
}

type versionPreviewBump struct {
	Contract string         `json:"contract"`
	Current  string         `json:"current"`
	Next     string         `json:"next"`
	Type     types.BumpType `json:"type"`
}

type versionAppliedBump struct {
	Contract string         `json:"contract"`
	Old      string         `json:"old"`
	New      string         `json:"new"`
	Type     types.BumpType `json:"type"`
}

type versionPreviewResult struct {
	DryRun     bool                 `json:"dryRun"`
	Bumps      []versionPreviewBump `json:"bumps"`
	Changesets int                  `json:"changesets"`
}

type versionApplyResult struct {
	Bumps      types.Array[versionAppliedBump] `json:"bumps"`
	Changesets int                             `json:"changesets"`
}

// versionPathDiagnostic renders common filesystem failures in the Node CLI's
// diagnostic form. In particular, readFile reports EISDIR during read without
// the path, but reports failures opening a file with the quoted path.
func versionPathDiagnostic(err error) string {
	var pathErr *os.PathError
	if !errors.As(err, &pathErr) {
		return err.Error()
	}
	var message string
	switch {
	case errors.Is(pathErr.Err, syscall.ENOENT):
		message = "ENOENT: no such file or directory"
	case errors.Is(pathErr.Err, syscall.EISDIR):
		message = "EISDIR: illegal operation on a directory"
		if pathErr.Op == "read" {
			return message + ", read"
		}
	case errors.Is(pathErr.Err, syscall.ENOTDIR):
		message = "ENOTDIR: not a directory"
	case errors.Is(pathErr.Err, syscall.EACCES):
		message = "EACCES: permission denied"
	case errors.Is(pathErr.Err, syscall.EPERM):
		message = "EPERM: operation not permitted"
	default:
		return err.Error()
	}
	return fmt.Sprintf("%s, %s %s", message, pathErr.Op, diagnostic.Quote(pathErr.Path))
}

func (r Runtime) versionError(err error) int {
	r.Output.Errorln("Error: " + versionPathDiagnostic(err))
	return 2
}

func (r Runtime) printVersionJSON(result any) int {
	encoder := json.NewEncoder(r.Output.Out)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(result); err != nil {
		return r.versionError(err)
	}
	return 0
}

// Version consumes pending changesets, updating versions, snapshots, and the
// changelog. A dry run or declined confirmation leaves project files intact.
func (r Runtime) Version(options VersionOptions) int {
	out := r.Output
	spinner := out.StartSpinner("Loading configuration...")
	cfg, err := config.LoadConfigWithWarnings(r.Cwd, out.Err)
	if err != nil {
		spinner.Fail("Failed to load configuration")
		out.Errorln(out.Red(versionPathDiagnostic(err)))
		return 1
	}
	spinner.Succeed("Configuration loaded")

	contractualDir := utils.FindContractualDir(cfg.ConfigDir)
	if contractualDir == "" {
		out.Errorln(out.Red(missingContractualDirectory))
		return 1
	}

	if cfg.Versioning.Or(types.VersioningConfig{}).Mode == types.VersioningModeFixed {
		return r.versionError(fmt.Errorf("Fixed versioning is not implemented. Use versioning.mode: independent. No versions were changed."))
	}

	readSpinner := out.StartSpinner("Reading changesets...")
	changesetsDir := filepath.Join(contractualDir, changesets.ChangesetsDir)
	files, order, err := changesets.ReadChangesetsWithOrder(changesetsDir)
	if err != nil {
		return r.versionError(err)
	}
	if len(files) == 0 {
		readSpinner.Succeed("No pending changesets")
		if options.JSON {
			return r.printVersionJSON(versionApplyResult{})
		}
		out.Println(out.Gray("Nothing to version."))
		return 0
	}
	readSpinner.Succeed(fmt.Sprintf("Found %d changeset(s)", len(files)))

	aggregated := changesets.AggregateBumps(files)
	contracts, unknown := versionContracts(cfg, order)
	if len(unknown) > 0 {
		return r.versionError(fmt.Errorf("Changesets reference unknown contracts: %s. No changesets were consumed.", strings.Join(unknown, ", ")))
	}
	if len(aggregated) == 0 {
		if options.JSON {
			return r.printVersionJSON(versionApplyResult{Changesets: len(files)})
		}
		out.Println(out.Gray("No version bumps required."))
		return 0
	}

	manager, err := changesets.NewVersionManager(contractualDir)
	if err != nil {
		return r.versionError(err)
	}
	preManager := changesets.NewPreReleaseManager(contractualDir)
	tag, _ := preManager.GetTag()

	// Calculate every bump before allowing any mutations, including versions
	// of contracts that occur later in the changeset order.
	bumps := make([]types.BumpResult, 0, len(aggregated))
	for _, name := range order {
		bump, err := planVersionBump(manager, files, name, aggregated[name], tag)
		if err != nil {
			return r.versionError(err)
		}
		bumps = append(bumps, bump)
	}

	if options.JSON {
		if options.DryRun {
			preview := make([]versionPreviewBump, 0, len(bumps))
			for _, bump := range bumps {
				preview = append(preview, versionPreviewBump{
					Contract: bump.Contract, Current: bump.OldVersion, Next: bump.NewVersion, Type: bump.BumpType,
				})
			}
			return r.printVersionJSON(versionPreviewResult{DryRun: true, Bumps: preview, Changesets: len(files)})
		}
	} else {
		if tag != "" {
			out.Println(out.Cyan("Pre-release mode: " + tag))
		}
		printVersionPreview(out, bumps)
		if options.DryRun {
			out.Println()
			out.Println(out.Dim("Dry run - no changes applied"))
			return 0
		}

		prompter := prompts.Prompter{Input: r.Input, Output: out.Out}
		apply, err := prompter.Confirm("Apply these version bumps?", true, prompts.Options{Yes: options.Yes})
		if err != nil {
			return r.versionError(err)
		}
		if !apply {
			out.Println(out.Dim("Cancelled"))
			return 0
		}
	}

	var bumpSpinner *presentation.Spinner
	if !options.JSON {
		bumpSpinner = out.StartSpinner("Applying version bumps...")
	}
	for _, bump := range bumps {
		if err := r.applyVersionBump(manager, contracts[bump.Contract], bump, options.SyncVersion); err != nil {
			return r.versionError(err)
		}
	}
	if bumpSpinner != nil {
		bumpSpinner.Succeed("Version bumps applied")
	}

	var changelogSpinner *presentation.Spinner
	if !options.JSON {
		changelogSpinner = out.StartSpinner("Updating changelog...")
	}
	err = changesets.AppendChangelog(filepath.Join(cfg.ConfigDir, "CHANGELOG.md"), bumps)
	if changelogSpinner != nil {
		if err != nil {
			changelogSpinner.Warn("Failed to update changelog: " + versionPathDiagnostic(err))
		} else {
			changelogSpinner.Succeed("Changelog updated")
		}
	}

	var cleanupSpinner *presentation.Spinner
	if !options.JSON {
		cleanupSpinner = out.StartSpinner("Cleaning up changesets...")
	}
	consumedFiles, _ := consumeVersionChangesets(changesetsDir, files, false)
	consumed := len(consumedFiles)
	if cleanupSpinner != nil {
		cleanupSpinner.Succeed(fmt.Sprintf("Removed %d changeset(s)", consumed))
	}

	if options.JSON {
		applied := make([]versionAppliedBump, 0, len(bumps))
		for _, bump := range bumps {
			applied = append(applied, versionAppliedBump{
				Contract: bump.Contract, Old: bump.OldVersion, New: bump.NewVersion, Type: bump.BumpType,
			})
		}
		return r.printVersionJSON(versionApplyResult{Bumps: applied, Changesets: consumed})
	}

	out.Println()
	out.Println(out.Bold("Version Summary:"))
	out.Println()
	for _, bump := range bumps {
		out.Println("  " + out.Cyan(bump.Contract) + ": " + out.Gray(bump.OldVersion) +
			" -> " + out.Green(bump.NewVersion) + " (" + string(bump.BumpType) + ")")
	}
	out.Println()
	out.Println(out.Green("Done!"), fmt.Sprintf("%d contract(s) versioned.", len(bumps)))
	return 0
}

// ApplyActionVersion consumes changesets through the Action's machine protocol.
// The tag is supplied by the Action, so an empty tag performs normal versioning
// even when the project has a persisted pre-release state.
func (r Runtime) ApplyActionVersion(preReleaseTag string, syncVersion bool) (types.VersionCommandResult, error) {
	var result types.VersionCommandResult
	cfg, err := config.LoadConfigWithWarnings(r.Cwd, r.Output.Err)
	if err != nil {
		return result, errors.New(versionPathDiagnostic(err))
	}
	if cfg.Versioning.Or(types.VersioningConfig{}).Mode == types.VersioningModeFixed {
		return result, errors.New("Fixed versioning is not implemented. Use independent versioning.")
	}
	contractualDir := utils.FindContractualDir(cfg.ConfigDir)
	if contractualDir == "" {
		return result, errors.New("No .contractual directory found")
	}

	// The Action's inspection reads changesets beside the config. Its version
	// workflow uses the discovered .contractual directory for registry writes
	// and for removal of the consumed filenames.
	files, order, err := changesets.ReadChangesetsWithOrder(filepath.Join(cfg.ConfigDir, utils.CONTRACTUAL_DIR, changesets.ChangesetsDir))
	if err != nil {
		return result, errors.New(versionPathDiagnostic(err))
	}
	aggregated := changesets.AggregateBumps(files)
	contracts, unknown := versionContracts(cfg, order)
	if len(unknown) > 0 {
		return result, fmt.Errorf("Unknown contracts in changesets: %s. No changesets were consumed.", strings.Join(unknown, ", "))
	}
	manager, err := changesets.NewVersionManager(contractualDir)
	if err != nil {
		return result, errors.New(versionPathDiagnostic(err))
	}

	// The Action applies bumps in changeset order, while the CLI plans them
	// all first to show a preview. Both use the same calculation and writes.
	for _, name := range order {
		bump, err := planVersionBump(manager, files, name, aggregated[name], preReleaseTag)
		if err != nil {
			return types.VersionCommandResult{}, err
		}
		if err := r.applyVersionBump(manager, contracts[name], bump, syncVersion); err != nil {
			return types.VersionCommandResult{}, errors.New(versionPathDiagnostic(err))
		}
		result.Bumps = append(result.Bumps, bump)
	}

	// Unlike the interactive command, the Action propagates changelog and
	// cleanup failures and consumes even changesets containing no bumps.
	if err := changesets.AppendChangelog(filepath.Join(cfg.ConfigDir, "CHANGELOG.md"), result.Bumps); err != nil {
		return types.VersionCommandResult{}, errors.New(versionPathDiagnostic(err))
	}
	result.ConsumedChangesets, err = consumeVersionChangesets(filepath.Join(contractualDir, changesets.ChangesetsDir), files, true)
	if err != nil {
		return types.VersionCommandResult{}, errors.New(versionPathDiagnostic(err))
	}
	return result, nil
}

// versionContracts returns the first configured contract for each name and
// unknown names in the original changeset order.
func versionContracts(cfg types.ResolvedConfig, order []string) (map[string]types.ResolvedContract, []string) {
	contracts := make(map[string]types.ResolvedContract, len(cfg.Contracts))
	for _, contract := range cfg.Contracts {
		if _, exists := contracts[contract.Name]; !exists {
			contracts[contract.Name] = contract
		}
	}
	var unknown []string
	for _, name := range order {
		if _, exists := contracts[name]; !exists {
			unknown = append(unknown, name)
		}
	}
	return contracts, unknown
}

func planVersionBump(manager *changesets.VersionManager, files []types.ChangesetFile, name string, bumpType types.BumpType, tag string) (types.BumpResult, error) {
	current, ok := manager.GetVersion(name)
	if !ok {
		current = changesets.DefaultVersion
	}
	var next string
	var err error
	if tag == "" {
		next, err = changesets.IncrementVersion(current, bumpType)
	} else {
		next, err = changesets.IncrementVersionWithPreRelease(current, bumpType, tag)
	}
	if err != nil {
		return types.BumpResult{}, err
	}
	return types.BumpResult{
		Contract: name, OldVersion: current, NewVersion: next, BumpType: bumpType,
		Changes: changesets.ExtractContractChanges(files, name),
	}, nil
}

func (r Runtime) applyVersionBump(manager *changesets.VersionManager, contract types.ResolvedContract, bump types.BumpResult, syncVersion bool) error {
	if syncVersion && contract.SyncVersion.Or(true) {
		_, err := changesets.UpdateSpecVersion(contract.AbsolutePath, bump.NewVersion, contract.Type, func(message string) {
			r.Output.Errorln(message)
		})
		if err != nil {
			return err
		}
	}
	// Snapshot the spec after synchronization and persist the calculated
	// version, using the same path for release and pre-release increments.
	return manager.SetVersion(bump.Contract, bump.NewVersion, contract.AbsolutePath)
}

func consumeVersionChangesets(dir string, files []types.ChangesetFile, strict bool) ([]string, error) {
	consumed := make([]string, 0, len(files))
	for _, file := range files {
		path := filepath.Join(dir, file.Filename)
		if !strict {
			// The CLI ignores cleanup failures, including files that no
			// longer exist or whose symlink target has disappeared.
			if _, err := os.Stat(path); err != nil {
				continue
			}
		}
		info, err := os.Lstat(path)
		if err == nil {
			if info.IsDir() {
				err = &os.PathError{Op: "unlink", Path: path, Err: syscall.EISDIR}
			} else {
				err = os.Remove(path)
			}
		}
		if err != nil {
			if strict {
				// The Action's unlinkSync reports the unlink operation.
				var pathErr *os.PathError
				if errors.As(err, &pathErr) {
					err = &os.PathError{Op: "unlink", Path: path, Err: pathErr.Err}
				}
				return consumed, err
			}
			continue
		}
		consumed = append(consumed, file.Filename)
	}
	return consumed, nil
}

func printVersionPreview(out presentation.Output, bumps []types.BumpResult) {
	out.Println()
	out.Println(out.Bold("Pending version bumps:"))
	out.Println()

	// Contract names and semantic versions are ASCII.
	contractWidth, currentWidth, nextWidth := 8, 7, 4
	for _, bump := range bumps {
		contractWidth = max(contractWidth, len(bump.Contract))
		currentWidth = max(currentWidth, len(bump.OldVersion))
		nextWidth = max(nextWidth, len(bump.NewVersion))
	}

	header := fmt.Sprintf("  %-*s  %-*s  →  %-*s  Reason", contractWidth, "Contract", currentWidth, "Current", nextWidth, "Next")
	out.Println(out.Dim(header))
	out.Println(out.Dim("  " + strings.Repeat("─", contractWidth+currentWidth+nextWidth+15)))
	for _, bump := range bumps {
		contract := out.Cyan(fmt.Sprintf("%-*s", contractWidth, bump.Contract))
		current := out.Gray(fmt.Sprintf("%-*s", currentWidth, bump.OldVersion))
		next := out.Green(fmt.Sprintf("%-*s", nextWidth, bump.NewVersion))
		out.Println("  " + contract + "  " + current + "  " + out.Dim("→") + "  " + next + "  " + versionBumpReason(out, bump.BumpType))
	}
}

func versionBumpReason(out presentation.Output, bumpType types.BumpType) string {
	switch bumpType {
	case types.BumpMajor:
		return out.Red("major (breaking)")
	case types.BumpMinor:
		return out.Yellow("minor (feature)")
	case types.BumpPatch:
		return out.Dim("patch (fix)")
	default:
		return string(bumpType)
	}
}
