// SPDX-License-Identifier: Apache-2.0

package version_test

import (
	"os"
	"strings"
	"testing"

	"github.com/contractual-dev/contractual/native/version"
)

func TestCurrentVersion(t *testing.T) {
	if got := version.Current("v1.2.3"); got != "1.2.3" {
		t.Fatalf("injected version: %q", got)
	}
	manifest, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatal(err)
	}
	if got := version.Current(""); got != strings.TrimSpace(string(manifest)) {
		t.Fatalf("development version: %q", got)
	}
}
