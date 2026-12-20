// SPDX-License-Identifier: Apache-2.0

package main

// Only real native package operations are registered here. Package-specific
// bindings belong beside this transport, never in the shipping CLI.
func nativeOperations() map[string]operation {
	return map[string]operation{}
}
