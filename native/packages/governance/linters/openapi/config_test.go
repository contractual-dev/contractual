// SPDX-License-Identifier: Apache-2.0

package openapi

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/contractual-dev/contractual/native/packages/types"
)

func writeTestFile(t *testing.T, name, content string) {
	t.Helper()
	if err := os.WriteFile(name, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestConfigInheritance(t *testing.T) {
	path, err := filepath.Abs("../../../../../tests/fixtures/openapi/required-properties-base.yaml")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	writeTestFile(t, "base.yaml", `extends: [minimal]
rules:
  operation-summary: error
  info-license: warn
`)
	writeTestFile(t, "redocly.yaml", `extends: [./base.yaml]
rules:
  info-license: {severity: error, message: spike-license}
  operation-operationId: off
  security-defined: {severity: error, exceptions: [{path: /agents, methods: [POST]}]}
  operation-4xx-response: {severity: warn, excludedMethods: [POST]}
oas3_1Rules:
  operation-summary: off
`)
	actual, err := Lint(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantErrors := types.Array[types.LintIssue]{{Path: "#/info", Message: "spike-license", Rule: types.Some("info-license"), Severity: types.LintSeverityError}}
	wantWarnings := types.Array[types.LintIssue]{{Path: "#/openapi", Message: "Servers must be present.", Rule: types.Some("no-empty-servers"), Severity: types.LintSeverityWarning}}
	if !reflect.DeepEqual(actual.Errors, wantErrors) || !reflect.DeepEqual(actual.Warnings, wantWarnings) {
		t.Fatalf("unexpected diagnostics: %s", jsonString(actual))
	}
}

const orderSpec = `openapi: 3.1.0
info: {title: Ordered, version: "1.0.0"}
paths:
  /z:
    post:
      responses:
        default: {description: default}
  /a:
    get:
      summary: ""
      operationId: ""
      security: []
      responses:
        4XX: {description: problem}
components:
  schemas:
    Z: {type: string}
    A: {type: string}
`

func TestConfigDiscoveryIgnoreAndAlias(t *testing.T) {
	t.Chdir(t.TempDir())
	writeTestFile(t, "spec.yaml", orderSpec)
	initial, err := Lint("spec.yaml", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(initial.Errors) != 4 || len(initial.Warnings) != 7 {
		t.Fatalf("unexpected baseline: %s", jsonString(initial))
	}
	writeTestFile(t, ".redocly.yaml", "extends: [spec]\n")
	hidden, err := Lint("spec.yaml", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(initial, hidden) {
		t.Fatal("dotfile unexpectedly affected lint")
	}
	writeTestFile(t, "redocly.yaml", `extends: [recommended]
apis:
  sample:
    root: ./spec.yaml
    rules:
      security-defined: off
`)
	writeTestFile(t, ".redocly.lint-ignore.yaml", `spec.yaml:
  security-defined:
    - "#/paths/~1z/post"
`)
	configured, err := Lint("spec.yaml", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(initial, configured) {
		t.Fatalf("ignore or unselected alias changed findings: %s", jsonString(configured))
	}
}

func TestUnsupportedConfigFailsExplicitly(t *testing.T) {
	t.Chdir(t.TempDir())
	writeTestFile(t, "spec.yaml", orderSpec)
	for _, c := range []struct{ config, contains string }{
		{"plugins: [./plugin.mjs]\n", "plugins"},
		{"rules: {path-segment-plural: error}\n", "path-segment-plural"},
		{"rules: {component-name-unique: error}\n", "component-name-unique"},
		{"rules: {custom/check: error}\n", "custom/check"},
		{"extends: [myplugin/preset]\n", "myplugin/preset"},
	} {
		writeTestFile(t, "redocly.yaml", c.config)
		result, err := Lint("spec.yaml", nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Errors) != 1 || result.Errors[0].Rule.Or("") != "parse-error" || !strings.Contains(result.Errors[0].Message, c.contains) {
			t.Fatalf("unexpected error: %s", jsonString(result))
		}
	}
}

func TestReferenceDiagnostics(t *testing.T) {
	t.Chdir(t.TempDir())
	writeTestFile(t, "redocly.yaml", "rules: {no-unresolved-refs: error, no-unused-components: warn}\n")
	writeTestFile(t, "schema.yaml", `type: object
properties:
  parent:
    $ref: "#/"
  missing:
    $ref: "#/does-not-exist"
`)
	writeTestFile(t, "spec.yaml", `openapi: 3.1.0
info: {title: Reference test, version: "1"}
paths: {}
components:
  schemas:
    Used: {$ref: ./schema.yaml}
    Missing: {$ref: ./does-not-exist.yaml}
`)
	result, err := Lint("spec.yaml", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Errors) != 2 {
		t.Fatalf("unexpected reference diagnostics %s", jsonString(result))
	}
	if issue := result.Errors[0]; issue.Path != "#/properties/missing" || issue.Message != "Can't resolve $ref" {
		t.Errorf("unexpected missing local target: %s", jsonString(issue))
	}
	if issue := result.Errors[1]; issue.Path != "#/components/schemas/Missing" || !strings.Contains(issue.Message, "ENOENT") {
		t.Errorf("unexpected missing source: %s", jsonString(issue))
	}
}

func TestConfigLocalExtendsAndEmptySettings(t *testing.T) {
	t.Chdir(t.TempDir())
	writeTestFile(t, "spec.yaml", orderSpec)
	for _, content := range []string{"", "null\n", "extends: [missing.yaml]\n"} {
		writeTestFile(t, "redocly.yaml", content)
		result, err := Lint("spec.yaml", nil)
		if err != nil || len(result.Errors) != 0 || len(result.Warnings) != 0 {
			t.Fatalf("expected empty rule settings: %s %v", jsonString(result), err)
		}
	}
	writeTestFile(t, "base.yaml", "rules: {info-license: warn}\n")
	writeTestFile(t, "redocly.yaml", "extends: [base.yaml]\n")
	result, err := Lint("spec.yaml", nil)
	if err != nil || len(result.Errors) != 0 || len(result.Warnings) != 1 || result.Warnings[0].Rule.Or("") != "info-license" {
		t.Fatalf("unexpected relative config result: %s %v", jsonString(result), err)
	}
}

func TestExampleReferenceSetting(t *testing.T) {
	t.Chdir(t.TempDir())
	writeTestFile(t, "spec.yaml", `openapi: 3.1.0
info: {title: Spec, version: "1"}
components:
  schemas:
    X:
      example: {$ref: "#/missing"}
    Y:
      examples: [{$ref: "#/missing"}]
`)
	writeTestFile(t, "redocly.yaml", "rules: {no-unresolved-refs: error}\n")
	result, err := Lint("spec.yaml", nil)
	if err != nil || len(result.Errors) != 1 || result.Errors[0].Path != "#/components/schemas/X/example" {
		t.Fatalf("unexpected example ref findings: %s %v", jsonString(result), err)
	}
	writeTestFile(t, "redocly.yaml", "rules: {no-unresolved-refs: error}\nresolve: {doNotResolveExamples: true}\n")
	result, err = Lint("spec.yaml", nil)
	if err != nil || len(result.Errors) != 0 {
		t.Fatalf("unexpected example ref findings: %s %v", jsonString(result), err)
	}
}

func TestParseErrorCompatibility(t *testing.T) {
	t.Chdir(t.TempDir())
	writeTestFile(t, "redocly.yaml", "rules: {no-unresolved-refs: error}\n")
	abs, err := filepath.Abs("spec.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ content, message string }{
		{"", "Document must be JSON object, got undefined"},
		{"[]", "Document must be JSON object, got object"},
		{"hello", "Document must be JSON object, got string"},
		{"3", "Document must be JSON object, got number"},
		{"true", "Document must be JSON object, got boolean"},
		{"openapi: 3.0", "Invalid OpenAPI version: should be a string but got \"number\""},
		{"openapi: [\n", "deficient indentation in " + fmt.Sprintf("%q", abs) + " (2:1)"},
		{"a: 1\na: 2\n", "duplicated mapping key in " + fmt.Sprintf("%q", abs) + " (2:1)"},
		{"openapi: 3.1.0\ncomponents: {schemas: {A: {$ref: '#/components/schemas/A'}}}", "Self-referencing circular pointer"},
	} {
		writeTestFile(t, "spec.yaml", c.content)
		result, err := Lint("spec.yaml", nil)
		if err != nil || len(result.Errors) != 1 || result.Errors[0].Rule.Or("") != "parse-error" || result.Errors[0].Message != c.message {
			t.Fatalf("unexpected parse result for %q: %s %v, want %s", c.content, jsonString(result), err, c.message)
		}
	}
	writeTestFile(t, "bad.yaml", "type: [\n")
	badPath, err := filepath.Abs("bad.yaml")
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, "spec.yaml", "openapi: 3.1.0\ncomponents: {schemas: {A: {$ref: './bad.yaml'}}}")
	result, err := Lint("spec.yaml", nil)
	message := fmt.Sprintf("deficient indentation in %q (2:1)", badPath)
	if err != nil || len(result.Errors) != 2 || result.Errors[0].Path != "" || result.Errors[0].Message != "Failed to parse: "+message || result.Errors[1].Path != "#/components/schemas/A" || result.Errors[1].Message != "Can't resolve $ref: "+message {
		t.Fatalf("unexpected external parse result: %s %v", jsonString(result), err)
	}
}
