// SPDX-License-Identifier: Apache-2.0

package presentation_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/contractual-dev/contractual/native/packages/cli/presentation"
	"github.com/contractual-dev/contractual/native/packages/types"
)

func TestTableAndStatusOutput(t *testing.T) {
	var stdout, stderr bytes.Buffer
	output := presentation.Output{Out: &stdout, Err: &stderr}
	output.PrintSuccess("ok")
	output.PrintError("error")
	output.PrintWarning("warning")
	output.PrintInfo("info")
	output.PrintTable([]string{"Name", "Version"}, [][]string{{"orders", "1.0.0"}, {"🐈", "0.0.0"}})
	want := "✓ ok\n✗ error\n⚠ warning\nℹ info\n" +
		"+--------+---------+\n" +
		"| Name   | Version |\n" +
		"+--------+---------+\n" +
		"| orders | 1.0.0   |\n" +
		"| 🐈     | 0.0.0   |\n" +
		"+--------+---------+\n"
	if got := stdout.String(); got != want {
		t.Errorf("table/status output:\n%q\nwant:\n%q", got, want)
	}

	spinner := output.StartSpinner("Loading configuration...")
	spinner.Succeed("Configuration loaded")
	spinner = output.StartSpinner("Checking for breaking changes...")
	spinner.SetText("Checking orders...")
	spinner.Persist("-", "orders: disabled")
	spinner.Start()
	spinner.Fail("Breaking changes detected")
	want = "- Loading configuration...\n✔ Configuration loaded\n" +
		"- Checking for breaking changes...\n- orders: disabled\n" +
		"- Checking orders...\n✖ Breaking changes detected\n"
	if got := stderr.String(); got != want {
		t.Errorf("spinner output: %q, want %q", got, want)
	}
}

func sampleDiff() []types.DiffResult {
	return []types.DiffResult{
		{
			Contract: "zebra", Changes: types.Array[types.Change]{
				{Path: "/properties/a", Severity: types.SeverityBreaking, Category: "property-removed", Message: "Removed <a>"},
				{Path: "/properties/b", Severity: types.SeverityNonBreaking, Category: "property-added", Message: "Added b"},
				{Path: "", Severity: types.SeverityPatch, Category: "description-changed", Message: "Changed description"},
				{Path: "/anyOf", Severity: types.SeverityUnknown, Category: "unknown-change", Message: "Unknown change"},
			},
			Summary:       types.DiffSummary{Breaking: 1, NonBreaking: 1, Patch: 1, Unknown: 1},
			SuggestedBump: types.SuggestedBumpMajor,
		},
		{Contract: "apple", SuggestedBump: types.SuggestedBumpNone},
	}
}

func TestDiffText(t *testing.T) {
	var stdout bytes.Buffer
	output := presentation.Output{Out: &stdout, Err: &stdout}
	output.FormatDiffText(sampleDiff(), true)
	want := "zebra: 4 change(s) (1 breaking, 1 non-breaking, 1 patch, 1 unknown) — suggested bump: major\n\n" +
		"  BREAKING     Removed <a>\n" +
		"              path: /properties/a\n" +
		"  non-breaking Added b\n" +
		"              path: /properties/b\n" +
		"  patch        Changed description\n" +
		"  unknown      Unknown change\n" +
		"              path: /anyOf\n\n" +
		"apple: no changes\n\n"
	if got := stdout.String(); got != want {
		t.Errorf("unexpected diff output:\n%q\nwant:\n%q", got, want)
	}
	stdout.Reset()
	output.FormatDiffText(nil, false)
	if got := stdout.String(); got != "No contracts to diff.\n" {
		t.Errorf("empty diff: %q", got)
	}
}

func TestDiffJSON(t *testing.T) {
	results := sampleDiff()
	content, err := presentation.FormatDiffJSON(presentation.FilterBySeverity(results, "patch"))
	if err != nil {
		t.Fatal(err)
	}
	// Preserve configuration order (zebra before apple) and exact envelope.
	want := `{
  "contracts": {
    "zebra": {
      "changes": [
        {
          "path": "",
          "severity": "patch",
          "category": "description-changed",
          "message": "Changed description"
        }
      ],
      "summary": {
        "breaking": 0,
        "nonBreaking": 0,
        "patch": 1,
        "unknown": 0
      },
      "suggestedBump": "patch"
    },
    "apple": {
      "changes": [],
      "summary": {
        "breaking": 0,
        "nonBreaking": 0,
        "patch": 0,
        "unknown": 0
      },
      "suggestedBump": "none"
    }
  }
}`
	if content != want {
		t.Errorf("diff JSON: %s\nwant:\n%s", content, want)
	}
	all, err := presentation.FormatDiffJSON(results)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(all, "Removed <a>") {
		t.Errorf("JSON must preserve literal HTML characters: %s", all)
	}
	if len(results[0].Changes) != 4 || results[0].Summary.Breaking != 1 {
		t.Fatal("filter mutated original diff")
	}
}

func TestSeverityFilter(t *testing.T) {
	tests := []struct {
		severity string
		bump     types.SuggestedBump
		summary  types.DiffSummary
	}{
		{"breaking", types.SuggestedBumpMajor, types.DiffSummary{Breaking: 1}},
		{"non-breaking", types.SuggestedBumpMinor, types.DiffSummary{NonBreaking: 1}},
		{"patch", types.SuggestedBumpPatch, types.DiffSummary{Patch: 1}},
		{"unknown", types.SuggestedBumpNone, types.DiffSummary{Unknown: 1}},
		{"other", types.SuggestedBumpNone, types.DiffSummary{}},
	}
	for _, tc := range tests {
		t.Run(tc.severity, func(t *testing.T) {
			results := presentation.FilterBySeverity(sampleDiff(), tc.severity)
			if results[0].SuggestedBump != tc.bump || results[0].Summary != tc.summary {
				t.Errorf("filter: %+v", results[0])
			}
			if len(results[1].Changes) != 0 || results[1].SuggestedBump != types.SuggestedBumpNone {
				t.Errorf("empty contract: %+v", results[1])
			}
		})
	}
}

func TestColorOverrides(t *testing.T) {
	cases := []struct {
		env  map[string]string
		tty  bool
		want bool
	}{
		{nil, false, false},
		{nil, true, true},
		{map[string]string{"NO_COLOR": "1"}, true, false},
		{map[string]string{"FORCE_COLOR": "0"}, true, false},
		{map[string]string{"NO_COLOR": "1", "FORCE_COLOR": "1"}, false, true},
		{map[string]string{"TERM": "dumb"}, true, false},
	}
	for _, tc := range cases {
		got := presentation.ColorEnabled(func(key string) (string, bool) { value, ok := tc.env[key]; return value, ok }, tc.tty)
		if got != tc.want {
			t.Errorf("environment %v, tty %v: got %v, want %v", tc.env, tc.tty, got, tc.want)
		}
	}
}

func TestJSONUnicodeSeparatorsAndBackslashes(t *testing.T) {
	output, err := presentation.JSON("x\u2028y\u2029z\\u2028 <&>", false)
	if err != nil {
		t.Fatal(err)
	}
	want := "\"x\u2028y\u2029z\\\\u2028 <&>\""
	if output != want {
		t.Errorf("JSON: %q, want %q", output, want)
	}
}
