// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/contractual-dev/contractual/packages/cli/presentation"
	"github.com/contractual-dev/contractual/packages/types"
)

const versionConfigFixture = `contracts:
  - name: api
    type: openapi
    path: api.yaml
  - name: orders
    type: json-schema
    path: orders.json
`

const versionRegistryFixture = `{"api":{"version":"1.0.0","released":"2026-01-01T00:00:00Z"},"orders":{"version":"2.0.0","released":"2026-01-01T00:00:00Z"}}`

const versionLoading = "- Loading configuration...\n✔ Configuration loaded\n"
const versionReading = "- Reading changesets...\n"

type versionTestProject struct {
	t   *testing.T
	dir string
	out bytes.Buffer
	err bytes.Buffer
}

func newVersionProject(t *testing.T) *versionTestProject {
	t.Helper()
	p := &versionTestProject{t: t, dir: t.TempDir()}
	p.write("contractual.yaml", versionConfigFixture)
	p.write(".contractual/versions.json", versionRegistryFixture)
	for _, dir := range []string{".contractual/changesets", ".contractual/snapshots"} {
		if err := os.MkdirAll(filepath.Join(p.dir, dir), 0755); err != nil {
			t.Fatal(err)
		}
	}
	p.copyFixture("openapi/petstore-base.yaml", "api.yaml")
	p.copyFixture("json-schema/order-base.json", "orders.json")
	return p
}

func (p *versionTestProject) write(name, content string) {
	p.t.Helper()
	path := filepath.Join(p.dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		p.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		p.t.Fatal(err)
	}
}

func (p *versionTestProject) read(name string) string {
	p.t.Helper()
	content, err := os.ReadFile(filepath.Join(p.dir, name))
	if err != nil {
		p.t.Fatal(err)
	}
	return string(content)
}

func (p *versionTestProject) absent(name string) {
	p.t.Helper()
	if _, err := os.Stat(filepath.Join(p.dir, name)); !os.IsNotExist(err) {
		p.t.Fatalf("expected %s to be absent; stat error: %v", name, err)
	}
}

func (p *versionTestProject) copyFixture(name, destination string) {
	p.t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "tests", "fixtures", name))
	if err != nil {
		p.t.Fatal(err)
	}
	p.write(destination, string(data))
}

func (p *versionTestProject) runtime() Runtime {
	p.out.Reset()
	p.err.Reset()
	return Runtime{
		Cwd: p.dir, Input: strings.NewReader(""), Output: presentation.Output{Out: &p.out, Err: &p.err},
	}
}

func (p *versionTestProject) check(exit, wantExit int, stdout, stderr string) {
	p.t.Helper()
	if exit != wantExit || p.out.String() != stdout || p.err.String() != stderr {
		p.t.Fatalf("exit=%d, want %d\nstdout=%q\nwant=%q\nstderr=%q\nwant=%q",
			exit, wantExit, p.out.String(), stdout, p.err.String(), stderr)
	}
}

func (p *versionTestProject) versions() types.VersionsFile {
	p.t.Helper()
	var versions types.VersionsFile
	if err := json.Unmarshal([]byte(p.read(".contractual/versions.json")), &versions); err != nil {
		p.t.Fatal(err)
	}
	return versions
}

