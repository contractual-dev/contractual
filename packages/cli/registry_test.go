// SPDX-License-Identifier: Apache-2.0

package cli_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/contractual-dev/contractual/packages/cli"
	"github.com/contractual-dev/contractual/packages/cli/commands"
	"github.com/contractual-dev/contractual/packages/cli/presentation"
)

const service = "@acme/payments-api"

func encode(t *testing.T, obj any) string {
	t.Helper()
	body, err := json.Marshal(obj)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

// Compute the published files and both integrity values independently of
// the application. No npm client, source checkout or remote account needed.
func fixture(t *testing.T, version, fault string) (map[string]any, []byte) {
	t.Helper()
	name := "payments-api"
	root := "openapi.yaml"
	format := "0.1.0"
	if fault == "format" {
		format = "99.0.0"
	}
	marker := map[string]any{"formatVersion": format, "contract": name, "type": "openapi", "entrypoint": root}
	meta := map[string]any{"name": service, "version": version}
	paths := "{}"
	if version == "2.4.0" {
		paths = "{/legacy-payments: {get: {responses: {'200': {description: OK}}}}}"
	}
	files := map[string]string{
		root:                    "openapi: 3.0.3\ninfo: {title: test, version: 1.0.0}\npaths: " + paths + "\ncomponents:\n  schemas:\n    Money: {$ref: './components/Money.yaml'}\n",
		"components/Money.yaml": "type: object\nproperties:\n  currency: {$ref: '../common/Currency.yaml'}\n",
		"common/Currency.yaml":  "type: string\n",
	}
	if fault == "missing" {
		delete(files, "common/Currency.yaml")
	}
	var names []string
	for file := range files {
		names = append(names, file)
	}
	sort.Strings(names)
	var inventory []map[string]any
	for _, file := range names {
		role := "reference"
		if file == root {
			role = "entrypoint"
		}
		inventory = append(inventory, map[string]any{"path": file, "role": role, "size": len(files[file]), "sha256": fmt.Sprintf("%x", sha256.Sum256([]byte(files[file])))})
	}
	record := encode(t, map[string]any{"name": name, "type": "openapi", "version": version, "entrypoint": root, "metadata": meta, "files": inventory})
	source := map[string]string{"repository": "acme/contracts", "path": ".contractual/contracts/" + name, "commit": strings.Repeat("b", 40), "releaseId": "bbbbbbb-green-silver-ocean"}
	files["contractual.json"] = encode(t, map[string]any{"contract": name, "type": "openapi", "version": version, "formatVersion": format, "entrypoint": root, "source": source, "files": inventory, "integrity": fmt.Sprintf("%x", sha256.Sum256([]byte(record)))})
	files["README.md"] = "# " + name + " " + version + "\n\nOpen `openapi.yaml`. Keep all referenced files together.\n"
	meta["contractual"] = marker
	files["package.json"] = encode(t, meta)
	if fault == "modified" {
		files["common/Currency.yaml"] = "type: number\n"
	}
	if fault == "extra" {
		files["unlisted.sh"] = "echo ERROR\n"
	}
	var buf bytes.Buffer
	z := gzip.NewWriter(&buf)
	w := tar.NewWriter(z)
	for file, body := range files {
		if err := w.WriteHeader(&tar.Header{Name: "package/" + file, Size: int64(len(body)), Mode: 0644}); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return meta, buf.Bytes()
}

func TestRegistryConsumer(t *testing.T) {
	dir := t.TempDir()
	userconfig := filepath.Join(t.TempDir(), ".npmrc")
	const secret = "fixture-token"
	var downloads atomic.Int32
	var mode atomic.Value
	mode.Store("")
	var index []byte
	archives := map[string][]byte{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.Header.Get("Authorization") != "Bearer "+secret {
			t.Error("unexpected method or credentials")
			w.WriteHeader(401)
			return
		}
		if r.URL.Path == "/"+service {
			w.Write(index)
			return
		}
		downloads.Add(1)
		if mode.Load() == "deny" {
			http.Error(w, secret, 403)
			return
		}
		if mode.Load() == "redirect" {
			http.Redirect(w, r, "https://outside.invalid/package.tgz", 302)
			return
		}
		data := archives[r.URL.Path]
		if mode.Load() == "tamper" {
			data = []byte("corrupt")
		}
		w.Write(data)
	}))
	defer srv.Close()
	write := func(file, body string) {
		if err := os.WriteFile(file, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	base := srv.URL + "/"
	write(userconfig, "@acme:registry="+base+"\n"+strings.TrimPrefix(base, "http:")+":_authToken="+secret+"\n")
	t.Setenv("npm_config_registry", base)
	t.Setenv("npm_config_userconfig", userconfig)
	versions := map[string]any{}
	pin := ""
	for version, fault := range map[string]string{"2.4.0": "", "3.0.0": "", "3.1.0-beta.0": "", "1.0.0": "modified", "1.0.1": "missing", "1.0.2": "format", "1.0.3": "extra"} {
		item, data := fixture(t, version, fault)
		route := "/" + service + "/-/payments-api-" + version + ".tgz"
		archives[route] = data
		sum := sha512.Sum512(data)
		integrity := "sha512-" + base64.StdEncoding.EncodeToString(sum[:])
		item["dist"] = map[string]any{"integrity": integrity, "tarball": srv.URL + route}
		versions[version] = item
		if version == "2.4.0" {
			pin = encode(t, map[string]any{"version": version, "resolved": srv.URL + route, "integrity": integrity})
		}
	}
	index = []byte(encode(t, map[string]any{"name": service, "versions": versions, "dist-tags": map[string]string{"latest": "2.4.0"}}))
	run := func(want int, args ...string) map[string]any {
		t.Helper()
		var out, stderr bytes.Buffer
		r := commands.Runtime{Cwd: dir, Output: presentation.Output{Out: &out, Err: &stderr}}
		status := cli.Run(append(append([]string{"registry"}, args...), "--format", "json"), r, "dev")
		if strings.Contains(out.String()+stderr.String(), secret) {
			t.Fatal("exposed credentials")
		}
		var result map[string]any
		if status != want || json.Unmarshal(out.Bytes(), &result) != nil || result["success"] != (want == 0) {
			t.Fatalf("%v: exit %d stdout=%s stderr=%s", args, status, out.String(), stderr.String())
		}
		return result
	}
	if run(0, "list")["coverage"] != "unsupported" {
		t.Fatal("claimed complete inventory")
	}
	got := run(0, "inspect", service+"@2.4.0")
	if got["verified"] != true || got["entrypoint"] != "openapi.yaml" || got["source"].(map[string]any)["verified"] != false || downloads.Load() != 1 {
		t.Fatal(got)
	}
	if run(0, "inspect", service+"@>=2.4.0")["version"] != "3.0.0" || run(0, "inspect", service+"@3.1.0-beta.0")["prerelease"] != true {
		t.Fatal("incorrect selection")
	}
	for _, test := range []struct{ from, to, change, bump string }{
		{"2.4.0", "3.0.0", "removed", "major"}, {"3.0.0", "2.4.0", "added", "minor"},
	} {
		d := run(0, "diff", service, "--from", test.from, "--to", test.to)
		f := d["findings"].([]any)[0].(map[string]any)
		if f["method"] != "GET" || f["path"] != "/legacy-payments" || f["change"] != test.change || d["suggestedBump"] != test.bump {
			t.Fatal(d)
		}
	}
	missing := run(1, "diff", service, "--from", "2.4.0", "--to", "2.9.9")
	if missing["compatible"] != nil || missing["suggestedBump"] != nil || !strings.Contains(missing["error"].(string), "2.9.9") {
		t.Fatal(missing)
	}
	for v, reason := range map[string]string{"1.0.0": "SHA256", "1.0.1": "unresolved reference", "1.0.2": "formatVersion", "1.0.3": "unlisted"} {
		report := run(1, "inspect", service+"@"+v)
		if !strings.Contains(report["error"].(string), reason) {
			t.Fatal(report)
		}
	}
	for k, reason := range map[string]string{"deny": "denied", "tamper": "integrity", "redirect": "302"} {
		mode.Store(k)
		exit := 1
		if k == "deny" {
			exit = 2
		}
		report := run(exit, "inspect", service+"@2.4.0")
		if !strings.Contains(report["error"].(string), reason) {
			t.Fatal(report)
		}
	}
	mode.Store("")
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatal("inspection modified the consumer")
	}
	root := `{"dependencies":{"@acme/payments-api":">=2.4.0"}}`
	lock := `{"lockfileVersion":3,"packages":{"":` + root + `,"node_modules/@acme/payments-api":` + pin + `}}`
	write(filepath.Join(dir, "package.json"), root)
	filename := filepath.Join(dir, "package-lock.json")
	write(filename, lock)
	got = run(0, "inspect", service, "--locked")
	if got["version"] != "2.4.0" || got["locked"] != true {
		t.Fatal(got)
	}
	if data, err := os.ReadFile(filename); err != nil || string(data) != lock {
		t.Fatal("lockfile changed")
	}
	write(filename, strings.Replace(lock, "sha512-", "sha512-tampered", 1))
	n := downloads.Load()
	run(1, "inspect", service, "--locked")
	if downloads.Load() != n {
		t.Fatal("downloaded a substituted artifact")
	}
}
