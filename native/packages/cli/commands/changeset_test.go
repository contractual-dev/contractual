// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/contractual-dev/contractual/native/packages/changesets"
	"github.com/contractual-dev/contractual/native/packages/types"
)

func TestWriteChangesetConcurrent(t *testing.T) {
	dir := t.TempDir()
	existingPath := filepath.Join(dir, "existing.md")
	existingContent := "---\norder: patch\n---\n\nExisting change\n"
	if err := os.WriteFile(existingPath, []byte(existingContent), 0644); err != nil {
		t.Fatal(err)
	}

	content := "---\norder: major\n---\n\nRemoved field\n"
	const writers = 16
	t.Run("concurrent writes", func(t *testing.T) {
		for i := range writers {
			t.Run(fmt.Sprint(i), func(t *testing.T) {
				t.Parallel()
				if _, err := writeChangeset(dir, content); err != nil {
					t.Fatal(err)
				}
			})
		}
	})

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != writers+1 {
		t.Fatalf("got %d files, want %d", len(entries), writers+1)
	}

	parsed, err := changesets.ReadChangesets(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed) != writers+1 {
		t.Fatalf("got %d changesets, want %d", len(parsed), writers+1)
	}
	for _, entry := range parsed {
		want := types.BumpMajor
		if entry.Filename == "existing.md" {
			want = types.BumpPatch
		}
		if entry.Bumps["order"] != want {
			t.Errorf("%s: got %s, want %s", entry.Filename, entry.Bumps["order"], want)
		}
	}
	got, err := os.ReadFile(existingPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != existingContent {
		t.Fatal("existing changeset was modified")
	}
}
