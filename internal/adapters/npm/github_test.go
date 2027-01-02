// SPDX-License-Identifier: Apache-2.0

package npm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"testing"

	"github.com/contractual-dev/contractual/internal/artifacts"
	"github.com/contractual-dev/contractual/internal/publication"
)

type githubHTTP func(*http.Request) (*http.Response, error)

func (f githubHTTP) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }
func ghReply(code int, body []byte) *http.Response {
	return &http.Response{StatusCode: code, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(body))}
}
func ghApproved(t *testing.T, version string) Package {
	p := approved(t, "payments-api", version)
	p.Payload.Metadata = strings.TrimSuffix(p.Payload.Metadata, "}") + `,"repository":{"type":"git","url":"git+https://github.com/acme/contracts.git"}}`
	sum, err := artifacts.ReviewedDigest(p.Payload)
	if err != nil {
		t.Fatal(err)
	}
	p.Delivery.Approved.Digest = sum
	p.Delivery.Approved.Registry = githubRegistry
	p.Delivery.Proposed = p.Delivery.Approved
	return p
}
func ghClient(t *testing.T, m publication.Member, initial string, run githubHTTP) *githubPackages {
	t.Helper()
	reg, err := NewGitHubPackages(m.Producer, "workflow-sentinel", []publication.Member{m}, initial)
	if err != nil {
		t.Fatal(err)
	}
	c := reg.(*githubPackages)
	c.client.Transport = githubHTTP(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Authorization") != "Bearer workflow-sentinel" || !strings.Contains(r.Header.Get("Cache-Control"), "no-cache") {
			t.Fatal("expected scoped, uncached request")
		}
		return run(r)
	})
	return c
}

func TestGitHubInitialPublishAndReplay(t *testing.T) {
	if _, err := exec.LookPath("npm"); err != nil {
		t.Skip("native npm required")
	}
	for _, lost := range []bool{false, true} {
		p := ghApproved(t, "3.0.0")
		m := p.Delivery.Approved
		var puts, gets int
		var metadata, archive []byte
		const endpoint = "https://npm.pkg.github.com/@acme%2fpayments-api"
		download := "https://npm.pkg.github.com/download/%40acme%2Fpayments-api/3.0.0/" + strings.Repeat("b", 40)
		transport := func(r *http.Request) (*http.Response, error) {
			switch r.Method + " " + r.URL.String() {
			case "GET https://api.github.com/repos/acme/contracts":
				return ghReply(200, []byte(`{"full_name":"acme/contracts","private":true}`)), nil
			case "GET " + endpoint:
				if archive == nil {
					return ghReply(404, nil), nil
				}
				return ghReply(200, metadata), nil
			case "PUT " + endpoint:
				puts++
				if r.Header.Get("If-None-Match") != "*" || r.Header.Get("Content-Type") != "application/json" {
					t.Fatal("not a create-only upload")
				}
				var doc struct {
					Name, Access string
					Tags         map[string]string `json:"dist-tags"`
					Versions     map[string]map[string]any
					Attachments  map[string]struct {
						Data   []byte
						Length int
					} `json:"_attachments"`
				}
				defer r.Body.Close()
				if json.NewDecoder(r.Body).Decode(&doc) != nil || doc.Name != m.Package || doc.Access != "restricted" ||
					len(doc.Tags) != 1 || doc.Tags["contractual-3.0.0"] != m.Version || len(doc.Versions) != 1 || len(doc.Attachments) != 1 {
					t.Fatal("invalid npm upload envelope")
				}
				a := doc.Attachments["@acme/payments-api-3.0.0.tgz"]
				archive = a.Data
				if len(archive) == 0 || a.Length != len(archive) {
					t.Fatal("invalid npm attachment")
				}
				version := doc.Versions[m.Version]
				dist := version["dist"].(map[string]any)
				if version["repository"].(map[string]any)["url"] != "git+https://github.com/acme/contracts.git" {
					t.Fatal("repository link lost")
				}
				if dist["integrity"] != archiveIntegrity(archive) || version["contractual"] == nil {
					t.Fatal("missing checksum or marker")
				}
				dist["tarball"] = download
				metadata, _ = json.Marshal(map[string]any{"name": m.Package, "versions": doc.Versions, "dist-tags": doc.Tags})
				if lost {
					return nil, errors.New("lost acknowledgement")
				}
				return ghReply(201, nil), nil
			case "GET " + download:
				gets++
				return ghReply(200, archive), nil
			default:
				t.Fatalf("unexpected %s %s", r.Method, r.URL)
				return nil, nil
			}
		}
		run := func(p Package, grant string) Receipt {
			t.Helper()
			reg := ghClient(t, p.Delivery.Approved, grant, transport)
			results, err := Publish(t.Context(), reg, []Package{p})
			if err != nil || len(results) != 1 || !results[0].Verified {
				t.Fatalf("lost=%t, got %+v %v", lost, results, err)
			}
			e := GitHubDiagnostics(reg, p.Delivery.Approved)
			want := GitHubEvidence{MetadataStatus: 200, ArchiveStatus: 200, IntegrityAvailable: true}
			if grant != "" {
				want.RepositoryStatus = 200
				if !lost {
					want.UploadStatus = 201
				}
			}
			if e != want {
				t.Fatalf("diagnostics %+v, want %+v", e, want)
			}
			return results[0]
		}
		first := run(p, key(m))
		replay := run(p, "")
		if !first.Attempted || first.Uploaded == lost || replay.Attempted || replay.Uploaded || gets != 2 || puts != 1 {
			t.Fatalf("first=%+v replay=%+v gets=%d puts=%d", first, replay, gets, puts)
		}
		next := ghApproved(t, "3.1.0").Delivery.Approved
		c := ghClient(t, next, "", transport)
		if r := c.Read(t.Context(), next); r.Status != 404 || !r.ReadAuthorized || !r.Complete {
			t.Fatal("verified prior contract must permit another version")
		}
		next.Contract = "unrelated"
		c = ghClient(t, next, "", transport)
		if r := c.Read(t.Context(), next); r.ReadAuthorized || r.Complete {
			t.Fatal("different contract cannot adopt an existing package")
		}
		archive[0] ^= 1
		reg := ghClient(t, m, "", transport)
		results, err := Publish(t.Context(), reg, []Package{p})
		if err == nil || len(results) != 1 || results[0].Status != "integrity-failure" || puts != 1 {
			t.Fatal("modified archive must block delivery")
		}
	}
}