func TestVersionOrderedPreviewAndApply(t *testing.T) {
	p := newVersionProject(t)
	first := "---\norders: patch\napi: minor\n---\n## orders\n- Fixed ordering\n\n## api\n- Added route\n"
	second := "---\napi: major\n---\n## api\n- Removed route\n"
	p.write(".contractual/changesets/a.md", first)
	p.write(".contractual/changesets/z.md", second)
	originalAPI := p.read("api.yaml")
	originalOrders := p.read("orders.json")
	stderr := versionLoading + versionReading + "✔ Found 2 changeset(s)\n"

	p.check(p.runtime().Version(VersionOptions{DryRun: true, SyncVersion: true}), 0,
		"\nPending version bumps:\n\n  Contract  Current  →  Next   Reason\n  ───────────────────────────────────\n  orders    2.0.0    →  2.0.1  patch (fix)\n  api       1.0.0    →  2.0.0  major (breaking)\n\nDry run - no changes applied\n", stderr)
	p.check(p.runtime().Version(VersionOptions{JSON: true, DryRun: true, SyncVersion: true}), 0,
		`{
  "dryRun": true,
  "bumps": [
    {
      "contract": "orders",
      "current": "2.0.0",
      "next": "2.0.1",
      "type": "patch"
    },
    {
      "contract": "api",
      "current": "1.0.0",
      "next": "2.0.0",
      "type": "major"
    }
  ],
  "changesets": 2
}
`, stderr)
	if p.read(".contractual/versions.json") != versionRegistryFixture || p.read("api.yaml") != originalAPI ||
		p.read(".contractual/changesets/a.md") != first || p.read(".contractual/changesets/z.md") != second {
		t.Fatal("dry run mutated project files")
	}
	p.absent("CHANGELOG.md")
	p.absent(".contractual/snapshots/api.yaml")
	p.absent(".contractual/snapshots/orders.json")

	p.write("CHANGELOG.md", "# Changelog\n\nPrevious release\n")
	p.check(p.runtime().Version(VersionOptions{JSON: true, SyncVersion: true}), 0,
		`{
  "bumps": [
    {
      "contract": "orders",
      "old": "2.0.0",
      "new": "2.0.1",
      "type": "patch"
    },
    {
      "contract": "api",
      "old": "1.0.0",
      "new": "2.0.0",
      "type": "major"
    }
  ],
  "changesets": 2
}
`, stderr)
	versions := p.versions()
	if versions["api"].Version != "2.0.0" || versions["orders"].Version != "2.0.1" {
		t.Fatalf("unexpected versions: %+v", versions)
	}
	if api := p.read("api.yaml"); !strings.Contains(api, "version: 2.0.0") || p.read(".contractual/snapshots/api.yaml") != api {
		t.Fatalf("spec and snapshot were not synchronized")
	}
	if p.read("orders.json") != originalOrders || p.read(".contractual/snapshots/orders.json") != originalOrders {
		t.Fatal("JSON Schema content changed or snapshot differs")
	}
	changelog := p.read("CHANGELOG.md")
	last := -1
	for _, text := range []string{"# Changelog", "[orders] v2.0.1", "- Fixed ordering", "[api] v2.0.0", "- Added route", "- Removed route", "Previous release"} {
		index := strings.Index(changelog, text)
		if index <= last {
			t.Fatalf("missing or out-of-order changelog entry %q in %q", text, changelog)
		}
		last = index
	}
	p.absent(".contractual/changesets/a.md")
	p.absent(".contractual/changesets/z.md")
}

func TestVersionEmptyAndNoBumps(t *testing.T) {
	p := newVersionProject(t)
	p.check(p.runtime().Version(VersionOptions{JSON: true, DryRun: true, SyncVersion: true}), 0,
		"{\n  \"bumps\": [],\n  \"changesets\": 0\n}\n", versionLoading+versionReading+"✔ No pending changesets\n")
	p.check(p.runtime().Version(VersionOptions{SyncVersion: true}), 0,
		"Nothing to version.\n", versionLoading+versionReading+"✔ No pending changesets\n")

	content := "---\n{}\n---\nNo bump\n"
	p.write(".contractual/changesets/empty.md", content)
	p.check(p.runtime().Version(VersionOptions{JSON: true, DryRun: true, SyncVersion: true}), 0,
		"{\n  \"bumps\": [],\n  \"changesets\": 1\n}\n", versionLoading+versionReading+"✔ Found 1 changeset(s)\n")
	p.check(p.runtime().Version(VersionOptions{SyncVersion: true}), 0,
		"No version bumps required.\n", versionLoading+versionReading+"✔ Found 1 changeset(s)\n")
	if p.read(".contractual/changesets/empty.md") != content {
		t.Fatal("changeset with no bumps was consumed")
	}
	p.absent("CHANGELOG.md")
}

