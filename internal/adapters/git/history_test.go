// SPDX-License-Identifier: Apache-2.0

package git

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/contractual-dev/contractual/internal/releases"
)

func TestReleaseHistory(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	run("init", "-q", "-b", "main", "--template=")
	run("config", "user.name", "Acme")
	run("config", "user.email", "review@example.invalid")
	run("config", "commit.gpgSign", "false")
	run("commit", "-q", "--allow-empty", "-m", "Initial project")
	const producer = "acme/contracts"
	if records, err := ReleaseHistory(t.Context(), dir, run("rev-parse", "HEAD"), producer); err != nil || len(records) != 0 {
		t.Fatalf("unexpected initial history: %+v, %v", records, err)
	}

	path := filepath.Join(dir, ".contractual", "release.json")
	if err := os.Mkdir(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	propose := func(name string) string {
		t.Helper()
		data := `{"producer":"acme/contracts","words":"brave-silver-ocean","contracts":[{"name":"` + name + `","version":"1.0.0"}]}`
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		run("add", ".contractual/release.json")
		run("commit", "-qm", name)
		return run("rev-parse", "HEAD")
	}
	first := propose("payments")
	run("switch", "-qc", "proposal")
	propose("orders")
	run("switch", "-q", "main")
	run("merge", "-q", "--no-ff", "-m", "Approve Orders", "proposal")
	second := run("rev-parse", "HEAD")
	run("commit", "-q", "--allow-empty", "-m", "Unrelated work")
	tip := run("rev-parse", "main")
	run("switch", "-qc", "draft")
	propose("inventory")

	// The checked-out branch contains a plausible new proposal. Only the
	// first-parent introductions at the supplied main tip count.
	before := run("show-ref", "--head")
	records, err := ReleaseHistory(t.Context(), dir, tip, producer)
	if err != nil || len(records) != 2 || records[0].Commit != second || records[1].Commit != first {
		t.Fatalf("wrong approvals: %+v, %v", records, err)
	}
	if got, ok := releases.Latest(records, "payments"); !ok || got.Commit != first {
		t.Fatalf("unrelated approval replaced Payments: %+v", got)
	}
	if run("show-ref", "--head") != before || run("status", "--porcelain") != "" {
		t.Fatal("history inspection modified checkout or refs")
	}
	if _, err := ReleaseHistory(t.Context(), dir, "HEAD", producer); err == nil {
		t.Fatal("accepted a mutable ref as the trusted commit")
	}

	shallow := t.TempDir()
	run("clone", "-q", "--no-local", "--branch", "main", "--depth", "1", dir, shallow)
	partial, err := ReleaseHistory(t.Context(), shallow, tip, producer)
	if !errors.Is(err, ErrShallowHistory) || len(partial) != 0 {
		t.Fatalf("shallow clone appeared complete: %+v, %v", partial, err)
	}
}

func TestLocalEnvRemovesRegistryCredentials(t *testing.T) {
	cmd := exec.Command("git")
	cmd.Env = []string{"NODE_AUTH_TOKEN=secret", "GH_TOKEN=secret", "NPM_TOKEN=secret", "GITHUB_TOKEN=secret", "HOME=/example"}
	if got := strings.Join(LocalEnv(cmd), "\n"); strings.Contains(got, "secret") || !strings.Contains(got, "HOME=/example") {
		t.Fatal("unsafe local Git environment")
	}
}
