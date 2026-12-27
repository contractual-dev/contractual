// SPDX-License-Identifier: Apache-2.0

package npmconsumer

import (
	"net/url"
	"testing"
)

func TestRejectUntrustedArchiveRoutes(t *testing.T) {
	base, _ := url.Parse("https://registry.invalid/protected/")
	client := &Client{base: base, token: "fixture"}
	for _, address := range []string{
		"https://outside.invalid/protected/foo.tgz",
		"https://registry.invalid/public/file.tgz",
		"https://registry.invalid/protected/%2e%2e/other",
		"https://registry.invalid/protected/%252e%252e/other",
		"https://user@registry.invalid/protected/path",
		"https://registry.invalid/protected/path?token=bad",
		"http://registry.invalid/protected/foo.tgz",
	} {
		_, err := client.get(t.Context(), address, 1024)
		if err == nil || err.Error() != "archive is outside the configured npm registry" {
			t.Errorf("unexpected result for %q: %v", address, err)
		}
	}
}