func TestVersionRejectsBeforeMutating(t *testing.T) {
	cases := []struct {
		name      string
		cfg       string
		registry  string
		changeset string
		stderr    string
	}{
		{
			name: "fixed", cfg: versionConfigFixture + "versioning:\n  mode: fixed\n",
			registry: versionRegistryFixture, changeset: "---\napi: major\n---\n",
			stderr: versionLoading + "Error: Fixed versioning is not implemented. Use versioning.mode: independent. No versions were changed.\n",
		},
		{
			name: "unknown", cfg: versionConfigFixture, registry: versionRegistryFixture,
			changeset: "---\napi: major\nmissing-z: patch\nmissing-a: minor\n---\n",
			stderr:    versionLoading + versionReading + "✔ Found 1 changeset(s)\nError: Changesets reference unknown contracts: missing-z, missing-a. No changesets were consumed.\n",
		},
		{
			name: "invalid bump", cfg: versionConfigFixture, registry: versionRegistryFixture,
			changeset: "---\napi: major\norders: invalid\n---\n",
			stderr:    versionLoading + versionReading + "Error: Failed to parse changeset \"change.md\": Invalid bump type \"invalid\" for contract \"orders\". Must be major, minor, patch.\n",
		},
		{
			name: "invalid version", cfg: versionConfigFixture, changeset: "---\napi: major\norders: minor\n---\n",
			registry: strings.Replace(versionRegistryFixture, "2.0.0", "invalid", 1),
			stderr:   versionLoading + versionReading + "✔ Found 1 changeset(s)\nError: Invalid semver version: invalid\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := newVersionProject(t)
			p.write("contractual.yaml", tc.cfg)
			p.write(".contractual/versions.json", tc.registry)
			p.write(".contractual/changesets/change.md", tc.changeset)
			api := p.read("api.yaml")
			p.check(p.runtime().Version(VersionOptions{Yes: true, SyncVersion: true}), 2, "", tc.stderr)
			if p.read(".contractual/versions.json") != tc.registry || p.read("api.yaml") != api ||
				p.read(".contractual/changesets/change.md") != tc.changeset {
				t.Fatal("failed validation mutated project files")
			}
			p.absent(".contractual/snapshots/api.yaml")
			p.absent("CHANGELOG.md")
		})
	}
}

func TestVersionSyncOptOut(t *testing.T) {
	for _, global := range []bool{false, true} {
		name := "global"
		if global {
			name = "contract"
		}
		t.Run(name, func(t *testing.T) {
			p := newVersionProject(t)
			if global {
				p.write("contractual.yaml", strings.Replace(versionConfigFixture, "path: api.yaml", "path: api.yaml\n    syncVersion: false", 1))
			}
			p.write(".contractual/changesets/change.md", "---\napi: minor\n---\n")
			before := p.read("api.yaml")
			code := p.runtime().Version(VersionOptions{Yes: true, SyncVersion: global})
			if code != 0 || p.read("api.yaml") != before || p.read(".contractual/snapshots/api.yaml") != before ||
				p.versions()["api"].Version != "1.1.0" {
				t.Fatalf("opt-out did not preserve the spec: exit=%d stderr=%s", code, p.err.String())
			}
		})
	}
}

