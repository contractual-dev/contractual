// SPDX-License-Identifier: Apache-2.0

package changesets

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/contractual-dev/contractual/native/packages/types"
)

func managerFixture(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, SnapshotsDir), 0755); err != nil {
		t.Fatal(err)
	}
	spec := writeTestFile(t, "api.yml", "info:\n  version: 1.0.0\n")
	return dir, spec
}

func TestVersionRegistry(t *testing.T) {
	dir, spec := managerFixture(t)
	registry := filepath.Join(dir, VersionsFile)
	initial := `{
  "z": {
    "future": {"z": 1, "a": [true, null]},
    "released": "2026-01-01T00:00:00Z",
    "version": "1.0.0"
  },
  "a": {"unknown": "<keep>", "version": "2.0.0", "released": "previous-release", "future": {"z": 1, "a": [true, null]}}
}`
	if err := os.WriteFile(registry, []byte(initial), 0644); err != nil {
		t.Fatal(err)
	}
	manager, err := NewVersionManager(dir)
	if err != nil {
		t.Fatal(err)
	}
	bump, err := manager.Bump("z", types.BumpMinor, spec)
	if err != nil || bump != (BumpOperationResult{OldVersion: "1.0.0", NewVersion: "1.1.0"}) {
		t.Fatalf("bump=%v, err=%v", bump, err)
	}
	if version, ok := manager.GetVersion("z"); !ok || version != "1.1.0" {
		t.Fatalf("version=%q, present=%v", version, ok)
	}
	if snapshot, ok := manager.GetSnapshotPath("z"); !ok || snapshot != filepath.Join(dir, SnapshotsDir, "z.yml") || readTestFile(t, snapshot) != readTestFile(t, spec) {
		t.Fatalf("snapshot=%q, present=%v", snapshot, ok)
	}
	timestampRE := regexp.MustCompile(`[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}\.[0-9]{3}Z`)
	got := timestampRE.ReplaceAllString(readTestFile(t, registry), "<timestamp>")
	want := `{
  "z": {
    "version": "1.1.0",
    "released": "<timestamp>"
  },
  "a": {
    "unknown": "<keep>",
    "version": "2.0.0",
    "released": "previous-release",
    "future": {
      "z": 1,
      "a": [
        true,
        null
      ]
    }
  }
}`
	if got != want {
		t.Fatalf("registry=%s\nwant=%s", got, want)
	}

	if err := manager.SetVersion("new", "v3.0.0", spec); err != nil {
		t.Fatal(err)
	}
	if names := manager.ContractNames(); !reflect.DeepEqual(names, []string{"z", "a", "new"}) {
		t.Fatalf("contract names=%v", names)
	}
	before := readTestFile(t, registry)
	if _, err := manager.Bump("z", types.BumpPatch, filepath.Join(dir, "missing.yaml")); err == nil {
		t.Fatal("missing spec should fail")
	}
	if readTestFile(t, registry) != before {
		t.Fatal("failed bump modified registry")
	}
	if _, err := manager.Bump("../escape", types.BumpPatch, spec); err == nil {
		t.Fatal("unsafe name should fail")
	}

	pre := NewPreReleaseManager(dir)
	if err := pre.Enter("beta", manager); err != nil {
		t.Fatal(err)
	}
	tag, ok := pre.GetTag()
	if !ok || tag != "beta" || !pre.IsActive() || pre.GetState().InitialVersions["new"] != "v3.0.0" {
		t.Fatalf("state=%+v", pre.GetState())
	}
	wantPre := "{\n  \"tag\": \"beta\",\n  \"enteredAt\": \"<timestamp>\",\n  \"initialVersions\": {\n    \"z\": \"1.1.0\",\n    \"a\": \"2.0.0\",\n    \"new\": \"v3.0.0\"\n  }\n}"
	if state := timestampRE.ReplaceAllString(readTestFile(t, filepath.Join(dir, PreReleaseFile)), "<timestamp>"); state != wantPre {
		t.Fatalf("pre.json=%s\nwant=%s", state, wantPre)
	}
	if err := pre.Enter("beta", manager); err == nil || err.Error() != "Already in pre-release mode. Run 'pre exit' first." {
		t.Fatalf("duplicate enter err=%v", err)
	}
	if err := pre.Exit(); err != nil || pre.IsActive() || pre.GetState() != nil {
		t.Fatalf("exit err=%v, active=%v", err, pre.IsActive())
	}
	if err := pre.Exit(); err == nil || err.Error() != "Not in pre-release mode." {
		t.Fatalf("duplicate exit err=%v", err)
	}
}

// The legacy VersionManager validates both fields as strings on load; the raw
// version DTO can represent a missing timestamp but a managed registry cannot.
func TestVersionRegistryEntryValidation(t *testing.T) {
	cases := []struct {
		name, entry string
		valid       bool
	}{
		{"missing version", `{"released":"old"}`, false},
		{"null version", `{"version":null,"released":"old"}`, false},
		{"numeric version", `{"version":1,"released":"old"}`, false},
		{"missing released", `{"version":"1.0.0"}`, false},
		{"null released", `{"version":"1.0.0","released":null}`, false},
		{"numeric released", `{"version":"1.0.0","released":1}`, false},
		{"object released", `{"version":"1.0.0","released":{}}`, false},
		{"boolean released", `{"version":"1.0.0","released":false}`, false},
		{"array released", `{"version":"1.0.0","released":[]}`, false},
		{"valid strings", `{"version":"1.0.0","released":"old","unknown":true}`, true},
		{"empty strings", `{"version":"","released":""}`, true},
		{"arbitrary strings", `{"version":"invalid","released":"not a date"}`, true},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			path := writeTestFile(t, VersionsFile, `{"api":`+test.entry+`}`)
			manager, err := NewVersionManager(filepath.Dir(path))
			if test.valid {
				if err != nil || manager == nil {
					t.Fatalf("valid entry: manager=%v, err=%v", manager, err)
				}
			} else if err == nil || err.Error() != "Invalid versions.json format at "+path {
				t.Fatalf("invalid entry: err=%v", err)
			}
		})
	}
}

