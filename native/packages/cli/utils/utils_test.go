// SPDX-License-Identifier: Apache-2.0

package utils_test

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/contractual-dev/contractual/native/packages/cli/utils"
	"github.com/contractual-dev/contractual/native/packages/types"
)

func write(t *testing.T, dir, path, content string) string {
	t.Helper()
	path = filepath.Join(dir, path)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestGlobCompatibility(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"1.json", "2.yaml", "order.json", "other.json", "third.json", ".hidden.json", "sub/order.json", "sub/.hidden/order.json", "a/z.json", "b/z.json", "node_modules/skipped.json", "dist/skipped.json"} {
		write(t, dir, "schemas/"+name, "{}")
	}
	if runtime.GOOS != "windows" {
		if err := os.Symlink("order.json", filepath.Join(dir, "schemas", "link.json")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("..", filepath.Join(dir, "schemas", "sub", "loop")); err != nil {
			t.Fatal(err)
		}
	}
	entries := []string{"schemas/1.json", "schemas/order.json", "schemas/other.json", "schemas/third.json"}
	negative := []string{"schemas/.hidden.json", "schemas/1.json", "schemas/other.json", "schemas/third.json"}
	if runtime.GOOS != "windows" {
		entries = append(entries[:1], append([]string{"schemas/link.json"}, entries[1:]...)...)
		negative = append(negative[:2], append([]string{"schemas/link.json"}, negative[2:]...)...)
	}
	cases := []struct {
		pattern string
		want    []string
	}{
		{"schemas/*.json", entries},
		{"schemas/{other,order}.j*", []string{"schemas/order.json", "schemas/other.json"}},
		{"schemas/{order,{other,third}}.j*", []string{"schemas/order.json", "schemas/other.json", "schemas/third.json"}},
		{"schemas/@(other|order).j*", []string{"schemas/order.json", "schemas/other.json"}},
		{"schemas/!(order).j*", negative},
		{"schemas/+(order|other).j*", []string{"schemas/order.json", "schemas/other.json"}},
		{"schemas/{1..3}*.json", []string{"schemas/1.json"}},
		{"schemas/[o]rder.j*", []string{"schemas/order.json"}},
		{"schemas/.*.json", []string{"schemas/.hidden.json"}},
		{"schemas/{b,a}/*.json", []string{"schemas/b/z.json", "schemas/a/z.json"}},
		{"schemas/@(b|a)/*.json", []string{"schemas/a/z.json", "schemas/b/z.json"}},
	}
	for _, c := range cases {
		t.Run(c.pattern, func(t *testing.T) {
			got, err := utils.GlobFiles([]string{c.pattern}, dir, nil)
			if err != nil || !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %v, %v; want %v", got, err, c.want)
			}
		})
	}
	got, err := utils.GlobFiles([]string{"schemas/**/*.json"}, dir, []string{"**/node_modules/**", "**/dist/**"})
	want := append(append([]string(nil), entries...), "schemas/a/z.json", "schemas/b/z.json", "schemas/sub/order.json")
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("recursive glob got %v (%v), want %v", got, err, want)
	}
}

func TestAdditionalGlobSyntax(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"foo.json", "{foo}.json", "[f]oo.json", ".foo.json", "bar.json"} {
		write(t, dir, name, "{}")
	}
	cases := map[string][]string{
		"{foo}*.json":       {"{foo}.json"},
		"[f]oo*.json":       {"[f]oo.json", "foo.json"},
		"[.]foo*.json":      {".foo.json"},
		"@(foo|.foo)*.json": {".foo.json", "foo.json"},
		"?(foo|bar)*.json":  {".foo.json", "[f]oo.json", "bar.json", "foo.json", "{foo}.json"},
	}
	for pattern, want := range cases {
		got, err := utils.GlobFiles([]string{pattern}, dir, nil)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %v (%v), want %v", pattern, got, err, want)
		}
	}
}

