// SPDX-License-Identifier: Apache-2.0

package npm

import (
	"bytes"
	"context"
	"os/exec"
	"slices"
	"testing"

	"github.com/contractual-dev/contractual/internal/artifacts"
	"github.com/contractual-dev/contractual/internal/publication"
)

// Keep the failed PUT acknowledgement, but let this publisher independently
// read the registry again before it exits.
type readableAfterDrop struct {
	*loopback
	fixture *npmFixture
}

func (r *readableAfterDrop) Create(ctx context.Context, m publication.Member, channel string, archive []byte) error {
	err := r.loopback.Create(ctx, m, channel, archive)
	r.fixture.mu.Lock()
	r.fixture.blocked = false
	r.fixture.mu.Unlock()
	return err
}

func TestLostReplyWithIndependentRead(t *testing.T) {
	if _, err := exec.LookPath("npm"); err != nil {
		t.Skip("native npm required for the archive round trip")
	}
	f := fixture(t, "after")
	p := approved(t, "orders-api", "1.8.3")
	p.Delivery.Approved.Registry, p.Delivery.Proposed.Registry = f.URL, f.URL
	id := key(p.Delivery.Approved)
	reg := &readableAfterDrop{loopback: &loopback{server: f.Server}, fixture: f}
	got, err := Publish(t.Context(), reg, []Package{p})
	if err != nil || len(got) != 1 || got[0].Status != "verified" || !got[0].Verified ||
		got[0].Uploaded || !got[0].Attempted || !slices.Equal(reg.reads, []string{id, id}) {
		t.Fatalf("lost acknowledgement: %+v, %v, reads %v", got, err, reg.reads)
	}
	checkStored(t, f.inspect(t, []string{id}, id), p)
}

func TestDifferentApprovalCannotOverwrite(t *testing.T) {
	if _, err := exec.LookPath("npm"); err != nil {
		t.Skip("native npm required for the archive round trip")
	}
	f := fixture(t, "")
	p := approved(t, "payments-api", "3.0.0")
	p.Delivery.Approved.Registry, p.Delivery.Proposed.Registry = f.URL, f.URL
	id := key(p.Delivery.Approved)
	got, err := Publish(t.Context(), &loopback{server: f.Server}, []Package{p})
	if err != nil || len(got) != 1 || !got[0].Verified || !got[0].Uploaded {
		t.Fatalf("first write: %+v, %v", got, err)
	}
	original := f.inspect(t, []string{id}, id)
	checkStored(t, original, p)
	for _, change := range []string{"other-source", "other-contents"} {
		t.Run(change, func(t *testing.T) {
			q := approved(t, "payments-api", "3.0.0")
			q.Delivery.Approved.Registry = f.URL
			if change == "other-source" {
				q.Delivery.Approved.Producer = "other/contracts"
			} else {
				q.Payload.Files["docs/usage.md"] = artifacts.File{Role: "documentation", Data: "Different"}
				digest, err := artifacts.ReviewedDigest(q.Payload)
				if err != nil {
					t.Fatal(err)
				}
				q.Delivery.Approved.Digest = digest
			}
			q.Delivery.Proposed = q.Delivery.Approved
			reg := &loopback{server: f.Server}
			got, err := Publish(t.Context(), reg, []Package{q})
			if err == nil || len(got) != 1 || got[0].Verified || got[0].Attempted || got[0].Uploaded ||
				got[0].Status != "content-conflict" || !slices.Equal(reg.reads, []string{id}) {
				t.Fatalf("expected conflict: %+v, %v, reads %v", got, err, reg.reads)
			}
			if !bytes.Equal(original, f.inspect(t, nil, id)) {
				t.Fatal("stored archive changed")
			}
		})
	}
}
