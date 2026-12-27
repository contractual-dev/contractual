// SPDX-License-Identifier: Apache-2.0

package npm

import (
	"net/http"
	"strings"
	"testing"
)

func TestGitHubArchiveRedirectPolicy(t *testing.T) {
	m := ghApproved(t, "3.0.0").Delivery.Approved
	source := githubRegistry + "download/@acme%2fpayments-api/3.0.0/" + strings.Repeat("a", 40)
	dest := "https://" + githubObjectHost + "/blob/archive?sig=signed-token"
	for _, redirect := range []string{
		"http://" + githubObjectHost + "/blob?sig=test",
		"//" + githubObjectHost + "/blob?sig=test",
		"https://user@" + githubObjectHost + "/blob?sig=test",
		"https://" + githubObjectHost + ":443/blob?sig=test",
		"https://" + githubObjectHost + ".example.invalid/blob?sig=test",
		"https://evil." + githubObjectHost + "/blob?sig=test",
		"https://" + githubObjectHost + "/blob",
		"https://" + githubObjectHost + "/blob/../private?sig=test",
		"https://" + githubObjectHost + "/blob?sig=test#fragment",
		dest,
	} {
		hops := 0
		transport := githubHTTP(func(req *http.Request) (*http.Response, error) {
			hops++
			switch hops {
			case 1:
				if req.URL.String() != source || req.Header.Get("Authorization") != "Bearer registry-only" {
					t.Fatal("wrong request target")
				}
			case 2:
				if req.URL.String() != dest || len(req.Header) != 0 || req.Method != "GET" {
					t.Fatal("unsafe redirect target or credential leak")
				}
			default:
				t.Fatal("followed more than one redirect")
			}
			res := ghReply(302, nil)
			res.Header.Set("Location", redirect)
			res.Header.Set("Set-Cookie", "token=sentinel")
			return res, nil
		})
		status, data := GitHubArchive(t.Context(), transport, "registry-only", m.Package, m.Version, source)
		if status == 200 || len(data) != 0 || (hops == 2) != (redirect == dest) {
			t.Fatal("unexpected redirect result")
		}
	}
}

func TestGitHubManifestOnlyRecoversMissingMarker(t *testing.T) {
	const archive = `{"name":"@acme/payments-api","version":"3.0.0","contractual":{"formatVersion":"0.1.0"}}`
	const ordinary = `{"name":"@acme/payments-api","version":"3.0.0"}`
	files := map[string]string{"package.json": archive}
	if GitHubManifest([]byte(ordinary), files) != archive {
		t.Fatal("missing GitHub marker")
	}
	for _, bad := range []string{
		"bad", "{}", strings.Replace(ordinary, "acme", "another", 1), strings.Replace(ordinary, "3.0.0", "2.0.0", 1),
		strings.TrimSuffix(ordinary, "}") + `,"contractual":null}`,
		strings.TrimSuffix(ordinary, "}") + `,"Contractual":{}}`,
		strings.TrimSuffix(ordinary, "}") + `,"contractual":{"formatVersion":"different"}}`,
		strings.TrimSuffix(ordinary, "}") + `,"version":"3.0.0"}`,
	} {
		if GitHubManifest([]byte(bad), files) != bad {
			t.Fatal("overwrote unrelated or conflicting manifest")
		}
	}
}
