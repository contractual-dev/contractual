// SPDX-License-Identifier: Apache-2.0

package npmconsumer

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/contractual-dev/contractual/internal/registry"
)

type githubWire func(*http.Request) (*http.Response, error)

func (f githubWire) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestGitHubSignedArchive(t *testing.T) {
	var encoded bytes.Buffer
	gz := gzip.NewWriter(&encoded)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: "package/schema.json", Size: 2, Mode: 0644}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte("{}")); err != nil {
		t.Fatal(err)
	}
	const manifest = `{"name":"@acme/payments-api","version":"3.0.0","contractual":{"contract":"payments-api"}}`
	if err := tw.WriteHeader(&tar.Header{Name: "package/package.json", Size: int64(len(manifest)), Mode: 0644}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte(manifest)); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	sum := sha512.Sum512(encoded.Bytes())
	hash := "sha512-" + base64.StdEncoding.EncodeToString(sum[:])
	base, _ := url.Parse("https://npm.pkg.github.com/")
	c := &Client{base: base, token: "credential"}
	const name = "@acme/payments-api"
	const version = "3.0.0"
	const signed = "https://pkg-npm.githubusercontent.com/blob/archive?sig=secret"
	tarball := base.String() + "download/" + name + "/" + version + "/" + strings.Repeat("a", 40)
	prev := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = prev })
	for _, mode := range []string{"valid", "tampered", "error", "metadata-redirect", "wrong-package", "denied-archive", "denied-object"} {
		calls := 0
		http.DefaultTransport = githubWire(func(r *http.Request) (*http.Response, error) {
			calls++
			reply := func(code int, data []byte) *http.Response {
				return &http.Response{StatusCode: code, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(data))}
			}
			switch r.URL.String() {
			case "https://npm.pkg.github.com/@acme%2fpayments-api":
				if mode == "metadata-redirect" {
					redirect := reply(302, nil)
					redirect.Header.Set("Location", signed)
					return redirect, nil
				}
				archive := tarball
				if mode == "wrong-package" {
					archive = strings.Replace(archive, "payments-api", "other", 1)
				}
				body, _ := json.Marshal(map[string]any{"name": name, "versions": map[string]any{version: map[string]any{"name": name, "version": version, "dist": map[string]any{"tarball": archive, "integrity": hash}}}})
				return reply(200, body), nil
			case tarball:
				if r.Header.Get("Authorization") != "Bearer credential" {
					t.Fatal("missing registry token")
				}
				if mode == "denied-archive" {
					return reply(http.StatusUnauthorized, []byte("secret")), nil
				}
				redirect := reply(302, nil)
				redirect.Header.Set("Location", signed)
				return redirect, nil
			case signed:
				if len(r.Header) != 0 {
					t.Fatal("inherited registry headers")
				}
				if mode == "denied-object" {
					return reply(http.StatusForbidden, []byte("secret")), nil
				}
				if mode == "error" {
					return nil, errors.New("secret")
				}
				if mode == "tampered" {
					return reply(200, []byte("other")), nil
				}
				return reply(200, encoded.Bytes()), nil
			default:
				t.Fatal("unexpected request")
				return nil, nil
			}
		})
		got, err := c.Fetch(t.Context(), registry.Request{Name: name, Selector: version})
		if strings.HasPrefix(mode, "denied-") && !errors.Is(err, ErrDenied) {
			t.Errorf("%s: expected a permission failure, got %v", mode, err)
		}
		if mode == "valid" {
			if err != nil || calls != 3 || got.Files["schema.json"] != "{}" || got.Manifest != manifest {
				t.Fatalf("read failed: %v", err)
			}
		} else if err == nil || strings.Contains(err.Error(), "secret") || (mode == "metadata-redirect" || mode == "wrong-package") && calls != 1 {
			t.Fatal("accepted an untrusted archive or disclosed a URL")
		}
	}
}