func TestFilesAndSnapshots(t *testing.T) {
	dir := t.TempDir()
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if _, err := utils.EnsureContractualDir(dir); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	root := filepath.Join(dir, utils.CONTRACTUAL_DIR)
	for _, path := range []string{"versions.json", "changesets/.gitkeep", "snapshots/.gitkeep"} {
		if _, err := os.Stat(filepath.Join(root, path)); err != nil {
			t.Fatal(err)
		}
	}
	write(t, root, "versions.json", `{"api":{"version":"1.0.0"}}`)
	if _, err := utils.EnsureContractualDir(dir); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(root, "versions.json")); err != nil || string(data) != `{"api":{"version":"1.0.0"}}` {
		t.Fatalf("versions overwritten: %s %v", data, err)
	}
	if got := utils.FindContractualDir(filepath.Join(dir, "missing", "nested")); got != "" {
		t.Fatalf("discovery exceeded the legacy immediate-parent boundary: %s", got)
	}
	if got := utils.FindContractualDir(filepath.Join(dir, "missing")); got != root {
		t.Fatalf("found %q want %q", got, root)
	}
	spec := write(t, dir, "specs/api.JSON", "{\n  \"openapi\": \"3.0.0\"\n}\n")
	path, err := utils.CopyToSnapshots(spec, "api", root)
	if err != nil || path != filepath.Join(root, "snapshots", "api.json") {
		t.Fatalf("%s %v", path, err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "{\n  \"openapi\": \"3.0.0\"\n}\n" {
		t.Fatalf("%s %v", data, err)
	}
	write(t, root, "snapshots/api.yml", "openapi: 3.0.0")
	yaml := write(t, root, "snapshots/api.yaml", "openapi: 3.1.0")
	if got := utils.GetSnapshotPath("api", root); got != yaml {
		t.Fatalf("preferred snapshot %s", got)
	}
	if utils.GetSnapshotPath("missing", root) != "" {
		t.Fatal("unexpected missing snapshot")
	}
	if _, err := utils.CopyToSnapshots(spec, "../../outside", root); err == nil {
		t.Fatal("accepted path traversal")
	}
	if runtime.GOOS != "windows" {
		outside := write(t, t.TempDir(), "target.json", "outside")
		if err := os.Symlink(outside, filepath.Join(root, "snapshots", "escaped.json")); err != nil {
			t.Fatal(err)
		}
		if _, err := utils.CopyToSnapshots(spec, "escaped", root); err == nil {
			t.Fatal("accepted external destination symlink")
		}
		if data, err := os.ReadFile(outside); err != nil || string(data) != "outside" {
			t.Fatalf("outside modified %s %v", data, err)
		}
	}
}

func TestSpecDetectionAndParsing(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name, content string
		kind          types.ContractType
	}{
		{"missing.OPENAPI.JSON", "invalid", types.ContractTypeOpenAPI},
		{"event.asyncapi.yml", "invalid", types.ContractTypeAsyncAPI},
		{"data.odcs.yaml", "invalid", types.ContractTypeODCS},
		{"my.schema.json", "invalid", types.ContractTypeJSONSchema},
		{"api.yaml", "swagger: 2.0", types.ContractTypeOpenAPI},
		{"api.yml", "openapi: null\nasyncapi: 3.0.0", types.ContractTypeOpenAPI},
		{"events.json", `{"asyncapi":null}`, types.ContractTypeAsyncAPI},
		{"contract", "kind: DataContract", types.ContractTypeODCS},
		{"data.json", `{"dataContractSpecification":null}`, types.ContractTypeODCS},
		{"order.json", `{"$schema":"http://json-schema.org/draft-07/schema#"}`, types.ContractTypeJSONSchema},
		{"order.yaml", "type: object\nproperties: {}", types.ContractTypeJSONSchema},
		{"invalid.json", "openapi: 3.0", ""},
		{"invalid.yaml", "[", ""},
	}
	for _, c := range cases {
		path := write(t, dir, c.name, c.content)
		if got := utils.DetectSpecType(path); got != c.kind {
			t.Errorf("%s got %q want %q", c.name, got, c.kind)
		}
	}
	// Read the unchanged fixture corpus with the public parsing API.
	for _, group := range []string{"json-schema", "openapi"} {
		pattern := filepath.Join("..", "..", "..", "..", "tests", "fixtures", group, "*")
		paths, err := filepath.Glob(pattern)
		if err != nil || len(paths) == 0 {
			t.Fatalf("fixture paths: %v %v", paths, err)
		}
		for _, p := range paths {
			if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() {
				if _, err := utils.ReadSpecFile(p); err != nil {
					t.Errorf("%s: %v", p, err)
				}
			}
		}
	}
	for path, ext := range map[string]string{"x.JSON": ".json", "x.YML": ".yml", "spec": ".yaml", ".schema": ".yaml", "example.": "."} {
		if got := utils.GetSpecExtension(path); got != ext {
			t.Errorf("%s: got %s want %s", path, got, ext)
		}
	}
}

func TestExec(t *testing.T) {
	if !utils.HasPlaceholders("test {spec} {old}") || !utils.HasPlaceholders("{new}") || utils.HasPlaceholders("{specs}") {
		t.Fatal("placeholder detection")
	}
	if got := utils.SubstitutePlaceholders("x {spec} {spec} {old} {new}", map[string]string{"spec": "a b", "old": "one", "new": "two"}); got != "x a b a b one two" {
		t.Fatal(got)
	}
	if got := utils.SubstitutePlaceholders("{spec}", map[string]string{"spec": "$$-$&"}); got != "$-{spec}" {
		t.Fatal(got)
	}
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell fixtures")
	}
	dir := t.TempDir()
	result := utils.ExecCommand(`printf '%s' "{spec}"; printf warning >&2`, map[string]string{"spec": "a b"})
	if result != (utils.ExecResult{Stdout: "a b"}) {
		t.Fatalf("%+v", result)
	}
	result = utils.ExecCommand(`printf stdout; printf stderr >&2; exit 7`, nil)
	if result != (utils.ExecResult{Stdout: "stdout", Stderr: "stderr", ExitCode: 7}) {
		t.Fatalf("%+v", result)
	}
	_, err := utils.ExecCommandOrThrow(`printf fail >&2; exit 3`, nil)
	if err == nil || err.Error() != "Command failed with exit code 3: fail" {
		t.Fatalf("%v", err)
	}
	result = utils.ExecCommand(`printf '%s:' "$VALUE"; cat > marker; cat marker`, nil, utils.ExecOptions{Cwd: dir, Env: append(os.Environ(), "VALUE=ok"), Input: "payload"})
	if result.Stdout != "ok:payload" || result.ExitCode != 0 {
		t.Fatalf("%+v", result)
	}
	if data, err := os.ReadFile(filepath.Join(dir, "marker")); err != nil || string(data) != "payload" {
		t.Fatalf("%s %v", data, err)
	}
	result = utils.ExecCommand("printf 123456789", nil, utils.ExecOptions{MaxBuffer: 4})
	if result.ExitCode == 0 || !strings.HasPrefix(result.Stdout, "1234") {
		t.Fatalf("%+v", result)
	}
}