func TestSetVersionReplacesOnlyUpdatedRegistryEntry(t *testing.T) {
	dir, spec := managerFixture(t)
	path := filepath.Join(dir, VersionsFile)
	initial := `{"z":{"released":"old","unknown":true,"version":"1.0.0"},"a":{"unknown":{"z":3,"a":1},"released":"old","version":"2.0.0"}}`
	if err := os.WriteFile(path, []byte(initial), 0644); err != nil {
		t.Fatal(err)
	}
	manager, err := NewVersionManager(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.SetVersion("z", "v4.0.0", spec); err != nil {
		t.Fatal(err)
	}
	timestampRE := regexp.MustCompile(`[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}\.[0-9]{3}Z`)
	want := `{
  "z": {
    "version": "v4.0.0",
    "released": "<timestamp>"
  },
  "a": {
    "unknown": {
      "z": 3,
      "a": 1
    },
    "released": "old",
    "version": "2.0.0"
  }
}`
	if got := timestampRE.ReplaceAllString(readTestFile(t, path), "<timestamp>"); got != want {
		t.Fatalf("registry=%s\nwant=%s", got, want)
	}
}

func TestVersionRegistryConcurrentBumps(t *testing.T) {
	dir, spec := managerFixture(t)
	var managers []*VersionManager
	for i := 0; i < 8; i++ {
		manager, err := NewVersionManager(dir)
		if err != nil {
			t.Fatal(err)
		}
		managers = append(managers, manager)
	}
	var wg sync.WaitGroup
	for _, manager := range managers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := manager.Bump("api", types.BumpPatch, spec); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	manager, err := NewVersionManager(dir)
	if err != nil {
		t.Fatal(err)
	}
	if version, ok := manager.GetVersion("api"); !ok || version != "0.0.8" {
		t.Fatalf("version=%q, present=%v", version, ok)
	}
}

func TestIncrementSemver(t *testing.T) {
	cases := []struct {
		version   string
		bump      types.BumpType
		tag, want string
	}{
		{"v1.2.3+build", types.BumpPatch, "", "1.2.4"},
		{" 1.2.3 ", types.BumpMinor, "", "1.3.0"},
		{"1.0.0-beta.1", types.BumpMajor, "", "1.0.0"},
		{"1.2.0-beta.1", types.BumpMinor, "", "1.2.0"},
		{"1.2.3-beta.1", types.BumpPatch, "", "1.2.3"},
		{"1.2.3-beta.foo.1", types.BumpMajor, "beta", "1.2.3-beta.0"},
		{"1.2.3-beta.1.foo.3", types.BumpMajor, "beta", "1.2.3-beta.1.foo.4"},
		{"1.2.3-beta.0x10.1", types.BumpMajor, "beta", "1.2.3-beta.0x10.2"},
		{"1.2.3-beta.9007199254740991", types.BumpMinor, "beta", "1.2.3-beta.9007199254740991.0"},
		{"1.2.3-beta.1", types.BumpMinor, "rc", "1.3.0-rc.0"},
		{"9007199254740991.0.0", types.BumpMajor, "", "9007199254740992.0.0"},
	}
	for _, test := range cases {
		got, err := IncrementVersionWithPreRelease(test.version, test.bump, test.tag)
		if err != nil || got != test.want {
			t.Errorf("%s %s %s: got %q, err=%v, want %s", test.version, test.bump, test.tag, got, err, test.want)
		}
	}
	for _, invalid := range []string{"1.2", "01.2.3", "1.2.3-beta.01", "9007199254740992.0.0"} {
		if _, err := IncrementVersion(invalid, types.BumpPatch); err == nil || err.Error() != "Invalid semver version: "+invalid {
			t.Fatalf("version %q err=%v", invalid, err)
		}
	}
}

func TestChangelog(t *testing.T) {
	path := writeTestFile(t, "CHANGELOG.md", "# Changelog\r\n\r\n\r\n## Older\n\nOld change\n")
	bumps := []types.BumpResult{{Contract: "orders", NewVersion: "1.2.0", Changes: "\n Added notes \n"}, {Contract: "api", NewVersion: "2.0.0", Changes: "Removed field"}}
	if err := AppendChangelog(path, bumps); err != nil {
		t.Fatal(err)
	}
	date := FormatDate(time.Now())
	want := "# Changelog\n\n## [orders] v1.2.0 - " + date + "\n\nAdded notes\n\n## [api] v2.0.0 - " + date + "\n\nRemoved field\r\n\r\n\r\n## Older\n\nOld change\n"
	if got := readTestFile(t, path); got != want {
		t.Fatalf("changelog=%q\nwant=%q", got, want)
	}
	if err := AppendChangelog(path, nil); err != nil || !strings.Contains(readTestFile(t, path), "Removed field") {
		t.Fatal(err)
	}
}