func TestVersionFilesystemDiagnostics(t *testing.T) {
	t.Run("missing spec", func(t *testing.T) {
		p := newVersionProject(t)
		p.write(".contractual/changesets/change.md", "---\napi: patch\n---\n")
		apiPath := filepath.Join(p.dir, "api.yaml")
		if err := os.Remove(apiPath); err != nil {
			t.Fatal(err)
		}
		p.check(p.runtime().Version(VersionOptions{JSON: true, SyncVersion: true}), 2, "",
			"- Loading configuration...\nWarning: File not found \"api.yaml\" for contract \"api\"\n✔ Configuration loaded\n"+
				versionReading+"✔ Found 1 changeset(s)\nError: ENOENT: no such file or directory, open '"+apiPath+"'\n")
		if p.read(".contractual/versions.json") != versionRegistryFixture {
			t.Fatal("the failed bump modified the registry")
		}
		p.read(".contractual/changesets/change.md")
		p.absent(".contractual/snapshots/api.yaml")
	})
	t.Run("changelog directory", func(t *testing.T) {
		p := newVersionProject(t)
		p.write(".contractual/changesets/change.md", "---\napi: patch\n---\n")
		if err := os.Mkdir(filepath.Join(p.dir, "CHANGELOG.md"), 0755); err != nil {
			t.Fatal(err)
		}
		exit := p.runtime().Version(VersionOptions{Yes: true, SyncVersion: true})
		if exit != 0 || !strings.Contains(p.err.String(), "⚠ Failed to update changelog: EISDIR: illegal operation on a directory, read\n") {
			t.Fatalf("exit=%d stderr=%q", exit, p.err.String())
		}
		if p.versions()["api"].Version != "1.0.1" {
			t.Fatal("the changelog failure prevented the version bump")
		}
		p.absent(".contractual/changesets/change.md")
	})
}

func TestApplyActionVersionUsesExplicitTagAndOrderedResults(t *testing.T) {
	p := newVersionProject(t)
	p.write(".contractual/changesets/a.md", "---\norders: patch\napi: minor\n---\n## orders\n- Fixed order\n\n## api\n- Added API route\n")
	p.write(".contractual/changesets/z.md", "---\napi: major\n---\n## api\n- Removed route\n")
	activePre := `{"tag":"beta","enteredAt":"2026-01-01T00:00:00.000Z","initialVersions":{"api":"1.0.0","orders":"2.0.0"}}`
	p.write(".contractual/pre.json", activePre)

	result, err := p.runtime().ApplyActionVersion("", true)
	if err != nil {
		t.Fatal(err)
	}
	want, err := json.Marshal(types.VersionCommandResult{
		Bumps: types.Array[types.BumpResult]{
			{Contract: "orders", OldVersion: "2.0.0", NewVersion: "2.0.1", BumpType: types.BumpPatch, Changes: "- Fixed order"},
			{Contract: "api", OldVersion: "1.0.0", NewVersion: "2.0.0", BumpType: types.BumpMajor, Changes: "- Added API route\n\n- Removed route"},
		},
		ConsumedChangesets: types.Array[string]{"a.md", "z.md"},
	})
	if err != nil {
		t.Fatal(err)
	}
	actual, err := json.Marshal(result)
	if err != nil || string(actual) != string(want) || p.out.Len() != 0 || p.err.Len() != 0 {
		t.Fatalf("result=%s, want %s; err=%v stdout=%s stderr=%s", actual, want, err, p.out.String(), p.err.String())
	}
	spec := p.read("api.yaml")
	if !strings.Contains(spec, "version: 2.0.0") || p.read(".contractual/snapshots/api.yaml") != spec ||
		p.read(".contractual/pre.json") != activePre {
		t.Fatal("explicit empty tag did not synchronize a stable version while preserving pre state")
	}
	p.absent(".contractual/changesets/a.md")
	p.absent(".contractual/changesets/z.md")

	p.write(".contractual/changesets/rc.md", "---\napi: minor\n---\n")
	result, err = p.runtime().ApplyActionVersion("rc", false)
	if err != nil || len(result.Bumps) != 1 || result.Bumps[0].NewVersion != "2.1.0-rc.0" ||
		p.versions()["api"].Version != "2.1.0-rc.0" ||
		p.read("api.yaml") != spec || p.read(".contractual/snapshots/api.yaml") != spec ||
		p.read(".contractual/pre.json") != activePre {
		t.Fatalf("explicit rc tag or sync override failed: result=%+v err=%v", result, err)
	}
}

