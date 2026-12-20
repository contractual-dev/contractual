// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/contractual-dev/contractual/native/packages/changesets"
	"github.com/contractual-dev/contractual/native/packages/cli/config"
	"github.com/contractual-dev/contractual/native/packages/cli/presentation"
	"github.com/contractual-dev/contractual/native/packages/cli/utils"
	"github.com/contractual-dev/contractual/native/packages/types"
)

type statusVersion struct {
	Version  *string `json:"version"`
	Released string  `json:"released"`
}

// Status deliberately tolerates a missing or malformed registry just as the
// legacy command does, allowing pending changesets to be inspected.
func readStatusVersions(dir string) map[string]*statusVersion {
	content, err := os.ReadFile(filepath.Join(dir, utils.VERSIONS_FILE))
	if err != nil {
		return nil
	}
	var entries map[string]json.RawMessage
	if err := json.Unmarshal(content, &entries); err != nil {
		return nil
	}
	result := make(map[string]*statusVersion, len(entries))
	for name, raw := range entries {
		var entry *statusVersion
		_ = json.Unmarshal(raw, &entry)
		result[name] = entry
	}
	return result
}

func (r Runtime) Status() int {
	o := r.Output
	fail := func(err error) int {
		o.Errorln(o.Red("Error:"), err.Error())
		return 1
	}
	cfg, err := config.LoadConfigWithWarnings(r.Cwd, o.Err)
	if err != nil {
		return fail(err)
	}
	dir := utils.FindContractualDir(r.Cwd)
	if dir == "" {
		o.Println(o.Red("Not initialized:") + " .contractual directory not found")
		o.Println(o.Dim("Run `contractual init` to get started"))
		return 1
	}

	versions := readStatusVersions(dir)
	pending, err := changesets.ReadChangesetsDetailed(filepath.Join(dir, utils.CHANGESETS_DIR))
	if err != nil {
		o.Errorln(o.Yellow("Warning: " + err.Error()))
		pending = nil
	}
	files := make([]types.ChangesetFile, 0, len(pending))
	for _, item := range pending {
		files = append(files, item.ChangesetFile)
	}
	projected := changesets.AggregateBumps(files)

	o.Println(o.Bold("\nContractual Status\n"))
	o.Println(o.Bold(o.Underline("Contracts")))
	o.Println()

	if len(cfg.Contracts) == 0 {
		o.Println(o.Dim("  No contracts configured"))
	}
	for _, contract := range cfg.Contracts {
		current := changesets.DefaultVersion
		entry := versions[contract.Name]
		if entry != nil && entry.Version != nil {
			current = *entry.Version
		}
		bump := projected[contract.Name]
		next := ""
		if bump != "" {
			next, err = changesets.IncrementVersion(current, bump)
			if err != nil {
				return fail(err)
			}
		}

		o.Println("  " + o.Cyan(contract.Name) + " " + o.Dim("("+string(contract.Type)+")"))
		label := o.Dim("v0.0.0 (unreleased)")
		if entry != nil {
			label = o.Green("v" + current)
		}
		if next != "" {
			o.Println("    " + label + " " + o.Dim("->") + " " +
				colorStatusBump(o, bump, "v"+next) + " " + o.Dim("("+string(bump)+")"))
		} else {
			o.Println("    " + label)
		}
		if entry != nil && entry.Released != "" {
			o.Println("    " + o.Dim("Released: "+localReleaseDate(entry.Released)))
		}
		o.Println()
	}

	o.Println(o.Bold(o.Underline("Pending Changesets")))
	o.Println()
	if len(pending) == 0 {
		o.Println(o.Dim("  No pending changesets"))
		o.Println(o.Dim("  Run `contractual add` to create one"))
	} else {
		o.Println("  " + o.Yellow(fmt.Sprint(len(pending))) + " changeset(s) pending\n")
		for _, item := range pending {
			o.Println("  " + o.Dim("-") + " " + item.Filename)
			for _, contract := range item.ContractNames {
				bump := item.Bumps[contract]
				o.Println("      " + o.Cyan(contract) + ": " + colorStatusBump(o, bump, string(bump)))
			}
		}
	}
	o.Println()
	if len(projected) > 0 {
		o.Println(o.Dim("Run `contractual version` to apply pending changesets and bump versions"))
	}
	return 0
}

func colorStatusBump(o presentation.Output, bump types.BumpType, label string) string {
	switch bump {
	case types.BumpMajor:
		return o.Red(label)
	case types.BumpMinor:
		return o.Yellow(label)
	default:
		return o.Green(label)
	}
}

func localReleaseDate(value string) string {
	for _, layout := range []string{time.RFC3339Nano, time.DateOnly} {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed.Local().Format("1/2/2006")
		}
	}
	return "Invalid Date"
}
