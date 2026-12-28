// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestApplyEditsPreflightAndRollback(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	initial := []byte("1.0.0\n")
	if err := root.WriteFile("version", initial, 0644); err != nil {
		t.Fatal(err)
	}
	for _, last := range []Edit{
		{Path: "version", Before: []byte("stale"), After: []byte("new")},
		{Path: "missing/parent", After: []byte("unwritable")},
	} {
		edits := []Edit{{Path: "version", Before: initial, After: []byte("1.1.0\n")}, {Path: "changelog", After: []byte("release")}, last}
		if err := ApplyEdits(root, edits); err == nil {
			t.Fatal("expected edit to fail")
		}
		if version, err := root.ReadFile("version"); err != nil || string(version) != string(initial) {
			t.Fatalf("version changed after failure: %q, %v", version, err)
		}
		if _, err := root.Lstat("changelog"); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("unexpected changelog after failure: %v", err)
		}
	}
}

func TestMoveOutRejectsSymlinksAndMetadata(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, ".contractual", "contracts", "orders")
	if err := os.MkdirAll(base, 0755); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]string{"schema.json": "{}", "version.json": `{"version":"1.0.0"}`} {
		if err := os.WriteFile(filepath.Join(base, name), []byte(value), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(".contractual", filepath.Join(dir, "archive")); err != nil {
		t.Skipf("cannot create symlinks: %v", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	for _, dest := range []string{"archive/linked", ".git/config", ".contractual/hidden", "../outside", "/absolute", "."} {
		if err := MoveOut(root, "orders", dest); err == nil {
			t.Errorf("unexpected move to %s", dest)
		}
	}
	if _, err := root.Stat(".contractual/contracts/orders/version.json"); err != nil {
		t.Fatal(err)
	}
}
