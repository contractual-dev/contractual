// SPDX-License-Identifier: Apache-2.0

package cli_test

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetupGitSources(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "empty"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, key := range []string{"CI", "CONTINUOUS_INTEGRATION", "GITHUB_ACTIONS", "GITLAB_CI", "CIRCLECI"} {
		t.Setenv(key, "")
	}
	dir := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		data, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, data)
		}
		return string(data)
	}
	commit := func() {
		t.Helper()
		git("add", ".")
		git("-c", "user.name=Fixture", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "-qm", "fixture")
	}
	git("init", "-qb", "main", "--template=")
	const api = "openapi: 3.1.0\ninfo: {title: Payments, version: 1.0.0}\npaths: {}\n"
	const ignored = "generated/secret.openapi.yaml"
	fixtureFile(t, dir, "api.yaml", api)
	fixtureFile(t, dir, "other/api.yaml", "settings: {port: 8080}\n")
	fixtureFile(t, dir, "generated/tracked.openapi.yaml", api)
	fixtureFile(t, dir, "specs/Billing-v2.yml", api)
	commit()
	fixtureFile(t, dir, ".gitignore", "generated/\n")
	fixtureFile(t, dir, ignored, api+"components: {schemas: {Money: {type: integer}}}\n")
	fixtureFile(t, dir, "specs/.gitignore", "*.schema.json\n!keep.schema.json\n")
	fixtureFile(t, dir, "specs/private.schema.json", "{}")
	fixtureFile(t, dir, "specs/keep.schema.json", "{}")
	commit()
	worktree := filepath.Join(t.TempDir(), "checkout")
	git("worktree", "add", "-q", "--detach", worktree)
	fixtureFile(t, worktree, ignored, api)
	fixtureFile(t, worktree, "specs/private.schema.json", "{}")
	discover := func(t *testing.T, root string) string {
		return setupRun(t, root, "", 0, "project", "init", "--dry-run", "--format", "json")
	}
	t.Run("discovery", func(t *testing.T) {
		for _, root := range []string{dir, worktree} {
			result := discover(t, root)
			for _, path := range []string{"api.yaml", "generated/tracked.openapi.yaml", "specs/keep.schema.json"} {
				if !strings.Contains(result, `"path":"`+path+`"`) {
					t.Errorf("missing %s in %s", path, result)
				}
			}
			for _, path := range []string{ignored, "other/api.yaml", "specs/private.schema.json"} {
				if strings.Contains(result, path) {
					t.Errorf("unexpected %s in %s", path, result)
				}
			}
			setupRun(t, root, "cancel\n", 0, "init")
			noWorkspace(t, root)
		}
	})
	register := func(t *testing.T, root, path string, code int, flags ...string) string {
		t.Helper()
		args := []string{"contract", "add", "--name", "payments", "--path", path, "--initial-version", "1.0.0", "--yes"}
		return setupRun(t, root, "", code, append(args, flags...)...)
	}
	t.Run("ignored entrypoint", func(t *testing.T) {
		for _, path := range []string{ignored, "specs/private.schema.json"} {
			for _, flags := range [][]string{{"--dry-run"}, {}} {
				got := register(t, worktree, path, 1, flags...)
				if !strings.Contains(got, path) || !strings.Contains(got, "Git") {
					t.Fatalf("missing Git guidance for %s: %s", path, got)
				}
				noWorkspace(t, worktree)
			}
		}
	})
	t.Run("ignored registration metadata", func(t *testing.T) {
		fixtureFile(t, worktree, ".gitignore", "generated/\n.contractual/\n")
		got := register(t, worktree, "api.yaml", 1)
		if !strings.Contains(got, ".contractual/") || !strings.Contains(got, "Git") {
			t.Fatalf("missing metadata guidance: %s", got)
		}
		noWorkspace(t, worktree)
	})
	t.Run("ignored managed reference", func(t *testing.T) {
		const prefix = ".contractual/contracts/payments/"
		fixtureFile(t, worktree, ".gitignore", "generated/\n"+prefix+"generated/\n")
		fixtureFile(t, worktree, prefix+"openapi.yaml", api+"components: {schemas: {Price: {$ref: generated/Price.yaml}}}\n")
		fixtureFile(t, worktree, prefix+"generated/Price.yaml", "type: number\n")
		got := setupRun(t, worktree, "", 1, "contract", "add", "--name", "payments", "--initial-version", "1.0.0", "--yes")
		if !strings.Contains(got, "generated/Price.yaml") || !strings.Contains(got, "Git") {
			t.Fatalf("missing reference guidance: %s", got)
		}
	})
	fixtureFile(t, dir, "api.yaml", api+"components: {schemas: {Payment: {$ref: parts/Payment.yaml}}}\n")
	fixtureFile(t, dir, "parts/Payment.yaml", "properties: {price: {$ref: '../generated/secret.openapi.yaml#/components/schemas/Money'}}\n")
	t.Run("ignored transitive reference", func(t *testing.T) {
		preview := discover(t, dir)
		if !strings.Contains(preview, `"problem"`) || !strings.Contains(preview, ignored) {
			t.Errorf("missing reference diagnostic: %s", preview)
		}
		got := register(t, dir, "api.yaml", 1)
		if !strings.Contains(got, ignored) || !strings.Contains(got, "Git") {
			t.Fatalf("missing Git guidance: %s", got)
		}
		noWorkspace(t, dir)
	})
	t.Run("clean clone", func(t *testing.T) {
		git("add", "-f", "--", ignored)
		register(t, dir, "specs/Billing-v2.yml", 0, "--dry-run")
		register(t, dir, "api.yaml", 0, "--dry-run")
		noWorkspace(t, dir)
		register(t, dir, "api.yaml", 0)
		commit()
		clone := filepath.Join(t.TempDir(), "clean")
		git("clone", "-q", "--no-local", dir, clone)
		for _, args := range [][]string{{"project", "status"}, {"contract", "context", "payments"}, {"changeset", "plan"}} {
			got := setupRun(t, clone, "", 0, append(args, "--format", "json")...)
			if !strings.Contains(got, "payments") {
				t.Errorf("%v did not find payments: %s", args, got)
			}
		}
	})
}