func TestGitHubRejectsUnapprovedRoutes(t *testing.T) {
	m := ghApproved(t, "3.0.0").Delivery.Approved
	for _, edit := range []func(*publication.Member){
		func(m *publication.Member) { m.Package = "@other/payments-api" },
		func(m *publication.Member) { m.Producer = "acme/other" },
		func(m *publication.Member) { m.Registry = "https://npm.pkg.github.com/other/" },
		func(m *publication.Member) { m.Registry = "https://npm.pkg.github.com@example.invalid/" },
		func(m *publication.Member) { m.Registry = "http://npm.pkg.github.com/" },
	} {
		other := m
		edit(&other)
		if _, err := NewGitHubPackages(m.Producer, "token", []publication.Member{other}, ""); err == nil {
			t.Fatalf("accepted %+v", other)
		}
	}
	if _, err := NewGitHubPackages(m.Producer, "token", []publication.Member{m}, "@acme/payments-api@2.4.0"); err == nil {
		t.Fatal("grant leaked across versions")
	}
	calls := 0
	c := ghClient(t, m, "", func(r *http.Request) (*http.Response, error) { calls++; return ghReply(404, nil), nil })
	if r := c.Read(t.Context(), m); r.ReadAuthorized || r.Complete || calls != 1 {
		t.Fatal("bare 404 became authority")
	}
	other := m
	other.Digest = strings.Repeat("0", 64)
	c.Read(t.Context(), other)
	if c.Create(t.Context(), other, "", nil) == nil || c.Create(t.Context(), m, "latest", nil) == nil || calls != 1 {
		t.Fatal("unreviewed dispatch")
	}
	for _, private := range []string{`{"full_name":"other/contracts","private":true}`, `{"full_name":"acme/contracts","private":false}`} {
		c := ghClient(t, m, key(m), func(r *http.Request) (*http.Response, error) {
			if r.URL.Host == "api.github.com" {
				return ghReply(200, []byte(private)), nil
			}
			return ghReply(404, nil), nil
		})
		if c.Read(context.Background(), m).ReadAuthorized {
			t.Fatal("unconfirmed private repository")
		}
	}
}

func TestGitHubArchiveTokenBoundary(t *testing.T) {
	m := ghApproved(t, "3.0.0").Delivery.Approved
	suffix := strings.Repeat("c", 40)
	good := githubRegistry + "download/@acme/payments-api/3.0.0/" + suffix
	for _, address := range []string{
		strings.Replace(good, "https:", "http:", 1), strings.Replace(good, "npm.pkg.github.com", "example.invalid", 1),
		strings.Replace(good, "payments-api", "other", 1), strings.Replace(good, "3.0.0", "2.0.0", 1),
		good + "?token=untrusted", good + "#fragment", good + "/../../other",
		strings.Replace(good, "@acme/", "%40acme%252F", 1), good,
	} {
		calls := 0
		reg := ghClient(t, m, "", func(r *http.Request) (*http.Response, error) {
			calls++
			if r.URL.String() == metadataURL(m) {
				b, _ := json.Marshal(map[string]any{"name": m.Package, "versions": map[string]any{m.Version: map[string]any{"name": m.Package, "version": m.Version, "dist": map[string]string{"tarball": address, "integrity": integrity(nil)}}}})
				return ghReply(200, b), nil
			}
			if r.URL.String() != good {
				t.Fatal("token sent to an unapproved endpoint")
			}
			redirect := ghReply(302, nil)
			redirect.Header.Set("Location", "https://example.invalid/")
			return redirect, nil
		})
		want := 1
		if address == good {
			want = 2
		}
		if r := reg.Read(t.Context(), m); r.Complete || r.ReadAuthorized || calls != want {
			t.Fatalf("unexpected authorization or requests for %s", address)
		}
	}
}
