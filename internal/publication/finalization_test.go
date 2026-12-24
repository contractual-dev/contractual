// SPDX-License-Identifier: Apache-2.0

//go:build beta_integration

package publication

import (
	"bytes"
	"maps"
	"slices"
	"testing"
)

// N8, release-decisions.feature. The archive values are opaque, already
// verified byte streams. Reconciliation must reuse them without packing.
func published(m Member, archive string) Result {
	return Result{Member: m, Registry: "verified", Audience: "authorized", Archive: []byte(archive), Verified: true, WriteGranted: true}
}
func github(results ...Result) Finalization {
	return Finalization{ReleaseID: releaseID, GitHubEnabled: true, Results: results}
}

func TestPartialRegistryDelivery(t *testing.T) {
	p, o := published(payments(), "Payments tgz"), published(orders(), "Orders tgz")
	o.Registry = "upload-failed"
	got := Reconcile(github(p, o))
	want := map[string][]byte{"@acme/payments-api": []byte("Payments tgz"), "@acme/orders-api": []byte("Orders tgz")}
	if !maps.EqualFunc(got.Attachments, want, bytes.Equal) || got.Repack || !slices.Equal(got.Pending, []Member{orders()}) || got.Status != "incomplete" {
		t.Fatalf("wrong partial delivery work: %+v", got)
	}
}

func TestRequiredAndOptionalWork(t *testing.T) {
	const url = "https://github.example.invalid/acme/contracts/releases/42"
	for _, tc := range []struct {
		event, release, status, required string
		warning                          bool
	}{
		{"announcement-failed", "", "incomplete", "announce", false},
		{"notes-failed", url, "incomplete", "update-notes", false},
		{"transfer-failed", url, "complete", "", true},
		{"attachment-conflict", url, "blocked", "", false},
		{"prohibited-disclosure", url, "blocked", "", false},
	} {
		t.Run(tc.event, func(t *testing.T) {
			in := github(published(payments(), "Payments tgz"))
			in.Event, in.ReleaseURL = tc.event, tc.release
			if tc.event == "prohibited-disclosure" {
				in.Results[0].Audience = "broader"
				in.Results[0].Restricted = true
			}
			got := Reconcile(in)
			if got.Status != tc.status || got.Required != tc.required || len(got.Uploads) != 0 || len(got.Pending) != 0 {
				t.Fatalf("wrong remaining work: %+v", got)
			}
			if tc.warning && len(got.Warnings) == 0 {
				t.Error("lost optional transfer warning")
			}
			if tc.event == "notes-failed" && got.ReleaseURL != url {
				t.Error("lost existing release URL")
			}
			if tc.release != "" && len(got.Attachments) > 0 {
				t.Fatalf("requested prohibited replacement or retry: %+v", got.Attachments)
			}
		})
	}
}

func TestDistributionAudience(t *testing.T) {
	for _, tc := range []struct {
		policy, audience string
		upload           bool
	}{
		{"private", "authorized", false},
		{"git-only", "authorized", false},
		{"restricted", "broader", true},
		{"restricted", "unknown", true},
	} {
		t.Run(tc.policy+" "+tc.audience, func(t *testing.T) {
			m := published(payments(), "secret archive")
			m.Audience, m.Registry = tc.audience, "confirmed-absent"
			m.Private, m.Restricted = tc.policy == "private", tc.policy == "restricted"
			if tc.policy == "git-only" {
				m.Member.Package, m.Member.Registry, m.Archive, m.Verified = "", "", nil, false
			}
			got := Reconcile(github(m))
			var want []Member
			if tc.upload {
				want = []Member{payments()}
			}
			if !slices.Equal(got.Uploads, want) || len(got.Attachments) != 0 {
				t.Fatalf("unexpected distribution: %+v", got)
			}
			if tc.audience != "authorized" {
				for _, secret := range []string{"payments-api", "3.0.0", registry, m.Member.Digest, "secret archive"} {
					if bytes.Contains([]byte(got.AudienceNotes), []byte(secret)) {
						t.Error("restricted detail in public notes")
					}
				}
			}
		})
	}
}
