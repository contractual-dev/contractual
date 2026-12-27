// SPDX-License-Identifier: Apache-2.0

package npm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/contractual-dev/contractual/internal/artifacts"
	"github.com/contractual-dev/contractual/internal/publication"
)

func approved(t *testing.T, contract, version string) Package {
	t.Helper()
	m := publication.Member{Producer: "acme/contracts", Contract: contract, Package: "@acme/" + contract, Version: version, Registry: "https://registry-a.example.invalid"}
	p := artifacts.Payload{
		Name: contract, Version: version, Type: "json-schema", Entrypoint: "schema.json",
		Metadata: fmt.Sprintf(`{"name":%q,"version":%q,"description":"Acme"}`, m.Package, version),
		Files: map[string]artifacts.File{
			"schema.json":        {Role: "entrypoint", Data: `{"$ref":"components/ID.json"}`},
			"components/ID.json": {Role: "reference", Data: `{"type":"integer"}`},
			"docs/usage.md":      {Role: "documentation", Data: "# Use the API\n"},
			"LICENSE":            {Role: "license", Data: "MIT\n"},
		},
	}
	var err error
	m.Digest, err = artifacts.ReviewedDigest(p)
	if err != nil {
		t.Fatal(err)
	}
	sha := strings.Repeat("a", 40)
	return Package{Delivery: publication.Delivery{
		Approved: m, Proposed: m, Commit: sha, TagCommit: sha, ReleaseID: "aaaaaaa-brave-silver-ocean", WriteGranted: true,
	}, Payload: p}
}

type isolatedRegistry struct {
	reads, writes []string
	alter         func(*Download)
}

func key(m publication.Member) string { return m.Package + "@" + m.Version }

func (r *isolatedRegistry) Read(_ context.Context, m publication.Member) Download {
	r.reads = append(r.reads, key(m))
	v := Download{Registry: m.Registry, Package: m.Package, Version: m.Version, Status: 404, Complete: true, ReadAuthorized: true}
	if r.alter != nil {
		r.alter(&v)
	}
	return v
}

func (r *isolatedRegistry) Create(_ context.Context, m publication.Member, _ string, _ []byte) error {
	r.writes = append(r.writes, key(m))
	return errors.New("unexpected write")
}

// Both interruptions look identical to the first publisher. Only the
// registry's independent contents differ. Each retry gets a new adapter.
func TestRecoverPartialGroup(t *testing.T) {
	if _, err := exec.LookPath("npm"); err != nil {
		t.Skip("native npm required for the archive round trip")
	}
	for _, fault := range []string{"before", "after"} {
		t.Run(fault, func(t *testing.T) {
			temp := t.TempDir()
			t.Setenv("TMPDIR", temp)
			f := fixture(t, fault)
			approval := func() []Package {
				packages := []Package{approved(t, "payments-api", "3.0.0"), approved(t, "orders-api", "1.8.3")}
				for i := range packages {
					d := &packages[i].Delivery
					d.Approved.Registry, d.Proposed.Registry = f.URL, f.URL
				}
				return packages
			}
			group := approval()
			p, o := key(group[0].Delivery.Approved), key(group[1].Delivery.Approved)
			first := &loopback{server: f.Server}
			partial, err := Publish(t.Context(), first, group)
			if err == nil || len(partial) != 2 || !partial[0].Uploaded || !partial[0].Verified ||
				!partial[1].Attempted || partial[1].Uploaded || partial[1].Verified || partial[1].Status != "unresolved" ||
				!slices.Equal(first.reads, []string{p, p, o, o}) {
				t.Fatalf("first delivery: %+v, %v, %v", partial, err, first.reads)
			}
			if (f.inspect(t, []string{p, o}, o) != nil) != (fault == "after") {
				t.Fatal("wrong simulated registry state")
			}
			checkStored(t, f.inspect(t, nil, p), group[0])
			// Throw away the clients, plans and reports. Preserve only the
			// registry and rebuild both approved packages on each retry.
			for attempt := 1; attempt <= 2; attempt++ {
				reg := &loopback{server: f.Server}
				retry := approval()
				got, err := Publish(t.Context(), reg, retry)
				var writes []string
				reads := []string{p, o}
				if attempt == 1 && fault == "before" {
					writes = []string{o}
					reads = append(reads, o)
				}
				if err != nil || len(got) != 2 || !got[0].Verified || !got[1].Verified || got[0].Attempted ||
					got[1].Uploaded != (len(writes) == 1) || !slices.Equal(reg.reads, reads) {
					t.Fatalf("retry %d: %+v, %v, %v", attempt, got, err, reg.reads)
				}
				checkStored(t, f.inspect(t, writes, o), group[1])
			}
			if entries, err := os.ReadDir(temp); err != nil || len(entries) != 0 {
				t.Fatalf("staging left behind: %v, %v", entries, err)
			}
		})
	}
}

func checkStored(t *testing.T, archive []byte, want Package) {
	t.Helper()
	files, err := Decode(archive, archiveIntegrity(archive))
	if err != nil || len(files) != 7 {
		t.Fatalf("unexpected archive: %v, %v", files, err)
	}
	for name, file := range want.Payload.Files {
		if files[name] != file.Data {
			t.Errorf("unexpected %q", name)
		}
	}
	var doc struct {
		Contract, Version, Integrity, FormatVersion string
		Source                                      struct{ Repository, Commit, ReleaseID string }
	}
	d := want.Delivery
	if json.Unmarshal([]byte(files["contractual.json"]), &doc) != nil || doc.FormatVersion != "0.1.0" ||
		doc.Contract != want.Payload.Name || doc.Version != want.Payload.Version || doc.Integrity != d.Approved.Digest ||
		doc.Source.Repository != d.Approved.Producer || doc.Source.Commit != d.Commit || doc.Source.ReleaseID != d.ReleaseID {
		t.Fatalf("unexpected provenance: %+v", doc)
	}
}

