// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"errors"
	"path"
	"regexp"
	"strings"

	"github.com/contractual-dev/contractual/packages/changesets"
	"github.com/contractual-dev/contractual/packages/types"
)

// Initial is registration intent, not a fourth SemVer increment. Only the
// workspace reader recognizes it, in a dedicated file for one contract.
const Initial types.BumpType = "initial"

func InitialIntent(name, version string) Edit {
	return Edit{
		Path:  path.Join(intentDir, "initial-"+name+".md"),
		After: []byte("---\n" + name + ": initial\n---\nRegister " + name + " at " + version + ".\n"),
	}
}

var initialPath = regexp.MustCompile("^\\.contractual/changesets/initial-([A-Za-z0-9][A-Za-z0-9._-]*)\\.md$")

// ParsePending is shared by on-disk plans and immutable Git revisions.
// Do not accept a registration under a different name or combined with
// another contract's bump. Body text is editable before approval.
func ParsePending(location string, data []byte) (types.ChangesetFile, error) {
	file := types.ChangesetFile{Filename: path.Base(location), Path: location}
	if match := initialPath.FindStringSubmatch(location); match != nil {
		name := match[1]
		value := strings.ReplaceAll(string(data), "\r\n", "\n")
		if body, ok := strings.CutPrefix(value, "---\n"+name+": initial\n---\n"); ok {
			file.Body = strings.TrimSpace(body)
			if file.Body == "" {
				return file, errors.New("empty initial changeset")
			}
			file.Bumps = types.Object[types.BumpType]{name: Initial}
			return file, nil
		}
	}
	parsed, err := changesets.ParseChangeset(string(data))
	if err != nil {
		return file, err
	}
	if len(parsed.Bumps) == 0 || strings.TrimSpace(parsed.Body) == "" {
		return file, errors.New("empty changeset")
	}
	file.Bumps, file.Body = parsed.Bumps, parsed.Body
	return file, nil
}
