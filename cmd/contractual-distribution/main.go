// SPDX-License-Identifier: Apache-2.0

// contractual-distribution is release tooling. It never builds or publishes a CLI.
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/Masterminds/semver/v3"
)

const header = "# contractual-distribution-v1"
const releaseURL = "https://github.com/contractual-dev/contractual/releases/download/v"

var versionPattern = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-beta\.(0|[1-9][0-9]*))?$`)
var commitPattern = regexp.MustCompile(`^[0-9a-f]{40}$`)
var digestPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// The manifest orders targets consistently for the shell installer and website.
var targets = [6]string{"darwin_amd64", "darwin_arm64", "linux_amd64", "linux_arm64", "windows_amd64", "windows_arm64"}

type release struct {
	Version string
	Commit  string
	Hashes  [6]string
}

type manifest map[string]release

func parseVersion(value string) (*semver.Version, error) {
	if !versionPattern.MatchString(value) {
		return nil, fmt.Errorf("invalid native release version %q", value)
	}
	return semver.StrictNewVersion(value)
}

func (m manifest) channels() (stable, beta string) {
	stable, beta = "-", "-"
	for _, row := range m {
		version, _ := parseVersion(row.Version)
		channel := &stable
		if version.Prerelease() != "" {
			channel = &beta
		}
		if *channel == "-" {
			*channel = row.Version
			continue
		}
		previous, _ := parseVersion(*channel)
		if version.GreaterThan(previous) {
			*channel = row.Version
		}
	}
	return stable, beta
}

func readManifest(path string, allowMissing bool) (manifest, error) {
	data, err := os.ReadFile(path)
	if allowMissing && errors.Is(err, os.ErrNotExist) {
		return make(manifest), nil
	}
	if err != nil {
		return nil, err
	}
	return parseManifest(string(data))
}

func parseManifest(data string) (manifest, error) {
	lines := strings.Split(strings.TrimSuffix(data, "\n"), "\n")
	if len(lines) < 3 || lines[0] != header {
		return nil, errors.New("invalid distribution manifest header")
	}
	m := make(manifest)
	for _, line := range lines[3:] {
		fields := strings.Split(line, "\t")
		if len(fields) != 9 || fields[0] != "release" {
			return nil, fmt.Errorf("invalid distribution release row %q", line)
		}
		if _, err := parseVersion(fields[1]); err != nil {
			return nil, err
		}
		if !commitPattern.MatchString(fields[2]) {
			return nil, fmt.Errorf("invalid release commit for %s", fields[1])
		}
		if _, exists := m[fields[1]]; exists {
			return nil, fmt.Errorf("duplicate release %s", fields[1])
		}
		row := release{Version: fields[1], Commit: fields[2]}
		for i, hash := range fields[3:] {
			if !digestPattern.MatchString(hash) {
				return nil, fmt.Errorf("invalid checksum for %s %s", row.Version, targets[i])
			}
			row.Hashes[i] = hash
		}
		m[row.Version] = row
	}
	stable, beta := m.channels()
	if lines[1] != "stable\t"+stable || lines[2] != "beta\t"+beta {
		return nil, errors.New("distribution channel heads must match the highest promoted stable and beta versions")
	}
	return m, nil
}

func (m manifest) encode() string {
	stable, beta := m.channels()
	var result strings.Builder
	fmt.Fprintf(&result, "%s\nstable\t%s\nbeta\t%s\n", header, stable, beta)
	versions := make([]*semver.Version, 0, len(m))
	for version := range m {
		parsed, _ := parseVersion(version)
		versions = append(versions, parsed)
	}
	sort.Sort(semver.Collection(versions))
	for _, version := range versions {
		row := m[version.String()]
		fmt.Fprintf(&result, "release\t%s\t%s\t%s\n", row.Version, row.Commit, strings.Join(row.Hashes[:], "\t"))
	}
	return result.String()
}

func archiveName(version, target string) string {
	extension := ".tar.gz"
	if strings.HasPrefix(target, "windows_") {
		extension = ".zip"
	}
	return "contractual_" + version + "_" + target + extension
}

// readRelease consumes the exact checksum manifest already verified by the
// immutable release workflow. Refuse missing, duplicated and unexpected assets.
func readRelease(version, commit, checksums string) (release, error) {
	if _, err := parseVersion(version); err != nil {
		return release{}, err
	}
	if !commitPattern.MatchString(commit) {
		return release{}, errors.New("a full lowercase Git commit is required")
	}
	file, err := os.Open(checksums)
	if err != nil {
		return release{}, err
	}
	defer file.Close()
	row := release{Version: version, Commit: commit}
	expected := make(map[string]int)
	for index, target := range targets {
		name := archiveName(version, target)
		expected[name] = index
		expected[name+".sbom.json"] = -1
	}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		hash, name, found := strings.Cut(scanner.Text(), "  ")
		index, ok := expected[name]
		if !found || !ok || !digestPattern.MatchString(hash) {
			return release{}, fmt.Errorf("invalid or unexpected checksum entry %q", scanner.Text())
		}
		delete(expected, name)
		if index >= 0 {
			row.Hashes[index] = hash
		}
	}
	if err := scanner.Err(); err != nil {
		return release{}, err
	}
	if len(expected) != 0 {
		return release{}, errors.New("checksum manifest is missing release assets")
	}
	return row, nil
}

func (m manifest) add(row release) error {
	if previous, exists := m[row.Version]; exists && previous != row {
		return fmt.Errorf("release %s already promoted with different identity or checksums", row.Version)
	}
	m[row.Version] = row
	return nil
}

func checkUpdate(current, next manifest) error {
	for version, row := range current {
		if next[version] != row {
			return fmt.Errorf("promotion would remove or alter existing release %s", version)
		}
	}
	return nil
}

func formula(row release, beta bool) string {
	class := "Contractual"
	other := "contractual-beta"
	if beta {
		class = "ContractualBeta"
		other = "contractual"
	}
	var output strings.Builder
	fmt.Fprintf(&output, "# Generated from distribution.tsv by Contractual's verified promotion workflow.\nclass %s < Formula\n", class)
	fmt.Fprint(&output, "  desc \"Schema contract lifecycle for OpenAPI and JSON Schema\"\n  homepage \"https://contractual.dev\"\n")
	fmt.Fprintf(&output, "  version %q\n  license \"Apache-2.0\"\n\n", row.Version)
	fmt.Fprintf(&output, "  conflicts_with %q, because: \"both install the contractual executable\"\n\n", other)
	for index, osName := range []string{"macos", "linux"} {
		fmt.Fprintf(&output, "  on_%s do\n", osName)
		for archIndex, archName := range []string{"intel", "arm"} {
			targetIndex := index*2 + archIndex
			fmt.Fprintf(&output, "    on_%s do\n      url %q\n      sha256 %q\n    end\n", archName, releaseURL+row.Version+"/"+archiveName(row.Version, targets[targetIndex]), row.Hashes[targetIndex])
		}
		fmt.Fprint(&output, "  end\n\n")
	}
	fmt.Fprint(&output, `  def install
    bin.install "contractual"
    pkgshare.install "LICENSE", "NOTICE", "THIRD_PARTY_LICENSES.txt"
  end

  test do
    assert_equal version.to_s, shell_output("#{bin}/contractual --version").strip
    assert_match "init", shell_output("#{bin}/contractual --help")
    (testpath/"order.schema.json").write <<~JSON
      {"type":"object","properties":{"id":{"type":"string"}},"required":["id"]}
    JSON
