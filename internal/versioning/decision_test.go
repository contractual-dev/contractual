// SPDX-License-Identifier: Apache-2.0

package versioning

import (
	"testing"

	"github.com/contractual-dev/contractual/packages/types"
)

func TestDecideUsesOnlySurvivingHeadIntent(t *testing.T) {
	const name = "payments-api"
	file := func(filename, body string, bump types.BumpType) types.ChangesetFile {
		return types.ChangesetFile{Filename: filename, Bumps: types.Object[types.BumpType]{name: bump}, Body: body}
	}
	major := file("legacy.md", "Remove legacy route", "major")
	refunds := file("new.md", "Add refunds", "minor")
	r := Facts{
		Name:           name,
		Prior:          "2.4.0",
		FailOnBreaking: true,
		PR:             types.DiffResult{SuggestedBump: "minor"},
		Cumulative:     types.DiffResult{SuggestedBump: "major", Summary: types.DiffSummary{Breaking: 1}},
		Previous:       []types.ChangesetFile{major},
		Current:        []types.ChangesetFile{major},
		Pending:        []types.ChangesetFile{major, refunds},
	}
	check := func(want string, fresh, blocked bool) {
		t.Helper()
		got := Decide(r)
		if got.Status != want || got.FreshIntent != fresh || got.GateFailed != blocked || got.Next != "3.0.0" {
			t.Fatalf("want status %s fresh %t blocked %t, got %+v", want, fresh, blocked, got)
		}
	}
	check("missing-pr-intent", false, false)
	renamed := file("copy.md", " Remove   legacy route ", "major")
	renamed.Bumps["orders-api"] = "patch"
	r.Current = []types.ChangesetFile{renamed}
	r.Pending = []types.ChangesetFile{renamed}
	check("missing-pr-intent", false, false)
	r.Current = []types.ChangesetFile{major, refunds}
	r.Pending = []types.ChangesetFile{major}
	check("missing-pr-intent", false, false)
	r.Pending = []types.ChangesetFile{major, refunds}
	check("covered", true, false)
	r.PR = types.DiffResult{SuggestedBump: "major", Summary: types.DiffSummary{Breaking: 2}}
	check("covered", true, true)
	r.FailOnBreaking = false
	check("covered", true, false)
}

func TestDecideRejectsMissingOrInvalidEvidence(t *testing.T) {
	none := types.DiffResult{SuggestedBump: "none"}
	f := Facts{Name: "payments-api", Prior: "2.4.0", PR: none}
	noPreview := func() {
		t.Helper()
		if got := Decide(f); got.Status != "unavailable" || got.Next != "" {
			t.Fatalf("invalid comparison supplied a verdict: %+v", got)
		}
	}
	noPreview()
	f.Cumulative = none
	f.Cumulative.Contract = "orders-api"
	noPreview()
	f.Cumulative = none
	f.PR.Summary.Unknown++
	noPreview()
	f.PR = none
	f.Pending = []types.ChangesetFile{{Bumps: types.Object[types.BumpType]{f.Name: "major"}, Body: "  "}}
	noPreview()
}
