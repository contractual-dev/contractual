// SPDX-License-Identifier: Apache-2.0

package npm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/contractual-dev/contractual/internal/registry"
)

const githubObjectHost = "pkg-npm.githubusercontent.com"

// GitHubArchive accepts a URL from registry metadata, never a lockfile URL.
// Only the exact package/version path can receive credentials. A signed URL
// is itself sensitive, so transport errors and response bodies never become
// diagnostics. Callers must still use Decode with the registry's SHA-512.
func GitHubArchive(ctx context.Context, transport http.RoundTripper, token, name, version, address string) (int, []byte) {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.Host != "npm.pkg.github.com" || u.User != nil || u.RawQuery != "" || u.ForceQuery || strings.Contains(address, "#") ||
		!registry.ValidateName(name) || !registry.Exact(version) {
		return 0, nil
	}
	id, ok := strings.CutPrefix(u.Path, "/download/"+name+"/"+version+"/")
	if !ok || !archiveID.MatchString(id) {
		return 0, nil
	}

	client := http.Client{Transport: transport, Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return 0, nil
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("Cache-Control", "no-cache, no-store")
	req.Header.Set("Accept-Encoding", "identity")
	res, err := client.Do(req)
	if err != nil {
		return 0, nil
	}
	if res.StatusCode == http.StatusFound {
		res.Body.Close()
		locations := res.Header.Values("Location")
		if len(locations) != 1 || !signedGitHubObject(locations[0]) {
			return http.StatusFound, nil
		}
		// A fresh request has neither the registry headers nor a Referer. This
		// client has no cookie jar and automatic redirects remain disabled.
		req, err = http.NewRequestWithContext(ctx, http.MethodGet, locations[0], nil)
		if err != nil {
			return 0, nil
		}
		res, err = client.Do(req)
		if err != nil {
			return 0, nil
		}
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return res.StatusCode, nil
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, MaxArchiveBytes+1))
	if err != nil || len(data) > MaxArchiveBytes {
		return 0, nil
	}
	return http.StatusOK, data
}

func signedGitHubObject(location string) bool {
	u, err := url.Parse(location)
	return err == nil && u.Scheme == "https" && u.Host == githubObjectHost && u.User == nil && u.RawQuery != "" &&
		len(u.Path) > 1 && path.Clean(u.Path) == u.Path && !strings.ContainsAny(u.Path, "\\%") && !strings.Contains(location, "#")
}

// GitHubManifest handles GitHub Packages omitting custom fields in version
// metadata. Only a missing marker may be recovered from the integrity-checked
// archive. Keep malformed, ambiguous or conflicting metadata for Inspect to
// reject, and require both identities to match before using the archive.
func GitHubManifest(metadata []byte, files map[string]string) string {
	original := string(metadata)
	if registry.Inspect(registry.Package{Manifest: original}).Status != "ordinary" {
		return original
	}
	var version, packed map[string]json.RawMessage
	archive := files["package.json"]
	if json.Unmarshal(metadata, &version) != nil || json.Unmarshal([]byte(archive), &packed) != nil {
		return original
	}
	for k := range version {
		if strings.EqualFold(k, "contractual") {
			return original
		}
	}
	for _, key := range []string{"name", "version"} {
		var a, b string
		if json.Unmarshal(version[key], &a) != nil || json.Unmarshal(packed[key], &b) != nil || a == "" || a != b {
			return original
		}
	}
	return archive
}