`)
	// The first native beta predates the project and contract commands.
	// The same archive can back either formula, so select by release, not channel.
	if row.Version == "0.2.0-beta.0" {
		output.WriteString(snapshotSmokeTest)
	} else {
		output.WriteString(workspaceSmokeTest)
	}
	output.WriteString("  end\nend\n")
	return output.String()
}

const snapshotSmokeTest = `    system bin/"contractual", "init", "--yes", "--initial-version", "1.0.0"
    assert_path_exists testpath/"contractual.yaml"
    system bin/"contractual", "lint"
    assert_match "no changes", shell_output("#{bin}/contractual diff")
    File.write(testpath/"order.schema.json", <<~JSON)
      {"type":"object","properties":{"id":{"type":"number"}},"required":["id"]}
    JSON
    shell_output("#{bin}/contractual breaking", 1)
    system bin/"contractual", "changeset"
    assert_match "2.0.0", shell_output("#{bin}/contractual version --yes --json")
    assert_match "2.0.0", (testpath/".contractual/versions.json").read
    assert_match "no changes", shell_output("#{bin}/contractual diff")
`

const workspaceSmokeTest = `    system bin/"contractual", "project", "init", "--path", "order.schema.json", "--name", "orders", "--yes", "--initial-version", "1.0.0"
    assert_path_exists testpath/"contractual.yaml"
    assert_match "1.0.0", (testpath/".contractual/contracts/orders/version.json").read
    assert_match "orders: initial", (testpath/".contractual/changesets/initial-orders.md").read
    refute (testpath/".contractual/snapshots").exist?
    system bin/"contractual", "contract", "lint", "orders"
    system "git", "init", "-q", "-b", "main"
    system "git", "add", "."
    system "git", "-c", "user.name=Example", "-c", "user.email=test@example.invalid", "commit", "-qm", "Register Orders"
    File.write(testpath/"order.schema.json", <<~JSON)
      {"type":"object","properties":{"id":{"type":"number"}},"required":["id"]}
    JSON
    assert_match "major", shell_output("#{bin}/contractual contract diff orders --since main")
    shell_output("#{bin}/contractual contract breaking orders --since main", 1)
