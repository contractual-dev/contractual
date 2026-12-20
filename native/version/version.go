// SPDX-License-Identifier: Apache-2.0

// Package version provides the native CLI's reviewed release version.
package version

import (
	_ "embed"
	"runtime/debug"
	"strings"
)

//go:embed VERSION
var manifest string

// Current prefers the release build's injected version, then the Go module
// version for source installations, and finally the reviewed manifest for
// local and snapshot builds.
func Current(injected string) string {
	if injected != "" {
		return strings.TrimPrefix(injected, "v")
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return strings.TrimPrefix(info.Main.Version, "v")
	}
	return strings.TrimSpace(manifest)
}