func TestRefuseUntrustedEvidence(t *testing.T) {
	p := approved(t, "payments-api", "3.0.0")
	// A previously saved positive absence observation must be ignored.
	p.Delivery.Exact = publication.Observation{Status: 404, Complete: true, ReadAuthorized: true}
	for name, change := range map[string]func(*Download){
		"hidden denial":         func(v *Download) { v.ReadAuthorized = false },
		"denied":                func(v *Download) { v.Status = 403 },
		"interrupted":           func(v *Download) { v.Complete = false },
		"wrong endpoint":        func(v *Download) { v.Registry = "https://registry-b.example.invalid" },
		"wrong version":         func(v *Download) { v.Version = "3.1.0" },
		"contradictory absence": func(v *Download) { v.Archive = []byte("data") },
		"corrupt archive":       func(v *Download) { v.Status = 200; v.Archive = []byte("data") },
	} {
		t.Run(name, func(t *testing.T) {
			reg := &isolatedRegistry{alter: change}
			receipts, err := Publish(t.Context(), reg, []Package{p})
			if err == nil || len(receipts) != 1 || receipts[0].Attempted || receipts[0].Verified || len(reg.reads) != 1 || len(reg.writes) != 0 {
				t.Fatalf("unsafe delivery: %+v, %v", receipts, err)
			}
		})
	}
}

func TestGroupValidationBeforeIO(t *testing.T) {
	for name, change := range map[string]func(*Package){
		"private":         func(p *Package) { p.Delivery.Private = true },
		"stale tag":       func(p *Package) { p.Delivery.TagCommit = strings.Repeat("b", 40) },
		"missing tag":     func(p *Package) { p.Delivery.TagCommit = "" },
		"modified source": func(p *Package) { delete(p.Payload.Files, "docs/usage.md") },
		"redirect":        func(p *Package) { p.Delivery.Proposed.Registry = "https://registry-b.example.invalid" },
		"wrong approval":  func(p *Package) { p.Delivery.ReleaseID = "bbbbbbb-brave-silver-ocean" },
	} {
		t.Run(name, func(t *testing.T) {
			reg := new(isolatedRegistry)
			group := []Package{approved(t, "payments-api", "3.0.0"), approved(t, "orders-api", "1.8.3")}
			change(&group[1])
			if _, err := Publish(t.Context(), reg, group); err == nil || len(reg.reads)+len(reg.writes) != 0 {
				t.Fatal("started delivery with invalid approval")
			}
		})
	}
}

func TestMissingNpmAndNoWritePermission(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	p := approved(t, "payments-api", "3.0.0")
	for _, tc := range []struct {
		write  bool
		status string
	}{{false, "pending"}, {true, "npm-unavailable"}} {
		reg := new(isolatedRegistry)
		p.Delivery.WriteGranted = tc.write
		receipts, err := Publish(t.Context(), reg, []Package{p})
		if err == nil || len(receipts) != 1 || receipts[0].Status != tc.status || receipts[0].Attempted || len(reg.writes) != 0 {
			t.Fatalf("unsafe publish with missing prerequisites: %+v, %v", receipts, err)
		}
	}
}

func TestPublishAndInspectAgree(t *testing.T) {
	makeOpenAPI := func(t *testing.T, data string) Package {
		t.Helper()
		p := approved(t, "payments-api", "3.0.0")
		p.Payload.Type, p.Payload.Entrypoint = "openapi", "openapi.yaml"
		p.Payload.Files = map[string]artifacts.File{"openapi.yaml": {Role: "entrypoint", Data: data}}
		return p
	}
	const api = "openapi: 3.1.0\ninfo: {title: Payments, version: 3.0.0}\npaths: {}\n"
	for name, tc := range map[string]struct {
		api      string
		producer string
		valid    bool
	}{
		"verified":                {"", "acme/contracts", true},
		"unbound producer":        {"", "acme", false},
		"URL producer":            {"", "https://github.com/acme/contracts", false},
		"invalid path":            {"", "../acme/contracts", false},
		"invalid OpenAPI version": {"openapi: 2.0.0\ninfo: {}", "acme/contracts", false},
		"missing info":            {"openapi: 3.1.0\npaths: {}", "acme/contracts", false},
		"schema as API":           {"false", "acme/contracts", false},
	} {
		t.Run(name, func(t *testing.T) {
			data := tc.api
			if data == "" {
				data = api
			}
			p := makeOpenAPI(t, data)
			sum, err := artifacts.ReviewedDigest(p.Payload)
			if err != nil {
				t.Fatal(err)
			}
			p.Delivery.Approved.Digest = sum
			p.Delivery.Approved.Producer = tc.producer
			p.Delivery.Proposed = p.Delivery.Approved
			p.Delivery.WriteGranted = false
			reg := new(isolatedRegistry)
			got, err := Publish(t.Context(), reg, []Package{p})
			if tc.valid {
				if len(got) != 1 || got[0].Status != "pending" || len(reg.reads) != 1 || len(reg.writes) != 0 {
					t.Fatalf("expected read-only plan: %+v, %v", got, err)
				}
			} else if err == nil || len(reg.reads)+len(reg.writes) != 0 {
				t.Fatalf("invalid archive reached registry: %+v", got)
			}
		})
	}
}
