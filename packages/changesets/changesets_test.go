// SPDX-License-Identifier: Apache-2.0

package changesets

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/contractual-dev/contractual/packages/types"
)

func TestChangesetCreateReadConsume(t *testing.T) {
	results := []types.DiffResult{
		{Contract: "z-api", Summary: types.DiffSummary{Breaking: 1}, Changes: types.Array[types.Change]{{Severity: types.SeverityBreaking, Message: "Removed endpoint"}}},
		{Contract: "orders", Summary: types.DiffSummary{NonBreaking: 1, Patch: 1}, Changes: types.Array[types.Change]{{Severity: types.SeverityNonBreaking, Message: "Added notes"}, {Severity: types.SeverityPatch, Message: "Fixed docs"}}},
		{Contract: "unchanged"},
	}
	created := CreateChangeset(results, map[string]types.BumpType{"z-api": types.BumpMinor})
	if !regexp.MustCompile(`^[a-z]+-[a-z]+-[a-z]+\.md$`).MatchString(created.Filename) {
		t.Fatalf("invalid file name %q", created.Filename)
	}
	want := "---\n\"z-api\": minor\n\"orders\": minor\n---\n\n## z-api\n\n- **[BREAKING]** Removed endpoint\n\n## orders\n\n- **[minor]** Added notes\n- **[patch]** Fixed docs\n"
	if created.Content != want {
		t.Fatalf("content=%q\nwant=%q", created.Content, want)
	}
	dir := t.TempDir()
	for name, content := range map[string]string{
		"01-first.md":  created.Content,
		"02-second.md": "---\norders: major\n---\n## orders\n\nRemoved field\n",
		".gitkeep":     "",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	changesets, names, err := ReadChangesetsWithOrder(dir)
	if err != nil || len(changesets) != 2 || !reflect.DeepEqual(names, []string{"z-api", "orders"}) {
		t.Fatalf("changesets=%v, names=%v, err=%v", changesets, names, err)
	}
	aggregated := AggregateBumps(changesets)
	if aggregated["orders"] != types.BumpMajor || aggregated["z-api"] != types.BumpMinor {
		t.Fatalf("aggregated=%v", aggregated)
	}
	if changes := ExtractContractChanges(changesets, "orders"); changes != "- **[minor]** Added notes\n- **[patch]** Fixed docs\n\nRemoved field" {
		t.Fatalf("changes=%q", changes)
	}
}

func TestParseChangesetErrors(t *testing.T) {
	cases := []struct{ input, errorMessage string }{
		{"foo", "Changeset must start with YAML frontmatter (---)"},
		{"---\na: minor", "Changeset frontmatter must be closed with ---"},
		{"---\n---", "Changeset frontmatter must contain a YAML object"},
		{"---\n- patch\n---", "Changeset frontmatter must contain a YAML object"},
		{"---\nfoo: bogus\n---", "Invalid bump type \"bogus\" for contract \"foo\". Must be major, minor, patch."},
		{"---\nfoo: null\n---", "Invalid bump type \"null\" for contract \"foo\". Must be major, minor, patch."},
		{"---\nfoo: [major, patch]\n---", "Invalid bump type \"major,patch\" for contract \"foo\". Must be major, minor, patch."},
		{"---\na: patch\na: major\n---", "Invalid YAML in frontmatter: Map keys must be unique at line 2, column 1:\n\na: patch\na: major\n^\n"},
		{"---\na: [\n---", "Invalid YAML in frontmatter: Flow sequence in block collection must be sufficiently indented and end with a ] at line 1, column 5:\n\na: [\n    ^\n"},
		{"---\nfoo: &x [*x]\n---", "Invalid bump type \"\" for contract \"foo\". Must be major, minor, patch."},
	}
	for _, test := range cases {
		t.Run(test.input, func(t *testing.T) {
			_, err := ParseChangeset(test.input)
			if err == nil || err.Error() != test.errorMessage {
				t.Fatalf("err=%v, want %q", err, test.errorMessage)
			}
			file := writeTestFile(t, "bad.md", test.input)
			_, err = ReadChangesets(filepath.Dir(file))
			if err == nil || err.Error() != "Failed to parse changeset \"bad.md\": "+test.errorMessage {
				t.Fatalf("err=%v", err)
			}
		})
	}
}

func TestChangesetNaming(t *testing.T) {
	for i := 0; i < 100; i++ {
		parts := strings.Split(GenerateChangesetName(), "-")
		if len(parts) != 3 {
			t.Fatalf("invalid parts: %v", parts)
		}
	}
	allNames := make([]string, 0, 8000)
	for _, a := range adjectives {
		for _, n := range nouns {
			for _, v := range verbs {
				allNames = append(allNames, fmt.Sprintf("%s-%s-%s", a, n, v))
			}
		}
	}
	got := GenerateUniqueChangesetName(allNames)
	if len(strings.Split(got, "-")) != 4 {
		t.Fatalf("fallback=%q", got)
	}
}

func TestQuotedBumpDiagnostic(t *testing.T) {
	_, err := ParseChangeset("---\n\"a\\\"b\": \"x\\\"y\\nmore\"\n---")
	const want = `Invalid bump type "x\"y\nmore" for contract "a\"b". Must be major, minor, patch.`
	if err == nil || err.Error() != want {
		t.Fatalf("got %v, want %s", err, want)
	}
}
