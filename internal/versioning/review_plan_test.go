// SPDX-License-Identifier: Apache-2.0

//go:build beta_integration

package versioning

import (
	"testing"

	"github.com/contractual-dev/contractual/packages/types"
)

// I2, review-coverage.feature. Inputs are the actual four trees for the
// comparison, including the changesets already present at the merge base.
func review(approved, base, head string) Review {
	tree := func(document string) map[string]Contract {
		return map[string]Contract{payments: {Version: "2.4.0", Document: document}}
	}
	return Review{FullHistory: true, Approved: tree(approved), Base: tree(base), Head: tree(head), Proposed: tree(head), FailOnBreaking: true}
}

// G6, C07, C08, C11
func TestPRGateAndCumulativeCoverage(t *testing.T) {
	t.Run("compatible PR follows an earlier break", func(t *testing.T) {
		// The target removed the route after the branch forked. Only the
		// proposed merge combines that removal with the PR's optional field.
		r := review(baseline+legacy, baseline+legacy, optionalField+legacy)
		r.Proposed[payments] = Contract{Version: "2.4.0", Document: optionalField}
		major := intent(t, "legacy.md", payments, "major", "Remove legacy route")
		r.Pending = []types.ChangesetFile{major, intent(t, "memo.md", payments, "minor", "Accept optional memo")}
		got := Plan(r)[payments]
		if got.PRBreaking || got.GateFailed || got.Minimum != "major" || got.Requested != "major" || got.Status != "covered" || got.Next != "3.0.0" {
			t.Fatalf("expected covered major and passing gate: %+v", got)
		}
	})
	t.Run("removing an unreleased route", func(t *testing.T) {
		r := review(baseline, baseline+refunds, baseline)
		r.Pending = []types.ChangesetFile{intent(t, "refunds.md", payments, "major", "Remove refunds")}
		got := Plan(r)[payments]
		if !got.PRBreaking || !got.GateFailed || got.Requested != "major" || got.Minimum != "none" {
			t.Fatalf("expected blocked PR with unchanged cumulative schema: %+v", got)
		}
	})
	t.Run("earlier intent needs amendment", func(t *testing.T) {
		r := review(baseline, baseline+refunds, baseline+refunds+receipt)
		first := intent(t, "routes.md", payments, "minor", "Add refunds")
		r.Previous = []types.ChangesetFile{first}
		r.Pending = []types.ChangesetFile{first}
		got := Plan(r)[payments]
		if got.Minimum != "minor" || got.Requested != "minor" || got.Status != "missing-pr-intent" {
			t.Fatalf("sufficient bump must not hide missing intent: %+v", got)
		}
		r.Pending = []types.ChangesetFile{intent(t, "routes.md", payments, "minor", "Add refunds and receipt")}
		got = Plan(r)[payments]
		if got.Status != "covered" || got.Next != "2.5.0" || got.GateFailed {
			t.Fatalf("amending the same entry should suffice: %+v", got)
		}
	})
}

// G6, DM1, DM2
func TestDirectoryRename(t *testing.T) {
	r := review(baseline, baseline, baseline)
	r.Head = map[string]Contract{"billing-api": r.Head[payments]}
	r.Proposed = map[string]Contract{"billing-api": r.Head["billing-api"]}
	got := Plan(r)
	old, newID := got[payments], got["billing-api"]
	if len(got) != 2 || old.Status != "removed" || old.Prior != "2.4.0" || newID.Status != "new" || newID.Prior != "" || newID.Next != "2.4.0" || newID.Package != "" || newID.Requested != "" {
		t.Fatalf("rename crossed local identities: %+v", got)
	}
	if _, ok := r.Approved[payments]; !ok || len(r.Approved) != 1 {
		t.Fatal("approval history changed")
	}
}

// C11
func TestMinimumCoverage(t *testing.T) {
	for _, tc := range []struct {
		minimum      types.SuggestedBump
		requests     []string
		status, next string
	}{
		{"minor", []string{"patch", "minor"}, "covered", "2.5.0"},
		{"minor", []string{"minor", "major"}, "covered", "3.0.0"},
		{"major", []string{"patch", "minor"}, "insufficient", ""},
		{"patch", nil, "missing-intent", ""},
	} {
		t.Run(string(tc.minimum)+" "+tc.status+" "+tc.next, func(t *testing.T) {
			r := review(baseline, baseline, baseline+refunds)
			switch tc.minimum {
			case "major":
				r = review(baseline+legacy, baseline+legacy, baseline)
			case "patch":
				r = review(baseline, baseline, baseline)
				withGuide(&r, "before", "after")
			}
			r.FailOnBreaking = false
			for _, b := range tc.requests {
				r.Pending = append(r.Pending, intent(t, b+".md", payments, b, "Review Payments"))
			}
			got := Plan(r)[payments]
			if got.Minimum != tc.minimum || got.Status != tc.status || got.Next != tc.next {
				t.Fatalf("minimum %s, requests %v: %+v", tc.minimum, tc.requests, got)
			}
		})
	}
}

func TestIndependentBaselines(t *testing.T) {
	r := review(baseline, baseline, baseline+refunds)
	r.FailOnBreaking = false
	r.Pending = []types.ChangesetFile{intent(t, "refunds.md", payments, "minor", "Add refunds")}
	first := Plan(r)[payments]
	if first.Prior != "2.4.0" || first.Minimum != "minor" || first.Next != "2.5.0" {
		t.Fatalf("wrong standalone plan: %+v", first)
	}
	before := Contract{Version: "1.8.2", Document: baseline + legacy}
	after := Contract{Version: "1.8.2", Document: baseline}
	r.Approved[orders], r.Base[orders] = before, before
	r.Head[orders], r.Proposed[orders] = after, after
	r.Pending = append(r.Pending, intent(t, "orders.md", orders, "major", "Remove route"))
	both := Plan(r)
	if both[payments] != first || both[orders].Minimum != "major" || both[orders].Next != "2.0.0" {
		t.Fatalf("combined plan: %+v", both)
	}
}

