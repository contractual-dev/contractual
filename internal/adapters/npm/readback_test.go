// SPDX-License-Identifier: Apache-2.0

package npm

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"testing"
)

func TestArchiveCallbackReceivesVerifiedRegistryBytesOnly(t *testing.T) {
	p := approved(t, "payments", "1.0.0")
	p.Delivery.WriteGranted = false
	files, err := p.files()
	if err != nil {
		t.Fatal(err)
	}
	tgz, err := pack(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}
	hash := fmt.Sprintf("%x", sha256.Sum256(tgz))
	for _, valid := range []bool{true, false} {
		reg := &isolatedRegistry{alter: func(d *Download) {
			d.Status = 200
			d.Integrity = integrity(tgz)
			d.Archive = tgz
			if !valid {
				d.Archive = []byte("wrong")
			}
		}}
		calls := 0
		receipts, err := PublishWithReadback(t.Context(), reg, []Package{p}, func(r Receipt, b []byte) {
			calls++
			if !valid || !r.Verified || r.ArchiveSHA256 != hash || !bytes.Equal(b, tgz) {
				t.Fatal("unverified archive exposed")
			}
		})
		if (err == nil) != valid || len(reg.writes) > 0 || len(receipts) != 1 || (calls == 1) != valid || (receipts[0].ArchiveSHA256 == hash) != valid {
			t.Fatalf("handoff %v: %d, %v, %v", valid, calls, receipts, err)
		}
	}
}
