// SPDX-License-Identifier: Apache-2.0

package npmconsumer

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

func TestDefaultTagRequiresAnExactProviderCapability(t *testing.T) {
	const name = "@team/orders-api"
	for _, tc := range []struct {
		label  string
		status int
		body   string
		allow  bool
	}{
		{"exact", 200, "contractual-monotonic-latest/v1\n%s\n@team/orders-api\n", true},
		{"unsupported", 404, "", false},
		{"denied", 403, "", false},
		{"unexpected-success", 204, "", false},
		{"moved", 302, "", false},
		{"legacy", 200, "contractual-monotonic-latest/v0\n%s\n@team/orders-api\n", false},
		{"different-package", 200, "contractual-monotonic-latest/v1\n%s\n@team/payments-api\n", false},
		{"different-registry", 200, "contractual-monotonic-latest/v1\nhttps://example.org/\n@team/orders-api\n", false},
		{"different-route", 200, "contractual-monotonic-latest/v1\n%sother/\n@team/orders-api\n", false},
		{"malformed", 200, "contractual-monotonic-latest/v1\n%s\n@team/orders-api\nextra", false},
		{"oversized", 200, strings.Repeat("x", 4097), false},
	} {
		t.Run(tc.label, func(t *testing.T) {
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				if r.Method != http.MethodGet || r.URL.Path != "/repo/-/contractual/v1/latest/"+name ||
					r.Header.Get("Authorization") != "Bearer test-fixture" || r.Header.Get("Cache-Control") != "no-cache" {
					t.Error("wrong identity, method or location")
				}
				if tc.status == 302 {
					w.Header().Set("Location", "/other")
				}
				w.WriteHeader(tc.status)
				fmt.Fprint(w, strings.ReplaceAll(tc.body, "%s", "http://"+r.Host+"/repo/"))
			}))
			defer server.Close()
			base, _ := url.Parse(server.URL + "/repo/")
			c := &Client{base: base, token: "test-fixture"}
			if err := c.RequireChannel(t.Context(), name, "latest"); (err == nil) != tc.allow {
				t.Fatalf("allow=%t, got %v", tc.allow, err)
			}
			for _, tag := range []string{"beta", "contractual-1.0.0"} {
				if err := c.RequireChannel(t.Context(), name, tag); err != nil {
					t.Error(err)
				}
			}
			if requests.Load() != 1 {
				t.Fatalf("got %d requests, expected exactly one", requests.Load())
			}
		})
	}
}

func TestStableReadbackRequiresPublishedDefaultAtOrAboveTarget(t *testing.T) {
	const name = "@team/orders-api"
	for _, tc := range []struct {
		label, target, latest, record string
		ok                            bool
	}{
		{"same", "3.1.0", "3.1.0", `{"name":"@team/orders-api","version":"3.1.0"}`, true},
		{"advanced", "3.1.0", "3.10.0", `{"name":"@team/orders-api","version":"3.10.0"}`, true},
		{"stale tag after upload", "3.1.0", "3.0.0", `{"name":"@team/orders-api","version":"3.0.0"}`, false},
		{"missing tag", "3.1.0", "", "", false},
		{"dangling default", "3.1.0", "3.2.0", "", false},
		{"wrong package", "3.1.0", "3.1.0", `{"name":"@team/other","version":"3.1.0"}`, false},
		{"mismatch", "3.1.0", "3.2.0", `{"name":"@team/orders-api","version":"3.1.0"}`, false},
		{"prerelease default", "3.1.0", "4.0.0-beta.1", `{"name":"@team/orders-api","version":"4.0.0-beta.1"}`, false},
		{"independent beta", "4.0.0-beta.1", "3.1.0", `{"name":"@team/orders-api","version":"3.1.0"}`, true},
	} {
		t.Run(tc.label, func(t *testing.T) {
			if err := verifyStableDefault(name, tc.target, tc.latest, []byte(tc.record)); (err == nil) != tc.ok {
				t.Fatalf("expected success=%v, got %v", tc.ok, err)
			}
		})
	}
}