const npm = `{"name":"@acme/payments-api","version":"2.4.0","files":["openapi.yaml","docs/usage.md","LICENSE"],"description":"Payments"}`

func withGuide(r *Review, old, newText string) {
	for _, tree := range []map[string]Contract{r.Approved, r.Base} {
		c := tree[payments]
		c.Manifest = npm
		c.Files = map[string]string{"docs/usage.md": old}
		tree[payments] = c
	}
	for _, tree := range []map[string]Contract{r.Head, r.Proposed} {
		c := tree[payments]
		c.Manifest = npm
		c.Files = map[string]string{"docs/usage.md": newText}
		tree[payments] = c
	}
}

func TestPackagingIntent(t *testing.T) {
	for _, tc := range []struct {
		name, path, oldManifest, newManifest string
		patch                                bool
	}{
		{"distributed Markdown", "docs/usage.md", npm, npm, true},
		{"license", "LICENSE", npm, npm, true},
		{"metadata", "", npm, `{"name":"@acme/payments-api","version":"2.4.0","files":["openapi.yaml","docs/usage.md","LICENSE"],"description":"New description"}`, true},
		{"excluded file", "test/example.txt", npm, npm, false},
		{"initial opt-in", "", "", npm, false},
		{"managed version repair", "", `{"name":"@acme/payments-api","version":"2.3.0","files":["openapi.yaml","docs/usage.md","LICENSE"],"description":"Payments"}`, npm, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := review(baseline, baseline, baseline)
			old, updated := r.Approved[payments], r.Head[payments]
			old.Manifest, updated.Manifest = tc.oldManifest, tc.newManifest
			if tc.path != "" {
				old.Files = map[string]string{tc.path: "before"}
				updated.Files = map[string]string{tc.path: "after"}
			}
			r.Approved[payments], r.Base[payments], r.Head[payments], r.Proposed[payments] = old, old, updated, updated
			got := Plan(r)[payments]
			if tc.patch {
				if got.Minimum != "patch" || got.Status != "missing-intent" || got.Requested != "" {
					t.Fatalf("expected explicit developer patch: %+v", got)
				}
			} else if got.Minimum != "none" || got.Status != "unchanged" || got.Next != "2.4.0" {
				t.Fatalf("unexpected release work: %+v", got)
			}
		})
	}
}

func TestWithdrawFeatureRetainGuide(t *testing.T) {
	r := review(baseline, baseline+refunds, baseline)
	r.FailOnBreaking = false
	withGuide(&r, "v1", "fixed")
	r.Base[payments].Files["docs/usage.md"] = "fixed"
	patch := intent(t, "docs.md", payments, "patch", "Fix guide")
	r.Previous = []types.ChangesetFile{intent(t, "new.md", payments, "minor", "Add endpoint"), patch}
	r.Pending = []types.ChangesetFile{patch}
	got := Plan(r)[payments]
	if got.Requested != "patch" || got.Minimum != "patch" || got.Next != "2.4.1" || got.Prior != "2.4.0" || r.Approved[payments].Files["docs/usage.md"] != "v1" {
		t.Fatalf("withdrawal affected retained intent or history: %+v", got)
	}
}

// G5, C16
func TestFirstPublication(t *testing.T) {
	for _, tc := range []struct{ name, pending, document, want string }{
		{"payments intent", payments, baseline, "pending-intent"},
		{"orders intent", orders, baseline, "review-current-version"},
		{"changed payload", "", baseline + refunds, "payload-mismatch"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var pending []types.ChangesetFile
			if tc.pending != "" {
				pending = []types.ChangesetFile{intent(t, "work.md", tc.pending, "minor", "Add route")}
			}
			approved := Contract{Version: "2.4.0", Document: baseline}
			proposed := Contract{Version: "2.4.0", Document: tc.document, Manifest: npm}
			got := CheckFirstPublication(payments, approved, proposed, pending)
			if got != tc.want {
				t.Fatalf("first publication = %s, want %s", got, tc.want)
			}
		})
	}
}

// C13, C12
func TestFirstBeta(t *testing.T) {
	r := review(baseline+legacy, baseline+legacy, baseline)
	r.Channel = "beta"
	r.FailOnBreaking = false
	for _, tree := range []map[string]Contract{r.Approved, r.Base, r.Head, r.Proposed} {
		tree[orders] = Contract{Version: "1.8.2", Document: baseline}
		tree["inventory-api"] = Contract{Version: "1.0.0", Document: baseline}
	}
	for _, tree := range []map[string]Contract{r.Head, r.Proposed} {
		tree[orders] = Contract{Version: "1.8.2", Document: baseline + receipt}
	}
	r.Pending = []types.ChangesetFile{intent(t, "legacy.md", payments, "major", "Remove route"), intent(t, "receipt.md", orders, "minor", "Add receipt")}
	got := Plan(r)
	if got[payments].Next != "3.0.0-beta.0" || got[orders].Next != "1.9.0-beta.0" || got["inventory-api"].Next != "1.0.0" || got["inventory-api"].Status != "unchanged" {
		t.Fatalf("wrong first prerelease: %+v", got)
	}
}
