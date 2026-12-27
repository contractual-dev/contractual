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
