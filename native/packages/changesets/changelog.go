// SPDX-License-Identifier: Apache-2.0

package changesets

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/contractual-dev/contractual/native/packages/types"
)

func FormatDate(date time.Time) string {
	return date.In(time.Local).Format("2006-01-02")
}

var leadingNewlines = regexp.MustCompile("^(\\r?\\n)*")

func AppendChangelog(path string, bumps []types.BumpResult) error {
	if len(bumps) == 0 {
		return nil
	}
	date := FormatDate(time.Now())
	entries := make([]string, 0, len(bumps))
	for _, bump := range bumps {
		entries = append(entries, fmt.Sprintf("## [%s] v%s - %s\n\n%s", bump.Contract, bump.NewVersion, date, trimSpace(bump.Changes)))
	}
	newEntries := strings.Join(entries, "\n\n")
	registryWrites.Lock()
	defer registryWrites.Unlock()
	content, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return writeFileAtomic(path, []byte("# Changelog\n\n"+newEntries+"\n"))
	}
	if err != nil {
		return err
	}
	existing := string(content)
	const heading = "# Changelog"
	before, after, found := strings.Cut(existing, heading)
	if !found {
		return writeFileAtomic(path, []byte(heading+"\n\n"+newEntries+"\n\n"+existing))
	}
	whitespace := leadingNewlines.FindString(after)
	if len(whitespace) <= 2 {
		whitespace = "\n\n"
	}
	updated := before + heading + "\n\n" + newEntries + whitespace + strings.TrimLeftFunc(after, jsWhitespace)
	return writeFileAtomic(path, []byte(updated))
}
