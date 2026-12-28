// SPDX-License-Identifier: Apache-2.0

package openapi

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/contractual-dev/contractual/packages/openapi/bundle"
	"github.com/contractual-dev/contractual/packages/types"
)

func TestFixtureDiagnostics(t *testing.T) {
	data, err := os.ReadFile("testdata/fixture-diagnostics.json")
	if err != nil {
		t.Fatal(err)
	}
	var expected map[string][]types.LintIssue
	if err := json.Unmarshal(data, &expected); err != nil {
		t.Fatal(err)
	}
	var total int
	for fixture, want := range expected {
		total += len(want)
		t.Run(fixture, func(t *testing.T) {
			spec := filepath.Join("../../../..", "tests", "fixtures", "openapi", fixture)
			config, err := presetConfig("recommended")
			if err != nil {
				t.Fatal(err)
			}
			got, err := lintFile(spec, config)
			if err != nil {
				t.Fatal(err)
			}

			if !reflect.DeepEqual(got, want) {
				for i := 0; i < max(len(got), len(want)); i++ {
					if i >= len(got) {
						t.Errorf("missing %d: %+v", i, want[i])
						continue
					}
					if i >= len(want) {
						t.Errorf("extra %d: %+v", i, got[i])
						continue
					}
					if !reflect.DeepEqual(got[i], want[i]) {
						t.Errorf("issue %d\ngot  %s\nwant %s", i, jsonString(got[i]), jsonString(want[i]))
					}
				}
			}
		})
	}
	if total != 162 {
		t.Fatalf("fixture baseline unexpectedly changed to %d findings", total)
	}
}

func TestRecommendedRuleSpecimens(t *testing.T) {
	data, err := os.ReadFile("testdata/rule-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases map[string]struct {
		Rule        string
		Document    json.RawMessage
		Diagnostics []types.LintIssue
		Settings    map[string]any
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for name, specimen := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "spec.json")
			if err := os.WriteFile(path, specimen.Document, 0600); err != nil {
				t.Fatal(err)
			}
			document, err := bundle.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			draft := str(document.Root.Get("openapi"))[:3]
			setting, err := readSetting(specimen.Settings)
			if err != nil {
				t.Fatal(err)
			}
			rules := settings{specimen.Rule: setting}
			got, err := lintDocument(document.Root, location{document.Source, "#/"}, draft, rules, documentResolver(document), false)
			if err != nil {
				t.Fatal(err)
			}

			if len(got) != len(specimen.Diagnostics) || len(got) > 0 && !reflect.DeepEqual(got, specimen.Diagnostics) {
				t.Errorf("got %s\nwant %s", jsonString(got), jsonString(specimen.Diagnostics))
			}
		})
	}
}

func TestOptionalRuleSpecimens(t *testing.T) {
	testFileSpecimens(t, "testdata/optional-rule-cases.json")
}
func TestExampleEdgeSpecimens(t *testing.T) {
	testFileSpecimens(t, "testdata/example-edge-cases.json")
}
func TestCombinedRuleSpecimens(t *testing.T) {
	testFileSpecimens(t, "testdata/combined-diagnostics.json")
}
func testFileSpecimens(t *testing.T, fixture string) {
	t.Helper()
	data, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	var cases map[string]struct {
		Rule        string
		Preset      string
		Document    json.RawMessage
		Files       map[string]json.RawMessage
		Diagnostics []types.LintIssue
		Settings    map[string]any
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for name, specimen := range cases {
		t.Run(name, func(t *testing.T) {
			dir, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			for filename, content := range specimen.Files {
				path := filepath.Join(dir, filename)
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, content, 0600); err != nil {
					t.Fatal(err)
				}
			}
			path := filepath.Join(dir, "spec.json")
			if err := os.WriteFile(path, specimen.Document, 0600); err != nil {
				t.Fatal(err)
			}
			document, err := bundle.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			draft := str(document.Root.Get("openapi"))[:3]
			var rules settings
			if specimen.Preset != "" {
				config, err := presetConfig(specimen.Preset)
				if err != nil {
					t.Fatal(err)
				}
				rules = config.forDraft(draft)
			} else {
				setting, err := readSetting(specimen.Settings)
				if err != nil {
					t.Fatal(err)
				}
				rules = settings{specimen.Rule: setting}
			}
			got, err := lintDocument(document.Root, location{document.Source, "#/"}, draft, rules, documentResolver(document), false)
			if err != nil {
				t.Fatal(err)
			}
			for i := range got {
				got[i].Message = strings.ReplaceAll(got[i].Message, dir, "<case>")
			}
			if len(got) != len(specimen.Diagnostics) || len(got) > 0 && !reflect.DeepEqual(got, specimen.Diagnostics) {
				t.Errorf("got %s\nwant %s", jsonString(got), jsonString(specimen.Diagnostics))
			}
		})
	}
}

func TestQuotedEnumDiagnostics(t *testing.T) {
	got := exampleEnumMessage([]any{"a\"b\nline", "plain"})
	if want := `must be equal to one of the allowed values "a\"b\nline", "plain"`; got != want {
		t.Errorf("got %q, want %q", got, want)
	}

	doc, err := bundle.Parse([]byte(`{"enum":["it's\nblue","it's\nblue"]}`))
	if err != nil {
		t.Fatal(err)
	}
	e := engine{rules: settings{"no-duplicated-enum-values": {Severity: "error"}}}
	e.schema(&visit{value: doc})
	if len(e.problems) != 1 || e.problems[0].Message != `Duplicated enum value found: "it's\nblue".` {
		t.Fatalf("unexpected enum diagnostics: %+v", e.problems)
	}
}
