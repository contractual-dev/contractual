// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/contractual-dev/contractual/packages/types"
)

func TestInitialIntentScope(t *testing.T) {
	intent := InitialIntent("orders-api", "1.8.2")
	if intent.Before != nil || intent.Path != ".contractual/changesets/initial-orders-api.md" || types.IsBumpType(Initial) {
		t.Fatalf("registration must be separate from regular version increments: %+v", intent)
	}
	files := fstest.MapFS{intent.Path: &fstest.MapFile{Data: intent.After}}
	pending, _, err := ReadPending(files)
	if err != nil || len(pending) != 1 || pending[0].Bumps["orders-api"] != Initial ||
		pending[0].Body != "Register orders-api at 1.8.2." {
		t.Fatalf("registration: %v %v", pending, err)
	}
	for _, invalid := range []string{
		"---\norders-api: initial\n---\n",
		"---\norders-api: initial\npayments: patch\n---\nSummary.",
		"---\nother: initial\n---\nSummary.",
	} {
		if _, err := ParsePending(intent.Path, []byte(invalid)); err == nil {
			t.Errorf("accepted invalid registration %q", invalid)
		}
	}
	if _, err := ParsePending(".contractual/changesets/other.md", intent.After); err == nil {
		t.Fatal("accepted an ordinary changeset as a registration")
	}
	if _, err := ParsePending(intent.Path, []byte(strings.ReplaceAll(string(intent.After), "\n", "\r\n"))); err != nil {
		t.Fatal(err)
	}
}
