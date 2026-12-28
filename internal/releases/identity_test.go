// SPDX-License-Identifier: Apache-2.0

//go:build beta_integration

package releases

import (
	"strings"
	"testing"
)

// C19, G3, release-history.feature. These are fixed synthetic identifiers,
// not Git objects. Both records are trusted introductions on the same branch.
func TestAmbiguousReleaseID(t *testing.T) {
	const id = "a83f912-brave-silver-ocean"
	first := Approval{Commit: "a83f912111111111111111111111111111111111", Words: "brave-silver-ocean"}
	second := Approval{Commit: "a83f912222222222222222222222222222222222", Words: "brave-silver-ocean"}
	for _, records := range [][]Approval{{first, second}, {second, first}} {
		if single, err := Resolve(records[:1], id); err != nil || single.Commit != records[0].Commit {
			t.Fatalf("unique introduction could not be recovered: %+v, %v", single, err)
		}
		got, err := Resolve(records, id)
		if err == nil || !strings.Contains(strings.ToLower(err.Error()), "ambig") || got.Commit != "" {
			t.Fatalf("ambiguous display ID selected an approval: %+v, %v", got, err)
		}
	}
}