`

func render(m manifest, output string) error {
	if err := os.MkdirAll(filepath.Join(output, "Formula"), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(output, "distribution.tsv"), []byte(m.encode()), 0o644); err != nil {
		return err
	}
	stable, beta := m.channels()
	primary := stable
	if primary == "-" {
		primary = beta
	}
	for _, item := range []struct {
		name, version string
		beta          bool
	}{{"contractual.rb", primary, false}, {"contractual-beta.rb", beta, true}} {
		path := filepath.Join(output, "Formula", item.name)
		if item.version == "-" {
			if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			continue
		}
		if err := os.WriteFile(path, []byte(formula(m[item.version], item.beta)), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func run(args []string, stderr io.Writer) error {
	if len(args) == 0 {
		return errors.New("expected promote, render, check, or check-update")
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	flags.SetOutput(stderr)
	manifestPath := flags.String("manifest", "", "distribution manifest path")
	checksums := flags.String("checksums", "", "verified checksums.txt path")
	version := flags.String("version", "", "native release version without v")
	commit := flags.String("commit", "", "verified source commit")
	output := flags.String("output", "", "output directory")
	current := flags.String("current", "", "current manifest path")
	next := flags.String("next", "", "proposed manifest path")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected positional arguments")
	}
	switch args[0] {
	case "check-update":
		if *current == "" || *next == "" {
			return errors.New("--current and --next are required")
		}
		old, err := readManifest(*current, true)
		if err != nil {
			return err
		}
		proposed, err := readManifest(*next, false)
		if err != nil {
			return err
		}
		return checkUpdate(old, proposed)
	case "render", "promote", "check":
		if *manifestPath == "" {
			return errors.New("--manifest is required")
		}
		m, err := readManifest(*manifestPath, args[0] == "promote")
		if err != nil {
			return err
		}
		if args[0] != "render" {
			row, err := readRelease(*version, *commit, *checksums)
			if err != nil {
				return err
			}
			if args[0] == "check" {
				if m[row.Version] != row {
					return fmt.Errorf("release %s has not been promoted with this identity and checksums", row.Version)
				}
				return nil
			}
			if err := m.add(row); err != nil {
				return err
			}
		}
		if *output == "" {
			return errors.New("--output is required")
		}
		return render(m, *output)
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func main() {
	if err := run(os.Args[1:], os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
