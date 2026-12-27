// SPDX-License-Identifier: Apache-2.0

package npm

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"os/exec"

	"github.com/contractual-dev/contractual/internal/publication"
)

// Registry is a capability bound to an npm endpoint and identity. Read must
// use current credentials and bypass caches. Create must check the route at
// submission, create the immutable version at most once, and never implicitly
// move latest. A provider without those guarantees must refuse the request.
type Registry interface {
	Read(context.Context, publication.Member) Download
	Create(ctx context.Context, member publication.Member, channel string, tgz []byte) error
}

type Download struct {
	Registry, Package, Version string
	Status                     int
	ReadAuthorized, Complete   bool
	Integrity                  string
	Archive                    []byte
}

type Receipt struct {
	Member                        publication.Member
	Status                        string
	Attempted, Uploaded, Verified bool
}

// Publish recomputes each member independently. No stored plan, HTTP success,
// previous receipt or timed-out write can substitute for a fresh archive read.
// A lost acknowledgement can be reconciled, but is never credited as a new
// upload without both an acknowledgement and matching readback.
func Publish(ctx context.Context, reg Registry, group []Package) ([]Receipt, error) {
	if reg == nil || len(group) == 0 {
		return nil, errors.New("missing registry or approval")
	}
	// Validate the whole group before the first registry operation.
	files := make([]map[string]string, len(group))
	seen := make(map[string]bool)
	for i, p := range group {
		d := p.Delivery
		if d.Commit != group[0].Delivery.Commit || d.ReleaseID != group[0].Delivery.ReleaseID ||
			d.Approved.Producer != group[0].Delivery.Approved.Producer || seen[d.Approved.Package] || seen[d.Approved.Contract] {
			return nil, errors.New("inconsistent delivery group")
		}
		seen[d.Approved.Package], seen[d.Approved.Contract] = true, true
		var err error
		files[i], err = p.files()
		if err != nil {
			return nil, err
		}
	}
	receipts := make([]Receipt, len(group))
	var err error
	for i, p := range group {
		receipts[i] = deliver(ctx, reg, p.Delivery, files[i])
		if !receipts[i].Verified {
			err = errors.New("npm delivery incomplete")
		}
	}
	return receipts, err
}

func deliver(ctx context.Context, reg Registry, d publication.Delivery, files map[string]string) Receipt {
	m := d.Approved
	result := Receipt{Member: m, Status: "unresolved"}
	if ctx.Err() != nil {
		return result
	}
	var channel string
	result.Status, channel = inspect(d, files, reg.Read(ctx, m), nil)
	if result.Status != "upload" {
		result.Verified = result.Status == "verified"
		return result
	}
	tgz, err := pack(ctx, files)
	if err != nil || ctx.Err() != nil {
		result.Status = "pack-failed"
		if errors.Is(err, exec.ErrNotFound) {
			result.Status = "npm-unavailable"
		}
		return result
	}
	result.Attempted = true
	err = reg.Create(ctx, m, channel, bytes.Clone(tgz))
	result.Status = "unresolved"
	if ctx.Err() == nil {
		result.Status, _ = inspect(d, files, reg.Read(ctx, m), tgz)
	}
	result.Verified = result.Status == "verified"
	result.Uploaded = result.Verified && err == nil
	return result
}

func inspect(d publication.Delivery, files map[string]string, r Download, submitted []byte) (string, string) {
	m := d.Approved
	if r.Registry != m.Registry || r.Package != m.Package || r.Version != m.Version {
		return "identity-conflict", ""
	}
	if r.Status == 200 && r.ReadAuthorized && r.Complete {
		got, err := Decode(r.Archive, r.Integrity)
		if err != nil {
			return "integrity-failure", ""
		}
		if !maps.Equal(got, files) || submitted != nil && !bytes.Equal(submitted, r.Archive) {
			return "content-conflict", ""
		}
		return "verified", ""
	}
	if r.Status == 404 && (len(r.Archive) != 0 || r.Integrity != "" || submitted != nil) {
		return "unresolved", ""
	}
	d.Exact = publication.Observation{Status: r.Status, Complete: r.Complete, ReadAuthorized: r.ReadAuthorized}
	decision := publication.PlanDelivery(d)
	return decision.Decision, decision.Channel
}
