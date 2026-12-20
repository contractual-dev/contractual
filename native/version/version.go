// SPDX-License-Identifier: Apache-2.0

// Package version provides the native CLI's reviewed release version.
package version

import (
	_ "embed"
	"strings"
)

//go:embed VERSION
var manifest string

// Current prefers the release build's injected version. Source installations
// and ordinary builds use the reviewed manifest, even when Go embeds an
// untagged commit's pseudo-version in the executable's build metadata.
func Current(injected string) string {
	if injected != "" {
		return strings.TrimPrefix(injected, "v")
	}
	return strings.TrimSpace(manifest)
}
