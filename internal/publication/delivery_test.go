// SPDX-License-Identifier: Apache-2.0

//go:build beta_integration

package publication

import (
	"slices"
	"strings"
	"testing"
)

// I4, C20, C21, release-decisions.feature. The observations describe exact
// reads. A 404 alone does not establish whether the write is safe.
const (
	registry  = "https://registry-a.example.invalid"
	approval  = "a83f912111111111111111111111111111111111"
	releaseID = "a83f912-brave-silver-ocean"
)

func payments() Member {
	return Member{Producer: "acme/contracts", Contract: "payments-api", Package: "@acme/payments-api", Version: "3.0.0", Digest: strings.Repeat("1a", 32), Registry: registry}
}
func orders() Member {
	return Member{Producer: "acme/contracts", Contract: "orders-api", Package: "@acme/orders-api", Version: "1.8.3", Digest: strings.Repeat("2b", 32), Registry: registry}
}
func absent(m Member) Delivery {
	return Delivery{Approved: m, Proposed: m, Commit: approval, TagCommit: approval, ReleaseID: releaseID, WriteGranted: true, Exact: Observation{Status: 404, ReadAuthorized: true, Complete: true}}
}

func TestExactVersionEvidence(t *testing.T) {
	match, other, altered := payments(), payments(), payments()
	other.Producer = "other/contracts"
	altered.Digest = strings.Repeat("ab", 32)
	for _, tc := range []struct {
		name     string
		observed Observation
		decision string
		uploads  int
	}{
		{"confirmed absence", Observation{Status: 404, ReadAuthorized: true, Complete: true}, "upload", 1},
		{"verified match", Observation{Status: 200, Body: &match, ReadAuthorized: true, Complete: true}, "skip", 0},
		{"wrong producer", Observation{Status: 200, Body: &other, ReadAuthorized: true, Complete: true}, "identity-conflict", 0},
		{"wrong contents", Observation{Status: 200, Body: &altered, ReadAuthorized: true, Complete: true}, "content-conflict", 0},
		{"denied", Observation{Status: 403, Complete: true}, "denied", 0},
		{"masked denial", Observation{Status: 404, Complete: true}, "unresolved", 0},
		{"incomplete read", Observation{Status: 200, ReadAuthorized: true}, "unresolved", 0},
		{"lost acknowledgement", Observation{UploadTimedOut: true}, "recheck", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := absent(payments())
			in.Exact = tc.observed
			got := PlanDelivery(in)
			if got.Decision != tc.decision || len(got.Uploads) != tc.uploads || got.SwitchIdentity {
				t.Fatalf("wrong work: %+v", got)
			}
			if tc.uploads == 1 && !slices.Equal(got.Uploads, []Member{payments()}) {
				t.Fatalf("upload targeted another package: %+v", got)
			}
			if (tc.uploads == 1 || tc.observed.UploadTimedOut) && !slices.Equal(got.Verify, []Member{payments()}) {
				t.Fatalf("missing exact verification: %+v", got)
			}
		})
	}
}

func TestApprovalMismatch(t *testing.T) {
	for _, tc := range []struct {
		field string
		alter func(*Member)
	}{
		{"producer", func(m *Member) { m.Producer = "other/contracts" }},
		{"contract", func(m *Member) { m.Contract = "billing-api" }},
		{"package", func(m *Member) { m.Package = "@other/payments-api" }},
		{"version", func(m *Member) { m.Version = "3.0.1" }},
		{"digest", func(m *Member) { m.Digest = strings.Repeat("ab", 32) }},
		{"registry", func(m *Member) { m.Registry = "https://registry-b.example.invalid" }},
	} {
		t.Run(tc.field, func(t *testing.T) {
			in := absent(payments())
			tc.alter(&in.Proposed)
			got := PlanDelivery(in)
			if got.Decision != "approval-mismatch" || len(got.Uploads) != 0 || got.UpdateLatest {
				t.Fatalf("unreviewed %s accepted: %+v", tc.field, got)
			}
		})
	}
}

func TestVerificationRetry(t *testing.T) {
	for _, tc := range []struct {
		name                   string
		status, attempt, after int
		decision               string
	}{
		{"temporary", 503, 1, 0, "retry"},
		{"rate limited", 429, 1, 60, "defer"},
		{"exhausted", 503, 3, 0, "unresolved"},
		{"permanent", 403, 1, 0, "denied"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := absent(orders())
			in.Attempt, in.Limit = tc.attempt, 3
			in.Exact = Observation{Status: tc.status, RetryAfter: tc.after}
			got := PlanDelivery(in)
			if got.Decision != tc.decision || len(got.Uploads) != 0 || got.SwitchIdentity || got.Delay < tc.after {
				t.Fatalf("unsafe retry: %+v", got)
			}
			if tc.decision == "retry" || tc.decision == "defer" {
				if !slices.Equal(got.Verify, []Member{orders()}) {
					t.Fatalf("wrong recheck: %+v", got)
				}
			} else if len(got.Verify) > 0 {
				t.Fatalf("retried final result: %+v", got)
			}
		})
	}
}

func TestFirstBeta(t *testing.T) {
	m := payments()
	m.Version = "1.0.0-beta.0"
	in := absent(m)
	in.First, in.BetaEvidenceRegistry, in.DefaultExcludesBeta, in.ExplicitBeta = true, registry, true, m.Version
	got := PlanDelivery(in)
	if !slices.Equal(got.Uploads, []Member{m}) || got.Channel != "beta" || got.UpdateLatest {
		t.Fatalf("unsafe beta delivery: %+v", got)
	}
	for _, tc := range []struct {
		provider, beta string
		excludesBeta   bool
	}{
		{"https://registry-b.example.invalid", m.Version, true},
		{registry, m.Version, false},
		{registry, "1.0.0-beta.1", true},
	} {
		in.BetaEvidenceRegistry, in.ExplicitBeta, in.DefaultExcludesBeta = tc.provider, tc.beta, tc.excludesBeta
		if got := PlanDelivery(in); len(got.Uploads) > 0 || got.UpdateLatest {
			t.Fatalf("accepted insufficient first beta evidence %+v: %+v", tc, got)
		}
	}
}