func TestApplyActionVersionStrictCleanupAndErrors(t *testing.T) {
	t.Run("consume empty changeset", func(t *testing.T) {
		p := newVersionProject(t)
		p.write(".contractual/changesets/empty.md", "---\n{}\n---\nNo bump\n")
		result, err := p.runtime().ApplyActionVersion("", true)
		if err != nil || len(result.Bumps) != 0 || len(result.ConsumedChangesets) != 1 || result.ConsumedChangesets[0] != "empty.md" {
			t.Fatalf("result=%+v err=%v", result, err)
		}
		p.absent(".contractual/changesets/empty.md")
		p.absent("CHANGELOG.md")
	})
	t.Run("fixed", func(t *testing.T) {
		p := newVersionProject(t)
		p.write("contractual.yaml", versionConfigFixture+"versioning:\n  mode: fixed\n")
		p.write(".contractual/changesets/change.md", "---\napi: minor\n---\n")
		_, err := p.runtime().ApplyActionVersion("", true)
		if err == nil || err.Error() != "Fixed versioning is not implemented. Use independent versioning." {
			t.Fatalf("fixed error=%v", err)
		}
		p.read(".contractual/changesets/change.md")
		if p.read(".contractual/versions.json") != versionRegistryFixture {
			t.Fatal("invalid fixed versioning modified versions")
		}
	})
	t.Run("unknown contracts", func(t *testing.T) {
		p := newVersionProject(t)
		p.write(".contractual/changesets/change.md", "---\napi: minor\nmissing-z: major\nmissing-a: patch\n---\n")
		_, err := p.runtime().ApplyActionVersion("", true)
		if err == nil || err.Error() != "Unknown contracts in changesets: missing-z, missing-a. No changesets were consumed." {
			t.Fatalf("unknown error=%v", err)
		}
		p.read(".contractual/changesets/change.md")
		if p.read(".contractual/versions.json") != versionRegistryFixture {
			t.Fatal("unknown contract modified versions")
		}
		p.absent("CHANGELOG.md")
	})
	t.Run("strict changelog", func(t *testing.T) {
		p := newVersionProject(t)
		p.write(".contractual/changesets/change.md", "---\napi: patch\n---\n")
		if err := os.Mkdir(filepath.Join(p.dir, "CHANGELOG.md"), 0755); err != nil {
			t.Fatal(err)
		}
		_, err := p.runtime().ApplyActionVersion("", true)
		if err == nil || err.Error() != "EISDIR: illegal operation on a directory, read" {
			t.Fatalf("changelog error=%v", err)
		}
		if p.versions()["api"].Version != "1.0.1" {
			t.Fatal("the Action must persist the applied bump before a changelog failure")
		}
		p.read(".contractual/changesets/change.md")
	})
	t.Run("strict missing changeset", func(t *testing.T) {
		p := newVersionProject(t)
		p.write(".contractual/changesets/a.md", "---\napi: patch\n---\n")
		p.write(".contractual/changesets/c.md", "---\napi: patch\n---\n")
		dir := filepath.Join(p.dir, ".contractual", "changesets")
		files := []types.ChangesetFile{{Filename: "a.md"}, {Filename: "b.md"}, {Filename: "c.md"}}
		consumed, err := consumeVersionChangesets(dir, files, true)
		if len(consumed) != 1 || consumed[0] != "a.md" || err == nil ||
			versionPathDiagnostic(err) != "ENOENT: no such file or directory, unlink '"+filepath.Join(dir, "b.md")+"'" {
			t.Fatalf("consumed=%v err=%v", consumed, err)
		}
		p.absent(".contractual/changesets/a.md")
		p.read(".contractual/changesets/c.md")
	})
}

func TestQuotedVersionPath(t *testing.T) {
	for _, tc := range []struct{ path, want string }{
		{`C:\contracts\orders`, `'C:\contracts\orders'`},
		{"bad\xffpath", "\"bad\\xffpath\""},
		{"order's\nfile", `"order's\nfile"`},
		{`a'b"c`, `"a'b\"c"`},
	} {
		got := versionPathDiagnostic(&os.PathError{Op: "open", Path: tc.path, Err: syscall.ENOENT})
		if want := "ENOENT: no such file or directory, open " + tc.want; got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
