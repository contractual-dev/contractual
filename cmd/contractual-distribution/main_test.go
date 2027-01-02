// SPDX-License-Identifier: Apache-2.0

package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixtureRelease(version string) release {
	row := release{Version: version, Commit: strings.Repeat("a", 40)}
	for i := range row.Hashes {
		row.Hashes[i] = strings.Repeat(string(rune('a'+i)), 64)
	}
	return row
}

func fixtureChecksums(t *testing.T, row release) string {
	t.Helper()
	var data strings.Builder
	for index, target := range targets {
		name := archiveName(row.Version, target)
		data.WriteString(row.Hashes[index] + "  " + name + "\n")
		data.WriteString(strings.Repeat("f", 64) + "  " + name + ".sbom.json\n")
	}
	path := filepath.Join(t.TempDir(), "checksums.txt")
	if err := os.WriteFile(path, []byte(data.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestPromotionChannelsAndHistory(t *testing.T) {
	m := make(manifest)
	for _, version := range []string{"0.2.0-beta.10", "0.2.0-beta.2", "0.1.0", "0.3.0-beta.0", "0.2.0", "0.1.1"} {
		if err := m.add(fixtureRelease(version)); err != nil {
			t.Fatal(err)
		}
	}
	stable, beta := m.channels()
	if stable != "0.2.0" || beta != "0.3.0-beta.0" {
		t.Fatalf("unexpected channel heads %s %s", stable, beta)
	}
	encoded := m.encode()
	parsed, err := parseManifest(encoded)
	if err != nil || parsed.encode() != encoded {
		t.Fatalf("manifest round trip failed: %v", err)
	}
	if err := checkUpdate(m, parsed); err != nil {
		t.Fatal(err)
	}
	delete(parsed, "0.2.0")
	if err := checkUpdate(m, parsed); err == nil {
		t.Fatal("removed stable version accepted")
	}
	row := fixtureRelease("0.2.0")
	if err := m.add(row); err != nil {
		t.Fatal(err)
	}
	row.Commit = strings.Repeat("b", 40)
	if err := m.add(row); err == nil {
		t.Fatal("conflicting release accepted")
	}
	if m.encode() != encoded {
		t.Fatal("conflicting retry changed manifest")
	}
}

func TestManifestRejectsInvalidRecords(t *testing.T) {
	row := fixtureRelease("0.2.0-beta.1")
	valid := manifest{row.Version: row}.encode()
	for _, invalid := range []string{
		strings.Replace(valid, header, "# unknown", 1),
		strings.Replace(valid, "stable\t-", "stable\t0.2.0-beta.1", 1),
		strings.Replace(valid, "beta\t0.2.0-beta.1", "beta\t-", 1),
		strings.ReplaceAll(valid, "0.2.0-beta.1", "0.2.0-beta.1-SNAPSHOT-abcd"),
		strings.ReplaceAll(valid, "0.2.0-beta.1", "0.02.0-beta.1"),
		strings.ReplaceAll(valid, "0.2.0-beta.1", "0.2.0-rc.1"),
		strings.Replace(valid, row.Commit, "not-a-commit", 1),
		strings.Replace(valid, row.Hashes[0], "bad-digest", 1),
		valid + strings.Split(valid, "\n")[3] + "\n",
	} {
		if _, err := parseManifest(invalid); err == nil {
			t.Fatalf("accepted invalid manifest %q", invalid)
		}
	}
}

func TestReleaseRequiresCompleteExactChecksums(t *testing.T) {
	row := fixtureRelease("0.2.0-beta.1")
	file := fixtureChecksums(t, row)
	parsed, err := readRelease(row.Version, row.Commit, file)
	if err != nil || parsed != row {
		t.Fatalf("parsed release %+v: %v", parsed, err)
	}
	valid, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(valid), "\n")
	for _, invalid := range []string{
		strings.Join(lines[1:], "\n"),
		string(valid) + lines[0] + "\n",
		strings.Replace(string(valid), row.Hashes[0], "bad", 1),
		strings.Replace(string(valid), archiveName(row.Version, targets[0]), "unexpected.tar.gz", 1),
	} {
		if err := os.WriteFile(file, []byte(invalid), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := readRelease(row.Version, row.Commit, file); err == nil {
			t.Fatal("invalid checksum manifest accepted")
		}
	}
}

func TestFormulaDefaultStableAndBeta(t *testing.T) {
	beta := fixtureRelease("0.3.0-beta.1")
	stable := fixtureRelease("0.2.0")
	m := manifest{beta.Version: beta}
	dir := t.TempDir()
	read := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dir, "Formula", name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	if err := render(m, dir); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(read("contractual.rb"), `version "0.3.0-beta.1"`) {
		t.Fatal("initial primary formula does not select beta")
	}
	if err := m.add(stable); err != nil {
		t.Fatal(err)
	}
	if err := render(m, dir); err != nil {
		t.Fatal(err)
	}
	for _, target := range []struct {
		name string
		row  release
	}{{"contractual.rb", stable}, {"contractual-beta.rb", beta}} {
		generated := read(target.name)
		for i, platform := range targets[:4] {
			if !strings.Contains(generated, releaseURL+target.row.Version+"/"+archiveName(target.row.Version, platform)) || !strings.Contains(generated, target.row.Hashes[i]) {
				t.Fatalf("%s missing %s metadata", target.name, platform)
			}
		}
		if strings.Contains(generated, "windows") || !strings.Contains(generated, `bin.install "contractual"`) {
			t.Fatal("formula contains wrong platform or install command")
		}
	}
}

func TestFormulaSmokeTestsFollowInstalledVersion(t *testing.T) {
	m := make(manifest)
	dir := t.TempDir()
	promote := func(version string) {
		t.Helper()
		if err := m.add(fixtureRelease(version)); err != nil {
			t.Fatal(err)
		}
		if err := render(m, dir); err != nil {
			t.Fatal(err)
		}
	}
	read := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dir, "Formula", name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	const primary, beta = "contractual.rb", "contractual-beta.rb"
	const projectInit = `"project", "init"`
	promote("0.2.0-beta.0")
	for _, name := range []string{primary, beta} {
		got := read(name)
		if !strings.Contains(got, `"init", "--yes"`) || !strings.Contains(got, `contractual breaking`) ||
			strings.Contains(got, projectInit) || strings.Contains(got, `contractual contract `) {
			t.Errorf("%s must exercise the snapshot CLI before the first stable release", name)
		}
	}
	originalBeta := read(beta)
	promote("0.3.0")
	if read(beta) != originalBeta {
		t.Error("promoting stable rewrote the retained beta formula")
	}
	checkWorkspace := func(name string) {
		t.Helper()
		got := read(name)
		if !strings.Contains(got, projectInit) || !strings.Contains(got, "contractual contract breaking orders --since main") {
			t.Errorf("%s must exercise project registration and Git-based compatibility checks", name)
		}
	}
	checkWorkspace(primary)
	promote("0.4.0-beta.0")
	checkWorkspace(beta)
}

func TestCommandsIdempotence(t *testing.T) {
	row := fixtureRelease("0.2.0-beta.0")
	checksums := fixtureChecksums(t, row)
	out := t.TempDir()
	path := filepath.Join(out, "distribution.tsv")
	args := []string{"--manifest", path, "--checksums", checksums, "--version", row.Version, "--commit", row.Commit}
	for i := 0; i < 2; i++ {
		if err := run(append(append([]string{"promote"}, args...), "--output", out), io.Discard); err != nil {
			t.Fatal(err)
		}
	}
	if err := run(append([]string{"check"}, args...), io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"check-update", "--current", path, "--next", path}, io.Discard); err != nil {
		t.Fatal(err)
	}
}
